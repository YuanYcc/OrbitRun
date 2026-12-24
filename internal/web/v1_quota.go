package web

import (
	"context"
	"math"
	"net/http"
	"slices"
	"strconv"
	"time"

	"github.com/onllm-dev/onwatch/v2/internal/agents"
	"github.com/onllm-dev/onwatch/v2/internal/sounding"
)

// Health is the unauthenticated liveness check used by installers and the
// Windows smoke test. It does not report quota.
func (h *Handler) Health(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		respondError(w, http.StatusMethodNotAllowed, "GET required")
		return
	}
	respondJSON(w, http.StatusOK, map[string]any{"ok": true, "service": "onwatch"})
}

// CodexRefresher polls Codex immediately. The dashboard refresh button uses it
// because the regular poll is 120s and the page only re-reads the database.
type CodexRefresher interface {
	RefreshNow(ctx context.Context) error
}

// SetCodexRefresher attaches the live Codex poller. A nil refresher means the
// page can still show the last stored snapshot and will say that a live poll
// is not available.
func (h *Handler) SetCodexRefresher(r CodexRefresher) {
	h.codexRefresh = r
}

func readTaskCost(w http.ResponseWriter, r *http.Request) (*float64, bool) {
	return readQuotaCost(w, r, "task_cost")
}

// Preserve the original percentage-point query fields. New callers can use
// integer basis points (1 basis point = 0.01 percentage point) explicitly.
// Never silently reinterpret fractions or choose between ambiguous values.
func readQuotaCost(w http.ResponseWriter, r *http.Request, name string) (*float64, bool) {
	q := r.URL.Query()
	old, basis := q[name], q[name+"_bps"]
	invalid := func() (*float64, bool) {
		respondError(w, http.StatusBadRequest, name+" must be 0-100 percentage points or "+name+"_bps must be an integer 0-10000; provide only one")
		return nil, false
	}
	if len(old) > 1 || len(basis) > 1 || len(old) != 0 && len(basis) != 0 {
		return invalid()
	}
	if len(basis) == 1 {
		bps, err := strconv.Atoi(basis[0])
		if err != nil || bps < 0 || bps > 10000 {
			return invalid()
		}
		v := float64(bps) / 100
		return &v, true
	}
	if len(old) == 0 || old[0] == "" {
		return nil, true
	}
	v, err := strconv.ParseFloat(old[0], 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) || v < 0 || v > 100 {
		return invalid()
	}
	return &v, true
}

// QuotaNow is the v1 summary: reset countdown, last stored sample, and whether
// a task cost fits. Missing data is unknown.
func (h *Handler) QuotaNow(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		respondError(w, http.StatusMethodNotAllowed, "GET required")
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	taskCost, ok := readTaskCost(w, r)
	if !ok {
		return
	}
	if h.store == nil {
		respondJSON(w, http.StatusOK, map[string]any{
			"verdict": sounding.VerdictInsufficient,
			"reason":  "no local database",
		})
		return
	}
	provider := r.URL.Query().Get("provider")
	if provider == "" {
		provider = "codex"
	}
	quota := r.URL.Query().Get("quota")
	weeklyCost, ok := readQuotaCost(w, r, "weekly_cost")
	if !ok {
		return
	}
	now := time.Now().UTC()
	// The selected-window forecast and two-window manual fit share the same
	// primary observations, not two independent global account selections.
	forecastCost := taskCost
	if quota == "seven_day" && weeklyCost != nil {
		forecastCost = weeklyCost
	}
	body, window := h.quotaNowWindow(r.Context(), provider, quota, forecastCost, now)
	body["task_estimate"] = "unknown"
	if provider == "codex" || provider == "anthropic" {
		reader := agents.StoreReader{DB: h.store, Context: r.Context()}
		body["task_estimate"] = taskBudget(reader.NamedWindows(provider, window, now), taskCost, weeklyCost)
	}
	respondJSON(w, http.StatusOK, body)
}

// RefreshCodex asks the running Codex poller to fetch now.
func (h *Handler) RefreshCodex(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST required", http.StatusMethodNotAllowed)
		return
	}
	if h.providerVisibilityMap()["codex"]["trashed"] {
		respondError(w, 409, "restore Codex before refreshing")
		return
	}
	if h.codexRefresh == nil {
		respondJSON(w, http.StatusOK, map[string]any{
			"polled": false,
			"reason": "the Codex poller is not running in this process",
		})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	err := h.codexRefresh.RefreshNow(ctx)
	if err != nil {
		respondJSON(w, http.StatusBadGateway, map[string]any{
			"polled": false,
			"reason": "Codex poll failed",
		})
		return
	}
	if h.responses != nil {
		h.responses.notePoll("codex")
	}
	respondJSON(w, http.StatusOK, map[string]any{
		"requested": true,
		"reason":    "the Codex poller was asked to fetch now; last updated changes when that fetch is stored",
	})
}

