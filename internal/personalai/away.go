// SPDX-License-Identifier: AGPL-3.0-only
package personalai

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"time"

	"github.com/onllm-dev/onwatch/v2/internal/dispatchplan"
)

const (
	MaxAwayMinutes      = 1440
	MaxAwayBudgetMicros = 1000000000
)

type AwayLimits struct {
	BudgetMicros  *int64   `json:"budgetMicros"`
	ModelDraftIDs []string `json:"modelDraftIds"`
	Minutes       int      `json:"minutes"`
	MaxSteps      int      `json:"maxSteps"`
	StopOnFailure bool     `json:"stopOnFailure"`
}

type AwayStep struct {
	Step          string              `json:"step"`
	Draft         string              `json:"-"`
	DraftRevision int64               `json:"-"`
	InputHash     string              `json:"-"`
	VerifyHash    string              `json:"-"`
	Workspace     string              `json:"-"`
	Target        dispatchplan.Target `json:"-"`
	Model         string              `json:"model"`
	Status        string              `json:"status"`
	ActualModel   string              `json:"actualModel,omitempty"`
	CostMicros    *int64              `json:"costMicros"`
	Verified      bool                `json:"verified"`
	// Legacy records with verified=false lack proof of a failed verifier.
	VerificationKnown bool   `json:"verificationKnown,omitempty"`
	ReservedMicros    *int64 `json:"reservedMicros"`
}

type AwayState struct {
	PlanID          string     `json:"planId"`
	Revision        int        `json:"revision"`
	Fingerprint     string     `json:"fingerprint"`
	Status          string     `json:"status"`
	Reason          string     `json:"reason,omitempty"`
	Deadline        time.Time  `json:"deadline"`
	Limits          AwayLimits `json:"limits"`
	SpentMicros     int64      `json:"spentMicros"`
	UnsettledMicros int64      `json:"unsettledMicros"`
	StartedSteps    int        `json:"startedSteps"`
	Steps           []AwayStep `json:"steps"`
	seq             int64
}

// AwayExecutor is only implemented by an in-process trusted native host.
// Reserve must not start or send a task; it must enforce an exact independent
// cap (including no overage/fallback) through the step deadline. Estimates
// cannot be returned as leases. Start must call permit once at the send edge,
// call started only after an exact native start acknowledgement and require
// its success before returning a terminal receipt that may advance the DAG.
// An exact terminal receipt without that ACK may settle cost but cannot
// authorize progression. Honor context cancellation as a stop request and
// return only original-turn evidence.
// Release frees unused holds without initiating or retrying work.
type AwayExecutor interface {
	Reserve(context.Context, AwayStep, int64, time.Time) (AwayLease, error)
}
type AwayLease interface {
	CapMicros() int64
	Start(context.Context, func() error, func(dispatchplan.Target) error) (AwayReceipt, error)
	Release()
}
type AwayReceipt struct {
	Target         dispatchplan.Target
	VerifierDigest string
	CostMicros     *int64
	Terminal       bool
}

// Private fields are stored separately from client summaries.
type awayRecord struct {
	State  AwayState
	Frozen []awayDraft
}
type awayDraft struct {
	Draft, InputHash, VerifyHash, Workspace string
	Revision                                int64
	Target                                  dispatchplan.Target
}

