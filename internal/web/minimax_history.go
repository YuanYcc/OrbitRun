package web

import (
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/onllm-dev/onwatch/v2/internal/api"
	"github.com/onllm-dev/onwatch/v2/internal/store"
)

func (h *Handler) buildMiniMaxCycleOverviewRows(groupBy string, limit int, accountID int64) ([]store.CycleOverviewRow, []string, string, error) {
	if h.store == nil {
		return nil, nil, groupBy, nil
	}
	minimaxAccID := accountID
	if minimaxAccID == 0 {
		minimaxAccID = h.defaultMiniMaxAccountID()
	}
	h.logger.Debug("buildMiniMaxCycleOverviewRows", "groupBy_in", groupBy, "accountID_in", accountID, "minimaxAccID", minimaxAccID)

	isWeeklyView := groupBy == "weekly_all"

	latest, err := h.store.QueryLatestMiniMax(minimaxAccID)
	if err != nil {
		return nil, nil, groupBy, err
	}

	// Resolve the shared display name ("coding_plan") or an empty/weekly request
	// to a concrete representative model. Only prefer the merged "MiniMax-M*"
	// model when the CURRENT plan actually shares a quota pool - otherwise an
	// account that switched to a single percentage-based model (e.g. "general")
	// would keep showing stale cycles from its old per-model plan.
	currentlyShared := latest != nil && latest.IsSharedQuota()
	if groupBy == "" || minimaxIsSharedGroup(groupBy) || isWeeklyView {
		if currentlyShared {
			if cycle, err := h.store.QueryActiveMiniMaxCycle("MiniMax-M*", minimaxAccID); err == nil && cycle != nil {
				groupBy = "MiniMax-M*"
			} else if history, err := h.store.QueryMiniMaxCycleHistory("MiniMax-M*", minimaxAccID, 1); err == nil && len(history) > 0 {
				groupBy = "MiniMax-M*"
			}
		} else if rep := minimaxRepresentativeModel(latest); rep != "" && !isWeeklyView {
			groupBy = rep
		}
	}

	useSharedPath := currentlyShared || groupBy == "MiniMax-M*" || isWeeklyView
	if useSharedPath {
		sourceModel := groupBy // use resolved groupBy (e.g. "MiniMax-M*") as primary
		if sourceModel == "" || minimaxIsSharedGroup(sourceModel) || isWeeklyView {
			// Resolution gave us the shared key ("coding_plan"), the weekly
			// sentinel ("weekly_all"), or nothing. Fall back to a real model
			// name so the cycle query finds data.
			sourceModel = minimaxRepresentativeModel(latest)
		}
		if sourceModel == "" {
			return nil, []string{minimaxSharedQuotaKey}, minimaxSharedQuotaKey, nil
		}
		rows, err := h.store.QueryMiniMaxCycleOverview(sourceModel, limit, minimaxAccID)
		if err != nil {
			return nil, nil, groupBy, err
		}
		mergedRows := make([]store.CycleOverviewRow, 0, len(rows))
		poolNameSet := map[string]bool{}
		for _, row := range rows {
			// Group cross-quota entries by pool (same limit+value = same pool).
			type poolKey struct{ limit, value float64 }
			var poolKeys []poolKey
			pools := map[poolKey]*store.CrossQuotaEntry{}
			poolModels := map[poolKey][]string{}
			for _, cq := range row.CrossQuotas {
				entry := cq
				hasWeeklyPrefix := strings.HasPrefix(strings.ToLower(entry.Name), "weekly_")
				// In 5-hour view, skip weekly entries; in weekly view, skip daily entries.
				if isWeeklyView && !hasWeeklyPrefix {
					continue
				}
				if !isWeeklyView && hasWeeklyPrefix {
					continue
				}
				k := poolKey{entry.Limit, entry.Value}
				if _, ok := pools[k]; !ok {
					poolKeys = append(poolKeys, k)
					pools[k] = &entry
				}
				poolModels[k] = append(poolModels[k], entry.Name)
			}
			crossQuotas := make([]store.CrossQuotaEntry, 0, len(poolKeys))
			var codingQuota *store.CrossQuotaEntry
			for _, k := range poolKeys {
				entry := pools[k]
				displayName := api.MiniMaxGroupDisplayName(poolModels[k])
				entry.Name = displayName
				poolNameSet[displayName] = true
				crossQuotas = append(crossQuotas, *entry)
				if displayName == "Coding" && codingQuota == nil {
					codingQuota = entry
				}
			}
			peakValue := row.PeakValue
			if codingQuota != nil {
				peakValue = codingQuota.Value
			}
			mergedRows = append(mergedRows, store.CycleOverviewRow{
				CycleID:     row.CycleID,
				QuotaType:   minimaxSharedQuotaKey,
				CycleStart:  row.CycleStart,
				CycleEnd:    row.CycleEnd,
				PeakValue:   peakValue,
				TotalDelta:  row.TotalDelta,
				PeakTime:    row.PeakTime,
				CrossQuotas: crossQuotas,
			})
		}
		quotaNames := make([]string, 0, len(poolNameSet))
		for name := range poolNameSet {
			quotaNames = append(quotaNames, name)
		}
		sort.Strings(quotaNames)
		if len(quotaNames) == 0 {
			quotaNames = []string{minimaxSharedQuotaKey}
		}
		return mergedRows, quotaNames, minimaxSharedQuotaKey, nil
	}

	rows, err := h.store.QueryMiniMaxCycleOverview(groupBy, limit, minimaxAccID)
	if err != nil {
		return nil, nil, groupBy, err
	}
	quotaNames := []string{}
	for _, row := range rows {
		if len(row.CrossQuotas) == 0 {
			continue
		}
		for _, cq := range row.CrossQuotas {
			quotaNames = append(quotaNames, cq.Name)
		}
		break
	}
	if len(quotaNames) == 0 {
		names, err := h.store.QueryAllMiniMaxModelNames(minimaxAccID)
		if err != nil {
			h.logger.Warn("Cannot load MiniMax quota names", "error", err)
		} else {
			quotaNames = names
		}
	}
	return rows, quotaNames, groupBy, nil
}

