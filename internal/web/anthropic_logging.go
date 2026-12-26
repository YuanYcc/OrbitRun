package web

import (
	"net/http"
	"sort"
	"time"

	"github.com/onllm-dev/onwatch/v2/internal/api"
)

func anthropicLoggingQuotaOrder(names []string) []string {
	preferred := []string{"five_hour", "seven_day", "seven_day_sonnet", "monthly_limit", "extra_usage"}
	present := make(map[string]bool, len(names))
	for _, n := range names {
		present[n] = true
	}
	ordered := make([]string, 0, len(names))
	for _, n := range preferred {
		if present[n] {
			ordered = append(ordered, n)
			delete(present, n)
		}
	}
	scoped := make([]string, 0, len(present))
	extra := make([]string, 0, len(present))
	for n := range present {
		if api.IsAnthropicScopedQuota(n) {
			scoped = append(scoped, n)
			continue
		}
		extra = append(extra, n)
	}
	sort.Strings(scoped)
	sort.Strings(extra)
	ordered = append(ordered, scoped...)
	ordered = append(ordered, extra...)
	return ordered
}

func (h *Handler) loggingHistoryAnthropic(w http.ResponseWriter, r *http.Request) {
	if h.store == nil {
		respondJSON(w, http.StatusOK, map[string]interface{}{"logs": []interface{}{}})
		return
	}

	start, end, limit := h.loggingHistoryRangeAndLimit(r)
	snapshots, err := h.store.QueryAnthropicRangeForAccount(h.anthropicRequestAccount(r), start, end, limit)
	if err != nil {
		h.logger.Error("failed to query Anthropic snapshots", "error", err)
		respondError(w, http.StatusInternalServerError, "failed to query logging history")
		return
	}

	// A per-model quota at 0% for weeks gets no column (see anthropicIdleQuotas).
	idle := h.anthropicIdleQuotas(h.anthropicResolveAccount(h.anthropicRequestAccount(r)))
	quotaSet := map[string]bool{}
	for _, snap := range snapshots {
		for _, q := range snap.Quotas {
			if !idle[q.Name] {
				quotaSet[q.Name] = true
			}
		}
	}
	quotaNames := make([]string, 0, len(quotaSet))
	for qn := range quotaSet {
		quotaNames = append(quotaNames, qn)
	}
	if len(quotaNames) == 0 {
		quotaNames = []string{"five_hour", "seven_day", "seven_day_sonnet"}
	} else {
		quotaNames = anthropicLoggingQuotaOrder(quotaNames)
	}

	capturedAt := make([]time.Time, 0, len(snapshots))
	ids := make([]int64, 0, len(snapshots))
	series := make([]map[string]loggingHistoryCrossQuota, 0, len(snapshots))

	for _, snap := range snapshots {
		capturedAt = append(capturedAt, snap.CapturedAt)
		ids = append(ids, snap.ID)
		row := make(map[string]loggingHistoryCrossQuota, len(snap.Quotas))
		for _, q := range snap.Quotas {
			row[q.Name] = loggingHistoryCrossQuota{
				Name:    q.Name,
				Percent: q.Utilization,
			}
		}
		series = append(series, row)
	}

	respondJSON(w, http.StatusOK, map[string]interface{}{
		"provider":   "anthropic",
		"quotaNames": quotaNames,
		"logs":       loggingHistoryRowsFromSnapshots(capturedAt, ids, quotaNames, series),
	})
}
