package web

import (
	"fmt"
	"net/http"
	"time"

	"github.com/onllm-dev/onwatch/v2/internal/api"
	"github.com/onllm-dev/onwatch/v2/internal/store"
	"github.com/onllm-dev/onwatch/v2/internal/tracker"
)

func (h *Handler) currentGrok(w http.ResponseWriter, r *http.Request) {
	respondJSON(w, http.StatusOK, h.buildGrokCurrent())
}

// latestGrokSnapshot returns the most recent Grok snapshot that actually carries
// quota values. Some polls store an empty snapshot (transient API response), so
// falling back keeps the card/insights populated instead of flickering empty.
func (h *Handler) latestGrokSnapshot() *api.GrokSnapshot {
	latest, _, _ := h.latestGrokSnapshotOK()
	return latest
}

// latestGrokSnapshotOK is latestGrokSnapshot plus the outcome of the reads it
// actually performed. ok is false when the latest read, or the 7-day fallback
// read it needed, failed. A latest snapshot with quotas needs no fallback read,
// so only that first read decides success then.
//
// A failed latest read still tries the 7-day fallback (the dashboard builder
// behaved that way before the menubar refactor). When the fallback supplies
// data, the snapshot is returned with ok=false so the menubar keeps serving its
// last good card while the dashboard still renders the older rows.
func (h *Handler) latestGrokSnapshotOK() (latest *api.GrokSnapshot, ok bool, hasData bool) {
	if h.store == nil {
		return nil, true, false
	}
	latest, err := h.store.QueryLatestGrok(store.DefaultGrokAccountID)
	if err != nil {
		latest = nil
	}
	if err == nil && latest != nil && len(latest.Quotas) > 0 {
		return latest, true, true
	}
	now := time.Now().UTC()
	snaps, rerr := h.store.QueryGrokRange(store.DefaultGrokAccountID, now.Add(-7*24*time.Hour), now)
	if rerr != nil {
		return latest, false, false
	}
	for i := len(snaps) - 1; i >= 0; i-- {
		if len(snaps[i].Quotas) > 0 {
			return snaps[i], err == nil, true
		}
	}
	return latest, err == nil, latest != nil
}

// buildGrokCurrent builds the response for the Grok provider using the dedicated store
// and tracker. Returns a structure with "quotas" array (for the custom Grok card renderer)
// plus identity info from the auth.json snapshot.
func (h *Handler) buildGrokCurrent() map[string]interface{} {
	response, _, _ := h.buildGrokCurrentOK()
	// Main's dashboard builder reports the build time here; the stored time is
	// used only by the menubar age label.
	response["capturedAt"] = time.Now().UTC().Format(time.RFC3339)
	return response
}