// historyMiniMax returns MiniMax usage history.
func (h *Handler) historyMiniMax(w http.ResponseWriter, r *http.Request) {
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
	minimaxAccID := h.parseMiniMaxAccountID(r)
	snapshots, err := h.store.QueryMiniMaxRangeSampled(start, now, minimaxAccID)
	if err != nil {
		h.logger.Error("failed to query MiniMax history", "error", err)
		respondError(w, http.StatusInternalServerError, "failed to query history")
		return
	}

	step := downsampleStep(len(snapshots), maxChartPoints)
	last := len(snapshots) - 1
	response := make([]map[string]interface{}, 0, min(len(snapshots), maxChartPoints))
	for i, snap := range snapshots {
		if step > 1 && i != 0 && i != last && i%step != 0 {
			continue
		}
		entry := map[string]interface{}{
			"capturedAt": snap.CapturedAt.Format(time.RFC3339),
		}
		for _, g := range snap.GroupByPool() {
			displayName := api.MiniMaxGroupDisplayName(g.ModelNames)
			entry[displayName] = g.Quota.UsedPercent
			if g.Quota.HasWeeklyQuota && g.Quota.WeeklyTotal > 0 {
				entry["Wkly "+displayName] = g.Quota.WeeklyUsedPercent
			}
		}
		response = append(response, entry)
	}
	respondJSON(w, http.StatusOK, response)
}