func (a awayRecord) state() AwayState {
	for i, d := range a.Frozen {
		a.State.Steps[i].Draft = d.Draft
		a.State.Steps[i].DraftRevision = d.Revision
		a.State.Steps[i].InputHash = d.InputHash
		a.State.Steps[i].VerifyHash = d.VerifyHash
		a.State.Steps[i].Workspace = d.Workspace
		a.State.Steps[i].Target = d.Target
	}
	return a.State
}
func (s *Store) awayInit(ctx context.Context) error {
	_, e := s.db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS personal_ai_away_v1(
 plan TEXT PRIMARY KEY, seq INTEGER NOT NULL, revision INTEGER NOT NULL, fingerprint TEXT NOT NULL,
 status TEXT NOT NULL, body BLOB NOT NULL);
 CREATE TRIGGER IF NOT EXISTS personal_ai_away_guard_adopt_v4
 BEFORE UPDATE OF adopted ON personal_ai_plans WHEN NEW.adopted=1 AND OLD.adopted=0
 AND EXISTS (SELECT 1 FROM personal_ai_away_v1 a WHERE a.plan=OLD.id AND (a.status IN ('queued','running','stopping','stop_unconfirmed','settlement_unconfirmed') OR (a.status='completed' AND a.revision=OLD.rev)))
 BEGIN SELECT RAISE(ABORT,'away_plan_active'); END;`)
	return e
}

func (s *Store) AwayAuthorize(ctx context.Context, id string, rev int, digest string, limits AwayLimits) (AwayState, error) {
	if limits.BudgetMicros == nil || *limits.BudgetMicros < 0 || *limits.BudgetMicros > MaxAwayBudgetMicros ||
		limits.Minutes < 1 || limits.Minutes > MaxAwayMinutes || limits.MaxSteps < 1 || limits.MaxSteps > MaxSteps ||
		!limits.StopOnFailure || len(limits.ModelDraftIDs) < 1 || len(limits.ModelDraftIDs) > MaxSteps*MaxChoices {
		return AwayState{}, ErrInput
	}
	models := map[string]bool{}
	for _, m := range limits.ModelDraftIDs {
		if !draftRE.MatchString(m) || models[m] {
			return AwayState{}, ErrInput
		}
		models[m] = true
	}
	v, e := s.load(ctx, id)
	if e != nil {
		return AwayState{}, e
	}
	if v.Adopted || v.Revision != rev || v.Fingerprint != digest {
		return AwayState{}, ErrReview
	}
	if *limits.BudgetMicros > v.Policy.BudgetMicros {
		return AwayState{}, ErrBlocked
	}
	r, e := s.build(ctx, v.Blueprint, v.Policy)
	if e != nil {
		return AwayState{}, e
	}
	if fingerprint(v.ID, rev, v.Blueprint, v.Policy, r) != digest {
		return AwayState{}, ErrState
	}
	b, e := ordered(v.Blueprint, v.Policy)
	if e != nil || len(b) == 0 || len(b) != len(r.Steps) {
		return AwayState{}, ErrBlocked
	}
	now := s.now()
	a := awayRecord{State: AwayState{PlanID: id, Revision: rev, Fingerprint: digest, Status: "queued", Deadline: now.Add(time.Duration(limits.Minutes) * time.Minute), Limits: limits}}
	known := map[string]bool{}
	for _, ids := range v.Policy.Drafts {
		for _, id := range ids {
			d, err := s.src.Snapshot(ctx, id)
			if err != nil {
				return AwayState{}, err
			}
			known[d.ID] = true
		}
	}
	for m := range models {
		if !known[m] {
			return AwayState{}, ErrInput
		}
	}
	visited := map[string]bool{}
	for i, d := range r.Steps {
		if d.ID != b[i].ID || d.Selected == "" || slices.ContainsFunc(d.Reasons, func(x string) bool { return x != "paid_suggestion_only" }) {
			return AwayState{}, ErrBlocked
		}
		for _, dep := range d.DependsOn {
			if !visited[dep] {
				return AwayState{}, ErrBlocked
			}
		}
		visited[d.ID] = true
		x, e := s.src.Snapshot(ctx, d.Selected)
		if e != nil {
			return AwayState{}, e
		}
		if x.ID != d.Selected || x.Revision != d.Revision || !x.Pending || x.Queued || !x.Binding || len(x.Blocks) > 0 || !models[x.ID] ||
			!digestRE.MatchString(x.InputHash) || !digestRE.MatchString(x.VerifyHash) || x.Workspace == "" {
			return AwayState{}, ErrBlocked
		}
		a.Frozen = append(a.Frozen, awayDraft{x.ID, x.InputHash, x.VerifyHash, x.Workspace, x.Revision, x.Candidate.Target})
		a.State.Steps = append(a.State.Steps, AwayStep{Step: d.ID, Model: x.Candidate.Model, Status: "queued"})
	}
	body, e := json.Marshal(a)
	if e != nil {
		return AwayState{}, e
	}
	x, e := s.db.ExecContext(ctx, `INSERT INTO personal_ai_away_v1(plan,seq,revision,fingerprint,status,body)
 SELECT ?,1,?,?, 'queued', ? WHERE EXISTS(SELECT 1 FROM personal_ai_plans WHERE id=? AND rev=? AND digest=? AND adopted=0)
 AND (SELECT enabled FROM personal_ai_settings WHERE id=1)=1
 ON CONFLICT(plan) DO UPDATE SET seq=personal_ai_away_v1.seq+1,revision=excluded.revision,fingerprint=excluded.fingerprint,status=excluded.status,body=excluded.body
 WHERE personal_ai_away_v1.revision<excluded.revision AND personal_ai_away_v1.status IN ('stopped','completed')`, id, rev, digest, body, id, rev, digest)
	if e != nil {
		return AwayState{}, e
	}
	n, e := x.RowsAffected()
	if e != nil || n != 1 {
		return AwayState{}, ErrState
	}
	return s.awayLoad(ctx, id)
}

func (s *Store) awayLoad(ctx context.Context, id string) (AwayState, error) {
	var a awayRecord
	var seq int64
	var body []byte
	e := s.db.QueryRowContext(ctx, `SELECT seq,body FROM personal_ai_away_v1 WHERE plan=?`, id).Scan(&seq, &body)
	if errors.Is(e, sql.ErrNoRows) {
		return AwayState{PlanID: id, Status: "off"}, nil
	}
	if e != nil {
		return AwayState{}, e
	}
	if json.Unmarshal(body, &a) != nil || a.State.PlanID != id || len(a.Frozen) != len(a.State.Steps) || len(a.Frozen) == 0 {
		return AwayState{}, ErrState
	}
	v := a.state()
	v.seq = seq
	return v, nil
}

func (s *Store) awaySave(ctx context.Context, v AwayState, mustBeCurrent bool) (bool, error) {
	a := awayRecord{State: v}
	for _, p := range v.Steps {
		a.Frozen = append(a.Frozen, awayDraft{p.Draft, p.InputHash, p.VerifyHash, p.Workspace, p.DraftRevision, p.Target})
	}
	body, e := json.Marshal(a)
	if e != nil {
		return false, e
	}
	stmt := `UPDATE personal_ai_away_v1 SET seq=seq+1,status=?,body=? WHERE plan=? AND seq=?`
	args := []any{v.Status, body, v.PlanID, v.seq}
	if mustBeCurrent {
		stmt += ` AND EXISTS(SELECT 1 FROM personal_ai_plans WHERE id=? AND rev=? AND digest=? AND adopted=0) AND (SELECT enabled FROM personal_ai_settings WHERE id=1)=1`
		args = append(args, v.PlanID, v.Revision, v.Fingerprint)
	}
	x, e := s.db.ExecContext(ctx, stmt, args...)
	if e != nil {
		return false, e
	}
	n, e := x.RowsAffected()
	return n == 1, e
}
func (s *Store) awayBound(ctx context.Context, v AwayState) (bool, error) {
	var yes bool
	e := s.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM personal_ai_plans WHERE id=? AND rev=? AND digest=? AND adopted=0 AND (SELECT enabled FROM personal_ai_settings WHERE id=1)=1)`, v.PlanID, v.Revision, v.Fingerprint).Scan(&yes)
	return yes, e
}
func awayStop(v *AwayState, reason string) {
	v.Status = "stopped"
	v.Reason = reason
	for i, p := range v.Steps {
		if p.Status == "starting" || p.Status == "running" {
			v.Status = "stopping"
			v.Steps[i].Status = "stopping"
		}
		if p.Status == "queued" {
			v.Steps[i].Status = "not_started"
		}
	}
}
func (s *Store) AwayStatus(ctx context.Context, id string) (AwayState, error) {
	return s.awayStatus(ctx, id, 0, "")
}
func (s *Store) AwayRevoke(ctx context.Context, id string, rev int, digest string) (AwayState, error) {
	if rev < 1 || !digestRE.MatchString(digest) {
		return AwayState{}, ErrInput
	}
	return s.awayStatus(ctx, id, rev, digest)
}
func (s *Store) awayStatus(ctx context.Context, id string, rev int, digest string) (AwayState, error) {
	if !draftRE.MatchString(id) {
		return AwayState{}, ErrInput
	}
	for range 5 {
		v, e := s.awayLoad(ctx, id)
		if e == nil && rev != 0 && (v.Revision != rev || v.Fingerprint != digest) {
			return AwayState{}, ErrReview
		}
		if e != nil || (v.Status != "queued" && v.Status != "running") {
			return v, e
		}
		bound, e := s.awayBound(ctx, v)
		if e != nil {
			return AwayState{}, e
		}
		reason := ""
		switch {
		case rev != 0:
			reason = "revoked"
		case !bound:
			reason = "authorization_invalid"
		case !s.now().Before(v.Deadline):
			reason = "timeout"
		}
		if reason == "" {
			return v, nil
		}
		awayStop(&v, reason)
		yes, e := s.awaySave(ctx, v, false)
		if e != nil {
			return AwayState{}, e
		}
		if yes {
			return v, nil
		}
	}
	return AwayState{}, ErrState
}
