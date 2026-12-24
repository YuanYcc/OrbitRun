package web

import (
	"fmt"
	"net/http"
	"time"

	"github.com/onllm-dev/onwatch/v2/internal/store"
)

// currentOpenRouter returns OpenRouter credits status
func (h *Handler) currentOpenRouter(w http.ResponseWriter, r *http.Request) {
	respondJSON(w, http.StatusOK, h.buildOpenRouterCurrent())
}

// buildOpenRouterCurrent builds the OpenRouter current credits response map.
func (h *Handler) buildOpenRouterCurrent() map[string]interface{} {
	response, _, _ := h.buildOpenRouterCurrentOK()
	return response
}

// buildOpenRouterCurrentOK is buildOpenRouterCurrent with an explicit storage
// outcome. readOK is false only when the store read itself failed; the menubar
// then serves the last good card instead of this time.Now()-stamped fallback.
// hasData reports whether a stored snapshot backed the payload.
func (h *Handler) buildOpenRouterCurrentOK() (response map[string]interface{}, readOK bool, hasData bool) {
	now := time.Now().UTC()
	response = map[string]interface{}{
		"capturedAt": now.Format(time.RFC3339),
		"credits": map[string]interface{}{
			"name":        "Credits",
			"description": "OpenRouter API credits usage",
			"usage":       0.0,
			"limit":       nil,
			"remaining":   nil,
			"percent":     0.0,
			"isFreeTier":  false,
			"rate":        0.0,
			"projected":   0.0,
		},
	}

	if h.store != nil {
		latest, err := h.store.QueryLatestOpenRouter()
		if err != nil {
			h.logger.Error("failed to query latest OpenRouter snapshot", "error", err)
			return response, false, false
		}

		if latest != nil {
			hasData = true
			response["hasData"] = true
			response["capturedAt"] = latest.CapturedAt.Format(time.RFC3339)
			credits := map[string]interface{}{
				"name":        "Credits",
				"description": "OpenRouter API credits usage",
				"usage":       latest.Usage,
				"usageDaily":  latest.UsageDaily,
				"limit":       nil,
				"remaining":   nil,
				"percent":     0.0,
				"isFreeTier":  latest.IsFreeTier,
				"rate":        0.0,
				"projected":   0.0,
			}
			if latest.Limit != nil && *latest.Limit > 0 {
				credits["limit"] = *latest.Limit
				credits["percent"] = (latest.Usage / *latest.Limit) * 100
			}
			if latest.LimitRemaining != nil {
				credits["remaining"] = *latest.LimitRemaining
			}

			// Enrich with tracker data
			if h.openrouterTracker != nil {
				if summary, err := h.openrouterTracker.UsageSummary(); err == nil && summary != nil {
					credits["rate"] = summary.CurrentRate
					credits["projected"] = summary.ProjectedUsage
					credits["completedCycles"] = summary.CompletedCycles
					credits["avgPerCycle"] = summary.AvgPerCycle
					credits["peakCycle"] = summary.PeakCycle
					credits["totalTracked"] = summary.TotalTracked
					if !summary.TrackingSince.IsZero() {
						credits["trackingSince"] = summary.TrackingSince.Format(time.RFC3339)
					}
				}
			}

			response["credits"] = credits
		}
	}

	return response, true, hasData
}

// historyOpenRouter returns OpenRouter usage history
func (h *Handler) historyOpenRouter(w http.ResponseWriter, r *http.Request) {
	if h.store == nil {
		respondJSON(w, http.StatusOK, []interface{}{})
		return
	}

	rangeStr := r.URL.Query().Get("range")
	duration, err := parseTimeRange(rangeStr)
	if err != nil {
		respondError(w, http.StatusBadRequest, err.Error())
		return
	}

	now := time.Now().UTC()
	start := now.Add(-duration)
	end := now

	snapshots, err := h.store.QueryOpenRouterRangeSampled(start, end)
	if err != nil {
		h.logger.Error("failed to query OpenRouter history", "error", err)
		respondError(w, http.StatusInternalServerError, "failed to query history")
		return
	}

	step := downsampleStep(len(snapshots), maxChartPoints)
	last := len(snapshots) - 1
	histResp := make([]map[string]interface{}, 0, min(len(snapshots), maxChartPoints))
	for i, snapshot := range snapshots {
		if step > 1 && i != 0 && i != last && i%step != 0 {
			continue
		}
		entry := map[string]interface{}{
			"capturedAt": snapshot.CapturedAt.Format(time.RFC3339),
			"usage":      snapshot.Usage,
			"usageDaily": snapshot.UsageDaily,
		}
		if snapshot.Limit != nil && *snapshot.Limit > 0 {
			entry["percent"] = (snapshot.Usage / *snapshot.Limit) * 100
		}
		histResp = append(histResp, entry)
	}

	respondJSON(w, http.StatusOK, histResp)
}

