package web

import (
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/onllm-dev/onwatch/v2/internal/api"
	"github.com/onllm-dev/onwatch/v2/internal/store"
	"github.com/onllm-dev/onwatch/v2/internal/tracker"
)

// ── Anthropic Provider Handlers ──

// anthropicAccountParam reads ?account= for Anthropic endpoints. 0 (absent or
// invalid) means the System default account. An id that is not an Anthropic
// account simply has no Anthropic rows.
func anthropicAccountParam(r *http.Request) int64 {
	if r == nil {
		return 0
	}
	id, err := strconv.ParseInt(r.URL.Query().Get("account"), 10, 64)
	if err != nil || id <= 0 {
		return 0
	}
	return id
}

// anthropicRequestAccount is the account an Anthropic endpoint describes:
// ?account= when given, else the primary account (see anthropicPrimaryAccount).
func (h *Handler) anthropicRequestAccount(r *http.Request) int64 {
	if id := anthropicAccountParam(r); id > 0 {
		return id
	}
	return h.anthropicResolveAccount(h.anthropicPrimaryAccount())
}

// anthropicTrackerFor returns the tracker that summarizes an account. Summaries
// only read the store, so a non-default account gets a fresh tracker bound to
// it. nil when tracking is off.
//
// The tracker is always bound to one concrete account, even for the System
// default: the live default tracker follows a /login switch, and a response
// must not describe one account at the start and another at the end.
func (h *Handler) anthropicTrackerFor(account int64) *tracker.AnthropicTracker {
	if h.anthropicTracker == nil || h.store == nil {
		return nil
	}
	return tracker.NewAnthropicTrackerForAccount(h.store, h.logger, h.anthropicResolveAccount(account))
}

// anthropicResolveAccount turns 0 (no account asked for) into the concrete
// account shown where one fits: the System default, or the first profile
// account when there is no System default login (see anthropicPrimaryAccount).
// One response then reads one account throughout.
func (h *Handler) anthropicResolveAccount(account int64) int64 {
	if account <= 0 {
		account = h.anthropicPrimaryAccount()
	}
	if account <= 0 && h.store != nil {
		return h.store.AnthropicDefaultAccountID()
	}
	return account
}

// currentAnthropic returns Anthropic quota status.
func (h *Handler) currentAnthropic(w http.ResponseWriter, r *http.Request) {
	response, _, _ := h.buildAnthropicCurrentForAccountOK(h.anthropicRequestAccount(r))
	respondJSON(w, http.StatusOK, response)
}

// buildAnthropicCurrent builds the Anthropic current quota response map.
// Merges data from the latest snapshot (statusline or API) with per-quota
// freshness information so the UI can show all quotas with age indicators.
func (h *Handler) buildAnthropicCurrent() map[string]interface{} {
	response, _, _ := h.buildAnthropicCurrentOK()
	return response
}

// buildAnthropicCurrentOK is buildAnthropicCurrent with an explicit storage
// outcome, for the System default account, or for the first profile account
// when there is no System default login to show.
func (h *Handler) buildAnthropicCurrentOK() (response map[string]interface{}, readOK bool, hasData bool) {
	return h.buildAnthropicCurrentForAccountOK(h.anthropicPrimaryAccount())
}

// anthropicPrimaryAccount is the account shown where only one Anthropic
// account fits (the All view): the System default (0), unless it is not
// offered at all (see anthropicActiveAccounts), then the first account that is.
func (h *Handler) anthropicPrimaryAccount() int64 {
	if h.store == nil || h.config == nil {
		return 0
	}
	h.config.ReadLock()
	hasDefaultToken := strings.TrimSpace(h.config.AnthropicToken) != ""
	h.config.ReadUnlock()
	if hasDefaultToken {
		return 0
	}
	accounts, err := h.anthropicActiveAccounts()
	if err != nil || len(accounts) == 0 || accounts[0].IsDefault {
		return 0
	}
	return accounts[0].ID
}

