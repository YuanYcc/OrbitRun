package web

import (
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/onllm-dev/onwatch/v2/internal/api"
	"github.com/onllm-dev/onwatch/v2/internal/store"
)

type minimaxMergedSample struct {
	CapturedAt     time.Time
	Used           int
	Remaining      int
	Total          int
	UsedPercent    float64
	ResetAt        *time.Time
	TimeUntilReset time.Duration
	WindowStart    *time.Time
	WindowEnd      *time.Time
	// Weekly quota data (zero when not available).
	HasWeeklyQuota    bool
	WeeklyUsed        int
	WeeklyRemain      int
	WeeklyTotal       int
	WeeklyUsedPercent float64
	WeeklyResetAt     *time.Time
}

// currentMiniMax returns current MiniMax model usage.
func (h *Handler) currentMiniMax(w http.ResponseWriter, r *http.Request) {
	accountID := h.parseMiniMaxAccountID(r)
	respondJSON(w, http.StatusOK, h.buildMiniMaxCurrent(accountID))
}

// buildMiniMaxCurrent builds current MiniMax response.
func (h *Handler) buildMiniMaxCurrent(accountID int64) map[string]interface{} {
	response, _, _ := h.buildMiniMaxCurrentOK(accountID)
	return response
}

// buildMiniMaxCurrentOK is buildMiniMaxCurrent with an explicit storage
// outcome. readOK is false only when the store read itself failed; the menubar
// then serves the last good card instead of the fallback payload stamped now.
// hasData reports whether a stored snapshot backed the payload.
func (h *Handler) buildMiniMaxCurrentOK(accountID int64) (response map[string]interface{}, readOK bool, hasData bool) {
	now := time.Now().UTC()
	response = map[string]interface{}{
		"capturedAt":  now.Format(time.RFC3339),
		"quotas":      []interface{}{},
		"sharedQuota": false,
	}
	if h.store == nil {
		return response, true, false
	}

	latest, err := h.store.QueryLatestMiniMax(accountID)
	if err != nil {
		h.logger.Error("failed to query latest MiniMax snapshot", "error", err)
		return response, false, false
	}
	if latest == nil {
		return response, true, false
	}
	hasData = true

	response["capturedAt"] = latest.CapturedAt.Format(time.RFC3339)

	buildQuota := func(quota api.MiniMaxModelQuota, summaryModelName string) map[string]interface{} {
		q := map[string]interface{}{
			"name":         quota.ModelName,
			"displayName":  api.MiniMaxDisplayName(quota.ModelName),
			"total":        quota.Total,
			"used":         quota.Used,
			"remaining":    quota.Remain,
			"usagePercent": quota.UsedPercent,
			"status":       minimaxUsageStatus(quota.UsedPercent),
		}
		if quota.ResetAt != nil {
			q["resetAt"] = quota.ResetAt.Format(time.RFC3339)
			putResetCountdown(q, time.Until(*quota.ResetAt))
		}
		if h.minimaxTracker != nil && summaryModelName != "" {
			if summary, err := h.minimaxTracker.UsageSummary(summaryModelName, accountID); err == nil && summary != nil {
				q["currentRate"] = summary.CurrentRate
				q["projectedUsage"] = summary.ProjectedUsage
			}
		}
		return q
	}

	buildWeeklyQuota := func(quota api.MiniMaxModelQuota, displayNameOverride string) map[string]interface{} {
		displayName := "Weekly " + api.MiniMaxDisplayName(quota.ModelName)
		if displayNameOverride != "" {
			displayName = displayNameOverride
		}
		q := map[string]interface{}{
			"name":         "weekly_" + quota.ModelName,
			"displayName":  displayName,
			"total":        quota.WeeklyTotal,
			"used":         quota.WeeklyUsed,
			"remaining":    quota.WeeklyRemain,
			"usagePercent": quota.WeeklyUsedPercent,
			"status":       minimaxUsageStatus(quota.WeeklyUsedPercent),
			"isWeekly":     true,
		}
		if quota.WeeklyResetAt != nil {
			q["resetAt"] = quota.WeeklyResetAt.Format(time.RFC3339)
			putResetCountdown(q, time.Until(*quota.WeeklyResetAt))
		}
		if quota.WeeklyWindowStart != nil {
			q["windowStart"] = quota.WeeklyWindowStart.Format(time.RFC3339)
		}
		if quota.WeeklyWindowEnd != nil {
			q["windowEnd"] = quota.WeeklyWindowEnd.Format(time.RFC3339)
		}
		return q
	}

	groups := latest.GroupByPool()
	dailyQuotas := make([]map[string]interface{}, 0, len(groups))
	weeklyQuotas := make([]map[string]interface{}, 0)
	allShared := len(groups) == 1 && len(groups[0].ModelNames) > 1

	for _, g := range groups {
		displayName := api.MiniMaxGroupDisplayName(g.ModelNames)
		summaryModel := g.ModelNames[0]

		q := buildQuota(g.Quota, summaryModel)
		q["name"] = displayName
		q["displayName"] = displayName
		if len(g.ModelNames) > 1 {
			q["sharedModels"] = g.ModelNames
		}
		dailyQuotas = append(dailyQuotas, q)

		if g.Quota.HasWeeklyQuota && (g.Quota.WeeklyTotal > 0 || g.Quota.WeeklyUsed > 0) {
			weeklyName := "Wkly " + displayName
			wq := buildWeeklyQuota(g.Quota, weeklyName)
			wq["name"] = "wkly_" + displayName
			if len(g.ModelNames) > 1 {
				wq["sharedModels"] = g.ModelNames
			}
			weeklyQuotas = append(weeklyQuotas, wq)
		}
	}

	// All daily quotas first, then all weekly quotas.
	quotas := make([]map[string]interface{}, 0, len(dailyQuotas)+len(weeklyQuotas))
	quotas = append(quotas, dailyQuotas...)
	quotas = append(quotas, weeklyQuotas...)

	response["sharedQuota"] = allShared
	if len(weeklyQuotas) > 0 {
		response["weeklyQuotas"] = weeklyQuotas
	}
	response["quotas"] = quotas
	applyDisplayModeToResponse(response, h.getDisplayMode("minimax"))
	return response, true, hasData
}

