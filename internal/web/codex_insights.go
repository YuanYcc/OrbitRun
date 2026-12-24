package web

import (
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/onllm-dev/onwatch/v2/internal/api"
	"github.com/onllm-dev/onwatch/v2/internal/tracker"
)

// codexInsightSeverity returns an insight severity based on usage percentage for Codex.
// Uses the same thresholds as codexUtilStatus for consistency.
func codexInsightSeverity(util float64) string {
	return codexUtilStatus(util)
}

func (h *Handler) summaryCodex(w http.ResponseWriter, r *http.Request) {
	accountID := parseCodexAccountID(r)
	respondJSON(w, http.StatusOK, h.buildCodexSummaryMap(accountID))
}

func (h *Handler) buildCodexSummaryMap(accountID int64) map[string]interface{} {
	response := map[string]interface{}{}
	if h.codexTracker == nil || h.store == nil {
		return response
	}
	latest, err := h.store.QueryLatestCodex(accountID)
	if err != nil || latest == nil {
		return response
	}
	for _, q := range latest.Quotas {
		if summary, err := h.codexTracker.UsageSummary(accountID, q.Name); err == nil && summary != nil {
			response[q.Name] = buildCodexSummaryResponse(summary)
		}
	}
	return response
}

func buildCodexSummaryResponse(summary *tracker.CodexSummary) map[string]interface{} {
	result := map[string]interface{}{
		"quotaName":       summary.QuotaName,
		"currentUtil":     summary.CurrentUtil,
		"currentRate":     summary.CurrentRate,
		"projectedUtil":   summary.ProjectedUtil,
		"completedCycles": summary.CompletedCycles,
		"avgPerCycle":     summary.AvgPerCycle,
		"peakCycle":       summary.PeakCycle,
		"totalTracked":    summary.TotalTracked,
		"trackingSince":   nil,
	}
	if summary.ResetsAt != nil {
		result["resetsAt"] = summary.ResetsAt.Format(time.RFC3339)
		// A reset already in the past reads as "reset due" rather than the
		// perpetual "Resetting..." that formatDuration would produce (#147).
		if summary.TimeUntilReset < 0 {
			result["timeUntilReset"] = "reset due"
			result["resetElapsed"] = true
		} else {
			result["timeUntilReset"] = formatDuration(summary.TimeUntilReset)
		}
	}
	if !summary.TrackingSince.IsZero() {
		result["trackingSince"] = summary.TrackingSince.Format(time.RFC3339)
	}
	return result
}

func (h *Handler) insightsCodex(w http.ResponseWriter, r *http.Request, rangeDur time.Duration) {
	accountID := parseCodexAccountID(r)
	hidden := h.getHiddenInsightKeys()
	respondInsights(w, h.buildCodexInsights(accountID, hidden, rangeDur))
}