// cyclesMiniMax returns cycle-like series data for one MiniMax model.
func (h *Handler) cyclesMiniMax(w http.ResponseWriter, r *http.Request) {
	if h.store == nil {
		respondJSON(w, http.StatusOK, []interface{}{})
		return
	}

	minimaxAccID := h.parseMiniMaxAccountID(r)
	modelName := r.URL.Query().Get("type")
	latest, err := h.store.QueryLatestMiniMax(minimaxAccID)
	if err != nil {
		h.logger.Error("failed to query latest MiniMax snapshot", "error", err)
		respondError(w, http.StatusInternalServerError, "failed to query cycles")
		return
	}

	sharedQuota := latest != nil && latest.IsSharedQuota()
	if sharedQuota && (modelName == "" || minimaxIsSharedGroup(modelName)) {
		rangeDur := parseInsightsRange(r.URL.Query().Get("range"))
		since := time.Now().UTC().Add(-rangeDur)
		snapshots, queryErr := h.store.QueryMiniMaxRange(since, time.Now().UTC(), minimaxAccID, minimaxInsightSampleLimit)
		if queryErr != nil {
			h.logger.Error("failed to query MiniMax shared usage series", "error", queryErr)
			respondError(w, http.StatusInternalServerError, "failed to query cycles")
			return
		}
		samples := minimaxMergedSamplesFromSnapshots(snapshots)
		response := make([]map[string]interface{}, 0, len(samples))
		for i, sample := range samples {
			var delta float64
			if i > 0 {
				prev := samples[i-1]
				if d := sample.UsedPercent - prev.UsedPercent; d > 0 {
					delta = d
				}
			}
			var cycleEnd interface{}
			if i < len(samples)-1 {
				cycleEnd = samples[i+1].CapturedAt.Format(time.RFC3339)
			}
			response = append(response, map[string]interface{}{
				"id":              i + 1,
				"modelName":       minimaxSharedQuotaDisplayName,
				"cycleStart":      sample.CapturedAt.Format(time.RFC3339),
				"cycleEnd":        cycleEnd,
				"peakUtilization": sample.UsedPercent,
				"totalDelta":      delta,
			})
		}
		for i, j := 0, len(response)-1; i < j; i, j = i+1, j-1 {
			response[i], response[j] = response[j], response[i]
		}
		respondJSON(w, http.StatusOK, response)
		return
	}

	if modelName == "" {
		models, err := h.store.QueryAllMiniMaxModelNames(minimaxAccID)
		if err != nil || len(models) == 0 {
			respondJSON(w, http.StatusOK, []interface{}{})
			return
		}
		modelName = models[0]
	}

	rangeDur := parseInsightsRange(r.URL.Query().Get("range"))
	since := time.Now().UTC().Add(-rangeDur)

	points, err := h.store.QueryMiniMaxUsageSeries(modelName, since, minimaxAccID)
	if err != nil {
		h.logger.Error("failed to query MiniMax usage series", "error", err)
		respondError(w, http.StatusInternalServerError, "failed to query cycles")
		return
	}

	response := make([]map[string]interface{}, 0, len(points))
	for i, pt := range points {
		usagePercent := 0.0
		if pt.Total > 0 {
			usagePercent = float64(pt.Used) / float64(pt.Total) * 100
		}
		var delta float64
		if i > 0 {
			prev := points[i-1]
			prevPercent := 0.0
			if prev.Total > 0 {
				prevPercent = float64(prev.Used) / float64(prev.Total) * 100
			}
			if d := usagePercent - prevPercent; d > 0 {
				delta = d
			}
		}
		var cycleEnd interface{}
		if i < len(points)-1 {
			cycleEnd = points[i+1].CapturedAt.Format(time.RFC3339)
		}
		response = append(response, map[string]interface{}{
			"id":              i + 1,
			"modelName":       modelName,
			"cycleStart":      pt.CapturedAt.Format(time.RFC3339),
			"cycleEnd":        cycleEnd,
			"peakUtilization": usagePercent,
			"totalDelta":      delta,
		})
	}
	for i, j := 0, len(response)-1; i < j; i, j = i+1, j-1 {
		response[i], response[j] = response[j], response[i]
	}
	respondJSON(w, http.StatusOK, response)
}

func minimaxCycleToMap(cycle *store.MiniMaxResetCycle) map[string]interface{} {
	result := map[string]interface{}{
		"id":         cycle.ID,
		"modelName":  cycle.ModelName,
		"cycleStart": cycle.CycleStart.Format(time.RFC3339),
		"cycleEnd":   nil,
		"peakUsed":   cycle.PeakUsed,
		"totalDelta": cycle.TotalDelta,
	}
	if cycle.CycleEnd != nil {
		result["cycleEnd"] = cycle.CycleEnd.Format(time.RFC3339)
	}
	if cycle.ResetAt != nil {
		result["resetAt"] = cycle.ResetAt.Format(time.RFC3339)
	}
	return result
}

