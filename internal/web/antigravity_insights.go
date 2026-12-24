package web

import (
	"fmt"
	"net/http"
	"time"

	"github.com/onllm-dev/onwatch/v2/internal/api"
)

// insightsAntigravity returns Antigravity-specific deep analytics.
func (h *Handler) insightsAntigravity(w http.ResponseWriter, r *http.Request, rangeDur time.Duration) {
	hidden := h.getHiddenInsightKeys()
	respondInsights(w, h.buildAntigravityInsights(hidden, rangeDur))
}

// buildAntigravityInsights builds Antigravity insights focused on burn rates and exhaustion forecast.
func (h *Handler) buildAntigravityInsights(hidden map[string]bool, rangeDur time.Duration) insightsResponse {
	resp := insightsResponse{Stats: []insightStat{}, Insights: []insightItem{}}

	if h.store == nil {
		return resp
	}

	now := time.Now().UTC()
	rangeStart := now.Add(-rangeDur)
	latest, err := h.store.QueryLatestAntigravity()
	markPartial(&resp.partial, err)
	if err != nil || latest == nil {
		return resp
	}

	groups := api.GroupAntigravityModelsByLogicalQuota(latest.Models)
	pollCount, firstPoll, lastPoll, err := h.store.QueryAntigravityRangeStats(rangeStart, now)
	markPartial(&resp.partial, err)
	if err != nil {
		pollCount = 0
	}

	type burnRateStats struct {
		avgCompleted float64
		current      float64
		hasCompleted bool
		hasCurrent   bool
	}

	burnRatesByGroup := map[string]burnRateStats{}
	for _, group := range groups {
		stats := burnRateStats{}

		for _, modelID := range group.ModelIDs {
			cycles, err := h.store.QueryAntigravityCycleHistory(modelID, 200)
			if err == nil {
				var sum float64
				var count int
				for _, cycle := range cycles {
					if cycle == nil || cycle.CycleEnd == nil {
						continue
					}
					// Filter by selected time range
					if cycle.CycleStart.Before(rangeStart) {
						continue
					}
					dur := cycle.CycleEnd.Sub(cycle.CycleStart)
					if dur <= 0 || cycle.TotalDelta <= 0 {
						continue
					}
					rate := (cycle.TotalDelta * 100) / dur.Hours()
					if rate <= 0 {
						continue
					}
					sum += rate
					count++
				}
				if count > 0 {
					stats.avgCompleted += sum / float64(count)
					stats.hasCompleted = true
				}
			}

			if active, err := h.store.QueryActiveAntigravityCycle(modelID); err == nil && active != nil {
				dur := now.Sub(active.CycleStart)
				if dur > 0 && active.TotalDelta > 0 {
					rate := (active.TotalDelta * 100) / dur.Hours()
					if rate > 0 {
						stats.current += rate
						stats.hasCurrent = true
					}
				}
			}
		}

		burnRatesByGroup[group.GroupKey] = stats
	}

	totalAvgBurn := 0.0
	totalCurrentBurn := 0.0
	avgBurnCount := 0
	currentBurnCount := 0
	for _, group := range groups {
		stats := burnRatesByGroup[group.GroupKey]
		if stats.hasCompleted {
			totalAvgBurn += stats.avgCompleted
			avgBurnCount++
		}
		if stats.hasCurrent {
			totalCurrentBurn += stats.current
			currentBurnCount++
		}
	}
	if avgBurnCount > 0 {
		totalAvgBurn = totalAvgBurn / float64(avgBurnCount)
	}
	if currentBurnCount > 0 {
		totalCurrentBurn = totalCurrentBurn / float64(currentBurnCount)
	}

	// Show effective burn rate (current if active, otherwise historical average)
	effectiveBurn := totalCurrentBurn
	burnLabel := "Current Burn"
	if effectiveBurn <= 0 && totalAvgBurn > 0 {
		effectiveBurn = totalAvgBurn
		burnLabel = "Avg Burn Rate"
	}
	if !hidden["avg_burn_rate"] && effectiveBurn > 0 {
		resp.Stats = append(resp.Stats, insightStat{
			Label: burnLabel,
			Value: fmt.Sprintf("%.1f%%/hr", effectiveBurn),
		})
	}

	var globalEta *time.Time

	for _, group := range groups {
		stats := burnRatesByGroup[group.GroupKey]
		groupRate := stats.current
		if groupRate <= 0 && stats.hasCompleted {
			groupRate = stats.avgCompleted
		}

		severity := "info"
		metric := "No burn"
		sublabel := fmt.Sprintf("%.0f%% left", group.RemainingPercent)

		if groupRate > 0 {
			metric = fmt.Sprintf("%.1f%%/hr", groupRate)
			hoursToZero := group.RemainingPercent / groupRate
			if hoursToZero > 0 {
				eta := now.Add(time.Duration(hoursToZero * float64(time.Hour)))

				if group.ResetTime != nil && eta.Before(*group.ResetTime) {
					severity = "critical"
					sublabel = fmt.Sprintf("Exhausts %s", eta.Format("Jan 2 15:04"))
					if globalEta == nil || eta.Before(*globalEta) {
						t := eta
						globalEta = &t
					}
				} else {
					if groupRate >= 5 {
						severity = "warning"
					}
					sublabel = fmt.Sprintf("~%s left", formatDuration(time.Duration(hoursToZero*float64(time.Hour))))
				}
			}
		}

		if !hidden["burn_group_"+group.GroupKey] {
			resp.Insights = append(resp.Insights, insightItem{
				Key:      "burn_group_" + group.GroupKey,
				Title:    group.DisplayName,
				Metric:   metric,
				Sublabel: sublabel,
				Severity: severity,
			})
		}
	}

	// Only show exhaustion warning if there's an impending burndown
	if globalEta != nil && !hidden["exhaustion_warning"] {
		resp.Stats = append(resp.Stats, insightStat{
			Label: "Exhausts By",
			Value: globalEta.Format("Jan 2 15:04"),
		})
	}

	if pollCount >= 2 && !hidden["coverage"] {
		dur := lastPoll.Sub(firstPoll)
		resp.Insights = append(resp.Insights, insightItem{
			Key:      "coverage",
			Title:    "Coverage",
			Metric:   formatDuration(dur),
			Sublabel: fmt.Sprintf("%d polls", pollCount),
			Severity: "info",
		})
	}

	return resp
}