func (h *Handler) buildCodexInsights(accountID int64, hidden map[string]bool, _ time.Duration) insightsResponse {
	resp := insightsResponse{Stats: []insightStat{}, Insights: []insightItem{}}
	if h.store == nil {
		return resp
	}
	latest, err := h.store.QueryLatestCodex(accountID)
	markPartial(&resp.partial, err)
	if err != nil || latest == nil {
		resp.Insights = append(resp.Insights, insightItem{Type: "info", Severity: "info", Copy: cxcopy(map[string]string{"title": "gettingStarted", "description": "gettingStartedDesc"}), Title: "Getting Started", Desc: "Keep OrbitRun running to collect Codex usage data. Insights will appear after a few snapshots."})
		return resp
	}
	normalizedLatest := *latest
	normalizedLatest.Quotas = codexNormalizeQuotasForPlan(latest.PlanType, latest.Quotas)

	quotaNames, quotaNamesErr := h.store.QueryAllCodexQuotaNames()
	markPartial(&resp.partial, quotaNamesErr)
	summaries := map[string]*tracker.CodexSummary{}
	if h.codexTracker != nil {
		for _, name := range quotaNames {
			if s, err := h.codexTracker.UsageSummary(accountID, name); err == nil && s != nil {
				normalizedName := codexNormalizedQuotaName(latest.PlanType, name)
				if existing, exists := summaries[normalizedName]; !exists || existing == nil {
					summaries[normalizedName] = s
				}
			}
		}
	}

	// Stats cards: keep non-duplicate metadata only.
	if latest.PlanType != "" {
		resp.Stats = append(resp.Stats, insightStat{
			Value: codexPlanLabel(latest.PlanType),
			Label: "Plan", Copy: cxcopy(map[string]string{"label": "plan"}),
		})
	}

	// Replace "Last Sample" with historical behavior metrics.
	windowStart := time.Now().UTC().Add(-30 * 24 * time.Hour)
	primaryQuotaName := "five_hour"
	primaryQuotaLabel := api.CodexDisplayName(primaryQuotaName)
	if codexIsFreePlan(latest.PlanType) {
		primaryQuotaName = "seven_day"
		primaryQuotaLabel = api.CodexDisplayName(primaryQuotaName)
	}

	primaryCycles, err := h.store.QueryCodexCyclesSince(accountID, primaryQuotaName, windowStart)
	markPartial(&resp.partial, err)
	if codexIsFreePlan(latest.PlanType) && (err != nil || len(primaryCycles) == 0) {
		if legacyCycles, legacyErr := h.store.QueryCodexCyclesSince(accountID, "five_hour", windowStart); legacyErr == nil {
			primaryCycles = legacyCycles
			err = nil
		}
	}
	if err == nil && len(primaryCycles) > 0 {
		var totalDelta float64
		var peak float64
		for _, c := range primaryCycles {
			totalDelta += c.TotalDelta
			if c.PeakUtilization > peak {
				peak = c.PeakUtilization
			}
		}
		resp.Stats = append(resp.Stats, insightStat{
			Value:    fmt.Sprintf("%.1f%%", totalDelta/float64(len(primaryCycles))),
			Label:    fmt.Sprintf("Average %s Usage/Cycle", primaryQuotaLabel),
			Copy:     &insightCopy{Window: primaryQuotaName, Fields: map[string]string{"label": "meanUsage", "sublabel": "cycleCount"}, Args: map[string]string{"count": fmt.Sprint(len(primaryCycles))}},
			Sublabel: fmt.Sprintf("%d cycles (30d)", len(primaryCycles)),
		})
		resp.Stats = append(resp.Stats, insightStat{
			Value: fmt.Sprintf("%.1f%%", peak),
			Label: fmt.Sprintf("%s Peak (30d)", primaryQuotaLabel),
			Copy:  &insightCopy{Window: primaryQuotaName, Fields: map[string]string{"label": "peak30"}},
		})
	} else if active, err := h.store.QueryActiveCodexCycle(accountID, primaryQuotaName); err == nil && active != nil {
		resp.Stats = append(resp.Stats, insightStat{
			Value:    fmt.Sprintf("%.1f%%", active.TotalDelta),
			Label:    fmt.Sprintf("%s Delta (Current)", primaryQuotaLabel),
			Sublabel: fmt.Sprintf("peak %.1f%%", active.PeakUtilization),
			Copy:     &insightCopy{Window: primaryQuotaName, Fields: map[string]string{"label": "delta", "sublabel": "peakValue"}, Args: map[string]string{"peak": fmt.Sprintf("%.1f", active.PeakUtilization)}},
		})
		resp.Stats = append(resp.Stats, insightStat{
			Value: fmt.Sprintf("%.1f%%", active.PeakUtilization),
			Label: fmt.Sprintf("%s Peak (Current)", primaryQuotaLabel),
			Copy:  &insightCopy{Window: primaryQuotaName, Fields: map[string]string{"label": "peakCurrent"}},
		})
	} else if codexIsFreePlan(latest.PlanType) {
		if legacyActive, legacyErr := h.store.QueryActiveCodexCycle(accountID, "five_hour"); legacyErr == nil && legacyActive != nil {
			resp.Stats = append(resp.Stats, insightStat{
				Value:    fmt.Sprintf("%.1f%%", legacyActive.TotalDelta),
				Label:    fmt.Sprintf("%s Delta (Current)", primaryQuotaLabel),
				Sublabel: fmt.Sprintf("peak %.1f%%", legacyActive.PeakUtilization),
				Copy:     &insightCopy{Window: primaryQuotaName, Fields: map[string]string{"label": "delta", "sublabel": "peakValue"}, Args: map[string]string{"peak": fmt.Sprintf("%.1f", legacyActive.PeakUtilization)}},
			})
			resp.Stats = append(resp.Stats, insightStat{
				Value: fmt.Sprintf("%.1f%%", legacyActive.PeakUtilization),
				Label: fmt.Sprintf("%s Peak (Current)", primaryQuotaLabel),
				Copy:  &insightCopy{Window: primaryQuotaName, Fields: map[string]string{"label": "peakCurrent"}},
			})
		}
	}

	quotaByName := map[string]*api.CodexQuota{}
	for i := range normalizedLatest.Quotas {
		quotaByName[normalizedLatest.Quotas[i].Name] = &normalizedLatest.Quotas[i]
	}

	// Keep explicit burn-rate insights using proper display names.
	if !hidden["forecast_five_hour"] && !codexIsFreePlan(latest.PlanType) {
		if q := quotaByName["five_hour"]; q != nil {
			displayName := api.CodexDisplayName("five_hour")
			resp.Insights = append(resp.Insights, buildCodexQuotaBurnRateInsight("forecast_five_hour", displayName+" Burn Rate", q, summaries["five_hour"]))
		}
	}
	if !hidden["forecast_seven_day"] {
		if q := quotaByName["seven_day"]; q != nil {
			displayName := api.CodexDisplayName("seven_day")
			resp.Insights = append(resp.Insights, buildCodexQuotaBurnRateInsight("forecast_seven_day", displayName+" Burn Rate", q, summaries["seven_day"]))
		}
	}

	if !hidden["forecast_code_review"] {
		if reviewInsight, ok := h.buildCodexReviewPaceInsight(&normalizedLatest, summaries); ok {
			resp.Insights = append(resp.Insights, reviewInsight)
		}
	}

	// Weekly pace insight (inspired by CodexBar's "on pace/deficit/reserve" model).
	if !hidden["weekly_pace"] {
		if paceInsight, ok := h.buildCodexWeeklyPaceInsight(&normalizedLatest, summaries); ok {
			resp.Insights = append(resp.Insights, paceInsight)
		}
	}

	if len(resp.Insights) == 0 {
		resp.Insights = append(resp.Insights, insightItem{
			Type:     "info",
			Severity: "info",
			Title:    "Collecting Insights",
			Copy:     cxcopy(map[string]string{"title": "collecting", "description": "collectingDesc"}),
			Desc:     "Keep OrbitRun running to collect enough Codex history for burn-rate and pace analytics.",
		})
	}

	return resp
}