// buildAnthropicCurrentForAccountOK builds one account's current quotas. The
// builder prefers the per-quota merge and falls back to the single latest
// snapshot, so only a failure of both reads is a storage failure.
func (h *Handler) buildAnthropicCurrentForAccountOK(account int64) (response map[string]interface{}, readOK bool, hasData bool) {
	account = h.anthropicResolveAccount(account)
	now := time.Now().UTC()
	response = map[string]interface{}{
		"capturedAt": now.Format(time.RFC3339),
		"quotas":     []interface{}{},
	}

	if h.store == nil {
		return response, true, false
	}

	// Get per-quota latest values (merges statusline + API snapshots).
	// This ensures we show Sonnet/extra_usage from older API polls alongside
	// fresh five_hour/seven_day from statusline.
	latestPerQuota, err := h.store.QueryAnthropicLatestPerQuotaForAccount(account)
	if err != nil {
		h.logger.Error("failed to query latest per-quota Anthropic data", "error", err)
		// Fall back to single-snapshot approach
		response, snapOK, snapData := h.buildAnthropicCurrentFallbackOK(response, account)
		if !snapOK {
			return response, false, false
		}
		return response, true, snapData
	}

	if len(latestPerQuota) == 0 {
		// The per-quota table is empty; the single-snapshot read can still hold
		// an older API poll, and its outcome decides success.
		response, snapOK, snapData := h.buildAnthropicCurrentFallbackOK(response, account)
		if !snapOK {
			return response, false, false
		}
		return response, true, snapData
	}

	// Find the most recent capturedAt across all quotas
	var latestCaptured time.Time
	for _, q := range latestPerQuota {
		if q.CapturedAt.After(latestCaptured) {
			latestCaptured = q.CapturedAt
		}
	}
	response["capturedAt"] = latestCaptured.Format(time.RFC3339)

	// Sort by display order
	sort.SliceStable(latestPerQuota, func(i, j int) bool {
		left := anthropicQuotaDisplayOrder(latestPerQuota[i].Name)
		right := anthropicQuotaDisplayOrder(latestPerQuota[j].Name)
		if left != right {
			return left < right
		}
		return latestPerQuota[i].Name < latestPerQuota[j].Name
	})

	// Initialise so an empty result serialises as [] like the public builder
	// always did, not null.
	quotas := make([]map[string]interface{}, 0, len(latestPerQuota))
	tr := h.anthropicTrackerFor(account)
	idle := h.anthropicIdleQuotas(account)
	for _, q := range latestPerQuota {
		if idle[q.Name] {
			continue
		}
		age := now.Sub(q.CapturedAt)
		qMap := map[string]interface{}{
			"name":          q.Name,
			"displayName":   api.AnthropicDisplayName(q.Name),
			"utilization":   q.Utilization,
			"status":        anthropicUtilStatus(q.Utilization),
			"source":        q.Source,
			"lastUpdatedAt": q.CapturedAt.Format(time.RFC3339),
			"ageSeconds":    int64(age.Seconds()),
			"isStale":       age > 30*time.Minute,
		}
		if q.ResetsAt != nil {
			timeUntilReset := time.Until(*q.ResetsAt)
			qMap["resetsAt"] = q.ResetsAt.Format(time.RFC3339)
			qMap["timeUntilReset"] = formatDuration(timeUntilReset)
			qMap["timeUntilResetSeconds"] = int64(timeUntilReset.Seconds())
		}
		// Enrich with tracker data
		if tr != nil {
			if summary, err := tr.UsageSummary(q.Name); err == nil && summary != nil {
				qMap["currentRate"] = summary.CurrentRate
				qMap["projectedUtil"] = summary.ProjectedUtil
			}
		}
		quotas = append(quotas, qMap)
	}
	response["quotas"] = quotas
	applyDisplayModeToResponse(response, h.getDisplayMode("anthropic"))
	return response, true, true
}

