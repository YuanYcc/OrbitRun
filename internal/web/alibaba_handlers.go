package web

import (
	"fmt"
	"math"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/onllm-dev/onwatch/v2/internal/api"
	"github.com/onllm-dev/onwatch/v2/internal/store"
	"github.com/onllm-dev/onwatch/v2/internal/tracker"
)

var alibabaQuotaDisplayOrder = map[string]int{
	api.AlibabaQuotaFiveHour: 1,
	api.AlibabaQuotaWeekly:   2,
	api.AlibabaQuotaMonthly:  3,
}

var alibabaDisplayNames = map[string]string{
	api.AlibabaQuotaFiveHour: "5-Hour",
	api.AlibabaQuotaWeekly:   "Weekly",
	api.AlibabaQuotaMonthly:  "Monthly",
}

func alibabaDisplayName(name string) string {
	if dn, ok := alibabaDisplayNames[name]; ok {
		return dn
	}
	return name
}

func alibabaQuotaOrder(name string) int {
	if order, ok := alibabaQuotaDisplayOrder[name]; ok {
		return order
	}
	return 99
}

// alibabaQuotaNames lists the windows in display order.
func alibabaQuotaNames() []string {
	return []string{api.AlibabaQuotaFiveHour, api.AlibabaQuotaWeekly, api.AlibabaQuotaMonthly}
}

// alibabaInsightsResponse is the JSON payload for Alibaba insights.
type alibabaInsightsResponse struct {
	Stats    []alibabaInsightStat `json:"stats"`
	Insights []insightItem        `json:"insights"`
	// partial marks an answer built after a swallowed read error; it is
	// served but never cached.
	partial bool
}

func (r alibabaInsightsResponse) isPartial() bool { return r.partial }

// alibabaInsightStat carries linked forecast metadata for the dashboard.
type alibabaInsightStat struct {
	Value    string `json:"value"`
	Label    string `json:"label"`
	Sublabel string `json:"sublabel,omitempty"`
	Key      string `json:"key,omitempty"`
	Metric   string `json:"metric,omitempty"`
	Severity string `json:"severity,omitempty"`
	Desc     string `json:"desc,omitempty"`
}

// ── Current ──

func (h *Handler) currentAlibaba(w http.ResponseWriter, r *http.Request) {
	respondJSON(w, http.StatusOK, h.buildAlibabaCurrent(h.parseAlibabaAccountID(r)))
}

// buildAlibabaCurrent builds the current Alibaba response for one account.
func (h *Handler) buildAlibabaCurrent(accountID int64) map[string]interface{} {
	response, _, _ := h.buildAlibabaCurrentOK(accountID)
	return response
}

