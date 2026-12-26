package web

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"time"

	"github.com/onllm-dev/onwatch/v2/internal/api"
	"github.com/onllm-dev/onwatch/v2/internal/store"
)

// ── Codex Handlers ──

func (h *Handler) currentCodex(w http.ResponseWriter, r *http.Request) {
	accountID := parseCodexAccountID(r)
	respondJSON(w, http.StatusOK, h.buildCodexCurrent(accountID))
}

// getCodexPaceMode returns the Codex pace mode from provider_settings.
// Returns "calendar", "5-day", or "6-day". Defaults to "calendar".
func (h *Handler) getCodexPaceMode() string {
	if h.store != nil {
		provJSON, err := h.store.GetSetting("provider_settings")
		if err == nil && provJSON != "" {
			var provSettings map[string]map[string]interface{}
			if json.Unmarshal([]byte(provJSON), &provSettings) == nil {
				if codexSettings, ok := provSettings["codex"]; ok {
					if pm, ok := codexSettings["pace_mode"].(string); ok && pm != "" {
						return pm
					}
				}
			}
		}
	}
	return "calendar"
}

func (h *Handler) buildCodexCurrent(accountID int64) map[string]interface{} {
	response, _, _ := h.buildCodexCurrentOK(accountID)
	return response
}

