package web

import (
	"fmt"
	"net/http"
	"time"

	"github.com/onllm-dev/onwatch/v2/internal/api"
	"github.com/onllm-dev/onwatch/v2/internal/tracker"
)

// summaryMiniMax returns MiniMax usage summary.
func (h *Handler) summaryMiniMax(w http.ResponseWriter, r *http.Request) {
	respondJSON(w, http.StatusOK, h.buildMiniMaxSummaryMap(h.parseMiniMaxAccountID(r)))
}

func (h *Handler) buildMiniMaxSummaryMap(accountID int64) map[string]interface{} {
	response := map[string]interface{}{}
	if h.minimaxTracker == nil || h.store == nil {
		return response
	}
	minimaxAccID := accountID
	if minimaxAccID == 0 {
		minimaxAccID = h.defaultMiniMaxAccountID()
	}
	latest, err := h.store.QueryLatestMiniMax(minimaxAccID)
	if err != nil || latest == nil {
		return response
	}
	if latest.IsSharedQuota() {
		summary, err := h.minimaxTracker.UsageSummary(latest.Models[0].ModelName, minimaxAccID)
		if err != nil || summary == nil {
			return response
		}
		item := buildMiniMaxSummaryResponse(summary)
		item["modelName"] = minimaxSharedQuotaDisplayName
		item["displayName"] = minimaxSharedQuotaDisplayName
		response["coding_plan"] = item
		return response
	}
	for _, model := range latest.Models {
		if summary, err := h.minimaxTracker.UsageSummary(model.ModelName, minimaxAccID); err == nil && summary != nil {
			response[model.ModelName] = buildMiniMaxSummaryResponse(summary)
		}
	}
	return response
}

func buildMiniMaxSummaryResponse(summary *tracker.MiniMaxSummary) map[string]interface{} {
	result := map[string]interface{}{
		"modelName":       summary.ModelName,
		"total":           summary.Total,
		"currentUsed":     summary.CurrentUsed,
		"currentRemain":   summary.CurrentRemain,
		"usagePercent":    summary.UsagePercent,
		"currentRate":     summary.CurrentRate,
		"projectedUsage":  summary.ProjectedUsage,
		"completedCycles": summary.CompletedCycles,
		"avgPerCycle":     summary.AvgPerCycle,
		"peakCycle":       summary.PeakCycle,
		"totalTracked":    summary.TotalTracked,
		"trackingSince":   nil,
	}
	if summary.ResetAt != nil {
		result["resetAt"] = summary.ResetAt.Format(time.RFC3339)
		putResetCountdown(result, summary.TimeUntilReset)
	}
	if !summary.TrackingSince.IsZero() {
		result["trackingSince"] = summary.TrackingSince.Format(time.RFC3339)
	}
	return result
}

// insightsMiniMax returns MiniMax insights.
func (h *Handler) insightsMiniMax(w http.ResponseWriter, r *http.Request, rangeDur time.Duration) {
	hidden := h.getHiddenInsightKeys()
	respondInsights(w, h.buildMiniMaxInsights(h.parseMiniMaxAccountID(r), hidden, rangeDur))
}

