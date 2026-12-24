package web

import (
	"net/http"
	"sort"
	"time"

	"github.com/onllm-dev/onwatch/v2/internal/api"
	"github.com/onllm-dev/onwatch/v2/internal/store"
)

// summaryAntigravity returns Antigravity usage summary.
func (h *Handler) summaryAntigravity(w http.ResponseWriter, r *http.Request) {
	respondJSON(w, http.StatusOK, h.buildAntigravitySummaryMap())
}

func (h *Handler) buildAntigravitySummaryMap() map[string]interface{} {
	response := map[string]interface{}{}
	if h.store == nil {
		return response
	}

	latest, err := h.store.QueryLatestAntigravity()
	if err != nil {
		h.logger.Error("failed to query latest Antigravity snapshot", "error", err)
		return response
	}
	if latest == nil {
		return response
	}

	groups := api.GroupAntigravityModelsByLogicalQuota(latest.Models)
	for _, group := range groups {
		item := map[string]interface{}{
			"quotaGroup":        group.GroupKey,
			"displayName":       group.DisplayName,
			"remainingFraction": group.RemainingFraction,
			"remainingPercent":  group.RemainingPercent,
			"usagePercent":      group.UsagePercent,
			"isExhausted":       group.IsExhausted,
			"models":            group.ModelIDs,
			"modelLabels":       group.Labels,
			"currentRate":       0.0,
			"projectedUsage":    0.0,
			"completedCycles":   0,
			"avgPerCycle":       0.0,
			"peakCycle":         0.0,
			"totalTracked":      0.0,
			"trackingSince":     nil,
		}
		if group.ResetTime != nil {
			item["resetTime"] = group.ResetTime.Format(time.RFC3339)
			item["timeUntilReset"] = formatDuration(group.TimeUntilReset)
		}

		if h.antigravityTracker != nil {
			currentRate := 0.0
			projectedUsage := 0.0
			completedCycles := 0
			avgPerCycleTotal := 0.0
			avgPerCycleCount := 0
			peakCycle := 0.0
			totalTracked := 0.0
			var trackingSince *time.Time

			for _, modelID := range group.ModelIDs {
				summary, err := h.antigravityTracker.UsageSummary(modelID)
				if err != nil || summary == nil {
					continue
				}
				currentRate += summary.CurrentRate
				projectedUsage += summary.ProjectedUsage
				completedCycles += summary.CompletedCycles
				totalTracked += summary.TotalTracked
				if summary.PeakCycle > peakCycle {
					peakCycle = summary.PeakCycle
				}
				if summary.AvgPerCycle > 0 {
					avgPerCycleTotal += summary.AvgPerCycle
					avgPerCycleCount++
				}
				if !summary.TrackingSince.IsZero() && (trackingSince == nil || summary.TrackingSince.Before(*trackingSince)) {
					ts := summary.TrackingSince
					trackingSince = &ts
				}
			}

			item["currentRate"] = currentRate
			item["projectedUsage"] = projectedUsage
			item["completedCycles"] = completedCycles
			item["peakCycle"] = peakCycle
			item["totalTracked"] = totalTracked
			if avgPerCycleCount > 0 {
				item["avgPerCycle"] = avgPerCycleTotal / float64(avgPerCycleCount)
			}
			if trackingSince != nil {
				item["trackingSince"] = trackingSince.Format(time.RFC3339)
			}
		}

		response[group.GroupKey] = item
	}

	return response
}

// currentAntigravity returns current Antigravity quota status.
func (h *Handler) currentAntigravity(w http.ResponseWriter, r *http.Request) {
	respondJSON(w, http.StatusOK, h.buildAntigravityCurrent())
}

// buildAntigravityCurrent builds the Antigravity current quota response map.
func (h *Handler) buildAntigravityCurrent() map[string]interface{} {
	response, _, _ := h.buildAntigravityCurrentOK()
	return response
}