// buildCodexCurrentOK is buildCodexCurrent with an explicit storage outcome.
// readOK is false only when the store read itself failed; the menubar then
// serves the last good card instead of the fallback payload stamped now.
// hasData reports whether a stored snapshot backed the payload.
func (h *Handler) buildCodexCurrentOK(accountID int64) (response map[string]interface{}, readOK bool, hasData bool) {
	now := time.Now().UTC()
	response = map[string]interface{}{
		"capturedAt": now.Format(time.RFC3339),
		"quotas":     []interface{}{},
	}

	// A paused account needs re-authentication: surface it explicitly so the UI
	// can flag it instead of rendering the last snapshot as live data (#147).
	pauseState, paused := h.codexPauseState(accountID)
	if paused {
		response["paused"] = true
		response["authRequired"] = true
		response["status"] = "paused"
		if pauseState.Reason != "" {
			response["pausedReason"] = pauseState.Reason
		}
		if !pauseState.Since.IsZero() {
			response["pausedSince"] = pauseState.Since.UTC().Format(time.RFC3339)
		}
	}

	if h.store == nil {
		return response, true, false
	}

	latest, err := h.store.QueryLatestCodex(accountID)
	if err != nil {
		h.logger.Error("failed to query latest Codex snapshot", "error", err)
		return response, false, false
	}
	if latest == nil {
		return response, true, false
	}
	hasData = true

	response["capturedAt"] = latest.CapturedAt.Format(time.RFC3339)
	// Snapshot age drives the dashboard's stale-card treatment: a polling-disabled
	// or long-paused account keeps serving its last snapshot, which must not look
	// live. ageSeconds lets the card show "Last updated <age> ago".
	age := now.Sub(latest.CapturedAt)
	if age < 0 {
		age = 0
	}
	response["ageSeconds"] = int64(age.Seconds())
	response["lastUpdatedAt"] = latest.CapturedAt.Format(time.RFC3339)
	// A snapshot old enough that it cannot be live is stale, not resetting: mark
	// it so the countdown does not read as a negative "Resetting..." forever.
	stale := snapshotStale(now, latest.CapturedAt)
	if stale {
		response["isStale"] = true
	}
	if latest.PlanType != "" {
		response["planType"] = latest.PlanType
		response["planLabel"] = codexPlanLabel(latest.PlanType)
	}
	if note := codexUsageSourceNote(latest.PlanType); note != "" {
		response["usageSourceNote"] = note
	}
	if latest.CreditsBalance != nil {
		response["creditsBalance"] = *latest.CreditsBalance
	}

	orderedQuotas := make([]api.CodexQuota, len(latest.Quotas))
	copy(orderedQuotas, latest.Quotas)
	sort.SliceStable(orderedQuotas, func(i, j int) bool {
		left := codexQuotaDisplayOrder(orderedQuotas[i].Name)
		right := codexQuotaDisplayOrder(orderedQuotas[j].Name)
		if left != right {
			return left < right
		}
		return orderedQuotas[i].Name < orderedQuotas[j].Name
	})

	quotas := make([]map[string]interface{}, 0, len(orderedQuotas))
	quotaIndexByName := make(map[string]int, len(orderedQuotas))
	displayMode := h.getCodexDisplayMode()
	showAvailable := displayMode == "available"
	for _, q := range orderedQuotas {
		normalizedName := codexNormalizedQuotaName(latest.PlanType, q.Name)
		headroom := 100 - q.Utilization
		if headroom < 0 {
			headroom = 0
		}
		status := codexUtilStatus(q.Utilization)
		qMap := map[string]interface{}{
			"name":        normalizedName,
			"displayName": api.CodexDisplayName(normalizedName),
			"utilization": q.Utilization,
			"headroom":    headroom,
			"status":      status,
			// Per-quota freshness so the card's stale treatment applies to a
			// polling-disabled or long-paused account (issue #147 review).
			"ageSeconds":    int64(age.Seconds()),
			"lastUpdatedAt": latest.CapturedAt.Format(time.RFC3339),
			"isStale":       stale,
		}
		// code_review always shows remaining; five_hour/seven_day show remaining when display_mode="available"
		if normalizedName == "code_review" || (showAvailable && (normalizedName == "five_hour" || normalizedName == "seven_day")) {
			remaining := 100 - q.Utilization
			if remaining < 0 {
				remaining = 0
			}
			qMap["cardPercent"] = remaining
			qMap["cardLabel"] = "Remaining"
			qMap["remainingPercent"] = remaining
			qMap["status"] = codexRemainingStatus(remaining)
		}
		if q.ResetsAt != nil {
			timeUntilReset := time.Until(*q.ResetsAt)
			qMap["resetsAt"] = q.ResetsAt.Format(time.RFC3339)
			// Clamp a reset already in the past to 0 so the UI shows an expired
			// window instead of a negative "Resetting..." countdown (#147).
			if timeUntilReset < 0 {
				qMap["timeUntilReset"] = "0m"
				qMap["timeUntilResetSeconds"] = int64(0)
				qMap["resetElapsed"] = true
			} else {
				qMap["timeUntilReset"] = formatDuration(timeUntilReset)
				qMap["timeUntilResetSeconds"] = int64(timeUntilReset.Seconds())
			}
		}
		if h.codexTracker != nil {
			if summary, err := h.codexTracker.UsageSummary(accountID, q.Name); err == nil && summary != nil {
				qMap["currentRate"] = summary.CurrentRate
				qMap["projectedUtil"] = summary.ProjectedUtil
			}
		}
		if idx, exists := quotaIndexByName[normalizedName]; exists {
			quotas[idx] = qMap
		} else {
			quotaIndexByName[normalizedName] = len(quotas)
			quotas = append(quotas, qMap)
		}
	}
	response["quotas"] = quotas
	response["resetCredits"] = h.buildCodexResetCredits(accountID, latest)
	applyDisplayModeToResponse(response, displayMode)
	return response, true, hasData
}

