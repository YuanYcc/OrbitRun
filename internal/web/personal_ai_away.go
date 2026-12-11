// SPDX-License-Identifier: AGPL-3.0-only

package web

import (
	"context"
	"net/http"
	"time"

	"github.com/onllm-dev/onwatch/v2/internal/dispatchapp"
	"github.com/onllm-dev/onwatch/v2/internal/personalai"
)

// The request supplies scope, not execution evidence or a provider.
type personalAwayInput struct {
	BudgetMicros  *int64   `json:"budgetMicros"`
	ModelDraftIDs []string `json:"modelDraftIds"`
	MaxMinutes    int      `json:"maxMinutes"`
	MaxSteps      int      `json:"maxSteps"`
	StopOnFailure bool     `json:"stopOnFailure"`
}

type personalAwayResponse struct {
	Available bool             `json:"available"`
	Away      personalAwayView `json:"away"`
}

type personalAwayView struct {
	State          string                 `json:"state"`
	Reason         string                 `json:"reason,omitempty"`
	BudgetMicros   *int64                 `json:"budgetMicros"`
	SpentMicros    int64                  `json:"spentMicros"`
	ReservedMicros int64                  `json:"reservedMicros"`
	MaxSteps       int                    `json:"maxSteps"`
	Started        int                    `json:"started"`
	ExpiresAt      *time.Time             `json:"expiresAt,omitempty"`
	Steps          []personalAwayStepView `json:"steps"`
}

type personalAwayStepView struct {
	Step        string `json:"step"`
	Model       string `json:"model,omitempty"`
	SpentMicros *int64 `json:"spentMicros"`
	Verified    *bool  `json:"verified"`
	State       string `json:"state"`
}

func projectAway(a personalai.AwayState, available bool) personalAwayResponse {
	state := a.Status
	if state == "" {
		state = "off"
	}
	v := personalAwayView{
		State: state, Reason: a.Reason, BudgetMicros: a.Limits.BudgetMicros,
		SpentMicros: a.SpentMicros, ReservedMicros: a.UnsettledMicros,
		MaxSteps: a.Limits.MaxSteps, Started: a.StartedSteps,
		Steps: make([]personalAwayStepView, 0, len(a.Steps)),
	}
	if !a.Deadline.IsZero() {
		v.ExpiresAt = &a.Deadline
	}
	running := false
	for _, s := range a.Steps {
		running = running || s.Status == "running"
		var verified *bool
		if s.Verified || s.CostMicros != nil && s.Status == "failed" {
			passed := s.Verified
			verified = &passed
		}
		v.Steps = append(v.Steps, personalAwayStepView{
			Step: s.Step, Model: safeLabel(s.ActualModel), SpentMicros: s.CostMicros,
			Verified: verified, State: s.Status,
		})
	}
	// A durable claim or a prepared native pipe is not an execution ACK.
	if v.State == "running" && !running {
		v.State = "starting"
	}
	return personalAwayResponse{Available: available, Away: v}
}

func (h *Handler) personalAway(ctx context.Context, s *personalai.Store, resolver dispatchapp.Resolver, in personalInput) (personalAwayResponse, error) {
	// Stock metadata-only resolvers do not implement this. Neither a request,
	// AI output, nor the presence of an authenticated CLI can install a host.
	executor, available := resolver.(personalai.AwayExecutor)
	switch in.Action {
	case "away-status":
		a, e := s.AwayStatus(ctx, in.ID)
		v := projectAway(a, available)
		if _, owns := h.personalAwayWorkers.Load(in.ID); !owns && (v.Away.State == "running" || v.Away.State == "starting") {
			v.Away.State = "stop_unconfirmed"
			v.Away.Reason = "runner_not_observed"
		}
		return v, e
	case "away-revoke":
		a, e := s.AwayRevoke(ctx, in.ID, in.Revision, in.Fingerprint)
		return projectAway(a, available), e
	}
	if !available {
		return personalAwayResponse{}, personalai.ErrBlocked
	}
	// Separate connection; the runner must outlive this HTTP request and the
	// page, but never the previously approved deadline.
	db, e := h.openDispatchDB()
	if e != nil {
		return personalAwayResponse{}, e
	}
	svc, e := dispatchapp.New(ctx, db, resolver)
	if e != nil {
		db.Close()
		return personalAwayResponse{}, e
	}
	runStore, e := personalai.New(ctx, db, planSource{svc}, svc)
	if e != nil {
		db.Close()
		return personalAwayResponse{}, e
	}
	g := in.Away
	a, e := s.AwayAuthorize(ctx, in.ID, in.Revision, in.Fingerprint, personalai.AwayLimits{
		BudgetMicros: g.BudgetMicros, ModelDraftIDs: g.ModelDraftIDs,
		Minutes: g.MaxMinutes, MaxSteps: g.MaxSteps, StopOnFailure: g.StopOnFailure,
	})
	if e != nil {
		db.Close()
		return personalAwayResponse{}, e
	}
	worker := new(int)
	h.personalAwayWorkers.Store(in.ID, worker)
	go func() {
		defer h.personalAwayWorkers.CompareAndDelete(in.ID, worker)
		defer db.Close()
		life, cancel := context.WithDeadline(context.Background(), a.Deadline)
		defer cancel()
		// All observable outcomes live in the durable ledger; no prompts,
		// provider results, credentials, or raw errors are logged here.
		_, _ = runStore.AwayRun(life, in.ID, executor)
	}()
	return projectAway(a, available), nil
}

// The desktop-wide indicator exposes only whether a locally owned worker has
// acknowledged a native start. It never reports a stale run after restart.
func (h *Handler) personalAwayOverview(w http.ResponseWriter, r *http.Request) {
	var ids []string
	h.personalAwayWorkers.Range(func(k, _ any) bool {
		ids = append(ids, k.(string))
		return true
	})
	running := false
	if len(ids) != 0 {
		db, err := h.openDispatchDB()
		if err != nil {
			respondError(w, 503, "storage_unavailable")
			return
		}
		defer db.Close()
		var resolver dispatchapp.Resolver
		if n := h.dispatchNative.Load(); n != nil {
			resolver = n.resolver
		}
		svc, err := dispatchapp.New(r.Context(), db, resolver)
		if err != nil {
			respondError(w, 503, "storage_unavailable")
			return
		}
		s, err := personalai.New(r.Context(), db, planSource{svc}, svc)
		if err != nil {
			respondError(w, 503, "storage_unavailable")
			return
		}
		for _, id := range ids {
			a, e := s.AwayStatus(r.Context(), id)
			_, owns := h.personalAwayWorkers.Load(id)
			if e == nil && owns && projectAway(a, true).Away.State == "running" {
				running = true
				break
			}
		}
	}
	respondJSON(w, 200, map[string]bool{"running": running})
}