// cyclesOpenRouter returns OpenRouter cycle data
func (h *Handler) cyclesOpenRouter(w http.ResponseWriter, r *http.Request) {
	if h.store == nil {
		respondJSON(w, http.StatusOK, []interface{}{})
		return
	}

	quotaType := "credits"
	response := make([]map[string]interface{}, 0)

	active, err := h.store.QueryActiveOpenRouterCycle(quotaType)
	if err != nil {
		h.logger.Error("failed to query active OpenRouter cycle", "error", err)
		respondError(w, http.StatusInternalServerError, "failed to query cycles")
		return
	}

	if active != nil {
		response = append(response, openrouterCycleToMap(active))
	}

	history, err := h.store.QueryOpenRouterCycleHistory(quotaType, 200)
	if err != nil {
		h.logger.Error("failed to query OpenRouter cycle history", "error", err)
		respondError(w, http.StatusInternalServerError, "failed to query cycles")
		return
	}

	for _, cycle := range history {
		response = append(response, openrouterCycleToMap(cycle))
	}

	respondJSON(w, http.StatusOK, response)
}

func openrouterCycleToMap(cycle *store.OpenRouterResetCycle) map[string]interface{} {
	result := map[string]interface{}{
		"id":           cycle.ID,
		"quotaType":    cycle.QuotaType,
		"cycleStart":   cycle.CycleStart.Format(time.RFC3339),
		"cycleEnd":     nil,
		"peakRequests": cycle.PeakUsage,
		"totalDelta":   cycle.TotalDelta,
	}

	if cycle.CycleEnd != nil {
		result["cycleEnd"] = cycle.CycleEnd.Format(time.RFC3339)
	}

	return result
}

// summaryOpenRouter returns OpenRouter usage summary
func (h *Handler) summaryOpenRouter(w http.ResponseWriter, r *http.Request) {
	respondJSON(w, http.StatusOK, h.buildOpenRouterSummaryMap())
}

// buildOpenRouterSummaryMap builds the OpenRouter summary response.
func (h *Handler) buildOpenRouterSummaryMap() map[string]interface{} {
	response := map[string]interface{}{
		"credits": map[string]interface{}{
			"quotaType":       "credits",
			"currentUsage":    0.0,
			"currentLimit":    0.0,
			"usagePercent":    0.0,
			"currentRate":     0.0,
			"projectedUsage":  0.0,
			"completedCycles": 0,
			"avgPerCycle":     0.0,
			"peakCycle":       0.0,
			"totalTracked":    0.0,
			"trackingSince":   nil,
		},
	}

	if h.openrouterTracker != nil {
		if summary, err := h.openrouterTracker.UsageSummary(); err == nil && summary != nil {
			response["credits"] = map[string]interface{}{
				"quotaType":       summary.QuotaType,
				"currentUsage":    summary.CurrentUsage,
				"currentLimit":    summary.CurrentLimit,
				"usagePercent":    summary.UsagePercent,
				"currentRate":     summary.CurrentRate,
				"projectedUsage":  summary.ProjectedUsage,
				"completedCycles": summary.CompletedCycles,
				"avgPerCycle":     summary.AvgPerCycle,
				"peakCycle":       summary.PeakCycle,
				"totalTracked":    summary.TotalTracked,
				"trackingSince":   nil,
				"isFreeTier":      summary.IsFreeTier,
			}
			if !summary.TrackingSince.IsZero() {
				response["credits"].(map[string]interface{})["trackingSince"] = summary.TrackingSince.Format(time.RFC3339)
			}
		}
		return response
	}

	// Fallback to snapshot-only summary
	if h.store != nil {
		latest, err := h.store.QueryLatestOpenRouter()
		if err != nil {
			h.logger.Error("failed to query latest OpenRouter snapshot", "error", err)
			return response
		}
		if latest != nil {
			creditsMap := response["credits"].(map[string]interface{})
			creditsMap["currentUsage"] = latest.Usage
			if latest.Limit != nil && *latest.Limit > 0 {
				creditsMap["currentLimit"] = *latest.Limit
				creditsMap["usagePercent"] = (latest.Usage / *latest.Limit) * 100
			}
		}
	}

	return response
}