// buildCodexResetCredits shapes the read-only banked reset-credit view for one
// account (issue #152). It only adds fields and never fails the response: a
// missing check row is reported as "unknown", and an absent usage count stays
// null rather than 0.
func (h *Handler) buildCodexResetCredits(accountID int64, latest *api.CodexSnapshot) map[string]interface{} {
	out := map[string]interface{}{
		"status":           "unknown",
		"available_count":  nil,
		"applicable_count": nil,
		"next_expires_at":  nil,
		"credits":          []interface{}{},
		"last_checked_at":  nil,
	}
	if h.store == nil {
		return out
	}

	// Counts from the latest snapshot are always available, even when the
	// detail endpoint cannot be reached.
	if latest != nil && latest.ResetCreditsAvailableCount.Valid {
		out["available_count"] = latest.ResetCreditsAvailableCount.Value
	}
	if latest != nil && latest.ResetCreditsApplicableCount.Valid {
		out["applicable_count"] = latest.ResetCreditsApplicableCount.Value
	}

	check, err := h.store.QueryCodexResetCreditCheckStatus(accountID)
	if err != nil {
		h.logger.Error("failed to query Codex reset-credit check", "error", err, "account_id", accountID)
		return out
	}
	if check != nil {
		switch check.Status {
		case "ok":
			out["status"] = "ok"
			// The detail response's own counts are authoritative once it has
			// served data; a NULL count stays unknown and falls back to the
			// snapshot value (never 0).
			if check.AvailableCount != nil {
				out["available_count"] = *check.AvailableCount
			}
			if check.ApplicableCount != nil {
				out["applicable_count"] = *check.ApplicableCount
			}
		case "unavailable":
			out["status"] = "unavailable"
		}
		if !check.LastCheckedAt.IsZero() {
			out["last_checked_at"] = check.LastCheckedAt.UTC().Format(time.RFC3339)
		}
	}

	rows, err := h.store.QueryCodexResetCredits(accountID)
	if err != nil {
		h.logger.Error("failed to query Codex reset credits", "error", err, "account_id", accountID)
		return out
	}

	credits := make([]interface{}, 0, len(rows))
	available := make([]store.CodexResetCreditRecord, 0, len(rows))
	for _, row := range rows {
		if row.GoneAt != nil || row.Status != "available" {
			continue
		}
		available = append(available, row)
	}
	// The store already orders by expiry with never-expiring last. Keep that
	// order, but put plan-usable credits first: the soonest usable expiry
	// drives next_expires_at and the card tooltip.
	sort.SliceStable(available, func(i, j int) bool {
		left, right := available[i], available[j]
		if left.UnsupportedByPlan != right.UnsupportedByPlan {
			return !left.UnsupportedByPlan
		}
		switch {
		case left.ExpiresAt == nil && right.ExpiresAt == nil:
			return left.CreditID < right.CreditID
		case left.ExpiresAt == nil:
			return false
		case right.ExpiresAt == nil:
			return true
		default:
			return left.ExpiresAt.Before(*right.ExpiresAt)
		}
	})
	for _, row := range available {
		entry := map[string]interface{}{
			"id":                  row.CreditID,
			"status":              row.Status,
			"reset_type":          row.ResetType,
			"title":               row.Title,
			"expires_at":          nil,
			"unsupported_by_plan": row.UnsupportedByPlan,
			"expiry_unknown":      row.ExpiryUnknown,
		}
		if row.ExpiresAt != nil {
			entry["expires_at"] = row.ExpiresAt.UTC().Format(time.RFC3339)
			if out["next_expires_at"] == nil && !row.UnsupportedByPlan {
				out["next_expires_at"] = row.ExpiresAt.UTC().Format(time.RFC3339)
			}
		}
		credits = append(credits, entry)
	}
	out["credits"] = credits
	return out
}

func codexUtilStatus(util float64) string {
	switch {
	case util >= 95:
		return "critical"
	case util >= 80:
		return "danger"
	case util >= 50:
		return "warning"
	default:
		return "healthy"
	}
}

func codexQuotaDisplayOrder(name string) int {
	switch name {
	case "five_hour":
		return 0
	case "seven_day":
		return 1
	case "code_review":
		return 2
	default:
		return 100
	}
}

func codexRemainingStatus(remaining float64) string {
	switch {
	case remaining <= 5:
		return "critical"
	case remaining <= 20:
		return "danger"
	case remaining <= 50:
		return "warning"
	default:
		return "healthy"
	}
}

func (h *Handler) historyCodex(w http.ResponseWriter, r *http.Request) {
	if h.store == nil {
		respondJSON(w, http.StatusOK, []interface{}{})
		return
	}
	accountID := parseCodexAccountID(r)
	duration, err := parseTimeRange(r.URL.Query().Get("range"))
	if err != nil {
		respondError(w, http.StatusBadRequest, err.Error())
		return
	}
	end := time.Now().UTC()
	start := end.Add(-duration)
	snapshots, err := h.store.QueryCodexRangeSampled(accountID, start, end)
	if err != nil {
		h.logger.Error("failed to query Codex history", "error", err)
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
		entry := map[string]interface{}{"capturedAt": snap.CapturedAt.Format(time.RFC3339)}
		for _, q := range snap.Quotas {
			name := codexNormalizedQuotaName(snap.PlanType, q.Name)
			entry[name] = q.Utilization
		}
		response = append(response, entry)
	}
	respondJSON(w, http.StatusOK, response)
}

