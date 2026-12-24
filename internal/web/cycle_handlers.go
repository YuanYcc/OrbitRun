package web

import (
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/onllm-dev/onwatch/v2/internal/api"
	"github.com/onllm-dev/onwatch/v2/internal/store"
)

// Cycles returns reset cycle data (API endpoint)
func (h *Handler) Cycles(w http.ResponseWriter, r *http.Request) {
	provider, err := h.getProviderFromRequest(r)
	if err != nil {
		respondError(w, http.StatusBadRequest, err.Error())
		return
	}

	switch provider {
	case "both":
		h.cyclesBoth(w, r)
	case "zai":
		h.cyclesZai(w, r)
	case "synthetic":
		h.cyclesSynthetic(w, r)
	case "anthropic":
		h.cyclesAnthropic(w, r)
	case "copilot":
		h.cyclesCopilot(w, r)
	case "codex":
		h.cyclesCodex(w, r)
	case "antigravity":
		h.cyclesAntigravity(w, r)
	case "minimax":
		h.cyclesMiniMax(w, r)
	case "openrouter":
		h.cyclesOpenRouter(w, r)
	case "moonshot":
		h.cyclesMoonshot(w, r)
	case "deepseek":
		h.cyclesDeepSeek(w, r)
	case "gemini":
		h.cyclesGemini(w, r)
	case "cursor":
		h.cyclesCursor(w, r)
	case "grok":
		respondJSON(w, http.StatusOK, map[string]interface{}{"cycles": []interface{}{}})
	case "kimi":
		respondJSON(w, http.StatusOK, map[string]interface{}{"cycles": []interface{}{}})
	case "mistral":
		h.cyclesMistral(w, r)
		return
	case "opencode":
		h.cyclesOpenCode(w, r)
	case "ollama":
		h.cyclesOllama(w, r)
	case "muse":
		h.cyclesMuse(w, r)
	case "commandcode":
		h.cyclesCommandCode(w, r)
	case "alibaba":
		h.cyclesAlibaba(w, r)
	default:
		respondError(w, http.StatusBadRequest, fmt.Sprintf("unknown provider: %s", provider))
	}
}