// buildAntigravityCurrentOK is buildAntigravityCurrent with an explicit storage
// outcome. readOK is false only when the store read itself failed.
func (h *Handler) buildAntigravityCurrentOK() (response map[string]interface{}, readOK bool, hasData bool) {
	now := time.Now().UTC()
	response = map[string]interface{}{
		"capturedAt": now.Format(time.RFC3339),
		"quotas":     []interface{}{},
		"pools":      []interface{}{},
	}

	if h.store == nil {
		return response, true, false
	}

	latest, err := h.store.QueryLatestAntigravity()
	if err != nil {
		h.logger.Error("failed to query latest Antigravity snapshot", "error", err)
		return response, false, false
	}

	if latest == nil {
		return response, true, false
	}

	response["capturedAt"] = latest.CapturedAt.Format(time.RFC3339)
	if latest.Email != "" {
		response["email"] = latest.Email
	}
	if latest.PlanName != "" {
		response["planName"] = latest.PlanName
	}
	if latest.PromptCredits > 0 || latest.MonthlyCredits > 0 {
		response["promptCredits"] = latest.PromptCredits
		response["monthlyCredits"] = latest.MonthlyCredits
	}
	if latest.Source != "" && latest.Source != "unknown" {
		response["source"] = latest.Source
	}

	// The agy CLI source reports bucket rows (weekly + 5h per group); render them
	// directly rather than collapsing into the IDE's logical model groups.
	if latest.Source == api.AntigravitySourceCLI {
		quotas := h.buildAntigravityCLIQuotas(latest.Models)
		response["quotas"] = quotas
		response["pools"] = quotas
		if lowest := lowestAntigravityPool(quotas); lowest != nil {
			response["lowestPool"] = lowest
		}
		applyDisplayModeToResponse(response, h.getDisplayMode("antigravity"))
		return response, true, true
	}

	groups := api.GroupAntigravityModelsByLogicalQuota(latest.Models)
	quotas := make([]map[string]interface{}, 0, len(groups))
	for _, g := range groups {
		status := antigravityUsageStatus(g.UsagePercent)
		qMap := map[string]interface{}{
			"modelId":           g.GroupKey,
			"quotaGroup":        g.GroupKey,
			"label":             g.DisplayName,
			"displayName":       g.DisplayName,
			"remainingFraction": g.RemainingFraction,
			"remainingPercent":  g.RemainingPercent,
			"usagePercent":      g.UsagePercent,
			"isExhausted":       g.IsExhausted,
			"status":            status,
			"models":            g.ModelIDs,
			"modelLabels":       g.Labels,
			"color":             g.Color,
		}
		if g.ResetTime != nil {
			timeUntilReset := g.TimeUntilReset
			if timeUntilReset < 0 {
				timeUntilReset = 0
			}
			qMap["resetTime"] = g.ResetTime.Format(time.RFC3339)
			qMap["timeUntilReset"] = formatDuration(timeUntilReset)
			qMap["timeUntilResetSeconds"] = int64(timeUntilReset.Seconds())
		}

		if h.antigravityTracker != nil {
			groupRate := 0.0
			groupProjected := 0.0
			for _, modelID := range g.ModelIDs {
				if summary, err := h.antigravityTracker.UsageSummary(modelID); err == nil && summary != nil {
					groupRate += summary.CurrentRate
					groupProjected += summary.ProjectedUsage
				}
			}
			qMap["currentRate"] = groupRate
			qMap["projectedUsage"] = groupProjected
		}
		quotas = append(quotas, qMap)
	}
	response["quotas"] = quotas
	response["pools"] = quotas

	if lowest := lowestAntigravityPool(quotas); lowest != nil {
		response["lowestPool"] = lowest
	}

	applyDisplayModeToResponse(response, h.getDisplayMode("antigravity"))
	return response, true, true
}

// buildAntigravityCLIQuotas renders agy CLI bucket rows (one card per bucket,
// e.g. Gemini Weekly/5h, Claude+GPT Weekly/5h) in stable display order.
func (h *Handler) buildAntigravityCLIQuotas(models []api.AntigravityModelQuota) []map[string]interface{} {
	ordered := make([]api.AntigravityModelQuota, len(models))
	copy(ordered, models)
	sort.SliceStable(ordered, func(i, j int) bool {
		return api.AgyBucketOrder(ordered[i].ModelID) < api.AgyBucketOrder(ordered[j].ModelID)
	})

	quotas := make([]map[string]interface{}, 0, len(ordered))
	for _, m := range ordered {
		usagePercent := 100 - m.RemainingPercent
		if usagePercent < 0 {
			usagePercent = 0
		}
		if usagePercent > 100 {
			usagePercent = 100
		}
		qMap := map[string]interface{}{
			"modelId":           m.ModelID,
			"quotaGroup":        m.ModelID,
			"label":             m.Label,
			"displayName":       m.Label,
			"remainingFraction": m.RemainingFraction,
			"remainingPercent":  m.RemainingPercent,
			"usagePercent":      usagePercent,
			"isExhausted":       m.IsExhausted,
			"status":            antigravityUsageStatus(usagePercent),
			"models":            []string{m.ModelID},
			"modelLabels":       []string{m.Label},
			"color":             api.AgyBucketColor(m.ModelID),
		}
		if m.ResetTime != nil {
			timeUntilReset := m.TimeUntilReset
			if timeUntilReset < 0 {
				timeUntilReset = 0
			}
			qMap["resetTime"] = m.ResetTime.Format(time.RFC3339)
			qMap["timeUntilReset"] = formatDuration(timeUntilReset)
			qMap["timeUntilResetSeconds"] = int64(timeUntilReset.Seconds())
		}
		if h.antigravityTracker != nil {
			if summary, err := h.antigravityTracker.UsageSummary(m.ModelID); err == nil && summary != nil {
				qMap["currentRate"] = summary.CurrentRate
				qMap["projectedUsage"] = summary.ProjectedUsage
			}
		}
		quotas = append(quotas, qMap)
	}
	return quotas
}