// buildAnthropicCurrentFallback uses the single latest snapshot when per-quota
// merge fails. This preserves the original behavior as a safety net.
func (h *Handler) buildAnthropicCurrentFallback(response map[string]interface{}) map[string]interface{} {
	result, readOK, _ := h.buildAnthropicCurrentFallbackOK(response, 0)
	if !readOK {
		h.logger.Warn("Failed to read Anthropic fallback data")
	}
	return result
}

// buildAnthropicCurrentFallbackOK is buildAnthropicCurrentFallback with an
// explicit storage outcome, for one account (0 = System default).
func (h *Handler) buildAnthropicCurrentFallbackOK(response map[string]interface{}, account int64) (result map[string]interface{}, readOK bool, hasData bool) {
	latest, err := h.store.QueryLatestAnthropicForAccount(account)
	if err != nil {
		return response, false, false
	}
	if latest == nil {
		return response, true, false
	}

	now := time.Now().UTC()
	response["capturedAt"] = latest.CapturedAt.Format(time.RFC3339)
	orderedQuotas := make([]api.AnthropicQuota, len(latest.Quotas))
	copy(orderedQuotas, latest.Quotas)
	sort.SliceStable(orderedQuotas, func(i, j int) bool {
		left := anthropicQuotaDisplayOrder(orderedQuotas[i].Name)
		right := anthropicQuotaDisplayOrder(orderedQuotas[j].Name)
		if left != right {
			return left < right
		}
		return orderedQuotas[i].Name < orderedQuotas[j].Name
	})
	// Initialise so an empty result serialises as [] rather than null, as the
	// public builder always did.
	quotas := make([]map[string]interface{}, 0, len(orderedQuotas))
	age := now.Sub(latest.CapturedAt)
	tr := h.anthropicTrackerFor(account)
	for _, q := range orderedQuotas {
		qMap := map[string]interface{}{
			"name":          q.Name,
			"displayName":   api.AnthropicDisplayName(q.Name),
			"utilization":   q.Utilization,
			"status":        anthropicUtilStatus(q.Utilization),
			"source":        "api",
			"lastUpdatedAt": latest.CapturedAt.Format(time.RFC3339),
			"ageSeconds":    int64(age.Seconds()),
			"isStale":       age > 30*time.Minute,
		}
		if q.ResetsAt != nil {
			timeUntilReset := time.Until(*q.ResetsAt)
			qMap["resetsAt"] = q.ResetsAt.Format(time.RFC3339)
			qMap["timeUntilReset"] = formatDuration(timeUntilReset)
			qMap["timeUntilResetSeconds"] = int64(timeUntilReset.Seconds())
		}
		if tr != nil {
			if summary, err := tr.UsageSummary(q.Name); err == nil && summary != nil {
				qMap["currentRate"] = summary.CurrentRate
				qMap["projectedUtil"] = summary.ProjectedUtil
			}
		}
		quotas = append(quotas, qMap)
	}
	response["quotas"] = quotas
	applyDisplayModeToResponse(response, h.getDisplayMode("anthropic"))
	return response, true, true
}

// anthropicUtilStatus returns a status string based on utilization percentage.
// warnIdleNearLimit turns an "Idle" forecast row into a warning when the
// quota is nearly used up (80%, the card's Danger line; 95% is negative).
// Idle says nothing about what is left, so on its own it reads as all clear
// next to a card that says Danger. The row shows the usage instead, and keeps
// the reset time it had as "idle - <sublabel>".
func warnIdleNearLimit(item *insightItem, utilization float64) {
	if utilization < 80 {
		return
	}
	item.Severity = "warning"
	if utilization >= 95 {
		item.Severity = "negative"
	}
	item.Metric = fmt.Sprintf("%.0f%% used", utilization)
	if item.Sublabel != "" {
		item.Sublabel = "idle - " + item.Sublabel
	} else {
		item.Sublabel = "idle"
	}
	item.Desc = fmt.Sprintf("No consumption detected recently, but %.0f%% is already used, so little is left until the reset.", utilization)
}