func minimaxSharedModelSummary(models []string) string {
	if len(models) == 0 {
		return ""
	}
	short := make([]string, 0, len(models))
	for _, model := range models {
		short = append(short, strings.TrimPrefix(model, "MiniMax-"))
	}
	return strings.Join(short, ", ")
}

func minimaxUsageStatus(usagePercent float64) string {
	switch {
	case usagePercent >= 95:
		return "critical"
	case usagePercent >= 80:
		return "danger"
	case usagePercent >= 50:
		return "warning"
	default:
		return "healthy"
	}
}

func minimaxInsightSeverity(usagePercent float64) string {
	switch minimaxUsageStatus(usagePercent) {
	case "critical":
		return "critical"
	case "danger", "warning":
		return "warning"
	default:
		return "positive"
	}
}

func minimaxStatusLabel(usagePercent float64) string {
	switch minimaxUsageStatus(usagePercent) {
	case "critical":
		return "Critical"
	case "danger":
		return "High"
	case "warning":
		return "Warning"
	default:
		return "Healthy"
	}
}

func minimaxRepresentativeModel(snapshot *api.MiniMaxSnapshot) string {
	if snapshot == nil || len(snapshot.Models) == 0 {
		return ""
	}
	// Prefer a model with an active quota allocation; the response also lists
	// inactive/discontinued models with zero totals that should not represent
	// the account's cycle overview.
	for _, m := range snapshot.Models {
		if m.ModelName != "" && (m.Total > 0 || m.Used > 0) {
			return m.ModelName
		}
	}
	return snapshot.Models[0].ModelName
}

func minimaxIsSharedGroup(groupBy string) bool {
	groupBy = strings.TrimSpace(groupBy)
	if groupBy == "" {
		return false
	}
	return strings.EqualFold(groupBy, minimaxSharedQuotaKey) || strings.EqualFold(groupBy, minimaxSharedQuotaDisplayName)
}

func minimaxSharedCrossQuota(quota *api.MiniMaxModelQuota) store.CrossQuotaEntry {
	if quota == nil {
		return store.CrossQuotaEntry{Name: minimaxSharedQuotaKey}
	}
	return store.CrossQuotaEntry{
		Name:         minimaxSharedQuotaKey,
		Value:        float64(quota.Used),
		Limit:        float64(quota.Total),
		Percent:      quota.UsedPercent,
		StartPercent: 0,
		Delta:        quota.UsedPercent,
	}
}

func minimaxMergedSamplesFromSnapshots(snapshots []*api.MiniMaxSnapshot) []minimaxMergedSample {
	samples := make([]minimaxMergedSample, 0, len(snapshots))
	for _, snap := range snapshots {
		if snap == nil || len(snap.Models) == 0 {
			continue
		}
		var quota *api.MiniMaxModelQuota
		if snap.IsSharedQuota() {
			quota = snap.MergedQuota()
		} else {
			quota = &snap.Models[0]
		}
		if quota == nil {
			continue
		}
		samples = append(samples, minimaxMergedSample{
			CapturedAt:        snap.CapturedAt,
			Used:              quota.Used,
			Remaining:         quota.Remain,
			Total:             quota.Total,
			UsedPercent:       quota.UsedPercent,
			ResetAt:           quota.ResetAt,
			TimeUntilReset:    quota.TimeUntilReset,
			WindowStart:       quota.WindowStart,
			WindowEnd:         quota.WindowEnd,
			HasWeeklyQuota:    quota.HasWeeklyQuota,
			WeeklyUsed:        quota.WeeklyUsed,
			WeeklyRemain:      quota.WeeklyRemain,
			WeeklyTotal:       quota.WeeklyTotal,
			WeeklyUsedPercent: quota.WeeklyUsedPercent,
			WeeklyResetAt:     quota.WeeklyResetAt,
		})
	}
	sort.Slice(samples, func(i, j int) bool {
		return samples[i].CapturedAt.Before(samples[j].CapturedAt)
	})
	return samples
}