// cyclesBoth returns combined cycles from all configured providers.
func (h *Handler) cyclesBoth(w http.ResponseWriter, r *http.Request) {
	response := map[string]interface{}{}
	if h.store == nil {
		respondJSON(w, http.StatusOK, response)
		return
	}

	if h.config.HasProvider("synthetic") {
		quotaType := r.URL.Query().Get("type")
		if quotaType == "" {
			quotaType = "subscription"
		}
		var synCycles []map[string]interface{}
		if active, err := h.store.QueryActiveCycle(quotaType); err == nil && active != nil {
			synCycles = append(synCycles, cycleToMap(active))
		}
		if history, err := h.store.QueryCycleHistory(quotaType, 50); err == nil {
			for _, c := range history {
				synCycles = append(synCycles, cycleToMap(c))
			}
		}
		response["synthetic"] = synCycles
	}

	if h.config.HasProvider("zai") {
		zaiType := r.URL.Query().Get("zaiType")
		if zaiType == "" {
			zaiType = "tokens"
		}
		var zaiCycles []map[string]interface{}
		if active, err := h.store.QueryActiveZaiCycle(zaiType); err == nil && active != nil {
			zaiCycles = append(zaiCycles, zaiCycleToMap(active))
		}
		if history, err := h.store.QueryZaiCycleHistory(zaiType, 50); err == nil {
			for _, c := range history {
				zaiCycles = append(zaiCycles, zaiCycleToMap(c))
			}
		}
		response["zai"] = zaiCycles
	}

	if h.config.HasProvider("anthropic") {
		anthType := r.URL.Query().Get("anthropicType")
		if anthType == "" {
			anthType = "five_hour"
		}
		var anthCycles []map[string]interface{}
		// Reject stale/unknown quota keys; leave the list empty.
		if api.IsKnownAnthropicQuota(anthType) {
			if active, err := h.store.QueryActiveAnthropicCycle(anthType); err == nil && active != nil {
				anthCycles = append(anthCycles, anthropicCycleToMap(active))
			}
			if history, err := h.store.QueryAnthropicCycleHistory(anthType, 200); err == nil {
				for _, c := range history {
					anthCycles = append(anthCycles, anthropicCycleToMap(c))
				}
			}
		}
		response["anthropic"] = anthCycles
	}

	if h.config.HasProvider("codex") {
		codexType := r.URL.Query().Get("codexType")
		if codexType == "" {
			codexType = r.URL.Query().Get("type")
		}
		if codexType == "" {
			codexType = "five_hour"
		}
		var codexCycles []map[string]interface{}
		if active, err := h.store.QueryActiveCodexCycle(DefaultCodexAccountID, codexType); err == nil && active != nil {
			codexCycles = append(codexCycles, codexCycleToMap(active))
		}
		if history, err := h.store.QueryCodexCycleHistory(DefaultCodexAccountID, codexType, 200); err == nil {
			for _, c := range history {
				codexCycles = append(codexCycles, codexCycleToMap(c))
			}
		}
		response["codex"] = codexCycles
	}

	if h.config.HasProvider("antigravity") {
		modelIDs, err := h.store.QueryAllAntigravityModelIDs()
		if err == nil {
			var antigravityCycles []map[string]interface{}
			for _, modelID := range modelIDs {
				if active, err := h.store.QueryActiveAntigravityCycle(modelID); err == nil && active != nil {
					antigravityCycles = append(antigravityCycles, antigravityCycleToMap(active))
				}
				if history, err := h.store.QueryAntigravityCycleHistory(modelID, 50); err == nil {
					for _, c := range history {
						antigravityCycles = append(antigravityCycles, antigravityCycleToMap(c))
					}
				}
			}
			response["antigravity"] = antigravityCycles
		}
	}
	if h.config.HasProvider("minimax") {
		minimaxAccID := h.parseMiniMaxAccountID(r)
		modelNames, err := h.store.QueryAllMiniMaxModelNames(minimaxAccID)
		if err == nil {
			var minimaxCycles []map[string]interface{}
			for _, modelName := range modelNames {
				if active, err := h.store.QueryActiveMiniMaxCycle(modelName, minimaxAccID); err == nil && active != nil {
					minimaxCycles = append(minimaxCycles, minimaxCycleToMap(active))
				}
				if history, err := h.store.QueryMiniMaxCycleHistory(modelName, minimaxAccID, 50); err == nil {
					for _, c := range history {
						minimaxCycles = append(minimaxCycles, minimaxCycleToMap(c))
					}
				}
			}
			response["minimax"] = minimaxCycles
		}
	}
	if h.config.HasProvider("openrouter") {
		quotaType := "credits"
		var orCycles []map[string]interface{}
		if active, err := h.store.QueryActiveOpenRouterCycle(quotaType); err == nil && active != nil {
			orCycles = append(orCycles, openrouterCycleToMap(active))
		}
		if history, err := h.store.QueryOpenRouterCycleHistory(quotaType, 50); err == nil {
			for _, c := range history {
				orCycles = append(orCycles, openrouterCycleToMap(c))
			}
		}
		response["openrouter"] = map[string]interface{}{
			"groupBy":    quotaType,
			"provider":   "openrouter",
			"quotaNames": []string{"credits"},
			"cycles":     orCycles,
		}
	}

	if h.config.HasProvider("moonshot") {
		response["moonshot"] = h.moonshotCycleOverview()
	}

	if h.config.HasProvider("deepseek") {
		response["deepseek"] = h.deepseekCycleOverview(h.deepseekCurrency(""))
	}

	if h.config.HasProvider("gemini") {
		response["gemini"] = []interface{}{}
	}

	respondJSON(w, http.StatusOK, response)
}

