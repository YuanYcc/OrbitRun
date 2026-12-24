package web

import (
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

// ── Deep Insights ──

// Localizable display metadata alongside stable English API fields. The action/plan
// names and measured values are never passed through a text-replacement table.
type insightCopy struct {
	Fields       map[string]string `json:"fields"`
	Args         map[string]string `json:"args,omitempty"`
	Window       string            `json:"window,omitempty"`
	ResetSeconds int64             `json:"reset_seconds,omitempty"`
}

func cxcopy(fields map[string]string) *insightCopy { return &insightCopy{Fields: fields} }

type insightStat struct {
	Copy     *insightCopy `json:"copy,omitempty"`
	Value    string       `json:"value"`
	Label    string       `json:"label"`
	Sublabel string       `json:"sublabel,omitempty"`
}

type insightItem struct {
	Copy     *insightCopy `json:"copy,omitempty"`
	Key      string       `json:"key"`
	Type     string       `json:"type"`
	Severity string       `json:"severity"`
	Title    string       `json:"title"`
	Metric   string       `json:"metric,omitempty"`
	Sublabel string       `json:"sublabel,omitempty"`
	Desc     string       `json:"description"`
}

// insightCorrelations maps analogous insight keys across providers.
// Hiding one key in a group hides all keys in that group.
var insightCorrelations = [][]string{
	{"cycle_utilization", "token_budget"},
	{"tool_share", "tool_breakdown"},
	{"trend", "trend_24h"},
	{"weekly_pace", "usage_7d"},
	// "coverage" uses the same key for both providers - auto-correlated
}

// getHiddenInsightKeys loads hidden insight keys from DB and expands correlations.
func (h *Handler) getHiddenInsightKeys() map[string]bool {
	hidden := map[string]bool{}
	if h.store == nil {
		return hidden
	}
	val, err := h.store.GetSetting("hidden_insights")
	if err != nil || val == "" {
		return hidden
	}
	var keys []string
	if err := json.Unmarshal([]byte(val), &keys); err != nil {
		return hidden
	}
	for _, k := range keys {
		hidden[k] = true
	}
	// Expand correlated keys
	for _, group := range insightCorrelations {
		groupHidden := false
		for _, k := range group {
			if hidden[k] {
				groupHidden = true
				break
			}
		}
		if groupHidden {
			for _, k := range group {
				hidden[k] = true
			}
		}
	}
	return hidden
}

type insightsResponse struct {
	Stats    []insightStat `json:"stats"`
	Insights []insightItem `json:"insights"`
	// partial marks an answer built after a swallowed read error; it is
	// served but never cached.
	partial bool
}

func (r insightsResponse) isPartial() bool { return r.partial }

// Insights returns computed deep analytics (API endpoint)
func (h *Handler) Insights(w http.ResponseWriter, r *http.Request) {
	provider, err := h.getProviderFromRequest(r)
	if err != nil {
		respondError(w, http.StatusBadRequest, err.Error())
		return
	}

	rangeDur := parseInsightsRange(r.URL.Query().Get("range"))

	switch provider {
	case "both":
		h.insightsBoth(w, r, rangeDur)
	case "zai":
		h.insightsZai(w, r, rangeDur)
	case "synthetic":
		h.insightsSynthetic(w, r, rangeDur)
	case "anthropic":
		h.insightsAnthropic(w, r, rangeDur)
	case "copilot":
		h.insightsCopilot(w, r, rangeDur)
	case "codex":
		h.insightsCodex(w, r, rangeDur)
	case "antigravity":
		h.insightsAntigravity(w, r, rangeDur)
	case "minimax":
		h.insightsMiniMax(w, r, rangeDur)
	case "openrouter":
		h.insightsOpenRouter(w, r, rangeDur)
	case "moonshot":
		h.insightsMoonshot(w, r, rangeDur)
	case "deepseek":
		h.insightsDeepSeek(w, r, rangeDur)
	case "gemini":
		h.insightsGemini(w, r, rangeDur)
	case "cursor":
		h.insightsCursor(w, r, rangeDur)
	case "grok":
		h.insightsGrok(w, r, rangeDur)
	case "kimi":
		h.insightsKimi(w, r, rangeDur)
	case "mistral":
		h.insightsMistral(w, r)
		return
	case "opencode":
		h.insightsOpenCode(w, r, rangeDur)
	case "ollama":
		h.insightsOllama(w, r, rangeDur)
	case "muse":
		h.insightsMuse(w, r, rangeDur)
	case "commandcode":
		h.insightsCommandCode(w, r, rangeDur)
	case "alibaba":
		h.insightsAlibaba(w, r, rangeDur)
	default:
		respondError(w, http.StatusBadRequest, fmt.Sprintf("unknown provider: %s", provider))
	}
}

// insightsBoth returns combined insights from all configured providers.
func (h *Handler) insightsBoth(w http.ResponseWriter, r *http.Request, rangeDur time.Duration) {
	hidden := h.getHiddenInsightKeys()
	response := map[string]interface{}{}
	partial := false
	visibility := h.providerVisibilitySettings()

	if h.config.HasProvider("synthetic") && providerTelemetryEnabled(visibility, "synthetic") {
		response["synthetic"] = h.buildSyntheticInsights(hidden, rangeDur)
	}
	if h.config.HasProvider("zai") && providerTelemetryEnabled(visibility, "zai") {
		response["zai"] = h.buildZaiInsights(hidden)
	}
	if h.config.HasProvider("anthropic") && providerTelemetryEnabled(visibility, "anthropic") {
		response["anthropic"] = h.buildAnthropicInsights(hidden, rangeDur)
	}
	if h.config.HasProvider("copilot") && providerTelemetryEnabled(visibility, "copilot") {
		response["copilot"] = h.buildCopilotInsights(hidden, rangeDur)
	}
	if h.config.HasProvider("codex") && providerTelemetryEnabled(visibility, "codex") {
		codexAccounts := h.codexUsageAccounts()
		codexInsights := make([]map[string]interface{}, 0, len(codexAccounts))
		for _, acc := range codexAccounts {
			accountID := codexUsageAccountID(acc)
			if !codexAccountTelemetryEnabled(visibility, accountID) {
				continue
			}
			ins := h.buildCodexInsights(accountID, hidden, rangeDur)
			partial = partial || ins.partial
			codexInsights = append(codexInsights, map[string]interface{}{
				"accountId":   accountID,
				"accountName": codexUsageAccountName(acc),
				"stats":       ins.Stats,
				"insights":    ins.Insights,
			})
		}
		if len(codexInsights) == 1 {
			response["codex"] = codexInsights[0]
		}
		if len(codexInsights) > 0 {
			response["codexAccounts"] = codexInsights
		}
	}
	if h.config.HasProvider("antigravity") && providerTelemetryEnabled(visibility, "antigravity") {
		response["antigravity"] = h.buildAntigravityInsights(hidden, rangeDur)
	}
	if h.config.HasProvider("minimax") && providerTelemetryEnabled(visibility, "minimax") {
		minimaxAccounts := h.minimaxUsageAccounts()
		minimaxInsights := make([]map[string]interface{}, 0, len(minimaxAccounts))
		for _, acc := range minimaxAccounts {
			accountID := minimaxUsageAccountID(acc)
			if !minimaxAccountTelemetryEnabled(visibility, accountID) {
				continue
			}
			ins := h.buildMiniMaxInsights(accountID, hidden, rangeDur)
			partial = partial || ins.partial
			minimaxInsights = append(minimaxInsights, map[string]interface{}{
				"accountId":   accountID,
				"accountName": minimaxUsageAccountName(acc),
				"stats":       ins.Stats,
				"insights":    ins.Insights,
			})
		}
		if len(minimaxInsights) == 1 {
			response["minimax"] = minimaxInsights[0]
		}
		if len(minimaxInsights) > 0 {
			response["minimaxAccounts"] = minimaxInsights
		}
	}
	if h.config.HasProvider("openrouter") && providerTelemetryEnabled(visibility, "openrouter") {
		response["openrouter"] = h.buildOpenRouterInsights(hidden)
	}
	if h.config.HasProvider("moonshot") && providerTelemetryEnabled(visibility, "moonshot") {
		response["moonshot"] = h.buildMoonshotInsights(hidden)
	}
	if h.config.HasProvider("deepseek") && providerTelemetryEnabled(visibility, "deepseek") {
		response["deepseek"] = h.buildDeepSeekInsights(h.deepseekCurrency(""), hidden)
	}
	if h.config.HasProvider("gemini") && providerTelemetryEnabled(visibility, "gemini") {
		response["gemini"] = insightsResponse{Stats: []insightStat{}, Insights: []insightItem{}}
	}
	if h.config.HasProvider("cursor") && providerTelemetryEnabled(visibility, "cursor") {
		response["cursor"] = h.buildCursorInsights(hidden, rangeDur)
	}
	if h.config.HasProvider("grok") && providerTelemetryEnabled(visibility, "grok") {
		response["grok"] = h.buildGrokInsights(hidden)
	}
	if h.config.HasProvider("kimi") && providerTelemetryEnabled(visibility, "kimi") {
		response["kimi"] = h.buildKimiInsights(hidden)
	}
	if h.config.HasProvider("mistral") && providerTelemetryEnabled(visibility, "mistral") {
		response["mistral"] = h.buildMistralInsights()
	}
	if h.config.HasProvider("opencode") && providerTelemetryEnabled(visibility, "opencode") {
		response["opencode"] = h.buildOpenCodeInsights(hidden, rangeDur)
	}
	if h.config.HasProvider("ollama") && providerTelemetryEnabled(visibility, "ollama") {
		response["ollama"] = h.buildOllamaInsights(hidden, rangeDur)
	}
	if h.config.HasProvider("muse") && providerTelemetryEnabled(visibility, "muse") {
		response["muse"] = h.buildMuseInsights(hidden, rangeDur)
	}
	if h.config.HasProvider("commandcode") && providerTelemetryEnabled(visibility, "commandcode") {
		response["commandcode"] = h.buildCommandCodeInsights(hidden, rangeDur)
	}
	if h.config.HasProvider("alibaba") && providerTelemetryEnabled(visibility, "alibaba") {
		alibabaAccounts := h.alibabaUsageAccounts()
		alibabaInsights := make([]map[string]interface{}, 0, len(alibabaAccounts))
		for _, acc := range alibabaAccounts {
			accountID := alibabaUsageAccountID(acc)
			if !alibabaAccountTelemetryEnabled(visibility, accountID) {
				continue
			}
			ins := h.buildAlibabaInsights(accountID, hidden, rangeDur)
			partial = partial || ins.partial
			alibabaInsights = append(alibabaInsights, map[string]interface{}{
				"accountId":   accountID,
				"accountName": alibabaUsageAccountName(acc),
				"stats":       ins.Stats,
				"insights":    ins.Insights,
			})
		}
		if len(alibabaInsights) == 1 {
			response["alibaba"] = alibabaInsights[0]
		}
		if len(alibabaInsights) > 0 {
			response["alibabaAccounts"] = alibabaInsights
		}
	}

	for _, v := range response {
		if pm, ok := v.(partialMarker); ok && pm.isPartial() {
			partial = true
		}
	}
	if partial {
		w.Header().Set(partialResponseHeader, "1")
	}
	respondJSON(w, http.StatusOK, response)
}