func anthropicUtilStatus(util float64) string {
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

func anthropicQuotaDisplayOrder(name string) int {
	switch name {
	case "five_hour":
		return 0
	case "seven_day":
		return 1
	case "seven_day_sonnet":
		return 2
	case "monthly_limit":
		return 4
	case "extra_usage":
		return 5
	default:
		// Per-model weekly buckets sit with the other weekly quotas rather than
		// at the end - one of them is often binding. Covers both the keys
		// promoted from limits[] and any the statusline reports directly.
		if api.IsAnthropicPerModelWeekly(name) {
			return 3
		}
		return 100
	}
}

// historyAnthropic returns Anthropic usage history.
func (h *Handler) historyAnthropic(w http.ResponseWriter, r *http.Request) {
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
	account := h.anthropicRequestAccount(r)
	snapshots, err := h.store.QueryAnthropicRangeSampledForAccount(account, start, now)
	if err != nil {
		h.logger.Error("failed to query Anthropic history", "error", err)
		respondError(w, http.StatusInternalServerError, "failed to query history")
		return
	}
	step := downsampleStep(len(snapshots), maxChartPoints)
	last := len(snapshots) - 1
	// Track last known value for each quota so statusline snapshots (which only
	// have five_hour + seven_day) don't chart supplementary quotas as 0.
	lastKnown := make(map[string]float64)
	// A per-model quota at 0% for weeks is not charted (see anthropicIdleQuotas).
	idle := h.anthropicIdleQuotas(account)
	response := make([]map[string]interface{}, 0, min(len(snapshots), maxChartPoints))
	for i, snap := range snapshots {
		// Update lastKnown for all quotas in this snapshot
		for _, q := range snap.Quotas {
			if !idle[q.Name] {
				lastKnown[q.Name] = q.Utilization
			}
		}
		if step > 1 && i != 0 && i != last && i%step != 0 {
			continue
		}
		entry := map[string]interface{}{
			"capturedAt": snap.CapturedAt.Format(time.RFC3339),
		}
		for _, q := range snap.Quotas {
			if !idle[q.Name] {
				entry[q.Name] = q.Utilization
			}
		}
		// For quotas not in this snapshot, carry forward last known value.
		// This prevents statusline-only snapshots from charting Sonnet/extra as 0.
		isStatusline := strings.Contains(snap.RawJSON, `"_source":"statusline"`)
		if isStatusline {
			for name, val := range lastKnown {
				if _, exists := entry[name]; !exists {
					entry[name] = val
				}
			}
		}
		// Tag source
		if isStatusline {
			entry["_source"] = "statusline"
		} else {
			entry["_source"] = "api"
		}
		response = append(response, entry)
	}
	respondJSON(w, http.StatusOK, response)
}

// cyclesAnthropic returns per-minute Anthropic snapshot data as cycle-shaped rows.
// Each polled snapshot becomes a row, enabling 1m/5m/30m/1h grouping in the frontend.
func (h *Handler) cyclesAnthropic(w http.ResponseWriter, r *http.Request) {
	if h.store == nil {
		respondJSON(w, http.StatusOK, []interface{}{})
		return
	}
	quotaName := r.URL.Query().Get("type")
	if quotaName == "" {
		quotaName = "five_hour"
	}
	// Reject stale/unknown quota keys (e.g. legacy seven_day_omelette links).
	if !api.IsKnownAnthropicQuota(quotaName) {
		respondJSON(w, http.StatusOK, []interface{}{})
		return
	}

	rangeDur := parseInsightsRange(r.URL.Query().Get("range"))
	since := time.Now().UTC().Add(-rangeDur)

	points, err := h.store.QueryAnthropicUtilizationSeriesForAccount(h.anthropicRequestAccount(r), quotaName, since)
	if err != nil {
		h.logger.Error("failed to query Anthropic utilization series", "error", err)
		respondError(w, http.StatusInternalServerError, "failed to query cycles")
		return
	}

	response := make([]map[string]interface{}, 0, len(points))
	for i, pt := range points {
		var delta float64
		if i > 0 {
			d := pt.Utilization - points[i-1].Utilization
			if d > 0 {
				delta = d
			}
		}
		var cycleEnd interface{}
		if i < len(points)-1 {
			cycleEnd = points[i+1].CapturedAt.Format(time.RFC3339)
		}
		response = append(response, map[string]interface{}{
			"id":              i + 1,
			"quotaName":       quotaName,
			"cycleStart":      pt.CapturedAt.Format(time.RFC3339),
			"cycleEnd":        cycleEnd,
			"peakUtilization": pt.Utilization,
			"totalDelta":      delta,
		})
	}

	// Reverse to DESC order (newest first) to match frontend expectations
	for i, j := 0, len(response)-1; i < j; i, j = i+1, j-1 {
		response[i], response[j] = response[j], response[i]
	}

	respondJSON(w, http.StatusOK, response)
}

// anthropicCycleToMap converts an AnthropicResetCycle to a JSON-friendly map.
func anthropicCycleToMap(cycle *store.AnthropicResetCycle) map[string]interface{} {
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
		result["renewsAt"] = cycle.ResetsAt.Format(time.RFC3339)
	}
	return result
}