// insightsOpenRouter returns OpenRouter insights
func (h *Handler) insightsOpenRouter(w http.ResponseWriter, r *http.Request, rangeDur time.Duration) {
	hidden := h.getHiddenInsightKeys()
	respondInsights(w, h.buildOpenRouterInsights(hidden))
}

// buildOpenRouterInsights builds the OpenRouter insights response.
func (h *Handler) buildOpenRouterInsights(hidden map[string]bool) insightsResponse {
	resp := insightsResponse{Stats: []insightStat{}, Insights: []insightItem{}}

	if h.store == nil {
		return resp
	}

	latest, err := h.store.QueryLatestOpenRouter()
	markPartial(&resp.partial, err)
	if err != nil {
		h.logger.Error("failed to query OpenRouter data for insights", "error", err)
		return resp
	}

	if latest == nil {
		resp.Insights = append(resp.Insights, insightItem{
			Type: "info", Severity: "info",
			Title: "Getting Started",
			Desc:  "Keep OrbitRun running to collect OpenRouter usage data. Insights appear after a few snapshots.",
		})
		return resp
	}

	// Stats cards
	if !hidden["usage"] {
		usageLabel := fmt.Sprintf("$%.4f", latest.Usage)
		resp.Stats = append(resp.Stats, insightStat{
			Label: "Total Usage", Value: usageLabel, Sublabel: "credits consumed",
		})
	}

	if !hidden["daily_usage"] {
		dailyLabel := fmt.Sprintf("$%.4f", latest.UsageDaily)
		resp.Stats = append(resp.Stats, insightStat{
			Label: "Daily Usage", Value: dailyLabel, Sublabel: "today",
		})
	}

	if latest.Limit != nil && *latest.Limit > 0 && !hidden["remaining"] {
		remaining := *latest.Limit - latest.Usage
		if remaining < 0 {
			remaining = 0
		}
		pct := (latest.Usage / *latest.Limit) * 100
		resp.Stats = append(resp.Stats, insightStat{
			Label: "Remaining", Value: fmt.Sprintf("$%.4f", remaining), Sublabel: fmt.Sprintf("%.1f%% used", pct),
		})
	}

	if h.openrouterTracker != nil {
		if summary, err := h.openrouterTracker.UsageSummary(); err == nil && summary != nil {
			if !hidden["rate"] && summary.CurrentRate > 0 {
				resp.Stats = append(resp.Stats, insightStat{
					Label: "Usage Rate", Value: fmt.Sprintf("$%.4f/hr", summary.CurrentRate), Sublabel: "current rate",
				})
			}
		}
	}

	// Insights
	if latest.IsFreeTier && !hidden["free_tier"] {
		resp.Insights = append(resp.Insights, insightItem{
			Key: "free_tier", Type: "info", Severity: "info",
			Title: "Free Tier",
			Desc:  "You're on the OpenRouter free tier. Some models may have limited access.",
		})
	}

	if latest.Limit != nil && *latest.Limit > 0 {
		pct := (latest.Usage / *latest.Limit) * 100
		if pct >= 90 {
			if !hidden["high_usage"] {
				resp.Insights = append(resp.Insights, insightItem{
					Key: "high_usage", Type: "warning", Severity: "negative",
					Title:  "High Credit Usage",
					Metric: fmt.Sprintf("%.1f%%", pct), Sublabel: "of credit limit used",
					Desc: fmt.Sprintf("You've used %.1f%% of your $%.2f credit limit.", pct, *latest.Limit),
				})
			}
		} else if pct >= 75 && !hidden["moderate_usage"] {
			resp.Insights = append(resp.Insights, insightItem{
				Key: "moderate_usage", Type: "info", Severity: "warning",
				Title:  "Moderate Credit Usage",
				Metric: fmt.Sprintf("%.1f%%", pct), Sublabel: "of credit limit used",
				Desc: fmt.Sprintf("You've used %.1f%% of your $%.2f credit limit.", pct, *latest.Limit),
			})
		}
	}

	return resp
}

