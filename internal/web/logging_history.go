package web

import (
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"time"
)

type loggingHistoryCrossQuota struct {
	Format   string
	ResetsAt *time.Time
	Name     string
	Value    float64
	Limit    float64
	Percent  float64
	HasValue bool
	HasLimit bool
}

// LoggingHistory returns polling snapshots (logging history) for providers.
// This is separate from cycle-overview which shows reset cycles.
func (h *Handler) LoggingHistory(w http.ResponseWriter, r *http.Request) {
	provider := r.URL.Query().Get("provider")
	switch provider {
	case "synthetic":
		h.loggingHistorySynthetic(w, r)
	case "zai":
		h.loggingHistoryZai(w, r)
	case "anthropic":
		h.loggingHistoryAnthropic(w, r)
	case "copilot":
		h.loggingHistoryCopilot(w, r)
	case "codex":
		h.loggingHistoryCodex(w, r)
	case "antigravity":
		h.loggingHistoryAntigravity(w, r)
	case "minimax":
		h.loggingHistoryMiniMax(w, r)
	case "openrouter":
		h.loggingHistoryOpenRouter(w, r)
	case "moonshot":
		h.loggingHistoryMoonshot(w, r)
	case "deepseek":
		h.loggingHistoryDeepSeek(w, r)
	case "gemini":
		h.loggingHistoryGemini(w, r)
	case "cursor":
		h.loggingHistoryCursor(w, r)
	case "grok":
		h.loggingHistoryGrok(w, r)
	case "kimi":
		h.loggingHistoryKimi(w, r)
	case "mistral":
		h.loggingHistoryMistral(w, r)
		return
	case "opencode":
		h.loggingHistoryOpenCode(w, r)
	case "ollama":
		h.loggingHistoryOllama(w, r)
	case "muse":
		h.loggingHistoryMuse(w, r)
	case "commandcode":
		h.loggingHistoryCommandCode(w, r)
	case "alibaba":
		h.loggingHistoryAlibaba(w, r)
	default:
		respondError(w, http.StatusBadRequest, fmt.Sprintf("unknown provider: %s", provider))
	}
}

func (h *Handler) loggingHistoryRangeAndLimit(r *http.Request) (time.Time, time.Time, int) {
	// Parse range parameter (in days, default 30)
	rangeDays := 30
	if rangeStr := r.URL.Query().Get("range"); rangeStr != "" {
		if parsed, err := strconv.Atoi(rangeStr); err == nil && parsed > 0 && parsed <= 30 {
			rangeDays = parsed
		}
	}

	// Parse limit with higher cap for logging history (1-minute polling needs ~1440 records/day)
	// Cap at 50000 to allow up to ~35 days of data while preventing unbounded queries
	const maxLoggingLimit = 50000
	limit := rangeDays * 24 * 60 // Default: enough for the requested range at 1-min polling
	if limitStr := r.URL.Query().Get("limit"); limitStr != "" {
		if n, err := strconv.Atoi(limitStr); err == nil && n > 0 {
			limit = n
		}
	}
	if limit > maxLoggingLimit {
		limit = maxLoggingLimit
	}
	if limit <= 0 {
		limit = 200
	}

	now := time.Now().UTC()
	start := now.Add(-time.Duration(rangeDays) * 24 * time.Hour)
	return start, now, limit
}

func loggingHistoryRowsFromSnapshots(
	capturedAt []time.Time,
	ids []int64,
	quotaNames []string,
	quotaSeries []map[string]loggingHistoryCrossQuota,
) []map[string]interface{} {
	rows := make([]map[string]interface{}, 0, len(capturedAt))
	prevPercent := map[string]float64{}

	for i := range capturedAt {
		crossQuotas := make([]map[string]interface{}, 0, len(quotaNames))
		for _, qn := range quotaNames {
			cq, ok := quotaSeries[i][qn]
			if !ok {
				continue
			}
			delta := 0.0
			if prev, seen := prevPercent[qn]; seen {
				delta = cq.Percent - prev
			}
			entry := map[string]interface{}{
				"name":    cq.Name,
				"percent": cq.Percent,
				"delta":   delta,
			}
			if cq.Format != "" {
				entry["format"] = cq.Format
			}
			if cq.ResetsAt != nil {
				entry["resetsAt"] = cq.ResetsAt.Format(time.RFC3339)
			}
			if cq.HasValue {
				entry["value"] = cq.Value
			}
			if cq.HasLimit {
				entry["limit"] = cq.Limit
			}
			crossQuotas = append(crossQuotas, entry)
			prevPercent[qn] = cq.Percent
		}

		row := map[string]interface{}{
			"capturedAt":  capturedAt[i].Format(time.RFC3339),
			"crossQuotas": crossQuotas,
		}
		if i < len(ids) {
			row["id"] = ids[i]
		} else {
			row["id"] = i + 1
		}
		rows = append(rows, row)
	}

	for i, j := 0, len(rows)-1; i < j; i, j = i+1, j-1 {
		rows[i], rows[j] = rows[j], rows[i]
	}
	return rows
}