// summaryAnthropic returns Anthropic usage summary.
func (h *Handler) summaryAnthropic(w http.ResponseWriter, r *http.Request) {
	respondJSON(w, http.StatusOK, h.buildAnthropicSummaryMapForAccount(h.anthropicRequestAccount(r)))
}

// buildAnthropicSummaryMap builds the System default account's summary.
func (h *Handler) buildAnthropicSummaryMap() map[string]interface{} {
	return h.buildAnthropicSummaryMapForAccount(0)
}

// buildAnthropicSummaryMapForAccount builds one account's summary response.
func (h *Handler) buildAnthropicSummaryMapForAccount(account int64) map[string]interface{} {
	account = h.anthropicResolveAccount(account)
	response := map[string]interface{}{}
	if tr := h.anthropicTrackerFor(account); tr != nil && h.store != nil {
		latest, err := h.store.QueryLatestAnthropicForAccount(account)
		idle := h.anthropicIdleQuotas(account)
		if err == nil && latest != nil {
			for _, q := range latest.Quotas {
				if idle[q.Name] {
					continue
				}
				if summary, err := tr.UsageSummary(q.Name); err == nil && summary != nil {
					response[q.Name] = buildAnthropicSummaryResponse(summary)
				}
			}
		}
	}
	return response
}

// buildAnthropicSummaryResponse builds a summary response from AnthropicTracker data.
func buildAnthropicSummaryResponse(summary *tracker.AnthropicSummary) map[string]interface{} {
	result := map[string]interface{}{
		"quotaName":       summary.QuotaName,
		"currentUtil":     summary.CurrentUtil,
		"currentRate":     summary.CurrentRate,
		"projectedUtil":   summary.ProjectedUtil,
		"completedCycles": summary.CompletedCycles,
		"avgPerCycle":     summary.AvgPerCycle,
		"peakCycle":       summary.PeakCycle,
		"totalTracked":    summary.TotalTracked,
		"trackingSince":   nil,
	}
	if summary.ResetsAt != nil {
		result["resetsAt"] = summary.ResetsAt.Format(time.RFC3339)
		result["timeUntilReset"] = formatDuration(summary.TimeUntilReset)
	}
	if !summary.TrackingSince.IsZero() {
		result["trackingSince"] = summary.TrackingSince.Format(time.RFC3339)
	}
	return result
}