// buildAlibabaCurrentOK is buildAlibabaCurrent with an explicit storage
// outcome. readOK is false only when the read that supplied the payload failed.
func (h *Handler) buildAlibabaCurrentOK(accountID int64) (response map[string]interface{}, readOK bool, hasData bool) {
	now := time.Now().UTC()
	response = map[string]interface{}{
		"capturedAt": now.Format(time.RFC3339),
		"quotas":     []interface{}{},
	}
	if h.store == nil {
		return response, true, false
	}

	latest, err := h.store.QueryLatestAlibaba(accountID)
	if err != nil {
		h.logger.Error("failed to query latest Alibaba snapshot", "error", err)
		// The dashboard tells this apart from "no data yet" by the readOK flag
		// and keeps its last-known cards instead of blanking the grid.
		response["readOK"] = false
		return response, false, false
	}
	if latest == nil {
		return response, true, false
	}
	hasData = true

	response["capturedAt"] = latest.CapturedAt.Format(time.RFC3339)
	if latest.SpecCode != "" {
		response["plan"] = latest.SpecCode
	}
	if latest.Status != "" {
		response["subscriptionStatus"] = latest.Status
	}
	response["remainingDays"] = latest.RemainingDays
	response["autoRenew"] = latest.AutoRenew
	if latest.EndTime != nil {
		response["periodEnd"] = latest.EndTime.Format(time.RFC3339)
	}

	// One summary per quota per request: UsageSummary runs an active-cycle
	// query, a bounded history scan and a latest-snapshot read.
	summaries := map[string]*tracker.AlibabaSummary{}
	summaryFor := func(name string) *tracker.AlibabaSummary {
		if h.alibabaTracker == nil {
			return nil
		}
		if cached, ok := summaries[name]; ok {
			return cached
		}
		summary, sErr := h.alibabaTracker.UsageSummary(name, accountID)
		if sErr != nil {
			summary = nil
		}
		summaries[name] = summary
		return summary
	}

	quotas := append([]api.AlibabaQuota(nil), latest.Quotas...)
	sort.SliceStable(quotas, func(i, j int) bool {
		left, right := alibabaQuotaOrder(quotas[i].Name), alibabaQuotaOrder(quotas[j].Name)
		if left != right {
			return left < right
		}
		return quotas[i].Name < quotas[j].Name
	})

	age := now.Sub(latest.CapturedAt)
	out := make([]interface{}, 0, len(quotas))
	for _, q := range quotas {
		qMap := map[string]interface{}{
			"name":          q.Name,
			"displayName":   alibabaDisplayName(q.Name),
			"utilization":   q.Utilization,
			"limit":         100,
			"used":          q.Utilization,
			"format":        "percent",
			"status":        utilStatus(q.Utilization),
			"lastUpdatedAt": latest.CapturedAt.Format(time.RFC3339),
			"ageSeconds":    int64(age.Seconds()),
			"isStale":       age > 30*time.Minute,
		}
		if q.ResetsAt != nil {
			timeUntilReset := time.Until(*q.ResetsAt)
			qMap["resetsAt"] = q.ResetsAt.Format(time.RFC3339)
			qMap["timeUntilReset"] = formatDuration(timeUntilReset)
			qMap["timeUntilResetSeconds"] = int64(timeUntilReset.Seconds())
		}
		if summary := summaryFor(q.Name); summary != nil {
			qMap["currentRate"] = summary.CurrentRate
			qMap["projectedUtil"] = summary.ProjectedUtil
			if !summary.TrackingSince.IsZero() {
				qMap["trackingSince"] = summary.TrackingSince.Format(time.RFC3339)
			}
		}
		out = append(out, qMap)
	}
	response["quotas"] = out
	applyDisplayModeToResponse(response, h.getDisplayMode("alibaba"))
	return response, true, hasData
}

// ── History ──

// alibabaHistoryRows converts snapshots to the { capturedAt, quotas: [...] }
// rows the single-provider chart reads.
func alibabaHistoryRows(snapshots []*api.AlibabaSnapshot) []map[string]interface{} {
	rows := make([]map[string]interface{}, 0, len(snapshots))
	for _, snap := range snapshots {
		quotas := make([]map[string]interface{}, 0, len(snap.Quotas))
		for _, q := range snap.Quotas {
			qMap := map[string]interface{}{
				"name":        q.Name,
				"utilization": q.Utilization,
			}
			if q.ResetsAt != nil {
				qMap["resetsAt"] = q.ResetsAt.Format(time.RFC3339)
			}
			quotas = append(quotas, qMap)
		}
		rows = append(rows, map[string]interface{}{
			"capturedAt": snap.CapturedAt.Format(time.RFC3339),
			"quotas":     quotas,
		})
	}
	return rows
}

// alibabaFlatHistory converts snapshots to the downsampled flat
// { capturedAt, <quota>: utilization } rows the combined view reads.
func alibabaFlatHistory(snapshots []*api.AlibabaSnapshot) []map[string]interface{} {
	step := downsampleStep(len(snapshots), maxChartPoints)
	last := len(snapshots) - 1
	data := make([]map[string]interface{}, 0, min(len(snapshots), maxChartPoints))
	for i, snap := range snapshots {
		if step > 1 && i != 0 && i != last && i%step != 0 {
			continue
		}
		entry := map[string]interface{}{"capturedAt": snap.CapturedAt.Format(time.RFC3339)}
		for _, q := range snap.Quotas {
			entry[q.Name] = q.Utilization
		}
		data = append(data, entry)
	}
	return data
}

func (h *Handler) historyAlibaba(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	if h.store == nil {
		respondJSON(w, http.StatusOK, []interface{}{})
		return
	}

	start, end := parseProviderHistoryRange(r.URL.Query().Get("range"))
	snapshots, err := h.store.QueryAlibabaChartRange(start, end, h.parseAlibabaAccountID(r))
	if err != nil {
		h.logger.Error("failed to query Alibaba history", "error", err)
		respondError(w, http.StatusInternalServerError, "failed to query history")
		return
	}
	respondJSON(w, http.StatusOK, alibabaHistoryRows(snapshots))
}

// ── Cycles ──