// lowestAntigravityPool returns the quota entry with the least remaining.
func lowestAntigravityPool(quotas []map[string]interface{}) map[string]interface{} {
	var lowest map[string]interface{}
	lowestRemaining := 101.0
	for _, q := range quotas {
		if remaining, ok := q["remainingPercent"].(float64); ok && remaining < lowestRemaining {
			lowestRemaining = remaining
			lowest = q
		}
	}
	return lowest
}

func antigravityUsageStatus(usagePercent float64) string {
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

// historyAntigravity returns Antigravity usage history with per-model datasets.
func (h *Handler) historyAntigravity(w http.ResponseWriter, r *http.Request) {
	if h.store == nil {
		respondJSON(w, http.StatusOK, map[string]interface{}{
			"labels":   []string{},
			"datasets": []interface{}{},
		})
		return
	}

	duration, err := parseTimeRange(r.URL.Query().Get("range"))
	if err != nil {
		respondError(w, http.StatusBadRequest, err.Error())
		return
	}

	end := time.Now().UTC()
	start := end.Add(-duration)

	snapshots, err := h.store.QueryAntigravityRangeSampled(start, end)
	if err != nil {
		h.logger.Error("failed to query antigravity history", "error", err)
		respondError(w, http.StatusInternalServerError, "failed to load history")
		return
	}

	if len(snapshots) == 0 {
		respondJSON(w, http.StatusOK, map[string]interface{}{
			"labels":   []string{},
			"datasets": []interface{}{},
		})
		return
	}

	step := downsampleStep(len(snapshots), maxChartPoints)
	var labels []string
	for i := 0; i < len(snapshots); i += step {
		labels = append(labels, snapshots[i].CapturedAt.Format(time.RFC3339))
	}

	groupKeys := api.AntigravityQuotaGroupOrder()
	groupedSeries := make(map[string][]float64, len(groupKeys))
	for _, key := range groupKeys {
		groupedSeries[key] = make([]float64, 0, len(labels))
	}

	for i := 0; i < len(snapshots); i += step {
		groups := api.GroupAntigravityModelsByLogicalQuota(snapshots[i].Models)
		valueByGroup := make(map[string]float64, len(groups))
		for _, g := range groups {
			valueByGroup[g.GroupKey] = g.UsagePercent
		}
		for _, key := range groupKeys {
			groupedSeries[key] = append(groupedSeries[key], valueByGroup[key])
		}
	}

	datasets := make([]map[string]interface{}, 0, len(groupKeys))
	for _, key := range groupKeys {
		datasets = append(datasets, map[string]interface{}{
			"modelId":     key,
			"label":       api.AntigravityQuotaGroupDisplayName(key),
			"data":        groupedSeries[key],
			"borderColor": api.AntigravityQuotaGroupColor(key),
			"fill":        false,
		})
	}

	respondJSON(w, http.StatusOK, map[string]interface{}{
		"labels":   labels,
		"datasets": datasets,
	})
}

func (h *Handler) cyclesAntigravity(w http.ResponseWriter, r *http.Request) {
	if h.store == nil {
		respondJSON(w, http.StatusOK, []interface{}{})
		return
	}

	modelID := r.URL.Query().Get("type")
	if modelID == "" {
		// If no model specified, return empty array
		respondJSON(w, http.StatusOK, []interface{}{})
		return
	}

	response := []map[string]interface{}{}

	active, err := h.store.QueryActiveAntigravityCycle(modelID)
	if err != nil {
		h.logger.Error("failed to query active Antigravity cycle", "error", err)
		respondError(w, http.StatusInternalServerError, "failed to query cycles")
		return
	}
	if active != nil {
		response = append(response, antigravityCycleToMap(active))
	}

	history, err := h.store.QueryAntigravityCycleHistory(modelID, 200)
	if err != nil {
		h.logger.Error("failed to query Antigravity cycle history", "error", err)
		respondError(w, http.StatusInternalServerError, "failed to query cycles")
		return
	}
	for _, cycle := range history {
		response = append(response, antigravityCycleToMap(cycle))
	}

	respondJSON(w, http.StatusOK, response)
}

func antigravityCycleToMap(cycle *store.AntigravityResetCycle) map[string]interface{} {
	result := map[string]interface{}{
		"id":         cycle.ID,
		"modelId":    cycle.ModelID,
		"cycleStart": cycle.CycleStart.Format(time.RFC3339),
		"cycleEnd":   nil,
		"peakUsage":  cycle.PeakUsage,
		"totalDelta": cycle.TotalDelta,
	}
	if cycle.CycleEnd != nil {
		result["cycleEnd"] = cycle.CycleEnd.Format(time.RFC3339)
	}
	if cycle.ResetTime != nil {
		result["resetTime"] = cycle.ResetTime.Format(time.RFC3339)
	}
	return result
}

func normalizeAntigravityGroupBy(groupBy string) string {
	groupBy = api.NormalizeAntigravityQuotaGroup(groupBy)
	switch groupBy {
	case api.AntigravityQuotaGroupClaudeGPT, api.AntigravityQuotaGroupGemini:
		return groupBy
	}

	if groupBy != "" {
		mapped := api.AntigravityQuotaGroupForModel(groupBy, groupBy)
		switch mapped {
		case api.AntigravityQuotaGroupClaudeGPT, api.AntigravityQuotaGroupGemini:
			return mapped
		}
	}

	return api.AntigravityQuotaGroupClaudeGPT
}

// cycleOverviewAntigravity returns Antigravity cycle overview with cross-quota data.
func (h *Handler) cycleOverviewAntigravity(w http.ResponseWriter, r *http.Request) {
	if h.store == nil {
		respondJSON(w, http.StatusOK, map[string]interface{}{"cycles": []interface{}{}})
		return
	}

	groupBy := normalizeAntigravityGroupBy(r.URL.Query().Get("groupBy"))
	limit := parseCycleOverviewLimit(r)

	rows, err := h.store.QueryAntigravityCycleOverview(groupBy, limit)
	if err != nil {
		h.logger.Error("failed to query Antigravity cycle overview", "error", err)
		respondError(w, http.StatusInternalServerError, "failed to query cycle overview")
		return
	}

	quotaNames := api.AntigravityQuotaGroupOrder()

	respondJSON(w, http.StatusOK, map[string]interface{}{
		"groupBy":    groupBy,
		"provider":   "antigravity",
		"quotaNames": quotaNames,
		"cycles":     cycleOverviewRowsToJSON(rows),
	})
}

// loggingHistoryAntigravity returns Antigravity polling snapshots with deltas.
func (h *Handler) loggingHistoryAntigravity(w http.ResponseWriter, r *http.Request) {
	if h.store == nil {
		respondJSON(w, http.StatusOK, map[string]interface{}{"logs": []interface{}{}})
		return
	}

	start, end, limit := h.loggingHistoryRangeAndLimit(r)
	snapshots, err := h.store.QueryAntigravityRange(start, end, limit)
	if err != nil {
		h.logger.Error("failed to query Antigravity snapshots", "error", err)
		respondError(w, http.StatusInternalServerError, "failed to query logging history")
		return
	}

	quotaNames := api.AntigravityQuotaGroupOrder()
	capturedAt := make([]time.Time, 0, len(snapshots))
	ids := make([]int64, 0, len(snapshots))
	series := make([]map[string]loggingHistoryCrossQuota, 0, len(snapshots))

	for _, snap := range snapshots {
		capturedAt = append(capturedAt, snap.CapturedAt)
		ids = append(ids, snap.ID)

		groups := api.GroupAntigravityModelsByLogicalQuota(snap.Models)
		groupByName := make(map[string]api.AntigravityGroupedQuota, len(groups))
		for _, group := range groups {
			groupByName[group.GroupKey] = group
		}

		row := make(map[string]loggingHistoryCrossQuota, len(quotaNames))
		for _, qn := range quotaNames {
			group, ok := groupByName[qn]
			if !ok {
				continue
			}
			row[qn] = loggingHistoryCrossQuota{
				Name:    qn,
				Percent: group.UsagePercent,
			}
		}
		series = append(series, row)
	}

	respondJSON(w, http.StatusOK, map[string]interface{}{
		"provider":   "antigravity",
		"quotaNames": quotaNames,
		"logs":       loggingHistoryRowsFromSnapshots(capturedAt, ids, quotaNames, series),
	})
}