func (h *Handler) loggingHistorySynthetic(w http.ResponseWriter, r *http.Request) {
	if h.store == nil {
		respondJSON(w, http.StatusOK, map[string]interface{}{"logs": []interface{}{}})
		return
	}

	start, end, limit := h.loggingHistoryRangeAndLimit(r)
	snapshots, err := h.store.QueryRange(start, end, limit)
	if err != nil {
		h.logger.Error("failed to query Synthetic snapshots", "error", err)
		respondError(w, http.StatusInternalServerError, "failed to query logging history")
		return
	}

	quotaNames := []string{"subscription", "search", "toolcall"}
	capturedAt := make([]time.Time, 0, len(snapshots))
	ids := make([]int64, 0, len(snapshots))
	series := make([]map[string]loggingHistoryCrossQuota, 0, len(snapshots))

	for _, snap := range snapshots {
		capturedAt = append(capturedAt, snap.CapturedAt)
		ids = append(ids, snap.ID)

		row := map[string]loggingHistoryCrossQuota{
			"subscription": {
				Name:     "subscription",
				Value:    snap.Sub.Requests,
				Limit:    snap.Sub.Limit,
				Percent:  percentUsed(snap.Sub.Requests, snap.Sub.Limit),
				HasValue: true,
				HasLimit: true,
			},
			"search": {
				Name:     "search",
				Value:    snap.Search.Requests,
				Limit:    snap.Search.Limit,
				Percent:  percentUsed(snap.Search.Requests, snap.Search.Limit),
				HasValue: true,
				HasLimit: true,
			},
			"toolcall": {
				Name:     "toolcall",
				Value:    snap.ToolCall.Requests,
				Limit:    snap.ToolCall.Limit,
				Percent:  percentUsed(snap.ToolCall.Requests, snap.ToolCall.Limit),
				HasValue: true,
				HasLimit: true,
			},
		}
		series = append(series, row)
	}

	respondJSON(w, http.StatusOK, map[string]interface{}{
		"provider":   "synthetic",
		"quotaNames": quotaNames,
		"logs":       loggingHistoryRowsFromSnapshots(capturedAt, ids, quotaNames, series),
	})
}

func (h *Handler) loggingHistoryZai(w http.ResponseWriter, r *http.Request) {
	if h.store == nil {
		respondJSON(w, http.StatusOK, map[string]interface{}{"logs": []interface{}{}})
		return
	}

	start, end, limit := h.loggingHistoryRangeAndLimit(r)
	snapshots, err := h.store.QueryZaiRange(start, end, limit)
	if err != nil {
		h.logger.Error("failed to query Z.ai snapshots", "error", err)
		respondError(w, http.StatusInternalServerError, "failed to query logging history")
		return
	}

	quotaNames := []string{"tokens", "time"}
	capturedAt := make([]time.Time, 0, len(snapshots))
	ids := make([]int64, 0, len(snapshots))
	series := make([]map[string]loggingHistoryCrossQuota, 0, len(snapshots))

	for _, snap := range snapshots {
		capturedAt = append(capturedAt, snap.CapturedAt)
		ids = append(ids, snap.ID)

		row := map[string]loggingHistoryCrossQuota{
			"tokens": {
				Name:     "tokens",
				Value:    snap.TokensUsage,
				Limit:    float64(snap.TokensLimit),
				Percent:  float64(snap.TokensPercentage),
				HasValue: true,
				HasLimit: true,
			},
			"time": {
				Name:     "time",
				Value:    snap.TimeUsage,
				Limit:    float64(snap.TimeLimit),
				Percent:  float64(snap.TimePercentage),
				HasValue: true,
				HasLimit: true,
			},
		}
		series = append(series, row)
	}

	respondJSON(w, http.StatusOK, map[string]interface{}{
		"provider":   "zai",
		"quotaNames": quotaNames,
		"logs":       loggingHistoryRowsFromSnapshots(capturedAt, ids, quotaNames, series),
	})
}

func percentUsed(value, limit float64) float64 {
	if limit <= 0 {
		return 0
	}
	pct := (value / limit) * 100
	if pct < 0 {
		return 0
	}
	if pct > 100 {
		return 100
	}
	return pct
}

func (h *Handler) loggingHistoryCursor(w http.ResponseWriter, r *http.Request) {
	if h.store == nil {
		respondJSON(w, http.StatusOK, map[string]interface{}{"logs": []interface{}{}})
		return
	}

	start, end, limit := h.loggingHistoryRangeAndLimit(r)
	snapshots, err := h.store.QueryCursorRange(start, end, limit)
	if err != nil {
		h.logger.Error("failed to query Cursor snapshots", "error", err)
		respondError(w, http.StatusInternalServerError, "failed to query logging history")
		return
	}

	quotaSet := map[string]bool{}
	for _, snap := range snapshots {
		for _, q := range snap.Quotas {
			quotaSet[q.Name] = true
		}
	}

	quotaNames := make([]string, 0, len(quotaSet))
	for qn := range quotaSet {
		quotaNames = append(quotaNames, qn)
	}
	if len(quotaNames) == 0 {
		quotaNames = []string{"total_usage", "auto_usage", "api_usage"}
	} else {
		sort.SliceStable(quotaNames, func(i, j int) bool {
			left := cursorQuotaOrder(quotaNames[i])
			right := cursorQuotaOrder(quotaNames[j])
			if left != right {
				return left < right
			}
			return quotaNames[i] < quotaNames[j]
		})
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
				Name:     q.Name,
				Value:    q.Used,
				Limit:    q.Limit,
				Percent:  q.Utilization,
				HasValue: q.Used > 0 || q.Limit > 0,
				HasLimit: q.Limit > 0,
			}
		}
		series = append(series, row)
	}

	respondJSON(w, http.StatusOK, map[string]interface{}{
		"provider":   "cursor",
		"quotaNames": quotaNames,
		"logs":       loggingHistoryRowsFromSnapshots(capturedAt, ids, quotaNames, series),
	})
}