func alibabaCycleToMap(c *store.AlibabaResetCycle, active bool) map[string]interface{} {
	cycleMap := map[string]interface{}{
		"id":              c.ID,
		"quotaName":       c.QuotaName,
		"cycleStart":      c.CycleStart.Format(time.RFC3339),
		"cycleEnd":        nil,
		"peakUtilization": c.PeakUtilization,
		"totalDelta":      c.TotalDelta,
		"isActive":        active,
	}
	if c.CycleEnd != nil {
		cycleMap["cycleEnd"] = c.CycleEnd.Format(time.RFC3339)
	}
	if c.ResetsAt != nil {
		cycleMap["resetsAt"] = c.ResetsAt.Format(time.RFC3339)
		if active {
			cycleMap["timeUntilReset"] = formatDuration(time.Until(*c.ResetsAt))
		}
	}
	return cycleMap
}

func (h *Handler) cyclesAlibaba(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	if h.store == nil {
		respondJSON(w, http.StatusOK, []interface{}{})
		return
	}

	accountID := h.parseAlibabaAccountID(r)
	quotaName := r.URL.Query().Get("type")
	if quotaName == "" {
		quotaName = api.AlibabaQuotaFiveHour
	}

	active, err := h.store.QueryActiveAlibabaCycle(quotaName, accountID)
	if err != nil {
		h.logger.Error("failed to query active Alibaba cycle", "error", err)
		respondError(w, http.StatusInternalServerError, "failed to query cycles")
		return
	}
	history, err := h.store.QueryAlibabaCycleHistory(quotaName, accountID, 50)
	if err != nil {
		h.logger.Error("failed to query Alibaba cycle history", "error", err)
		respondError(w, http.StatusInternalServerError, "failed to query cycles")
		return
	}

	cycles := make([]map[string]interface{}, 0, len(history)+1)
	if active != nil {
		cycles = append(cycles, alibabaCycleToMap(active, true))
	}
	for _, c := range history {
		cycles = append(cycles, alibabaCycleToMap(c, false))
	}
	respondJSON(w, http.StatusOK, cycles)
}

func (h *Handler) cycleOverviewAlibaba(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	if h.store == nil {
		respondJSON(w, http.StatusOK, map[string]interface{}{"cycles": []interface{}{}})
		return
	}

	// The dashboard sends `groupBy`; accept `group_by` too.
	groupBy := r.URL.Query().Get("groupBy")
	if groupBy == "" {
		groupBy = r.URL.Query().Get("group_by")
	}
	if groupBy == "" {
		groupBy = api.AlibabaQuotaFiveHour
	}

	overview, err := h.store.QueryAlibabaCycleOverview(groupBy, cycleOverviewProviderLimit(r), h.parseAlibabaAccountID(r))
	if err != nil {
		h.logger.Error("failed to query Alibaba cycle overview", "error", err)
		respondError(w, http.StatusInternalServerError, "failed to query cycle overview")
		return
	}

	respondJSON(w, http.StatusOK, map[string]interface{}{
		"groupBy":    groupBy,
		"provider":   "alibaba",
		"quotaNames": alibabaQuotaNames(),
		"cycles":     cycleOverviewRowsToJSON(overview),
	})
}

// ── Summary ──

func (h *Handler) summaryAlibaba(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	respondJSON(w, http.StatusOK, h.buildAlibabaSummaryMap(h.parseAlibabaAccountID(r)))
}

func (h *Handler) buildAlibabaSummaryMap(accountID int64) map[string]interface{} {
	if h.store == nil || h.alibabaTracker == nil {
		return map[string]interface{}{}
	}

	quotaNames, err := h.store.QueryAllAlibabaQuotaNames(accountID)
	if err != nil {
		h.logger.Error("failed to query Alibaba quota names", "error", err)
		return map[string]interface{}{}
	}

	result := make(map[string]interface{})
	for _, name := range quotaNames {
		summary, err := h.alibabaTracker.UsageSummary(name, accountID)
		if err != nil || summary == nil {
			continue
		}
		entry := map[string]interface{}{
			"currentUtil":     summary.CurrentUtil,
			"completedCycles": summary.CompletedCycles,
			"peakCycle":       summary.PeakCycle,
			"avgPerCycle":     summary.AvgPerCycle,
			"totalTracked":    summary.TotalTracked,
		}
		if summary.ResetsAt != nil {
			entry["resetsAt"] = summary.ResetsAt.Format(time.RFC3339)
			entry["timeUntilReset"] = formatDuration(summary.TimeUntilReset)
		}
		result[name] = entry
	}
	return result
}

// ── Insights ──