// buildGrokCurrentOK is buildGrokCurrent with an explicit storage outcome.
// readOK reports the outcome of the very read that supplied the payload,
// including the fallback range read, so the menubar never treats a failed read
// as a successful empty one.
func (h *Handler) buildGrokCurrentOK() (response map[string]interface{}, readOK bool, hasData bool) {
	now := time.Now().UTC()
	response = map[string]interface{}{
		"provider":   "grok",
		"capturedAt": now.Format(time.RFC3339),
		"quotas":     []interface{}{},
	}

	if h.store == nil {
		return response, true, false
	}

	latest, readOK, hasData := h.latestGrokSnapshotOK()
	if !readOK && !hasData {
		return response, false, false
	}
	if latest == nil {
		// No data yet (agent may not have run, or first poll pending). Return empty quotas but identity if we can detect.
		if creds := api.DetectGrokCredentials(h.logger); creds != nil {
			response["email"] = creds.Email
			response["team_id"] = creds.TeamID
			response["login_method"] = creds.LoginMethod()
		}
		return response, true, false
	}

	// The menubar age label reads capturedAt, so it must be the stored snapshot
	// time, not the build time: a provider whose polls have stopped must show a
	// growing age even while the daemon keeps serving snapshots.
	response["capturedAt"] = latest.CapturedAt.Format(time.RFC3339)

	// Build quotas array matching what renderGrokQuotaCards expects.
	// Also provide displayName/label so menubar normalizeQuotas shows nice "Credits".
	quotas := make([]map[string]interface{}, 0, len(latest.Quotas))
	for _, q := range latest.Quotas {
		display := q.Name
		if q.Name == "credits" {
			display = "Credits"
		}
		qm := map[string]interface{}{
			"name":        q.Name,
			"displayName": display,
			"label":       display,
			"utilization": q.Utilization,
			"status":      q.Status,
		}
		if q.ResetsAt != nil {
			// CamelCase fields match menubar normalizeQuotas + other providers;
			// snake_case kept for dashboard renderGrokQuotaCards compatibility.
			timeUntilReset := time.Until(*q.ResetsAt)
			resetStr := q.ResetsAt.Format(time.RFC3339)
			qm["resetsAt"] = resetStr
			qm["resets_at"] = resetStr
			qm["timeUntilReset"] = formatDuration(timeUntilReset)
			qm["timeUntilResetSeconds"] = int64(timeUntilReset.Seconds())
		}
		quotas = append(quotas, qm)
	}
	response["quotas"] = quotas

	// Carry identity for potential future UI use (displayed in settings or menubar perhaps).
	response["email"] = latest.Email
	response["team_id"] = latest.TeamID
	response["login_method"] = latest.LoginMethod

	// If tracker available, we could enrich with rate/projected, but the custom renderer
	// currently focuses on the quota cards. The summary is available for insights.
	if h.grokTracker != nil {
		// Optionally attach a top-level summary for the primary quota.
		if len(latest.Quotas) > 0 {
			primary := latest.Quotas[0]
			sum := h.grokTracker.GetGrokSummary(store.DefaultGrokAccountID, primary.Name, latest)
			if sum != nil {
				sm := map[string]interface{}{
					"current_util":     sum.CurrentUtil,
					"current_rate":     sum.CurrentRate,
					"projected_util":   sum.ProjectedUtil,
					"completed_cycles": sum.CompletedCycles,
				}
				if sum.ResetsAt != nil {
					timeUntilReset := time.Until(*sum.ResetsAt)
					resetStr := sum.ResetsAt.Format(time.RFC3339)
					sm["resetsAt"] = resetStr
					sm["resets_at"] = resetStr
					sm["timeUntilReset"] = formatDuration(timeUntilReset)
					sm["timeUntilResetSeconds"] = int64(timeUntilReset.Seconds())
				}
				response["summary"] = sm
			}
		}
	}

	return response, readOK, hasData
}

// historyGrok serves /api/history?provider=grok . Returns a flat array of points
// keyed by quota name (e.g. {capturedAt, credits: <utilization%>}) for the chart.
func (h *Handler) historyGrok(w http.ResponseWriter, r *http.Request) {
	if h.store == nil {
		respondJSON(w, http.StatusOK, []interface{}{})
		return
	}

	duration, err := parseTimeRange(r.URL.Query().Get("range"))
	if err != nil {
		respondError(w, http.StatusBadRequest, err.Error())
		return
	}
	now := time.Now().UTC()
	snaps, err := h.store.QueryGrokRangeSampled(store.DefaultGrokAccountID, now.Add(-duration), now)
	if err != nil {
		h.logger.Error("failed to query grok range for history", "error", err)
		// An error status, not an empty 200: the dashboard keeps its last
		// chart on a failed fetch, and the response cache never stores it.
		respondError(w, http.StatusInternalServerError, "failed to load history")
		return
	}
	// Drop snapshots without quota values - some grok polls store an empty
	// snapshot, and plotting those as 0% produces a false sawtooth on the chart.
	withQuotas := make([]*api.GrokSnapshot, 0, len(snaps))
	for _, s := range snaps {
		if len(s.Quotas) > 0 {
			withQuotas = append(withQuotas, s)
		}
	}

	step := downsampleStep(len(withQuotas), maxChartPoints)
	last := len(withQuotas) - 1
	out := make([]map[string]interface{}, 0, min(len(withQuotas), maxChartPoints))
	for i, s := range withQuotas {
		if step > 1 && i != 0 && i != last && i%step != 0 {
			continue
		}
		entry := map[string]interface{}{"capturedAt": s.CapturedAt.Format(time.RFC3339)}
		for _, q := range s.Quotas {
			entry[q.Name] = q.Utilization
		}
		out = append(out, entry)
	}
	respondJSON(w, http.StatusOK, out)
}