func minimaxCurrentWindowSamples(samples []minimaxMergedSample, latest minimaxMergedSample) []minimaxMergedSample {
	if len(samples) == 0 {
		return nil
	}
	filtered := make([]minimaxMergedSample, 0, len(samples))
	for _, sample := range samples {
		if latest.WindowStart != nil && sample.CapturedAt.Before(*latest.WindowStart) {
			continue
		}
		if latest.ResetAt != nil {
			if sample.ResetAt == nil {
				continue
			}
			diff := latest.ResetAt.Sub(*sample.ResetAt)
			if diff < 0 {
				diff = -diff
			}
			if diff > time.Second {
				continue
			}
		}
		filtered = append(filtered, sample)
	}
	if len(filtered) == 0 {
		return samples
	}
	return filtered
}

func minimaxDailyUsage(samples []minimaxMergedSample) []struct {
	day   time.Time
	value float64
} {
	if len(samples) < 2 {
		return nil
	}
	usageByDay := map[time.Time]float64{}
	prev := samples[0]
	for _, sample := range samples[1:] {
		delta := sample.Used - prev.Used
		if delta < 0 {
			prev = sample
			continue
		}
		day := time.Date(sample.CapturedAt.Year(), sample.CapturedAt.Month(), sample.CapturedAt.Day(), 0, 0, 0, 0, time.UTC)
		usageByDay[day] += float64(delta)
		prev = sample
	}
	if len(usageByDay) == 0 {
		return nil
	}
	days := make([]struct {
		day   time.Time
		value float64
	}, 0, len(usageByDay))
	for day, value := range usageByDay {
		days = append(days, struct {
			day   time.Time
			value float64
		}{day: day, value: value})
	}
	sort.Slice(days, func(i, j int) bool { return days[i].day.Before(days[j].day) })
	return days
}

func minimaxTrendDirection(days []struct {
	day   time.Time
	value float64
}) string {
	if len(days) < 2 {
		return "Stable"
	}
	mid := len(days) / 2
	if mid == 0 {
		return "Stable"
	}
	var firstTotal float64
	for _, day := range days[:mid] {
		firstTotal += day.value
	}
	var secondTotal float64
	for _, day := range days[mid:] {
		secondTotal += day.value
	}
	firstAvg := firstTotal / float64(mid)
	secondAvg := secondTotal / float64(len(days)-mid)
	diff := secondAvg - firstAvg
	threshold := 5.0
	if firstAvg > 0 {
		relative := firstAvg * 0.15
		if relative > threshold {
			threshold = relative
		}
	}
	switch {
	case diff > threshold:
		return "Increasing"
	case diff < -threshold:
		return "Decreasing"
	default:
		return "Stable"
	}
}

func minimaxProjectionSummary(projectedUsage, total int) string {
	if total <= 0 {
		return fmt.Sprintf("%d requests", projectedUsage)
	}
	projectedPercent := float64(projectedUsage) / float64(total) * 100
	return fmt.Sprintf("%d/%d (%.1f%%)", projectedUsage, total, projectedPercent)
}

func minimaxUsageRecommendation(projectedUsage, total int, timeToExhaustion, timeUntilReset time.Duration) string {
	if total <= 0 {
		return "Keep collecting data to validate the plan."
	}
	projectedPercent := float64(projectedUsage) / float64(total) * 100
	if timeToExhaustion > 0 && timeUntilReset > 0 && timeToExhaustion < timeUntilReset {
		return "Current rate would exhaust the pool before reset; reduce usage or increase capacity."
	}
	switch {
	case projectedPercent >= 90:
		return "Projected usage is high for this window; monitor closely."
	case projectedPercent >= 60:
		return "Usage is rising but remains within the current plan."
	default:
		return "Current plan remains adequate at the present burn rate."
	}
}

func minimaxBurnStatus(projectedUsage, total int, timeToExhaustion, timeUntilReset time.Duration) string {
	if total <= 0 {
		return "Waiting for enough data to model burn rate."
	}
	projectedPercent := float64(projectedUsage) / float64(total) * 100
	if timeToExhaustion > 0 && timeUntilReset > 0 && timeToExhaustion < timeUntilReset {
		return "Quota exhaustion is projected before the reset window."
	}
	if projectedPercent >= 80 {
		return "Current rate would consume most of the pool before reset."
	}
	if projectedPercent <= 10 {
		return "Current rate is well within the available quota."
	}
	return "Current burn rate remains within the available quota."
}