type alibabaQuotaRate struct {
	Rate          float64
	HasRate       bool
	TimeToReset   time.Duration
	TimeToExhaust time.Duration
	ExhaustsFirst bool
	ProjectedPct  float64
}

func (h *Handler) computeAlibabaRate(quotaName string, currentUtil float64, summary *tracker.AlibabaSummary, accountID int64) alibabaQuotaRate {
	var result alibabaQuotaRate

	if summary != nil && summary.ResetsAt != nil {
		result.TimeToReset = time.Until(*summary.ResetsAt)
	}

	if h.store != nil {
		points, err := h.store.QueryAlibabaUtilizationSeries(quotaName, time.Now().Add(-30*time.Minute), accountID)
		if err == nil && len(points) >= 2 {
			first, last := points[0], points[len(points)-1]
			// A short burst cannot support an hourly projection.
			if elapsed := last.CapturedAt.Sub(first.CapturedAt); elapsed >= 20*time.Minute {
				result.Rate = math.Max(0, last.Utilization-first.Utilization) / elapsed.Hours()
				result.HasRate = true
			}
		}
	}

	if !result.HasRate && summary != nil && summary.CurrentRate > 0 {
		result.Rate = summary.CurrentRate
		result.HasRate = true
	}

	if result.HasRate && result.Rate > 0 {
		if remaining := 100 - currentUtil; remaining > 0 {
			result.TimeToExhaust = time.Duration(remaining / result.Rate * float64(time.Hour))
		}
		if result.TimeToReset > 0 {
			result.ProjectedPct = currentUtil + (result.Rate * result.TimeToReset.Hours())
			if result.ProjectedPct > 100 {
				result.ProjectedPct = 100
			}
			result.ExhaustsFirst = result.TimeToExhaust > 0 && result.TimeToExhaust < result.TimeToReset
		}
	}
	return result
}

func buildAlibabaBurnRateInsight(quota api.AlibabaQuota, rate alibabaQuotaRate) insightItem {
	item := insightItem{
		Key:   fmt.Sprintf("forecast_%s", quota.Name),
		Title: fmt.Sprintf("%s Burn Rate", alibabaDisplayName(quota.Name)),
	}
	if !rate.HasRate {
		return item
	}

	projected := quota.Utilization
	if rate.ProjectedPct > projected {
		projected = rate.ProjectedPct
	}
	sublabel := fmt.Sprintf("~%.0f%% by reset", projected)
	if rate.TimeToReset > 0 {
		sublabel = fmt.Sprintf("~%.0f%% by reset in %s", projected, formatDuration(rate.TimeToReset))
	}

	item.Type = "forecast"
	item.Sublabel = sublabel
	if rate.Rate < 0.01 {
		item.Severity = "positive"
		item.Metric = "Flat"
		item.Desc = fmt.Sprintf("Currently at %.0f%%. No measurable increase in the last 30 minutes, so this window is on pace to finish near %.0f%%.", quota.Utilization, projected)
		return item
	}

	item.Metric = fmt.Sprintf("%.1f%%/hr", rate.Rate)
	switch {
	case rate.ExhaustsFirst:
		item.Severity = "negative"
		item.Desc = fmt.Sprintf("Currently at %.0f%%. At this rate, projected %.0f%% by reset and likely to exhaust in %s before reset.", quota.Utilization, projected, formatDuration(rate.TimeToExhaust))
	case rate.ProjectedPct >= 80:
		item.Severity = "warning"
		item.Desc = fmt.Sprintf("Currently at %.0f%%. At this rate, projected %.0f%% by reset.", quota.Utilization, projected)
	default:
		item.Severity = "positive"
		item.Desc = fmt.Sprintf("Currently at %.0f%%. At this rate, projected %.0f%% by reset.", quota.Utilization, projected)
	}
	return item
}

func (h *Handler) insightsAlibaba(w http.ResponseWriter, r *http.Request, rangeDur time.Duration) {
	hidden := h.getHiddenInsightKeys()
	respondInsights(w, h.buildAlibabaInsights(h.parseAlibabaAccountID(r), hidden, rangeDur))
}

// alibabaPeriodSublabel describes the time left on the plan period. A past end
// time is an expired plan, not a quota window about to reset, so it must not
// reuse formatDuration's "Resetting..." label.
func alibabaPeriodSublabel(remaining time.Duration) string {
	if remaining < 0 {
		return "Expired"
	}
	return formatDuration(remaining)
}