// cycleOverviewOpenRouter returns OpenRouter cycle overview.
func (h *Handler) cycleOverviewOpenRouter(w http.ResponseWriter, r *http.Request) {
	if h.store == nil {
		respondJSON(w, http.StatusOK, map[string]interface{}{"cycles": []interface{}{}})
		return
	}

	quotaType := "credits"
	var cycles []map[string]interface{}

	if active, err := h.store.QueryActiveOpenRouterCycle(quotaType); err == nil && active != nil {
		cycles = append(cycles, openrouterCycleToMap(active))
	}
	if history, err := h.store.QueryOpenRouterCycleHistory(quotaType, 50); err == nil {
		for _, c := range history {
			cycles = append(cycles, openrouterCycleToMap(c))
		}
	}

	respondJSON(w, http.StatusOK, map[string]interface{}{
		"groupBy":    quotaType,
		"provider":   "openrouter",
		"quotaNames": []string{"credits"},
		"cycles":     cycles,
	})
}

// loggingHistoryOpenRouter returns OpenRouter polling history.
func (h *Handler) loggingHistoryOpenRouter(w http.ResponseWriter, r *http.Request) {
	if h.store == nil {
		respondJSON(w, http.StatusOK, map[string]interface{}{"provider": "openrouter", "quotaNames": []string{}, "logs": []interface{}{}})
		return
	}

	start, end, limit := h.loggingHistoryRangeAndLimit(r)

	snapshots, err := h.store.QueryOpenRouterRange(start, end, limit)
	if err != nil {
		h.logger.Error("failed to query OpenRouter logging history", "error", err)
		respondError(w, http.StatusInternalServerError, "failed to query history")
		return
	}

	quotaNames := []string{"credits"}
	type quotaVal struct {
		Name     string
		Value    float64
		Limit    float64
		Percent  float64
		HasValue bool
		HasLimit bool
	}

	capturedAt := make([]string, 0, len(snapshots))
	ids := make([]int64, 0, len(snapshots))
	series := make([]map[string]quotaVal, 0, len(snapshots))

	for _, snap := range snapshots {
		capturedAt = append(capturedAt, snap.CapturedAt.Format(time.RFC3339))
		ids = append(ids, snap.ID)

		limitVal := 0.0
		pct := 0.0
		hasLimit := false
		if snap.Limit != nil && *snap.Limit > 0 {
			limitVal = *snap.Limit
			pct = (snap.Usage / *snap.Limit) * 100
			hasLimit = true
		}

		row := map[string]quotaVal{
			"credits": {
				Name:     "credits",
				Value:    snap.Usage,
				Limit:    limitVal,
				Percent:  pct,
				HasValue: true,
				HasLimit: hasLimit,
			},
		}
		series = append(series, row)
	}

	// Build logs manually since loggingHistoryRowsFromSnapshots expects specific types
	logs := make([]map[string]interface{}, 0, len(snapshots))
	for i := range snapshots {
		entry := map[string]interface{}{
			"capturedAt": capturedAt[i],
			"id":         ids[i],
			"quotas":     map[string]interface{}{},
		}
		quotas := map[string]interface{}{}
		for _, qn := range quotaNames {
			if qv, ok := series[i][qn]; ok {
				quotas[qn] = map[string]interface{}{
					"name":     qv.Name,
					"value":    qv.Value,
					"limit":    qv.Limit,
					"percent":  qv.Percent,
					"hasValue": qv.HasValue,
					"hasLimit": qv.HasLimit,
				}
			}
		}
		entry["quotas"] = quotas
		logs = append(logs, entry)
	}

	respondJSON(w, http.StatusOK, map[string]interface{}{
		"provider":   "openrouter",
		"quotaNames": quotaNames,
		"logs":       logs,
	})
}