func (h *Handler) cyclesCodex(w http.ResponseWriter, r *http.Request) {
	if h.store == nil {
		respondJSON(w, http.StatusOK, []interface{}{})
		return
	}

	accountID := parseCodexAccountID(r)
	quotaName := r.URL.Query().Get("type")
	if quotaName == "" {
		quotaName = "five_hour"
	}

	validTypes := map[string]bool{
		"five_hour":   true,
		"seven_day":   true,
		"code_review": true,
	}
	if !validTypes[quotaName] {
		respondError(w, http.StatusBadRequest, fmt.Sprintf("invalid quota type: %s", quotaName))
		return
	}

	response := []map[string]interface{}{}

	active, err := h.store.QueryActiveCodexCycle(accountID, quotaName)
	if err != nil {
		h.logger.Error("failed to query active Codex cycle", "error", err)
		respondError(w, http.StatusInternalServerError, "failed to query cycles")
		return
	}
	if active != nil {
		response = append(response, codexCycleToMap(active))
	}

	history, err := h.store.QueryCodexCycleHistory(accountID, quotaName, 200)
	if err != nil {
		h.logger.Error("failed to query Codex cycle history", "error", err)
		respondError(w, http.StatusInternalServerError, "failed to query cycles")
		return
	}
	for _, cycle := range history {
		response = append(response, codexCycleToMap(cycle))
	}

	respondJSON(w, http.StatusOK, response)
}

func codexCycleToMap(cycle *store.CodexResetCycle) map[string]interface{} {
	result := map[string]interface{}{
		"id":              cycle.ID,
		"quotaName":       cycle.QuotaName,
		"cycleStart":      cycle.CycleStart.Format(time.RFC3339),
		"cycleEnd":        nil,
		"peakUtilization": cycle.PeakUtilization,
		"totalDelta":      cycle.TotalDelta,
	}
	if cycle.CycleEnd != nil {
		result["cycleEnd"] = cycle.CycleEnd.Format(time.RFC3339)
	}
	if cycle.ResetsAt != nil {
		result["resetsAt"] = cycle.ResetsAt.Format(time.RFC3339)
	}
	return result
}

func (h *Handler) cycleOverviewCodex(w http.ResponseWriter, r *http.Request) {
	if h.store == nil {
		respondJSON(w, http.StatusOK, map[string]interface{}{"cycles": []interface{}{}})
		return
	}
	accountID := parseCodexAccountID(r)
	groupBy := r.URL.Query().Get("groupBy")
	if groupBy == "" {
		groupBy = "five_hour"
	}
	rows, err := h.store.QueryCodexCycleOverview(accountID, groupBy, parseCycleOverviewLimit(r))
	if err != nil {
		h.logger.Error("failed to query Codex cycle overview", "error", err)
		respondError(w, http.StatusInternalServerError, "failed to query cycle overview")
		return
	}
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
	respondJSON(w, http.StatusOK, map[string]interface{}{
		"groupBy":    groupBy,
		"provider":   "codex",
		"quotaNames": quotaNames,
		"cycles":     cycleOverviewRowsToJSON(rows),
	})
}

func (h *Handler) loggingHistoryCodex(w http.ResponseWriter, r *http.Request) {
	if h.store == nil {
		respondJSON(w, http.StatusOK, map[string]interface{}{"logs": []interface{}{}})
		return
	}

	accountID := parseCodexAccountID(r)
	start, end, limit := h.loggingHistoryRangeAndLimit(r)
	snapshots, err := h.store.QueryCodexRange(accountID, start, end, limit)
	if err != nil {
		h.logger.Error("failed to query Codex snapshots", "error", err)
		respondError(w, http.StatusInternalServerError, "failed to query logging history")
		return
	}

	quotaNames := []string{"five_hour", "seven_day", "code_review"}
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
		"provider":   "codex",
		"quotaNames": quotaNames,
		"logs":       loggingHistoryRowsFromSnapshots(capturedAt, ids, quotaNames, series),
	})
}