func codexPlanLabel(plan string) string {
	if plan == "" {
		return ""
	}
	switch strings.ToLower(strings.TrimSpace(plan)) {
	case "pro":
		return "Pro (More)"
	case "prolite":
		return "Pro"
	case "promax":
		return "Pro (Max)"
	}
	plan = strings.ReplaceAll(plan, "_", " ")
	parts := strings.Fields(plan)
	for i := range parts {
		if len(parts[i]) == 0 {
			continue
		}
		parts[i] = strings.ToUpper(parts[i][:1]) + strings.ToLower(parts[i][1:])
	}
	return strings.Join(parts, " ")
}

const codexProUsageSourceNote = "Pro (More) weekly usage comes from Codex's usage API. Codex CLI /status may show a different effective percentage; OrbitRun displays the API-reported value unchanged."

func codexUsageSourceNote(planType string) string {
	if strings.EqualFold(strings.TrimSpace(planType), "pro") {
		return codexProUsageSourceNote
	}
	return ""
}

func codexQuotaInsightLabel(name string) string {
	switch name {
	case "five_hour":
		return "Short Window"
	case "seven_day":
		return "Weekly Window"
	default:
		return api.CodexDisplayName(name)
	}
}

func buildCodexQuotaBurnRateInsight(key string, title string, quota *api.CodexQuota, summary *tracker.CodexSummary) insightItem {
	projected := quota.Utilization
	if summary != nil && summary.ProjectedUtil > projected {
		projected = summary.ProjectedUtil
	}
	sublabel := fmt.Sprintf("~%.0f%% by reset", projected)
	cp := &insightCopy{Window: quota.Name, Fields: map[string]string{"title": "burnRate", "metric": "analyzing", "sublabel": "byReset", "description": "burnCollect"}, Args: map[string]string{"projected": fmt.Sprintf("%.0f", projected), "used": fmt.Sprintf("%.0f", quota.Utilization)}}

	if summary != nil && summary.CurrentRate > 0.01 {
		cp.Fields["metric"] = "rate"
		cp.Args["rate"] = fmt.Sprintf("%.1f", summary.CurrentRate)
		cp.Fields["description"] = "burnDesc"
		desc := fmt.Sprintf("Currently at %.0f%%. At this rate, projected %.0f%% by reset.", quota.Utilization, projected)
		if summary.ResetsAt != nil && summary.TimeUntilReset > 0 {
			cp.Fields["description"] = "burnDescTimed"
			cp.ResetSeconds = int64(summary.TimeUntilReset.Seconds())
			desc = fmt.Sprintf("Currently at %.0f%%. At this rate, projected %.0f%% by reset in %s.", quota.Utilization, projected, formatDuration(summary.TimeUntilReset))
		}
		return insightItem{
			Key: key, Copy: cp,
			Type:     "forecast",
			Severity: codexInsightSeverity(quota.Utilization),
			Title:    title,
			Metric:   fmt.Sprintf("%.1f%%/hr", summary.CurrentRate),
			Sublabel: sublabel,
			Desc:     desc,
		}
	}

	return insightItem{
		Key: key, Copy: cp,
		Type:     "info",
		Severity: "info",
		Title:    title,
		Metric:   "Analyzing...",
		Sublabel: sublabel,
		Desc:     fmt.Sprintf("Currently at %.0f%%. Collecting more snapshots to estimate burn rate and refine reset projection.", quota.Utilization),
	}
}