// CycleOverview returns cycle overview with cross-quota data at peak moments.
func (h *Handler) CycleOverview(w http.ResponseWriter, r *http.Request) {
	provider, err := h.getProviderFromRequest(r)
	if err != nil {
		respondError(w, http.StatusBadRequest, err.Error())
		return
	}

	switch provider {
	case "both":
		h.cycleOverviewBoth(w, r)
	case "zai":
		h.cycleOverviewZai(w, r)
	case "synthetic":
		h.cycleOverviewSynthetic(w, r)
	case "anthropic":
		h.cycleOverviewAnthropic(w, r)
	case "copilot":
		h.cycleOverviewCopilot(w, r)
	case "codex":
		h.cycleOverviewCodex(w, r)
	case "antigravity":
		h.cycleOverviewAntigravity(w, r)
	case "minimax":
		h.cycleOverviewMiniMax(w, r)
	case "openrouter":
		h.cycleOverviewOpenRouter(w, r)
	case "moonshot":
		h.cycleOverviewMoonshot(w, r)
	case "deepseek":
		h.cycleOverviewDeepSeek(w, r)
	case "gemini":
		h.cycleOverviewGemini(w, r)
	case "cursor":
		h.cycleOverviewCursor(w, r)
	case "grok":
		h.cycleOverviewGrok(w, r)
	case "kimi":
		h.cycleOverviewKimi(w, r)
	case "mistral":
		h.cycleOverviewMistral(w, r)
		return
	case "opencode":
		h.cycleOverviewOpenCode(w, r)
	case "ollama":
		h.cycleOverviewOllama(w, r)
	case "muse":
		h.cycleOverviewMuse(w, r)
	case "commandcode":
		h.cycleOverviewCommandCode(w, r)
	case "alibaba":
		h.cycleOverviewAlibaba(w, r)
	default:
		respondError(w, http.StatusBadRequest, fmt.Sprintf("unknown provider: %s", provider))
	}
}

// parseCycleOverviewLimit parses the limit query param, defaulting to 50.
// Caps at 500 to prevent unbounded queries.
func parseCycleOverviewLimit(r *http.Request) int {
	const maxLimit = 500
	if limitStr := r.URL.Query().Get("limit"); limitStr != "" {
		if n, err := strconv.Atoi(limitStr); err == nil && n > 0 {
			if n > maxLimit {
				return maxLimit
			}
			return n
		}
	}
	return 50
}