// cycleOverviewMiniMax returns MiniMax cycle overview.
func (h *Handler) cycleOverviewMiniMax(w http.ResponseWriter, r *http.Request) {
	if h.store == nil {
		respondJSON(w, http.StatusOK, map[string]interface{}{"cycles": []interface{}{}})
		return
	}
	groupBy := r.URL.Query().Get("groupBy")
	limit := parseCycleOverviewLimit(r)
	rows, quotaNames, resolvedGroupBy, err := h.buildMiniMaxCycleOverviewRows(groupBy, limit, h.parseMiniMaxAccountID(r))
	if err != nil {
		h.logger.Error("failed to query MiniMax cycle overview", "error", err)
		respondError(w, http.StatusInternalServerError, "failed to query cycle overview")
		return
	}
	respondJSON(w, http.StatusOK, map[string]interface{}{
		"groupBy":    resolvedGroupBy,
		"provider":   "minimax",
		"quotaNames": quotaNames,
		"cycles":     cycleOverviewRowsToJSON(rows),
	})
}

func (h *Handler) loggingHistoryMiniMax(w http.ResponseWriter, r *http.Request) {
	if h.store == nil {
		respondJSON(w, http.StatusOK, map[string]interface{}{"logs": []interface{}{}})
		return
	}

	start, end, limit := h.loggingHistoryRangeAndLimit(r)
	minimaxAccID := h.parseMiniMaxAccountID(r)
	snapshots, err := h.store.QueryMiniMaxRange(start, end, minimaxAccID, limit)
	if err != nil {
		h.logger.Error("failed to query MiniMax snapshots", "error", err)
		respondError(w, http.StatusInternalServerError, "failed to query logging history")
		return
	}

	// Build quota names and series using pool-grouped data.
	quotaNameSet := map[string]bool{}
	for _, snap := range snapshots {
		for _, g := range snap.GroupByPool() {
			name := api.MiniMaxGroupDisplayName(g.ModelNames)
			quotaNameSet[name] = true
			if g.Quota.HasWeeklyQuota && (g.Quota.WeeklyTotal > 0 || g.Quota.WeeklyUsed > 0) {
				quotaNameSet["wkly_"+name] = true
			}
		}
	}
	if len(quotaNameSet) == 0 {
		allNames, allNamesErr := h.store.QueryAllMiniMaxModelNames(minimaxAccID)
		if allNamesErr != nil {
			h.logger.Warn("Failed to load quota names", "error", allNamesErr)
		}
		for _, n := range allNames {
			quotaNameSet[n] = true
		}
	}

	quotaNames := make([]string, 0, len(quotaNameSet))
	for name := range quotaNameSet {
		quotaNames = append(quotaNames, name)
	}
	sort.Strings(quotaNames)

	capturedAt := make([]time.Time, 0, len(snapshots))
	ids := make([]int64, 0, len(snapshots))
	series := make([]map[string]loggingHistoryCrossQuota, 0, len(snapshots))
	for _, snap := range snapshots {
		capturedAt = append(capturedAt, snap.CapturedAt)
		ids = append(ids, snap.ID)
		row := make(map[string]loggingHistoryCrossQuota, len(quotaNames))

		for _, g := range snap.GroupByPool() {
			name := api.MiniMaxGroupDisplayName(g.ModelNames)
			row[name] = loggingHistoryCrossQuota{
				Name:     name,
				Value:    float64(g.Quota.Used),
				Limit:    float64(g.Quota.Total),
				Percent:  g.Quota.UsedPercent,
				HasValue: true,
				HasLimit: true,
			}
			if g.Quota.HasWeeklyQuota && (g.Quota.WeeklyTotal > 0 || g.Quota.WeeklyUsed > 0) {
				wKey := "wkly_" + name
				row[wKey] = loggingHistoryCrossQuota{
					Name:     wKey,
					Value:    float64(g.Quota.WeeklyUsed),
					Limit:    float64(g.Quota.WeeklyTotal),
					Percent:  g.Quota.WeeklyUsedPercent,
					HasValue: true,
					HasLimit: true,
				}
			}
		}
		series = append(series, row)
	}

	respondJSON(w, http.StatusOK, map[string]interface{}{
		"provider":   "minimax",
		"quotaNames": quotaNames,
		"logs":       loggingHistoryRowsFromSnapshots(capturedAt, ids, quotaNames, series),
	})
}