func (h *Handler) buildMiniMaxInsights(accountID int64, hidden map[string]bool, rangeDur time.Duration) insightsResponse {
	resp := insightsResponse{Stats: []insightStat{}, Insights: []insightItem{}}
	if h.store == nil {
		return resp
	}
	minimaxAccID := accountID
	if minimaxAccID == 0 {
		minimaxAccID = h.defaultMiniMaxAccountID()
	}
	latest, err := h.store.QueryLatestMiniMax(minimaxAccID)
	markPartial(&resp.partial, err)
	if err != nil || latest == nil || len(latest.Models) == 0 {
		resp.Insights = append(resp.Insights, insightItem{
			Type: "info", Severity: "info", Title: "Getting Started",
			Desc: "Keep OrbitRun running to collect MiniMax usage data. Insights will appear after a few snapshots.",
		})
		return resp
	}

	if latest.IsSharedQuota() {
		merged := latest.MergedQuota()
		if merged == nil {
			return resp
		}
		rangeWindow := rangeDur
		if rangeWindow < 7*24*time.Hour {
			rangeWindow = 7 * 24 * time.Hour
		}
		now := time.Now().UTC()
		snapshots, err := h.store.QueryMiniMaxRange(now.Add(-rangeWindow), now, minimaxAccID, minimaxInsightSampleLimit)
		markPartial(&resp.partial, err)
		if err != nil {
			h.logger.Error("failed to query MiniMax snapshots for insights", "error", err)
		}
		samples := minimaxMergedSamplesFromSnapshots(snapshots)
		currentSample := minimaxMergedSample{
			CapturedAt:        latest.CapturedAt,
			Used:              merged.Used,
			Remaining:         merged.Remain,
			Total:             merged.Total,
			UsedPercent:       merged.UsedPercent,
			ResetAt:           merged.ResetAt,
			TimeUntilReset:    merged.TimeUntilReset,
			WindowStart:       merged.WindowStart,
			WindowEnd:         merged.WindowEnd,
			HasWeeklyQuota:    merged.HasWeeklyQuota,
			WeeklyUsed:        merged.WeeklyUsed,
			WeeklyRemain:      merged.WeeklyRemain,
			WeeklyTotal:       merged.WeeklyTotal,
			WeeklyUsedPercent: merged.WeeklyUsedPercent,
			WeeklyResetAt:     merged.WeeklyResetAt,
		}
		if len(samples) == 0 {
			samples = append(samples, currentSample)
		}

		windowSamples := minimaxCurrentWindowSamples(samples, currentSample)
		currentRate := 0.0
		if len(windowSamples) >= 2 {
			first := windowSamples[0]
			last := windowSamples[len(windowSamples)-1]
			if deltaUsed := last.Used - first.Used; deltaUsed > 0 {
				if elapsed := last.CapturedAt.Sub(first.CapturedAt); elapsed > 0 {
					currentRate = float64(deltaUsed) / elapsed.Hours()
				}
			}
		}

		projectedUsage := merged.Used
		projectedPercent := merged.UsedPercent
		if merged.Total > 0 && merged.TimeUntilReset > 0 && currentRate > 0 {
			projected := float64(merged.Used) + (currentRate * merged.TimeUntilReset.Hours())
			if projected > float64(merged.Total) {
				projected = float64(merged.Total)
			}
			if projected < 0 {
				projected = 0
			}
			projectedUsage = int(projected + 0.5)
			projectedPercent = (float64(projectedUsage) / float64(merged.Total)) * 100
		}

		timeToExhaustion := time.Duration(0)
		if merged.Remain > 0 && currentRate > 0 {
			hoursToExhaustion := float64(merged.Remain) / currentRate
			if hoursToExhaustion > 0 {
				timeToExhaustion = time.Duration(hoursToExhaustion * float64(time.Hour))
			}
		}

		dailyUsage := minimaxDailyUsage(samples)
		avgDailyUsage := 0.0
		peakUsage := 0
		var peakDate time.Time
		if len(dailyUsage) > 0 {
			totalUsage := 0.0
			for _, day := range dailyUsage {
				totalUsage += day.value
				if int(day.value+0.5) > peakUsage {
					peakUsage = int(day.value + 0.5)
					peakDate = day.day
				}
			}
			avgDailyUsage = totalUsage / float64(len(dailyUsage))
		}
		trendDirection := minimaxTrendDirection(dailyUsage)

		lastCyclePercent := 0.0
		if sourceModel := minimaxRepresentativeModel(latest); sourceModel != "" {
			if history, err := h.store.QueryMiniMaxCycleHistory(sourceModel, minimaxAccID, 1); err == nil && len(history) > 0 && merged.Total > 0 {
				lastCyclePercent = (float64(history[0].TotalDelta) / float64(merged.Total)) * 100
			}
		}

		resetText := "--"
		if merged.TimeUntilReset > 0 {
			resetText = formatDuration(merged.TimeUntilReset)
		}
		burnRateText := fmt.Sprintf("%.1f/hr", currentRate)
		recommendation := minimaxUsageRecommendation(projectedUsage, merged.Total, timeToExhaustion, merged.TimeUntilReset)

		resp.Stats = append(resp.Stats,
			insightStat{Value: fmt.Sprintf("%d / %d", merged.Used, merged.Total), Label: "Current Usage", Sublabel: fmt.Sprintf("%d remaining", merged.Remain)},
			insightStat{Value: burnRateText, Label: "Burn Rate", Sublabel: "Projected " + minimaxProjectionSummary(projectedUsage, merged.Total)},
			insightStat{Value: resetText, Label: "Resets In"},
			insightStat{Value: fmt.Sprintf("%.1f%%", merged.UsedPercent), Label: "Current Status", Sublabel: minimaxStatusLabel(merged.UsedPercent)},
		)

		if !hidden["shared_status"] {
			resp.Insights = append(resp.Insights, insightItem{
				Key:      "shared_status",
				Type:     "factual",
				Severity: minimaxInsightSeverity(merged.UsedPercent),
				Title:    fmt.Sprintf("%s: %s", minimaxSharedQuotaDisplayName, minimaxStatusLabel(merged.UsedPercent)),
				Metric:   fmt.Sprintf("%.1f%% used", merged.UsedPercent),
				Sublabel: "Shared quota pool",
				Desc: fmt.Sprintf(
					"%d of %d requests used, %d remaining. Pool resets in %s.",
					merged.Used,
					merged.Total,
					merged.Remain,
					resetText,
				),
			})
		}
		if !hidden["burn_rate"] {
			exhaustionText := "No exhaustion projected at the current rate."
			if timeToExhaustion > 0 {
				exhaustionText = "Estimated exhaustion in " + formatDuration(timeToExhaustion) + "."
			}
			resp.Insights = append(resp.Insights, insightItem{
				Key:      "burn_rate",
				Type:     "trend",
				Severity: minimaxInsightSeverity(projectedPercent),
				Title:    "Burn Rate Analysis",
				Metric:   burnRateText,
				Sublabel: "Projected " + minimaxProjectionSummary(projectedUsage, merged.Total),
				Desc:     fmt.Sprintf("%s %s", minimaxBurnStatus(projectedUsage, merged.Total, timeToExhaustion, merged.TimeUntilReset), exhaustionText),
			})
		}
		if !hidden["trend"] {
			trendDesc := "Need more historical samples to measure the usage trend."
			if len(dailyUsage) > 0 {
				peakText := "no peak day recorded yet"
				if !peakDate.IsZero() {
					peakText = fmt.Sprintf("peak day %s with %d requests", peakDate.Format("Jan 2"), peakUsage)
				}
				trendDesc = fmt.Sprintf("Average daily usage is %.0f requests, with %s.", avgDailyUsage, peakText)
			}
			resp.Insights = append(resp.Insights, insightItem{
				Key:      "trend",
				Type:     "trend",
				Severity: "info",
				Title:    "Usage Trend (7d)",
				Metric:   trendDirection,
				Sublabel: fmt.Sprintf("%.0f/day average", avgDailyUsage),
				Desc:     trendDesc,
			})
		}
		if !hidden["efficiency"] {
			comparisonText := "No completed prior cycle recorded yet."
			if lastCyclePercent > 0 {
				comparisonText = fmt.Sprintf("Last completed cycle used %.1f%% of the pool.", lastCyclePercent)
			}
			resp.Insights = append(resp.Insights, insightItem{
				Key:      "efficiency",
				Type:     "recommendation",
				Severity: "info",
				Title:    "Quota Efficiency",
				Metric:   fmt.Sprintf("%.1f%% this cycle", merged.UsedPercent),
				Sublabel: recommendation,
				Desc:     comparisonText,
			})
		}
		// Weekly quota insight - only for accounts with weekly limits.
		if !hidden["ratio_5h_weekly"] && merged.HasWeeklyQuota && merged.WeeklyTotal > 0 {
			ratio := 0.0
			if merged.WeeklyUsedPercent > 0 {
				ratio = merged.UsedPercent / merged.WeeklyUsedPercent
			}
			weeklyResetText := "--"
			if merged.WeeklyTimeUntilReset > 0 {
				weeklyResetText = formatDuration(merged.WeeklyTimeUntilReset)
			}
			resp.Insights = append(resp.Insights, insightItem{
				Key:      "ratio_5h_weekly",
				Type:     "factual",
				Severity: minimaxInsightSeverity(merged.WeeklyUsedPercent),
				Title:    "5-Hour vs Weekly",
				Metric:   fmt.Sprintf("%.1f%% weekly", merged.WeeklyUsedPercent),
				Sublabel: fmt.Sprintf("1%% weekly ~ %.0f%% of 5-hr", ratio),
				Desc: fmt.Sprintf(
					"Weekly quota: %d of %d used (%d remaining). Resets in %s. "+
						"Current interval at %.1f%%, weekly at %.1f%%.",
					merged.WeeklyUsed, merged.WeeklyTotal, merged.WeeklyRemain,
					weeklyResetText, merged.UsedPercent, merged.WeeklyUsedPercent,
				),
			})
		}
		return resp
	}

	var totalCap, totalUsed int
	var maxPct float64
	for _, m := range latest.Models {
		totalCap += m.Total
		totalUsed += m.Used
		if m.UsedPercent > maxPct {
			maxPct = m.UsedPercent
		}
	}
	avgPct := 0.0
	if len(latest.Models) > 0 {
		for _, m := range latest.Models {
			avgPct += m.UsedPercent
		}
		avgPct /= float64(len(latest.Models))
	}

	resp.Stats = append(resp.Stats, insightStat{Value: fmt.Sprintf("%d", len(latest.Models)), Label: "Active Models"})
	resp.Stats = append(resp.Stats, insightStat{Value: fmt.Sprintf("%.1f%%", avgPct), Label: "Average Utilization"})
	resp.Stats = append(resp.Stats, insightStat{Value: fmt.Sprintf("%.1f%%", maxPct), Label: "Peak Utilization"})
	if totalCap > 0 {
		resp.Stats = append(resp.Stats, insightStat{Value: fmt.Sprintf("%d/%d", totalUsed, totalCap), Label: "Total Usage"})
	} else {
		resp.Stats = append(resp.Stats, insightStat{Value: fmt.Sprintf("%d", totalUsed), Label: "Total Usage"})
	}

	if !hidden["trend"] {
		resp.Insights = append(resp.Insights, insightItem{
			Key: "trend", Type: "trend", Severity: "info",
			Title:  "Range",
			Metric: fmt.Sprintf("%dd", int(rangeDur.Hours()/24)),
			Desc:   "Trend analytics are based on recent MiniMax snapshot history.",
		})
	}
	if !hidden["coverage"] {
		resp.Insights = append(resp.Insights, insightItem{
			Key: "coverage", Type: "info", Severity: "info",
			Title:  "Data Coverage",
			Metric: latest.CapturedAt.Format("2006-01-02 15:04"),
			Desc:   "Current insight sample is generated from the latest MiniMax capture.",
		})
	}

	for _, m := range latest.Models {
		if m.UsedPercent < 80 {
			continue
		}
		resp.Insights = append(resp.Insights, insightItem{
			Key:      "model_" + m.ModelName,
			Type:     "recommendation",
			Severity: map[bool]string{true: "critical", false: "warning"}[m.UsedPercent >= 95],
			Title:    "High Utilization: " + api.MiniMaxDisplayName(m.ModelName),
			Metric:   fmt.Sprintf("%.1f%%", m.UsedPercent),
			Desc:     fmt.Sprintf("%s has used %d of %d requests in the current window.", api.MiniMaxDisplayName(m.ModelName), m.Used, m.Total),
		})
	}

	return resp
}