// cycleOverviewBoth returns combined cycle overview from all configured providers.
func (h *Handler) cycleOverviewBoth(w http.ResponseWriter, r *http.Request) {
	response := map[string]interface{}{}
	if h.store == nil {
		respondJSON(w, http.StatusOK, response)
		return
	}

	limit := parseCycleOverviewLimit(r)

	if h.config.HasProvider("synthetic") {
		groupBy := r.URL.Query().Get("groupBy")
		if groupBy == "" {
			groupBy = "subscription"
		}
		if rows, err := h.store.QuerySyntheticCycleOverview(groupBy, limit); err == nil {
			response["synthetic"] = map[string]interface{}{
				"groupBy":    groupBy,
				"provider":   "synthetic",
				"quotaNames": []string{"subscription", "search", "toolcall"},
				"cycles":     cycleOverviewRowsToJSON(rows),
			}
		}
	}

	if h.config.HasProvider("zai") {
		groupBy := r.URL.Query().Get("zaiGroupBy")
		if groupBy == "" {
			groupBy = "tokens"
		}
		if rows, err := h.store.QueryZaiCycleOverview(groupBy, limit); err == nil {
			response["zai"] = map[string]interface{}{
				"groupBy":    groupBy,
				"provider":   "zai",
				"quotaNames": []string{"tokens", "time"},
				"cycles":     cycleOverviewRowsToJSON(rows),
			}
		}
	}

	if h.config.HasProvider("anthropic") {
		groupBy := r.URL.Query().Get("anthropicGroupBy")
		if groupBy == "" {
			groupBy = "five_hour"
		}
		if rows, err := h.store.QueryAnthropicCycleOverview(groupBy, limit); err == nil {
			quotaNames := []string{}
			for _, row := range rows {
				if len(row.CrossQuotas) > 0 {
					for _, cq := range row.CrossQuotas {
						quotaNames = append(quotaNames, cq.Name)
					}
					break
				}
			}
			if len(quotaNames) == 0 {
				quotaNames = []string{"five_hour", "seven_day", "seven_day_sonnet"}
			}
			response["anthropic"] = map[string]interface{}{
				"groupBy":    groupBy,
				"provider":   "anthropic",
				"quotaNames": quotaNames,
				"cycles":     cycleOverviewRowsToJSON(rows),
			}
		}
	}

	if h.config.HasProvider("copilot") {
		groupBy := r.URL.Query().Get("copilotGroupBy")
		if groupBy == "" {
			groupBy = "premium_interactions"
		}
		if rows, err := h.store.QueryCopilotCycleOverview(groupBy, limit); err == nil {
			quotaNames := []string{}
			for _, row := range rows {
				if len(row.CrossQuotas) > 0 {
					for _, cq := range row.CrossQuotas {
						quotaNames = append(quotaNames, cq.Name)
					}
					break
				}
			}
			if len(quotaNames) == 0 {
				quotaNames = []string{"premium_interactions", "chat", "completions"}
			}
			response["copilot"] = map[string]interface{}{
				"groupBy":    groupBy,
				"provider":   "copilot",
				"quotaNames": quotaNames,
				"cycles":     cycleOverviewRowsToJSON(rows),
			}
		}
	}

	if h.config.HasProvider("codex") {
		groupBy := r.URL.Query().Get("codexGroupBy")
		if groupBy == "" {
			groupBy = r.URL.Query().Get("groupBy")
		}
		if groupBy == "" {
			groupBy = "five_hour"
		}
		if rows, err := h.store.QueryCodexCycleOverview(DefaultCodexAccountID, groupBy, limit); err == nil {
			quotaNames := []string{}
			for _, row := range rows {
				if len(row.CrossQuotas) > 0 {
					for _, cq := range row.CrossQuotas {
						quotaNames = append(quotaNames, cq.Name)
					}
					break
				}
			}
			if len(quotaNames) == 0 {
				quotaNames = []string{"five_hour", "seven_day", "code_review"}
			}
			response["codex"] = map[string]interface{}{
				"groupBy":    groupBy,
				"provider":   "codex",
				"quotaNames": quotaNames,
				"cycles":     cycleOverviewRowsToJSON(rows),
			}
		}
	}

	if h.config.HasProvider("openrouter") {
		quotaType := "credits"
		var orCycles []map[string]interface{}
		if active, err := h.store.QueryActiveOpenRouterCycle(quotaType); err == nil && active != nil {
			orCycles = append(orCycles, openrouterCycleToMap(active))
		}
		if history, err := h.store.QueryOpenRouterCycleHistory(quotaType, 50); err == nil {
			for _, c := range history {
				orCycles = append(orCycles, openrouterCycleToMap(c))
			}
		}
		response["openrouter"] = map[string]interface{}{
			"groupBy":    quotaType,
			"provider":   "openrouter",
			"quotaNames": []string{"credits"},
			"cycles":     orCycles,
		}
	}

	if h.config.HasProvider("moonshot") {
		response["moonshot"] = h.moonshotCycleOverview()
	}

	if h.config.HasProvider("deepseek") {
		response["deepseek"] = h.deepseekCycleOverview(h.deepseekCurrency(""))
	}

	if h.config.HasProvider("gemini") {
		response["gemini"] = map[string]interface{}{
			"groupBy":    "",
			"provider":   "gemini",
			"quotaNames": []string{},
			"cycles":     []interface{}{},
		}
	}

	respondJSON(w, http.StatusOK, response)
}

// cycleOverviewRowsToJSON converts CycleOverviewRow slices to JSON-friendly maps.
func cycleOverviewRowsToJSON(rows []store.CycleOverviewRow) []map[string]interface{} {
	result := make([]map[string]interface{}, 0, len(rows))
	for _, row := range rows {
		entry := map[string]interface{}{
			"cycleId":    row.CycleID,
			"quotaType":  row.QuotaType,
			"cycleStart": row.CycleStart.Format(time.RFC3339),
			"peakValue":  row.PeakValue,
			"totalDelta": row.TotalDelta,
			"peakTime":   row.PeakTime.Format(time.RFC3339),
		}
		if row.ResetsAt != nil {
			entry["resetsAt"] = row.ResetsAt.Format(time.RFC3339)
		}
		if row.CycleEnd != nil {
			entry["cycleEnd"] = row.CycleEnd.Format(time.RFC3339)
		} else {
			entry["cycleEnd"] = nil
		}

		crossQuotas := make([]map[string]interface{}, 0, len(row.CrossQuotas))
		for _, cq := range row.CrossQuotas {
			crossQuotas = append(crossQuotas, map[string]interface{}{
				"name":         cq.Name,
				"value":        cq.Value,
				"limit":        cq.Limit,
				"percent":      cq.Percent,
				"startPercent": cq.StartPercent,
				"delta":        cq.Delta,
			})
		}
		entry["crossQuotas"] = crossQuotas
		result = append(result, entry)
	}
	return result
}
