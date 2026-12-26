package web

import (
	"fmt"
	"net/http"
	"time"

	"github.com/onllm-dev/onwatch/v2/internal/api"
	"github.com/onllm-dev/onwatch/v2/internal/store"
)

// historyBoth returns both providers' history.
func (h *Handler) historyBoth(w http.ResponseWriter, r *http.Request) {
	response := map[string]interface{}{}
	historyErrors := map[string]string{}
	visibility := h.providerVisibilitySettings()

	rangeStr := r.URL.Query().Get("range")
	duration, err := parseTimeRange(rangeStr)
	if err != nil {
		respondError(w, http.StatusBadRequest, err.Error())
		return
	}

	now := time.Now().UTC()
	start := now.Add(-duration)

	if h.config.HasProvider("synthetic") && providerTelemetryEnabled(visibility, "synthetic") && h.store != nil {
		snapshots, err := h.store.QueryRangeSampled(start, now)
		if err != nil {
			historyErrors["synthetic"] = "history read failed"
		} else {
			step := downsampleStep(len(snapshots), maxChartPoints)
			last := len(snapshots) - 1
			synData := make([]map[string]interface{}, 0, min(len(snapshots), maxChartPoints))
			for i, s := range snapshots {
				if step > 1 && i != 0 && i != last && i%step != 0 {
					continue
				}
				subPct, searchPct, toolPct := 0.0, 0.0, 0.0
				if s.Sub.Limit > 0 {
					subPct = (s.Sub.Requests / s.Sub.Limit) * 100
				}
				if s.Search.Limit > 0 {
					searchPct = (s.Search.Requests / s.Search.Limit) * 100
				}
				if s.ToolCall.Limit > 0 {
					toolPct = (s.ToolCall.Requests / s.ToolCall.Limit) * 100
				}
				synData = append(synData, map[string]interface{}{
					"capturedAt":          s.CapturedAt.Format(time.RFC3339),
					"subscription":        s.Sub.Requests,
					"subscriptionLimit":   s.Sub.Limit,
					"subscriptionPercent": subPct,
					"search":              s.Search.Requests,
					"searchLimit":         s.Search.Limit,
					"searchPercent":       searchPct,
					"toolCalls":           s.ToolCall.Requests,
					"toolCallsLimit":      s.ToolCall.Limit,
					"toolCallsPercent":    toolPct,
				})
			}
			response["synthetic"] = synData
		}
	}

	if h.config.HasProvider("zai") && providerTelemetryEnabled(visibility, "zai") && h.store != nil {
		snapshots, err := h.store.QueryZaiRangeSampled(start, now)
		if err != nil {
			historyErrors["zai"] = "history read failed"
		} else {
			step := downsampleStep(len(snapshots), maxChartPoints)
			last := len(snapshots) - 1
			zaiData := make([]map[string]interface{}, 0, min(len(snapshots), maxChartPoints))
			for i, s := range snapshots {
				if step > 1 && i != 0 && i != last && i%step != 0 {
					continue
				}
				zaiData = append(zaiData, map[string]interface{}{
					"capturedAt":       s.CapturedAt.Format(time.RFC3339),
					"tokensLimit":      s.TokensUsage,
					"tokensUsage":      s.TokensCurrentValue,
					"tokensPercent":    float64(s.TokensPercentage),
					"timeLimit":        s.TimeUsage,
					"timeUsage":        s.TimeCurrentValue,
					"timePercent":      float64(s.TimePercentage),
					"toolCallsPercent": zaiToolCallsPercent(s),
				})
			}
			response["zai"] = zaiData
		}
	}

	if h.config.HasProvider("anthropic") && providerTelemetryEnabled(visibility, "anthropic") && h.store != nil {
		snapshots, err := h.store.QueryAnthropicRangeSampled(start, now)
		if err != nil {
			historyErrors["anthropic"] = "history read failed"
		} else {
			step := downsampleStep(len(snapshots), maxChartPoints)
			last := len(snapshots) - 1
			anthData := make([]map[string]interface{}, 0, min(len(snapshots), maxChartPoints))
			for i, snap := range snapshots {
				if step > 1 && i != 0 && i != last && i%step != 0 {
					continue
				}
				entry := map[string]interface{}{
					"capturedAt": snap.CapturedAt.Format(time.RFC3339),
				}
				for _, q := range snap.Quotas {
					entry[q.Name] = q.Utilization
				}
				anthData = append(anthData, entry)
			}
			response["anthropic"] = anthData
		}
	}

	if h.config.HasProvider("copilot") && providerTelemetryEnabled(visibility, "copilot") && h.store != nil {
		snapshots, err := h.store.QueryCopilotRangeSampled(start, now)
		if err != nil {
			historyErrors["copilot"] = "history read failed"
		} else {
			step := downsampleStep(len(snapshots), maxChartPoints)
			last := len(snapshots) - 1
			copData := make([]map[string]interface{}, 0, min(len(snapshots), maxChartPoints))
			for i, snap := range snapshots {
				if step > 1 && i != 0 && i != last && i%step != 0 {
					continue
				}
				entry := map[string]interface{}{
					"capturedAt": snap.CapturedAt.Format(time.RFC3339),
				}
				for _, q := range snap.Quotas {
					if q.Entitlement > 0 {
						entry[q.Name] = float64(q.Entitlement-q.Remaining) / float64(q.Entitlement) * 100
					}
				}
				copData = append(copData, entry)
			}
			response["copilot"] = copData
		}
	}

	if h.config.HasProvider("codex") && providerTelemetryEnabled(visibility, "codex") && h.store != nil {
		codexAccountUsages, enumerated := h.codexUsageAccountsOK()
		if !enumerated {
			historyErrors["codex"] = "failed to list accounts"
		}
		codexAccounts := make([]map[string]interface{}, 0, len(codexAccountUsages))
		for _, usage := range codexAccountUsages {
			codexAccounts = append(codexAccounts, usage.Usage)
		}
		codexHistories := make([]map[string]interface{}, 0, len(codexAccounts))
		for _, acc := range codexAccounts {
			accountID := codexUsageAccountID(acc)
			if !codexAccountTelemetryEnabled(visibility, accountID) {
				continue
			}
			snapshots, err := h.store.QueryCodexRangeSampled(accountID, start, now)
			if err != nil {
				historyErrors[fmt.Sprintf("codex:%d", accountID)] = "history read failed"
				continue
			}
			step := downsampleStep(len(snapshots), maxChartPoints)
			last := len(snapshots) - 1
			codexData := make([]map[string]interface{}, 0, min(len(snapshots), maxChartPoints))
			for i, snap := range snapshots {
				if step > 1 && i != 0 && i != last && i%step != 0 {
					continue
				}
				entry := map[string]interface{}{
					"capturedAt": snap.CapturedAt.Format(time.RFC3339),
				}
				for _, q := range snap.Quotas {
					name := codexNormalizedQuotaName(snap.PlanType, q.Name)
					entry[name] = q.Utilization
				}
				codexData = append(codexData, entry)
			}
			codexHistories = append(codexHistories, map[string]interface{}{
				"accountId":   accountID,
				"accountName": codexUsageAccountName(acc),
				"history":     codexData,
			})
		}

		if len(codexHistories) == 1 {
			if single, ok := codexHistories[0]["history"]; ok {
				response["codex"] = single
			}
		}
		if len(codexHistories) > 0 {
			response["codexAccounts"] = codexHistories
		}
	}

	if h.config.HasProvider("antigravity") && providerTelemetryEnabled(visibility, "antigravity") && h.store != nil {
		snapshots, err := h.store.QueryAntigravityRangeSampled(start, now)
		if err != nil {
			historyErrors["antigravity"] = "history read failed"
		} else {
			step := downsampleStep(len(snapshots), maxChartPoints)
			last := len(snapshots) - 1
			antData := make([]map[string]interface{}, 0, min(len(snapshots), maxChartPoints))
			for i, snap := range snapshots {
				if step > 1 && i != 0 && i != last && i%step != 0 {
					continue
				}
				entry := map[string]interface{}{
					"capturedAt": snap.CapturedAt.Format(time.RFC3339),
				}
				for _, model := range snap.Models {
					entry[model.ModelID] = 100 - model.RemainingPercent
				}
				antData = append(antData, entry)
			}
			response["antigravity"] = antData
		}
	}

	if h.config.HasProvider("minimax") && providerTelemetryEnabled(visibility, "minimax") && h.store != nil {
		minimaxAccountUsages, enumerated := h.minimaxUsageAccountsOK()
		if !enumerated {
			historyErrors["minimax"] = "failed to list accounts"
		}
		minimaxAccounts := make([]map[string]interface{}, 0, len(minimaxAccountUsages))
		for _, usage := range minimaxAccountUsages {
			minimaxAccounts = append(minimaxAccounts, usage.Usage)
		}
		minimaxHistories := make([]map[string]interface{}, 0, len(minimaxAccounts))
		for _, acc := range minimaxAccounts {
			accountID := minimaxUsageAccountID(acc)
			if !minimaxAccountTelemetryEnabled(visibility, accountID) {
				continue
			}
			snapshots, err := h.store.QueryMiniMaxRangeSampled(start, now, accountID)
			if err != nil {
				historyErrors[fmt.Sprintf("minimax:%d", accountID)] = "history read failed"
				continue
			}
			step := downsampleStep(len(snapshots), maxChartPoints)
			last := len(snapshots) - 1
			mmData := make([]map[string]interface{}, 0, min(len(snapshots), maxChartPoints))
			for i, snap := range snapshots {
				if step > 1 && i != 0 && i != last && i%step != 0 {
					continue
				}
				entry := map[string]interface{}{
					"capturedAt": snap.CapturedAt.Format(time.RFC3339),
				}
				for _, g := range snap.GroupByPool() {
					entry[api.MiniMaxGroupDisplayName(g.ModelNames)] = g.Quota.UsedPercent
				}
				mmData = append(mmData, entry)
			}
			minimaxHistories = append(minimaxHistories, map[string]interface{}{
				"accountId":   accountID,
				"accountName": minimaxUsageAccountName(acc),
				"history":     mmData,
			})
		}

		if len(minimaxHistories) == 1 {
			if single, ok := minimaxHistories[0]["history"]; ok {
				response["minimax"] = single
			}
		}
		if len(minimaxHistories) > 0 {
			response["minimaxAccounts"] = minimaxHistories
		}
	}

	if h.config.HasProvider("openrouter") && providerTelemetryEnabled(visibility, "openrouter") && h.store != nil {
		snapshots, err := h.store.QueryOpenRouterRangeSampled(start, now)
		if err != nil {
			historyErrors["openrouter"] = "history read failed"
		} else {
			step := downsampleStep(len(snapshots), maxChartPoints)
			last := len(snapshots) - 1
			orData := make([]map[string]interface{}, 0, min(len(snapshots), maxChartPoints))
			for i, s := range snapshots {
				if step > 1 && i != 0 && i != last && i%step != 0 {
					continue
				}
				entry := map[string]interface{}{
					"capturedAt": s.CapturedAt.Format(time.RFC3339),
					"usage":      s.Usage,
					"usageDaily": s.UsageDaily,
					"isFreeTier": s.IsFreeTier,
				}
				if s.Limit != nil {
					entry["limit"] = *s.Limit
					if *s.Limit > 0 {
						entry["percent"] = (s.Usage / *s.Limit) * 100
					}
				}
				orData = append(orData, entry)
			}
			response["openrouter"] = orData
		}
	}

	if h.config.HasProvider("moonshot") && providerTelemetryEnabled(visibility, "moonshot") && h.store != nil {
		snapshots, err := h.store.QueryMoonshotRangeSampled(start, now)
		if err != nil {
			historyErrors["moonshot"] = "history read failed"
		} else {
			step := downsampleStep(len(snapshots), maxChartPoints)
			last := len(snapshots) - 1
			msData := make([]map[string]interface{}, 0, min(len(snapshots), maxChartPoints))
			for i, s := range snapshots {
				if step > 1 && i != 0 && i != last && i%step != 0 {
					continue
				}
				entry := map[string]interface{}{
					"capturedAt":        s.CapturedAt.Format(time.RFC3339),
					"available_balance": s.AvailableBalance,
					"voucher_balance":   s.VoucherBalance,
					"cash_balance":      s.CashBalance,
				}
				msData = append(msData, entry)
			}
			response["moonshot"] = msData
		}
	}

	if h.config.HasProvider("deepseek") && providerTelemetryEnabled(visibility, "deepseek") && h.store != nil {
		snapshots, err := h.store.QueryDeepSeekRangeSampled(start, now)
		if err != nil {
			historyErrors["deepseek"] = "history read failed"
		} else {
			step := downsampleStep(len(snapshots), maxChartPoints)
			last := len(snapshots) - 1
			dsData := make([]map[string]interface{}, 0, min(len(snapshots), maxChartPoints))
			for i, s := range snapshots {
				if step > 1 && i != 0 && i != last && i%step != 0 {
					continue
				}
				entry := map[string]interface{}{
					"capturedAt":        s.CapturedAt.Format(time.RFC3339),
					"available":         s.IsAvailable,
					"currency":          s.Currency,
					"total_balance":     s.TotalBalance,
					"granted_balance":   s.GrantedBalance,
					"topped_up_balance": s.ToppedUpBalance,
				}
				dsData = append(dsData, entry)
			}
			response["deepseek"] = dsData
		}
	}

	if h.config.HasProvider("gemini") && providerTelemetryEnabled(visibility, "gemini") && h.store != nil {
		snapshots, err := h.store.QueryGeminiRangeSampled(start, now)
		if err != nil {
			historyErrors["gemini"] = "history read failed"
		} else {
			// Filter empty snapshots and aggregate by family
			var valid []*api.GeminiSnapshot
			for _, s := range snapshots {
				if len(s.Quotas) > 0 {
					valid = append(valid, s)
				}
			}
			step := downsampleStep(len(valid), maxChartPoints)
			last := len(valid) - 1
			gemData := make([]map[string]interface{}, 0, min(len(valid), maxChartPoints))
			for i, snap := range valid {
				if step > 1 && i != 0 && i != last && i%step != 0 {
					continue
				}
				entry := map[string]interface{}{"capturedAt": snap.CapturedAt.Format(time.RFC3339)}
				families := api.AggregateGeminiByFamily(snap.Quotas)
				for _, fq := range families {
					entry[fq.FamilyID] = fq.UsagePercent
				}
				gemData = append(gemData, entry)
			}
			response["gemini"] = gemData
		}
	}

	if h.config.HasProvider("cursor") && providerTelemetryEnabled(visibility, "cursor") && h.store != nil {
		snapshots, err := h.store.QueryCursorRange(start, now, 200)
		if err != nil {
			historyErrors["cursor"] = "history read failed"
		} else {
			step := downsampleStep(len(snapshots), maxChartPoints)
			last := len(snapshots) - 1
			cursorData := make([]map[string]interface{}, 0, min(len(snapshots), maxChartPoints))
			for i, snap := range snapshots {
				if step > 1 && i != 0 && i != last && i%step != 0 {
					continue
				}
				entry := map[string]interface{}{
					"capturedAt": snap.CapturedAt.Format(time.RFC3339),
				}
				for _, q := range snap.Quotas {
					entry[q.Name] = q.Utilization
				}
				cursorData = append(cursorData, entry)
			}
			response["cursor"] = cursorData
		}
	}

	if h.config.HasProvider("grok") && providerTelemetryEnabled(visibility, "grok") && h.store != nil {
		snaps, err := h.store.QueryGrokRangeSampled(store.DefaultGrokAccountID, start, now)
		if err != nil {
			historyErrors["grok"] = "history read failed"
		} else {
			withQuotas := make([]*api.GrokSnapshot, 0, len(snaps))
			for _, s := range snaps {
				if len(s.Quotas) > 0 {
					withQuotas = append(withQuotas, s)
				}
			}
			step := downsampleStep(len(withQuotas), maxChartPoints)
			last := len(withQuotas) - 1
			grokData := make([]map[string]interface{}, 0, min(len(withQuotas), maxChartPoints))
			for i, s := range withQuotas {
				if step > 1 && i != 0 && i != last && i%step != 0 {
					continue
				}
				entry := map[string]interface{}{"capturedAt": s.CapturedAt.Format(time.RFC3339)}
				for _, q := range s.Quotas {
					entry[q.Name] = q.Utilization
				}
				grokData = append(grokData, entry)
			}
			response["grok"] = grokData
		}
	}

	if h.config.HasProvider("kimi") && providerTelemetryEnabled(visibility, "kimi") && h.store != nil {
		snaps, err := h.store.QueryKimiRangeSampled(store.DefaultKimiAccountID, start, now)
		if err != nil {
			historyErrors["kimi"] = "history read failed"
		} else {
			withQuotas := make([]*api.KimiSnapshot, 0, len(snaps))
			for _, s := range snaps {
				if len(s.Quotas) > 0 {
					withQuotas = append(withQuotas, s)
				}
			}
			step := downsampleStep(len(withQuotas), maxChartPoints)
			last := len(withQuotas) - 1
			kimiData := make([]map[string]interface{}, 0, min(len(withQuotas), maxChartPoints))
			for i, s := range withQuotas {
				if step > 1 && i != 0 && i != last && i%step != 0 {
					continue
				}
				entry := map[string]interface{}{"capturedAt": s.CapturedAt.Format(time.RFC3339)}
				for _, q := range s.Quotas {
					entry[q.Name] = q.Utilization
				}
				kimiData = append(kimiData, entry)
			}
			response["kimi"] = kimiData
		}
	}

	if h.config.HasProvider("mistral") && providerTelemetryEnabled(visibility, "mistral") && h.store != nil {
		rows, err := h.store.MistralHistory(r.Context(), start, now, 200)
		if err != nil {
			historyErrors["mistral"] = "history read failed"
		} else {
			response["mistral"] = rows
		}
	}
	if h.config.HasProvider("opencode") && providerTelemetryEnabled(visibility, "opencode") && h.store != nil {
		snapshots, err := h.store.QueryOpenCodeChartRange(start, now)
		if err != nil {
			historyErrors["opencode"] = "history read failed"
		} else {
			step := downsampleStep(len(snapshots), maxChartPoints)
			last := len(snapshots) - 1
			opencodeData := make([]map[string]interface{}, 0, min(len(snapshots), maxChartPoints))
			for i, snap := range snapshots {
				if step > 1 && i != 0 && i != last && i%step != 0 {
					continue
				}
				entry := map[string]interface{}{
					"capturedAt": snap.CapturedAt.Format(time.RFC3339),
				}
				for _, q := range snap.Quotas {
					entry[q.Name] = q.Utilization
				}
				opencodeData = append(opencodeData, entry)
			}
			response["opencode"] = opencodeData
		}
	}

	if h.config.HasProvider("ollama") && providerTelemetryEnabled(visibility, "ollama") && h.store != nil {
		snapshots, err := h.store.QueryOllamaRangeSampled(start, now)
		if err != nil {
			historyErrors["ollama"] = "history read failed"
		} else {
			step := downsampleStep(len(snapshots), maxChartPoints)
			last := len(snapshots) - 1
			ollamaData := make([]map[string]interface{}, 0, min(len(snapshots), maxChartPoints))
			for i, snap := range snapshots {
				if step > 1 && i != 0 && i != last && i%step != 0 {
					continue
				}
				entry := map[string]interface{}{
					"capturedAt": snap.CapturedAt.Format(time.RFC3339),
				}
				for _, q := range snap.Quotas {
					entry[q.Name] = q.Utilization
				}
				ollamaData = append(ollamaData, entry)
			}
			response["ollama"] = ollamaData
		}
	}

	if h.config.HasProvider("muse") && providerTelemetryEnabled(visibility, "muse") && h.store != nil {
		snapshots, err := h.store.QueryMuseRange(start, now, 200)
		if err != nil {
			historyErrors["muse"] = "history read failed"
		} else {
			step := downsampleStep(len(snapshots), maxChartPoints)
			last := len(snapshots) - 1
			museData := make([]map[string]interface{}, 0, min(len(snapshots), maxChartPoints))
			for i, snap := range snapshots {
				if step > 1 && i != 0 && i != last && i%step != 0 {
					continue
				}
				entry := map[string]interface{}{
					"capturedAt": snap.CapturedAt.Format(time.RFC3339),
				}
				for _, q := range snap.Quotas {
					entry[q.Name] = q.Utilization
				}
				museData = append(museData, entry)
			}
			response["muse"] = museData
		}
	}

	if h.config.HasProvider("commandcode") && providerTelemetryEnabled(visibility, "commandcode") && h.store != nil {
		snapshots, err := h.store.QueryCommandCodeChartRange(start, now)
		if err != nil {
			historyErrors["commandcode"] = "history read failed"
		} else {
			step := downsampleStep(len(snapshots), maxChartPoints)
			last := len(snapshots) - 1
			ccData := make([]map[string]interface{}, 0, min(len(snapshots), maxChartPoints))
			for i, snap := range snapshots {
				if step > 1 && i != 0 && i != last && i%step != 0 {
					continue
				}
				entry := map[string]interface{}{
					"capturedAt": snap.CapturedAt.Format(time.RFC3339),
				}
				for _, q := range snap.Quotas {
					entry[q.Name] = q.Utilization
				}
				ccData = append(ccData, entry)
			}
			response["commandcode"] = ccData
		}
	}

	if h.config.HasProvider("zenmux") && providerTelemetryEnabled(visibility, "zenmux") && h.store != nil {
		rows, err := h.zenmuxHistoryRange(start, now)
		if err != nil {
			historyErrors["zenmux"] = "history read failed"
		} else {
			response["zenmux"] = rows
		}
	}

	if h.config.HasProvider("alibaba") && providerTelemetryEnabled(visibility, "alibaba") && h.store != nil {
		alibabaAccountUsages, enumerated := h.alibabaUsageAccountsOK()
		if !enumerated {
			historyErrors["alibaba"] = "failed to list accounts"
		}
		alibabaHistories := make([]map[string]interface{}, 0, len(alibabaAccountUsages))
		for _, usage := range alibabaAccountUsages {
			accountID := alibabaUsageAccountID(usage.Usage)
			if !alibabaAccountTelemetryEnabled(visibility, accountID) {
				continue
			}
			snapshots, err := h.store.QueryAlibabaChartRange(start, now, accountID)
			if err != nil {
				historyErrors[fmt.Sprintf("alibaba:%d", accountID)] = "history read failed"
				continue
			}
			alibabaHistories = append(alibabaHistories, map[string]interface{}{
				"accountId":   accountID,
				"accountName": alibabaUsageAccountName(usage.Usage),
				"history":     alibabaFlatHistory(snapshots),
			})
		}
		if len(alibabaHistories) == 1 {
			response["alibaba"] = alibabaHistories[0]["history"]
		}
		if len(alibabaHistories) > 0 {
			response["alibabaAccounts"] = alibabaHistories
		}
	}

	if len(historyErrors) > 0 {
		response["errors"] = historyErrors
		w.Header().Set(partialResponseHeader, "1")
	}

	respondJSON(w, http.StatusOK, response)
}
