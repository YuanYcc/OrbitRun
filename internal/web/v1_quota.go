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
	raw := r.URL.Query().Get("task_cost")
	if raw == "" {
		return nil, true
	}
	v, err := strconv.ParseFloat(raw, 64)
	if err != nil || math.IsNaN(v) || v < 0 || v > 100 {
		respondError(w, http.StatusBadRequest, "task_cost must be 0-100 percentage points")
		return nil, false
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
	body := h.quotaNow(r.Context(), provider, quota, taskCost, time.Now().UTC())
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

func (h *Handler) quotaNow(ctx context.Context, provider, quota string, taskCost *float64, now time.Time) map[string]any {
	out := map[string]any{
		"provider": provider,
		"verdict":  sounding.VerdictInsufficient,
		"reason":   "no local samples",
	}
	if quota == "" {
		names, err := h.store.QuotaNamesContext(ctx, provider)
		if err != nil || len(names) == 0 {
			out["reason"] = "no stored quota names for this provider"
			return out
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
		return out
	}
	if len(points) == 0 {
		return out
	}
	last := points[len(points)-1]
	window := agents.HistoryWindow(quota, points)
	out["fresh"] = window.Current(now)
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
	if !last.ResetsAt.After(now) {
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
	fit := window.Forecast(*taskCost, now)
	if fit.Verdict == sounding.VerdictInsufficient && fit.Reason == agents.StaleSampleReason {
		out["verdict"] = "unknown"
		out["reason"] = fit.Reason
		return out
	}
	fit, _ = sounding.Annotate(fit, "")
	out["verdict"] = fit.Verdict
	out["reason"] = fit.Reason
	out["confidence"] = fit.Confidence
	out["samples"] = fit.UsedSamples
	return out
}