func (h *Handler) buildCodexReviewPaceInsight(latest *api.CodexSnapshot, summaries map[string]*tracker.CodexSummary) (insightItem, bool) {
	var reviewQuota *api.CodexQuota
	for i := range latest.Quotas {
		if latest.Quotas[i].Name == "code_review" {
			reviewQuota = &latest.Quotas[i]
			break
		}
	}
	if reviewQuota == nil {
		return insightItem{}, false
	}

	remaining := 100 - reviewQuota.Utilization
	if remaining < 0 {
		remaining = 0
	}

	cp := &insightCopy{Fields: map[string]string{"title": "review", "sublabel": "remaining", "metric": "analyzing", "description": "reviewCollect"}, Args: map[string]string{"remaining": fmt.Sprintf("%.0f", remaining)}}
	item := insightItem{
		Copy: cp, Key: "forecast_code_review",
		Type:     "forecast",
		Title:    "Review Request Pace",
		Sublabel: fmt.Sprintf("%.0f%% remaining", remaining),
	}

	summary := summaries["code_review"]
	if summary == nil || summary.CurrentRate <= 0.01 {
		item.Severity = "info"
		item.Metric = "Analyzing..."
		item.Desc = fmt.Sprintf("%.0f%% remaining. Collecting more snapshots to estimate review request pace.", remaining)
		return item, true
	}

	projected := reviewQuota.Utilization
	if summary.ProjectedUtil > projected {
		projected = summary.ProjectedUtil
	}
	cp.Fields["metric"] = "rate"
	cp.Args["rate"] = fmt.Sprintf("%.1f", summary.CurrentRate)
	cp.Fields["sublabel"] = "byReset"
	cp.Args["projected"] = fmt.Sprintf("%.0f", projected)
	cp.Fields["description"] = "reviewDesc"
	item.Severity = codexRemainingStatus(remaining)
	item.Metric = fmt.Sprintf("%.1f%%/hr", summary.CurrentRate)
	item.Sublabel = fmt.Sprintf("~%.0f%% by reset", projected)
	item.Desc = fmt.Sprintf("%.0f%% remaining. At this pace, projected %.0f%% used by reset.", remaining, projected)
	if summary.ResetsAt != nil && summary.TimeUntilReset > 0 {
		cp.Fields["description"] = "reviewDescTimed"
		cp.ResetSeconds = int64(summary.TimeUntilReset.Seconds())
		item.Desc = fmt.Sprintf(
			"%.0f%% remaining. At this pace, projected %.0f%% used by reset in %s.",
			remaining,
			projected,
			formatDuration(summary.TimeUntilReset),
		)
	}

	return item, true
}

// isWorkDay returns whether the given weekday is a work day for the mode.
func isWorkDay(wd time.Weekday, mode string) bool {
	switch mode {
	case "5-day":
		return wd != time.Saturday && wd != time.Sunday
	case "6-day":
		return wd != time.Sunday
	default:
		return true
	}
}

// countWorkTime returns fractional work days in [from, to).
// Full work days contribute 1.0; partial days contribute the elapsed fraction.
// Non-work days contribute 0. Window is always <=7 days.
func countWorkTime(from, to time.Time, mode string) float64 {
	dayDur := 24 * time.Hour
	total := 0.0
	for d := from; d.Before(to); d = d.Add(dayDur) {
		if !isWorkDay(d.Weekday(), mode) {
			continue
		}
		dayEnd := d.Add(dayDur)
		if dayEnd.After(to) {
			total += to.Sub(d).Seconds() / dayDur.Seconds()
		} else {
			total += 1.0
		}
	}
	return total
}