// cycleOverviewAnthropic returns Anthropic cycle overview with cross-quota data.
func (h *Handler) cycleOverviewAnthropic(w http.ResponseWriter, r *http.Request) {
	if h.store == nil {
		respondJSON(w, http.StatusOK, map[string]interface{}{"cycles": []interface{}{}})
		return
	}

	groupBy := r.URL.Query().Get("groupBy")
	if groupBy == "" {
		groupBy = "five_hour"
	}

	limit := parseCycleOverviewLimit(r)
	rows, err := h.store.QueryAnthropicCycleOverviewForAccount(h.anthropicRequestAccount(r), groupBy, limit)
	if err != nil {
		h.logger.Error("failed to query Anthropic cycle overview", "error", err)
		respondError(w, http.StatusInternalServerError, "failed to query cycle overview")
		return
	}

	// Determine quota names from first row with cross-quota data, or default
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
		// Fallback defaults
		quotaNames = []string{"five_hour", "seven_day", "seven_day_sonnet"}
	}

	respondJSON(w, http.StatusOK, map[string]interface{}{
		"groupBy":    groupBy,
		"provider":   "anthropic",
		"quotaNames": quotaNames,
		"cycles":     cycleOverviewRowsToJSON(rows),
	})
}

// anthropicAccountActiveWindow is how recently an account must have data to
// be offered in the dashboard's account selector. Rows are kept forever.
const anthropicAccountActiveWindow = 30 * 24 * time.Hour

// anthropicActiveAccounts lists the Claude logins worth showing: the System
// default, others with data in the last anthropicAccountActiveWindow. Every
// entry has a display label. The System default is left out only when it has
// no token and no data, as in a setup with profile accounts alone: it would be
// an empty account in their place.
func (h *Handler) anthropicActiveAccounts() ([]store.AnthropicAccount, error) {
	accounts, err := h.store.QueryAnthropicAccounts()
	if err != nil {
		return nil, err
	}
	hasDefaultToken := true
	if h.config != nil {
		h.config.ReadLock()
		hasDefaultToken = strings.TrimSpace(h.config.AnthropicToken) != ""
		h.config.ReadUnlock()
	}
	cutoff := time.Now().Add(-anthropicAccountActiveWindow)
	out := accounts[:0]
	for _, a := range accounts {
		if a.IsDefault && !hasDefaultToken && a.LastSeenAt.IsZero() {
			continue
		}
		if !a.IsDefault && (a.LastSeenAt.IsZero() || a.LastSeenAt.Before(cutoff)) {
			continue
		}
		if a.Label == "" {
			if a.IsDefault {
				a.Label = "System default"
			} else {
				a.Label = "Claude account"
			}
		}
		out = append(out, a)
	}
	return out, nil
}

// AnthropicAccounts lists the Claude logins with recent data, the System
// default first, for the dashboard's account selector.
func (h *Handler) AnthropicAccounts(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		respondError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	out := []map[string]interface{}{}
	if h.store == nil || h.config == nil || !h.config.HasProvider("anthropic") {
		respondJSON(w, http.StatusOK, map[string]interface{}{"accounts": out})
		return
	}
	accounts, err := h.anthropicActiveAccounts()
	if err != nil {
		h.logger.Error("failed to list Anthropic accounts", "error", err)
		respondError(w, http.StatusInternalServerError, "failed to list accounts")
		return
	}
	for _, a := range accounts {
		entry := map[string]interface{}{
			"accountId": a.ID,
			"label":     a.Label,
			"isDefault": a.IsDefault,
			"hasData":   !a.LastSeenAt.IsZero(),
		}
		if !a.LastSeenAt.IsZero() {
			entry["lastSeenAt"] = a.LastSeenAt.UTC().Format(time.RFC3339)
		}
		out = append(out, entry)
	}
	respondJSON(w, http.StatusOK, map[string]interface{}{"accounts": out})
}
