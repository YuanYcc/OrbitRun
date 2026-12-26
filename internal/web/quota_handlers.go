package web

import (
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

// Current returns current quota status (API endpoint)
func (h *Handler) Current(w http.ResponseWriter, r *http.Request) {
	provider, err := h.getProviderFromRequest(r)
	if err != nil {
		respondError(w, http.StatusBadRequest, err.Error())
		return
	}

	switch provider {
	case "both":
		h.currentBoth(w, r)
	case "zai":
		h.currentZai(w, r)
	case "synthetic":
		h.currentSynthetic(w, r)
	case "anthropic":
		h.currentAnthropic(w, r)
	case "copilot":
		h.currentCopilot(w, r)
	case "codex":
		h.currentCodex(w, r)
	case "antigravity":
		h.currentAntigravity(w, r)
	case "minimax":
		h.currentMiniMax(w, r)
	case "openrouter":
		h.currentOpenRouter(w, r)
	case "moonshot":
		h.currentMoonshot(w, r)
	case "deepseek":
		h.currentDeepSeek(w, r)
	case "gemini":
		h.currentGemini(w, r)
	case "cursor":
		h.currentCursor(w, r)
	case "grok":
		h.currentGrok(w, r)
	case "kimi":
		h.currentKimi(w, r)
	case "mistral":
		h.currentMistral(w, r)
		return
	case "opencode":
		h.currentOpenCode(w, r)
	case "ollama":
		h.currentOllama(w, r)
	case "muse":
		h.currentMuse(w, r)
	case "commandcode":
		h.currentCommandCode(w, r)
	case "zenmux":
		respondJSON(w, http.StatusOK, h.buildZenmuxCurrent(r.Context()))
	case "alibaba":
		h.currentAlibaba(w, r)
	default:
		respondError(w, http.StatusBadRequest, fmt.Sprintf("unknown provider: %s", provider))
	}
}

func (h *Handler) currentCursor(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	response := h.buildCursorCurrent()
	json.NewEncoder(w).Encode(response)
}

// currentBoth returns combined quota status for all configured providers.
func (h *Handler) currentBoth(w http.ResponseWriter, r *http.Request) {
	response := map[string]interface{}{}
	visibility := h.providerVisibilitySettings()

	if h.config.HasProvider("synthetic") && providerTelemetryEnabled(visibility, "synthetic") {
		response["synthetic"] = h.buildSyntheticCurrent()
	}
	if h.config.HasProvider("zai") && providerTelemetryEnabled(visibility, "zai") {
		response["zai"] = h.buildZaiCurrent()
	}
	if h.config.HasProvider("anthropic") && providerTelemetryEnabled(visibility, "anthropic") {
		response["anthropic"] = h.buildAnthropicCurrent()
	}
	if h.config.HasProvider("copilot") && providerTelemetryEnabled(visibility, "copilot") {
		response["copilot"] = h.buildCopilotCurrent()
	}
	if h.config.HasProvider("codex") && providerTelemetryEnabled(visibility, "codex") {
		codexAccounts := h.codexUsageAccounts()
		originalAccountCount := len(codexAccounts)
		filteredAccounts := make([]map[string]interface{}, 0, len(codexAccounts))
		for _, acc := range codexAccounts {
			accountID := codexUsageAccountID(acc)
			if codexAccountTelemetryEnabled(visibility, accountID) {
				filteredAccounts = append(filteredAccounts, acc)
			}
		}
		codexAccounts = filteredAccounts
		if len(codexAccounts) > 1 {
			response["codexAccounts"] = codexAccounts
		} else if len(codexAccounts) == 1 {
			response["codex"] = codexAccounts[0]
		} else if originalAccountCount == 0 {
			response["codex"] = h.buildCodexCurrent(DefaultCodexAccountID)
		}
	}
	if h.config.HasProvider("antigravity") && providerTelemetryEnabled(visibility, "antigravity") {
		response["antigravity"] = h.buildAntigravityCurrent()
	}
	if h.config.HasProvider("minimax") && providerTelemetryEnabled(visibility, "minimax") {
		minimaxAccounts := h.minimaxUsageAccounts()
		originalCount := len(minimaxAccounts)
		filtered := make([]map[string]interface{}, 0, len(minimaxAccounts))
		for _, acc := range minimaxAccounts {
			accountID := minimaxUsageAccountID(acc)
			if minimaxAccountTelemetryEnabled(visibility, accountID) {
				filtered = append(filtered, acc)
			}
		}
		minimaxAccounts = filtered
		if len(minimaxAccounts) > 1 {
			response["minimaxAccounts"] = minimaxAccounts
		} else if len(minimaxAccounts) == 1 {
			response["minimax"] = minimaxAccounts[0]
		} else if originalCount == 0 {
			response["minimax"] = h.buildMiniMaxCurrent(h.defaultMiniMaxAccountID())
		}
	}
	if h.config.HasProvider("openrouter") && providerTelemetryEnabled(visibility, "openrouter") {
		response["openrouter"] = h.buildOpenRouterCurrent()
	}
	if h.config.HasProvider("moonshot") && providerTelemetryEnabled(visibility, "moonshot") {
		response["moonshot"] = h.buildMoonshotCurrent()
	}
	if h.config.HasProvider("deepseek") && providerTelemetryEnabled(visibility, "deepseek") {
		response["deepseek"] = h.buildDeepSeekCurrent()
	}
	if h.config.HasProvider("gemini") && providerTelemetryEnabled(visibility, "gemini") {
		response["gemini"] = h.buildGeminiCurrent()
	}
	if h.config.HasProvider("cursor") && providerTelemetryEnabled(visibility, "cursor") {
		response["cursor"] = h.buildCursorCurrent()
	}
	if h.config.HasProvider("grok") && providerTelemetryEnabled(visibility, "grok") {
		response["grok"] = h.buildGrokCurrent()
	}
	if h.config.HasProvider("kimi") && providerTelemetryEnabled(visibility, "kimi") {
		response["kimi"] = h.buildKimiCurrent()
	}
	if h.config.HasProvider("mistral") && providerTelemetryEnabled(visibility, "mistral") {
		response["mistral"] = h.buildMistralCurrent()
	}
	if h.config.HasProvider("opencode") && providerTelemetryEnabled(visibility, "opencode") {
		response["opencode"] = h.buildOpenCodeCurrent()
	}
	if h.config.HasProvider("ollama") && providerTelemetryEnabled(visibility, "ollama") {
		response["ollama"] = h.buildOllamaCurrent()
	}
	if h.config.HasProvider("muse") && providerTelemetryEnabled(visibility, "muse") {
		response["muse"] = h.buildMuseCurrent()
	}
	if h.config.HasProvider("commandcode") && providerTelemetryEnabled(visibility, "commandcode") {
		response["commandcode"] = h.buildCommandCodeCurrent()
	}
	if h.config.HasProvider("zenmux") && providerTelemetryEnabled(visibility, "zenmux") {
		response["zenmux"] = h.buildZenmuxCurrent(r.Context())
	}
	if h.config.HasProvider("alibaba") && providerTelemetryEnabled(visibility, "alibaba") {
		alibabaAccounts := h.alibabaUsageAccounts()
		originalCount := len(alibabaAccounts)
		filtered := make([]map[string]interface{}, 0, len(alibabaAccounts))
		for _, acc := range alibabaAccounts {
			if alibabaAccountTelemetryEnabled(visibility, alibabaUsageAccountID(acc)) {
				filtered = append(filtered, acc)
			}
		}
		alibabaAccounts = filtered
		if len(alibabaAccounts) > 1 {
			response["alibabaAccounts"] = alibabaAccounts
		} else if len(alibabaAccounts) == 1 {
			response["alibaba"] = alibabaAccounts[0]
		} else if originalCount == 0 {
			response["alibaba"] = h.buildAlibabaCurrent(h.defaultAlibabaAccountID())
		}
	}
	respondJSON(w, http.StatusOK, response)
}

// History returns usage history (API endpoint)
func (h *Handler) History(w http.ResponseWriter, r *http.Request) {
	provider, err := h.getProviderFromRequest(r)
	if err != nil {
		respondError(w, http.StatusBadRequest, err.Error())
		return
	}

	switch provider {
	case "both":
		h.historyBoth(w, r)
	case "zai":
		h.historyZai(w, r)
	case "synthetic":
		h.historySynthetic(w, r)
	case "anthropic":
		h.historyAnthropic(w, r)
	case "copilot":
		h.historyCopilot(w, r)
	case "codex":
		h.historyCodex(w, r)
	case "antigravity":
		h.historyAntigravity(w, r)
	case "minimax":
		h.historyMiniMax(w, r)
	case "openrouter":
		h.historyOpenRouter(w, r)
	case "moonshot":
		h.historyMoonshot(w, r)
	case "deepseek":
		h.historyDeepSeek(w, r)
	case "gemini":
		h.historyGemini(w, r)
	case "cursor":
		h.historyCursor(w, r)
	case "grok":
		h.historyGrok(w, r)
	case "kimi":
		h.historyKimi(w, r)
	case "mistral":
		h.historyMistral(w, r)
		return
	case "opencode":
		h.historyOpenCode(w, r)
	case "ollama":
		h.historyOllama(w, r)
	case "muse":
		h.historyMuse(w, r)
	case "commandcode":
		h.historyCommandCode(w, r)
	case "zenmux":
		h.historyZenmux(w, r)
	case "alibaba":
		h.historyAlibaba(w, r)
	default:
		respondError(w, http.StatusBadRequest, fmt.Sprintf("unknown provider: %s", provider))
	}
}

// Summary returns usage summary (API endpoint)
func (h *Handler) Summary(w http.ResponseWriter, r *http.Request) {
	provider, err := h.getProviderFromRequest(r)
	if err != nil {
		respondError(w, http.StatusBadRequest, err.Error())
		return
	}

	switch provider {
	case "both":
		h.summaryBoth(w, r)
	case "zai":
		h.summaryZai(w, r)
	case "synthetic":
		h.summarySynthetic(w, r)
	case "anthropic":
		h.summaryAnthropic(w, r)
	case "copilot":
		h.summaryCopilot(w, r)
	case "codex":
		h.summaryCodex(w, r)
	case "antigravity":
		h.summaryAntigravity(w, r)
	case "minimax":
		h.summaryMiniMax(w, r)
	case "openrouter":
		h.summaryOpenRouter(w, r)
	case "moonshot":
		h.summaryMoonshot(w, r)
	case "deepseek":
		h.summaryDeepSeek(w, r)
	case "gemini":
		h.summaryGemini(w, r)
	case "cursor":
		h.summaryCursor(w, r)
	case "grok":
		// Grok summary can be derived from the current or tracker; return minimal for now
		respondJSON(w, http.StatusOK, map[string]interface{}{"summaries": []interface{}{}})
	case "kimi":
		respondJSON(w, http.StatusOK, map[string]interface{}{"summaries": []interface{}{}})
	case "mistral":
		h.summaryMistral(w, r)
		return
	case "opencode":
		h.summaryOpenCode(w, r)
	case "ollama":
		h.summaryOllama(w, r)
	case "muse":
		h.summaryMuse(w, r)
	case "commandcode":
		h.summaryCommandCode(w, r)
	case "alibaba":
		h.summaryAlibaba(w, r)
	default:
		respondError(w, http.StatusBadRequest, fmt.Sprintf("unknown provider: %s", provider))
	}
}

// summaryBoth returns combined summaries from all configured providers.
func (h *Handler) summaryBoth(w http.ResponseWriter, r *http.Request) {
	response := map[string]interface{}{}
	if h.config.HasProvider("synthetic") {
		synResp := map[string]interface{}{
			"subscription": buildEmptySummaryResponse("subscription"),
			"search":       buildEmptySummaryResponse("search"),
			"toolCalls":    buildEmptySummaryResponse("toolcall"),
		}
		if h.store != nil && h.tracker != nil {
			for _, qt := range []string{"subscription", "search", "toolcall"} {
				if s, err := h.tracker.UsageSummary(qt); err == nil && s != nil {
					key := qt
					if qt == "toolcall" {
						key = "toolCalls"
					}
					synResp[key] = buildSummaryResponse(s)
				}
			}
		}
		response["synthetic"] = synResp
	}
	if h.config.HasProvider("zai") {
		response["zai"] = h.buildZaiSummaryMap()
	}
	if h.config.HasProvider("openrouter") {
		response["openrouter"] = h.buildOpenRouterSummaryMap()
	}
	if h.config.HasProvider("moonshot") {
		response["moonshot"] = h.buildMoonshotSummaryMap()
	}
	if h.config.HasProvider("deepseek") {
		response["deepseek"] = h.buildDeepSeekSummaryMap(h.deepseekCurrency(""))
	}
	if h.config.HasProvider("anthropic") {
		response["anthropic"] = h.buildAnthropicSummaryMap()
	}
	if h.config.HasProvider("copilot") {
		response["copilot"] = h.buildCopilotSummaryMap()
	}
	if h.config.HasProvider("codex") {
		response["codex"] = h.buildCodexSummaryMap(DefaultCodexAccountID)
	}
	if h.config.HasProvider("antigravity") {
		response["antigravity"] = h.buildAntigravitySummaryMap()
	}
	if h.config.HasProvider("minimax") {
		response["minimax"] = h.buildMiniMaxSummaryMap(h.defaultMiniMaxAccountID())
	}
	if h.config.HasProvider("gemini") && h.geminiTracker != nil {
		modelIDs, modelIDsErr := h.store.QueryAllGeminiModelIDs()
		if modelIDsErr != nil {
			h.logger.Warn("Failed to load quota names", "error", modelIDsErr)
		}
		var geminiSummaries []map[string]interface{}
		for _, modelID := range modelIDs {
			if summary, err := h.geminiTracker.UsageSummary(modelID); err == nil && summary != nil {
				s := map[string]interface{}{
					"modelId":           summary.ModelID,
					"remainingFraction": summary.RemainingFraction,
					"usagePercent":      summary.UsagePercent,
					"currentRate":       summary.CurrentRate,
				}
				if summary.ResetTime != nil {
					s["resetTime"] = summary.ResetTime.Format(time.RFC3339)
				}
				geminiSummaries = append(geminiSummaries, s)
			}
		}
		response["gemini"] = geminiSummaries
	}
	if h.config.HasProvider("cursor") && h.cursorTracker != nil {
		response["cursor"] = h.buildCursorSummaryMap()
	}
	if h.config.HasProvider("mistral") {
		response["mistral"] = h.buildMistralSummary(r.Context())
	}
	respondJSON(w, http.StatusOK, response)
}