func (h *Handler) buildCodexWeeklyPaceInsight(latest *api.CodexSnapshot, summaries map[string]*tracker.CodexSummary) (insightItem, bool) {
	var weeklyQuota *api.CodexQuota
	for i := range latest.Quotas {
		if latest.Quotas[i].Name == "seven_day" {
			weeklyQuota = &latest.Quotas[i]
			break
		}
	}
	if weeklyQuota == nil || weeklyQuota.ResetsAt == nil {
		return insightItem{}, false
	}

	now := time.Now()
	window := 7 * 24 * time.Hour
	timeUntilReset := weeklyQuota.ResetsAt.Sub(now)
	if timeUntilReset <= 0 || timeUntilReset > window {
		return insightItem{}, false
	}

	// Compute expected pace based on configured mode.
	paceMode := h.getCodexPaceMode()
	var expectedUsed float64
	todayIsOff := false
	if paceMode == "5-day" || paceMode == "6-day" {
		windowStart := weeklyQuota.ResetsAt.Add(-window)
		totalWork := countWorkTime(windowStart, *weeklyQuota.ResetsAt, paceMode)
		elapsedWork := countWorkTime(windowStart, now, paceMode)
		if totalWork > 0 {
			expectedUsed = (elapsedWork / totalWork) * 100
		} else {
			// Fallback to calendar if no work days in window.
			elapsed := window - timeUntilReset
			expectedUsed = (elapsed.Seconds() / window.Seconds()) * 100
		}
		todayIsOff = !isWorkDay(now.Weekday(), paceMode)
	} else {
		elapsed := window - timeUntilReset
		expectedUsed = (elapsed.Seconds() / window.Seconds()) * 100
	}

	delta := weeklyQuota.Utilization - expectedUsed
	if delta < 0 {
		delta = -delta
	}

	cp := &insightCopy{Fields: map[string]string{"title": "weeklyPace", "description": "paceDesc"}, Args: map[string]string{"used": fmt.Sprintf("%.0f", weeklyQuota.Utilization), "expected": fmt.Sprintf("%.0f", expectedUsed)}}
	item := insightItem{Copy: cp,
		Key:      "weekly_pace",
		Type:     "trend",
		Severity: "info",
		Title:    "Weekly Pace",
	}

	// Mode suffix for description clarity.
	modeSuffix := ""
	if paceMode == "5-day" || paceMode == "6-day" {
		cp.Args["workdays"] = strings.TrimSuffix(paceMode, "-day")
		cp.Fields["description"] = "paceDescWorkdays"
		modeSuffix = fmt.Sprintf(" [%s]", paceMode)
	}

	rawDelta := weeklyQuota.Utilization - expectedUsed
	switch {
	case rawDelta >= -2 && rawDelta <= 2:
		cp.Fields["metric"] = "onPace"
		cp.Args["delta"] = fmt.Sprintf("%.0f", delta)
		item.Metric = "On pace"
		item.Severity = "positive"
		item.Desc = fmt.Sprintf("Weekly usage is tracking expected pace (%.0f%% used vs %.0f%% expected by now).%s", weeklyQuota.Utilization, expectedUsed, modeSuffix)
	case rawDelta > 2:
		cp.Fields["metric"] = "overPace"
		cp.Args["delta"] = fmt.Sprintf("%.0f", delta)
		item.Metric = fmt.Sprintf("%.0f%% over pace", rawDelta)
		item.Severity = "warning"
		item.Desc = fmt.Sprintf("Weekly usage is ahead of pace (%.0f%% used vs %.0f%% expected by now).%s", weeklyQuota.Utilization, expectedUsed, modeSuffix)
	default:
		cp.Fields["metric"] = "reserve"
		cp.Args["delta"] = fmt.Sprintf("%.0f", delta)
		item.Metric = fmt.Sprintf("%.0f%% in reserve", delta)
		item.Severity = "positive"
		item.Desc = fmt.Sprintf("Weekly usage is below pace (%.0f%% used vs %.0f%% expected by now).%s", weeklyQuota.Utilization, expectedUsed, modeSuffix)
	}

	// Sublabel: weekend/off-day indicator takes priority.
	if todayIsOff {
		cp.Fields["sublabel"] = "offDay"
		item.Sublabel = "off day - pace paused"
	} else if summary := summaries["seven_day"]; summary != nil && summary.CurrentRate > 0 && summary.ResetsAt != nil {
		hoursLeft := summary.TimeUntilReset.Hours()
		if hoursLeft > 0 {
			projected := weeklyQuota.Utilization + (summary.CurrentRate * hoursLeft)
			if projected <= 100 {
				cp.Fields["sublabel"] = "lasts"
				item.Sublabel = "lasts until reset"
			} else {
				cp.Fields["sublabel"] = "risk"
				item.Sublabel = "risk before reset"
			}
		}
	}

	return item, true
}
