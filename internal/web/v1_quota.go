package web

import (
	"context"
	"github.com/onllm-dev/onwatch/v2/internal/agents"
	"math"
	"net/http"
	"strconv"
	"time"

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

// QuotaNow is the v1 summary: reset countdown, last stored sample, and whether
// a task cost fits. Missing data is unknown.
func (h *Handler) QuotaNow(w http.ResponseWriter, r *http.Request) {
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
	var taskCost *float64
	if raw := r.URL.Query().Get("task_cost"); raw != "" {
		v, err := strconv.ParseFloat(raw, 64)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) || v < 0 || v > 100 {
			respondJSON(w, http.StatusBadRequest, map[string]any{"reason": "task_cost must be a number"})
			return
		}
		taskCost = &v
	}
	var weeklyCost *float64
	if raw := r.URL.Query().Get("weekly_cost"); raw != "" {
		v, e := strconv.ParseFloat(raw, 64)
		if e != nil || math.IsNaN(v) || math.IsInf(v, 0) || v < 0 || v > 100 {
			respondError(w, 400, "weekly_cost must be 0–100 percentage points")
			return
		}
		weeklyCost = &v
	}
	now := time.Now().UTC()
	body := h.quotaNow(provider, quota, taskCost, now)
	body["task_estimate"] = "unknown"
	if provider == "codex" || provider == "anthropic" {
		reader := agents.StoreReader{DB: h.store}
		primary, err := reader.Window(provider)
		if err == nil {
			body["task_estimate"] = taskBudget(reader.NamedWindows(provider, primary, now), taskCost, weeklyCost)
		}
	}
	respondJSON(w, http.StatusOK, body)
}

// RefreshCodex asks the running Codex poller to fetch now.
func (h *Handler) RefreshCodex(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST required", http.StatusMethodNotAllowed)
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

func (h *Handler) quotaNow(provider, quota string, taskCost *float64, now time.Time) map[string]any {
	out := map[string]any{
		"provider": provider,
		"verdict":  sounding.VerdictInsufficient,
		"reason":   "no local samples",
	}
	if quota == "" {
		names, err := h.store.QuotaNames(provider)
		if err != nil || len(names) == 0 {
			out["reason"] = "no stored quota names for this provider"
			return out
		}
		quota = names[0]
	}
	out["quota"] = quota
	points, err := h.store.QuotaHistory(provider, quota, -1, 50)
	if err != nil {
		out["verdict"] = sounding.VerdictInsufficient
		out["reason"] = "quota history is not available for this provider"
		return out
	}
	if len(points) == 0 {
		return out
	}
	last := points[len(points)-1]
	out["last_updated"] = last.At.UTC().Format(time.RFC3339)
	out["age_seconds"] = int(now.Sub(last.At).Seconds())
	if !last.ResetKnown {
		out["reset"] = "unknown"
		out["verdict"] = sounding.VerdictUnknownReset
		out["reason"] = "the provider sample has no reset time"
		return out
	}
	out["resets_at"] = last.ResetsAt.UTC().Format(time.RFC3339)
	seconds := int(last.ResetsAt.Sub(now).Seconds())
	if seconds < 0 {
		out["reset"] = "unknown"
		out["seconds_remaining"] = 0
		out["verdict"] = sounding.VerdictUnknownReset
		out["reason"] = "the stored reset time is already past"
		return out
	}
	out["reset"] = "known"
	out["seconds_remaining"] = seconds
	if taskCost == nil {
		out["verdict"] = "unknown"
		out["reason"] = "no task cost was given, so remaining quota cannot be compared with a task"
		return out
	}
	if last.At.IsZero() || last.At.After(now) || now.Sub(last.At) > 15*time.Minute {
		out["verdict"] = "unknown"
		out["reason"] = "stale sample"
		return out
	}
	samples := make([]sounding.Sample, 0, len(points))
	for _, p := range points {
		if p.AccountID != last.AccountID || !p.ResetKnown || !p.ResetsAt.Equal(last.ResetsAt) || p.At.After(now) || math.IsNaN(p.Utilization) || p.Utilization < 0 || p.Utilization > 100 {
			continue
		}
		samples = append(samples, sounding.Sample{At: p.At, Used: p.Utilization, Limit: 100})
	}
	fit := sounding.Fit(samples, *taskCost, now, last.ResetsAt)
	fit, _ = sounding.Annotate(fit, "")
	out["verdict"] = fit.Verdict
	out["reason"] = fit.Reason
	out["confidence"] = fit.Confidence
	out["samples"] = fit.UsedSamples
	return out
}