// loggingHistoryGrok serves /api/logging-history?provider=grok - per-poll rows
// with the credits utilization for the Logging History table.
func (h *Handler) loggingHistoryGrok(w http.ResponseWriter, r *http.Request) {
	if h.store == nil {
		respondJSON(w, http.StatusOK, map[string]interface{}{"provider": "grok", "quotaNames": []string{}, "logs": []interface{}{}})
		return
	}
	start, end, limit := h.loggingHistoryRangeAndLimit(r)
	snaps, err := h.store.QueryGrokRange(store.DefaultGrokAccountID, start, end, limit)
	if err != nil {
		h.logger.Error("failed to query grok logging history", "error", err)
		respondError(w, http.StatusInternalServerError, "failed to query history")
		return
	}

	quotaNames := []string{"credits"}
	// Only include snapshots that actually carry the credits value (some polls
	// store an empty snapshot); the table reads crossQuotas via the shared helper.
	capturedAt := make([]time.Time, 0, len(snaps))
	ids := make([]int64, 0, len(snaps))
	series := make([]map[string]loggingHistoryCrossQuota, 0, len(snaps))
	for _, s := range snaps {
		var credits *api.GrokQuota
		for i := range s.Quotas {
			if s.Quotas[i].Name == "credits" {
				credits = &s.Quotas[i]
				break
			}
		}
		if credits == nil {
			continue
		}
		capturedAt = append(capturedAt, s.CapturedAt)
		ids = append(ids, s.ID)
		series = append(series, map[string]loggingHistoryCrossQuota{
			"credits": {
				Name:     "credits",
				Value:    credits.Utilization,
				Limit:    100,
				Percent:  credits.Utilization,
				HasValue: true,
				HasLimit: true,
			},
		})
	}

	respondJSON(w, http.StatusOK, map[string]interface{}{
		"provider":   "grok",
		"quotaNames": quotaNames,
		"logs":       loggingHistoryRowsFromSnapshots(capturedAt, ids, quotaNames, series),
	})
}

// grokCycleToMap renders a reset cycle. The tracker only persists peak/delta when
// a cycle closes, so for the active (open) cycle we fold in the live utilization
// so the table shows the current peak instead of a stale value.
func grokCycleToMap(c *store.GrokResetCycle, liveUtil float64) map[string]interface{} {
	peak := c.PeakUtilization
	delta := c.TotalDelta
	if c.CycleEnd == nil && liveUtil > peak {
		peak = liveUtil
	}
	m := map[string]interface{}{
		"id":           c.ID,
		"quotaType":    c.QuotaName,
		"cycleStart":   c.CycleStart.Format(time.RFC3339),
		"cycleEnd":     nil,
		"peakRequests": peak,
		"totalDelta":   delta,
		"crossQuotas": []map[string]interface{}{{
			"name":    c.QuotaName,
			"value":   peak,
			"limit":   100.0,
			"percent": peak,
			"delta":   delta,
		}},
	}
	if c.CycleEnd != nil {
		m["cycleEnd"] = c.CycleEnd.Format(time.RFC3339)
	}
	return m
}

// cycleOverviewGrok serves /api/cycle-overview?provider=grok .
func (h *Handler) cycleOverviewGrok(w http.ResponseWriter, r *http.Request) {
	if h.store == nil {
		respondJSON(w, http.StatusOK, map[string]interface{}{"cycles": []interface{}{}, "provider": "grok"})
		return
	}
	quotaType := "credits"
	// Current utilization, used to keep the active cycle's peak up to date.
	liveUtil := 0.0
	if latest := h.latestGrokSnapshot(); latest != nil {
		for _, q := range latest.Quotas {
			if q.Name == quotaType {
				liveUtil = q.Utilization
				break
			}
		}
	}
	cycles := make([]map[string]interface{}, 0)
	// QueryGrokCyclesForQuota already includes the active (open) cycle, so we don't
	// query the active cycle separately to avoid duplicate rows.
	if history, err := h.store.QueryGrokCyclesForQuota(store.DefaultGrokAccountID, quotaType, 50); err == nil {
		for _, c := range history {
			cycles = append(cycles, grokCycleToMap(c, liveUtil))
		}
	}
	respondJSON(w, http.StatusOK, map[string]interface{}{
		"groupBy":    quotaType,
		"provider":   "grok",
		"quotaNames": []string{"credits"},
		"cycles":     cycles,
	})
}

// insightsGrok serves /api/insights?provider=grok .
func (h *Handler) insightsGrok(w http.ResponseWriter, _ *http.Request, _ time.Duration) {
	respondInsights(w, h.buildGrokInsights(h.getHiddenInsightKeys()))
}