func (h *Handler) buildAlibabaInsights(accountID int64, hidden map[string]bool, _ time.Duration) alibabaInsightsResponse {
	resp := alibabaInsightsResponse{Stats: []alibabaInsightStat{}, Insights: []insightItem{}}
	if h.store == nil {
		return resp
	}

	latest, err := h.store.QueryLatestAlibaba(accountID)
	markPartial(&resp.partial, err)
	if err != nil || latest == nil || len(latest.Quotas) == 0 {
		return resp
	}

	if latest.SpecCode != "" {
		value := strings.ToUpper(latest.SpecCode[:1]) + latest.SpecCode[1:]
		if latest.Status != "" {
			value = fmt.Sprintf("%s (%s)", value, strings.ToLower(latest.Status))
		}
		resp.Stats = append(resp.Stats, alibabaInsightStat{Label: "Plan", Value: value})
	}
	if latest.EndTime != nil {
		label := "Expires"
		if latest.AutoRenew {
			label = "Renews"
		}
		resp.Stats = append(resp.Stats, alibabaInsightStat{
			Label:    label,
			Value:    latest.EndTime.UTC().Format("Jan 2"),
			Sublabel: alibabaPeriodSublabel(time.Until(*latest.EndTime)),
		})
	}

	quotas := append([]api.AlibabaQuota(nil), latest.Quotas...)
	sort.SliceStable(quotas, func(i, j int) bool {
		left, right := alibabaQuotaOrder(quotas[i].Name), alibabaQuotaOrder(quotas[j].Name)
		if left != right {
			return left < right
		}
		return quotas[i].Name < quotas[j].Name
	})

	for _, quota := range quotas {
		var summary *tracker.AlibabaSummary
		if h.alibabaTracker != nil {
			if s, sErr := h.alibabaTracker.UsageSummary(quota.Name, accountID); sErr == nil {
				summary = s
			}
		}
		rate := h.computeAlibabaRate(quota.Name, quota.Utilization, summary, accountID)
		insightKey := fmt.Sprintf("forecast_%s", quota.Name)
		if hidden[insightKey] {
			continue
		}
		insight := buildAlibabaBurnRateInsight(quota, rate)
		if insight.Metric == "" {
			continue
		}
		resp.Stats = append(resp.Stats, alibabaInsightStat{
			Key:      insightKey,
			Label:    fmt.Sprintf("%s Burn Rate", alibabaDisplayName(quota.Name)),
			Value:    insight.Metric,
			Sublabel: insight.Sublabel,
			Metric:   insight.Metric,
			Severity: insight.Severity,
			Desc:     insight.Desc,
		})
		if insight.Severity == "negative" || insight.Severity == "warning" {
			resp.Insights = appendWindowInsight(resp.Insights, insight)
		}
	}

	resp.Stats, resp.Insights = boundWindowInsights(resp.Stats, resp.Insights)
	return resp
}

// ── Logging history ──

func (h *Handler) loggingHistoryAlibaba(w http.ResponseWriter, r *http.Request) {
	if h.store == nil {
		respondJSON(w, http.StatusOK, map[string]interface{}{"logs": []interface{}{}})
		return
	}

	start, end, limit := h.loggingHistoryRangeAndLimit(r)
	snapshots, err := h.store.QueryAlibabaRange(start, end, h.parseAlibabaAccountID(r), limit)
	if err != nil {
		h.logger.Error("failed to query Alibaba snapshots", "error", err)
		respondError(w, http.StatusInternalServerError, "failed to query logging history")
		return
	}

	quotaNames := alibabaQuotaNames()
	capturedAt := make([]time.Time, 0, len(snapshots))
	ids := make([]int64, 0, len(snapshots))
	series := make([]map[string]loggingHistoryCrossQuota, 0, len(snapshots))
	for _, snap := range snapshots {
		capturedAt = append(capturedAt, snap.CapturedAt)
		ids = append(ids, snap.ID)
		row := make(map[string]loggingHistoryCrossQuota, len(snap.Quotas))
		for _, q := range snap.Quotas {
			row[q.Name] = loggingHistoryCrossQuota{
				Format:   "percent",
				ResetsAt: q.ResetsAt,
				Name:     q.Name,
				Value:    q.Utilization,
				Limit:    100,
				Percent:  q.Utilization,
				HasValue: true,
				HasLimit: true,
			}
		}
		series = append(series, row)
	}

	respondJSON(w, http.StatusOK, map[string]interface{}{
		"provider":   "alibaba",
		"quotaNames": quotaNames,
		"logs":       loggingHistoryRowsFromSnapshots(capturedAt, ids, quotaNames, series),
	})
}