// Manual costs are percentage points of *different* windows. Session history
// has no verified task/model-to-quota attribution; never infer a task cost from it.
func taskBudget(w map[string]agents.Reading, shortCost, weekCost *float64) string {
	unknown := false
	accepted := 0
	low := false
	for _, constraint := range []struct {
		window string
		cost   *float64
	}{{"five_hour", shortCost}, {"seven_day", weekCost}} {
		v := w[constraint.window]
		if v.State == "not_applicable" {
			continue
		}
		if v.State != "known" || !v.Fresh || v.Percent == nil || *v.Percent < 0 || *v.Percent > 100 {
			unknown = true
			continue
		}
		pct := *v.Percent
		if pct == 0 {
			return "exhausted"
		}
		if constraint.cost == nil {
			unknown = true
		} else if *constraint.cost > pct {
			return "insufficient"
		} else {
			accepted++
		}
		if pct <= 1 {
			low = true
		}
	}
	if low {
		return "low"
	}
	if unknown || accepted == 0 {
		return "unknown"
	}
	return "manualFit"
}

func (h *Handler) quotaNow(ctx context.Context, provider, quota string, taskCost *float64, now time.Time) map[string]any {
	out, _ := h.quotaNowWindow(ctx, provider, quota, taskCost, now)
	return out
}

func (h *Handler) quotaNowWindow(ctx context.Context, provider, quota string, taskCost *float64, now time.Time) (map[string]any, agents.Window) {
	out := map[string]any{
		"provider": provider,
		"verdict":  sounding.VerdictInsufficient,
		"reason":   "no local samples",
	}
	if quota == "" {
		names, err := h.store.QuotaNamesContext(ctx, provider)
		if err != nil || len(names) == 0 {
			out["reason"] = "no stored quota names for this provider"
			return out, agents.Window{}
		}
		quota = names[0]
		if slices.Contains(names, "five_hour") {
			quota = "five_hour"
		}
	}
	out["quota"] = quota
	points, err := h.store.QuotaHistoryContext(ctx, provider, quota, -1, 50)
	if err != nil {
		out["verdict"] = sounding.VerdictInsufficient
		out["reason"] = "quota history is not available for this provider"
		return out, agents.Window{}
	}
	if len(points) == 0 {
		return out, agents.Window{}
	}
	last := points[len(points)-1]
	reader := agents.StoreReader{DB: h.store, Context: ctx}
	window, err := reader.HistoryWithNamedWindows(provider, quota, points)
	if err != nil {
		// The primary observation remains valid but a failed sibling read
		// must not produce a definitive paired-window verdict.
		window.Named = nil
	}
	out["fresh"] = window.Current(now)
	out["last_updated"] = last.At.UTC().Format(time.RFC3339)
	out["age_seconds"] = int(now.Sub(last.At).Seconds())
	if !last.ResetKnown {
		out["reset"] = "unknown"
		out["verdict"] = sounding.VerdictUnknownReset
		out["reason"] = "the provider sample has no reset time"
		return out, window
	}
	out["resets_at"] = last.ResetsAt.UTC().Format(time.RFC3339)
	seconds := int(last.ResetsAt.Sub(now).Seconds())
	if !last.ResetsAt.After(now) {
		out["reset"] = "unknown"
		out["seconds_remaining"] = 0
		out["verdict"] = sounding.VerdictUnknownReset
		out["reason"] = "the stored reset time is already past"
		return out, window
	}
	out["reset"] = "known"
	out["seconds_remaining"] = seconds
	if taskCost == nil {
		out["verdict"] = "unknown"
		out["reason"] = "no task cost was given, so remaining quota cannot be compared with a task"
		return out, window
	}
	fit := window.Forecast(*taskCost, now)
	if fit.Verdict == sounding.VerdictInsufficient && fit.Reason == agents.StaleSampleReason {
		out["verdict"] = "unknown"
		out["reason"] = fit.Reason
		return out, window
	}
	fit, _ = sounding.Annotate(fit, "")
	out["verdict"] = fit.Verdict
	out["reason"] = fit.Reason
	out["confidence"] = fit.Confidence
	out["samples"] = fit.UsedSamples
	return out, window
}