// buildGrokInsights builds stats + forecast insights for the single Grok credits quota.
func (h *Handler) buildGrokInsights(hidden map[string]bool) insightsResponse {
	resp := insightsResponse{Stats: []insightStat{}, Insights: []insightItem{}}
	if h.store == nil {
		return resp
	}
	latest := h.latestGrokSnapshot()
	if latest == nil || len(latest.Quotas) == 0 {
		return resp
	}

	primary := latest.Quotas[0]
	var sum *tracker.GrokSummary
	if h.grokTracker != nil {
		sum = h.grokTracker.GetGrokSummary(store.DefaultGrokAccountID, primary.Name, latest)
	}

	if !hidden["utilization"] {
		resp.Stats = append(resp.Stats, insightStat{
			Label: "Credits Used", Value: fmt.Sprintf("%.1f%%", primary.Utilization), Sublabel: "current cycle",
		})
	}
	if sum != nil {
		if !hidden["rate"] && sum.CurrentRate > 0 {
			resp.Stats = append(resp.Stats, insightStat{
				Label: "Burn Rate", Value: fmt.Sprintf("%.2f%%/poll", sum.CurrentRate), Sublabel: "recent",
			})
		}
		if !hidden["completed_cycles"] && sum.CompletedCycles > 0 {
			resp.Stats = append(resp.Stats, insightStat{
				Label: "Cycles Tracked", Value: fmt.Sprintf("%d", sum.CompletedCycles), Sublabel: fmt.Sprintf("avg %.1f%%", sum.AvgPerCycle),
			})
		}
		// The tracker only persists peak on cycle close, so fold in the live value.
		peak := sum.PeakCycle
		if primary.Utilization > peak {
			peak = primary.Utilization
		}
		if !hidden["peak"] && peak > 0 {
			resp.Stats = append(resp.Stats, insightStat{
				Label: "Peak Cycle", Value: fmt.Sprintf("%.1f%%", peak), Sublabel: "highest usage",
			})
		}
	}

	// Forecast / threshold insights. Severities use the frontend's insight
	// classes (positive, info, warning, negative), and every card carries a
	// metric so it never renders as a bare title.
	if primary.Utilization >= 90 {
		if !hidden["high_usage"] {
			resp.Insights = append(resp.Insights, insightItem{
				Key: "high_usage", Type: "warning", Severity: "negative",
				Title:  "High Credit Usage",
				Metric: fmt.Sprintf("%.1f%%", primary.Utilization), Sublabel: "of credits used",
				Desc: fmt.Sprintf("Grok credits are at %.1f%% for the current cycle.", primary.Utilization),
			})
		}
	} else if primary.Utilization >= 75 && !hidden["moderate_usage"] {
		resp.Insights = append(resp.Insights, insightItem{
			Key: "moderate_usage", Type: "info", Severity: "warning",
			Title:  "Moderate Credit Usage",
			Metric: fmt.Sprintf("%.1f%%", primary.Utilization), Sublabel: "of credits used",
			Desc: fmt.Sprintf("Grok credits are at %.1f%% for the current cycle.", primary.Utilization),
		})
	}
	if sum != nil && sum.ProjectedUtil > 100 && sum.TimeUntilReset > 0 && !hidden["projected"] {
		resp.Insights = append(resp.Insights, insightItem{
			Key: "projected", Type: "warning", Severity: "negative",
			Title:  "Projected to Exhaust",
			Metric: fmt.Sprintf("%.0f%%", sum.ProjectedUtil), Sublabel: "projected at reset",
			Desc: fmt.Sprintf("At the current rate, Grok credits may reach 100%% before the reset in %s.", formatDuration(sum.TimeUntilReset)),
		})
	}
	if primary.ResetsAt != nil && !hidden["resets_at"] {
		metric, sublabel := primary.ResetsAt.Format("Jan 2, 15:04 MST"), "reset time"
		if until := time.Until(*primary.ResetsAt); until > 0 {
			metric, sublabel = formatDuration(until), "until reset"
		}
		resp.Insights = append(resp.Insights, insightItem{
			Key: "resets_at", Type: "info", Severity: "info",
			Title:  "Next Reset",
			Metric: metric, Sublabel: sublabel,
			Desc: fmt.Sprintf("The current Grok credit cycle resets at %s.", primary.ResetsAt.Format("Jan 2, 15:04 MST")),
		})
	}
	return resp
}
