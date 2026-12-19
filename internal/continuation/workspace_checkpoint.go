// SPDX-License-Identifier: AGPL-3.0-only
package continuation

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"github.com/onllm-dev/onwatch/v2/internal/handoff"
)

// WorkNotes are operator reports, not verified claims from a provider, command
// results, permission grants, or inputs to another model. [] means none reported.
type WorkNotes struct {
	Acceptance  []string `json:"acceptance"`
	CurrentGoal string   `json:"currentGoal"`
	Results     []string `json:"results"`
	Pending     []string `json:"pending"`
	Tests       []string `json:"tests"`
	Issues      []string `json:"knownIssues"`
	Decisions   []string `json:"decisions"`
	Next        string   `json:"next"`
}

func (n WorkNotes) valid(p Spec) bool {
	check := func(s string) bool {
		if len(s) > 1024 {
			return false
		}
		_, e := handoff.NewManual(p.Source.label(), p.Destination.label(), s)
		return e == nil
	}
	if len(n.Acceptance) == 0 || !check(n.CurrentGoal) || !check(n.Next) {
		return false
	}
	for _, group := range [][]string{n.Acceptance, n.Results, n.Pending, n.Tests, n.Issues, n.Decisions} {
		if group == nil || len(group) > 8 {
			return false
		}
		for _, v := range group {
			if !check(v) {
				return false
			}
		}
	}
	return true
}

type WorkGrant struct {
	Role     string `json:"role"`
	Approved bool   `json:"approvedInLedger"`
	Proof    string `json:"decisionDigest,omitempty"`
}
type WorkLedger struct {
	PlanDigest         string       `json:"planDigest"`
	Epoch              int64        `json:"approvalEpoch"`
	Phase              string       `json:"phase"`
	Run                string       `json:"currentRunId,omitempty"`
	SourceReceipt      *ReceiptView `json:"sourceReceipt,omitempty"`
	DestinationReceipt *ReceiptView `json:"destinationReceipt,omitempty"`
	Grants             []WorkGrant  `json:"grants"`
	SourceCap          int64        `json:"declaredSourceCapMicros"`
	DestinationCap     int64        `json:"declaredDestinationCapMicros"`
	ExpiresAt          time.Time    `json:"expiresAt"`
	Revoked            bool         `json:"revoked"`
}

// LocalWorkCheckpoint never goes into sourceInput or the cross-provider Envelope.
type LocalWorkCheckpoint struct {
	Kind           string     `json:"kind"`
	SourceTaskID   string     `json:"linkedSourceTaskId,omitempty"`
	WorkspaceLabel string     `json:"plannedWorkspaceLabel"`
	Task           string     `json:"task"`
	Mode           string     `json:"executionMode"`
	Requirement    string     `json:"requirement"`
	PlannedSteps   []Step     `json:"planSteps"`
	Source         Target     `json:"plannedSource"`
	Destination    Target     `json:"plannedDestination"`
	Notes          WorkNotes  `json:"operatorReported"`
	Git            WorkGit    `json:"observedLocalGit"`
	Ledger         WorkLedger `json:"observedLocalLedger"`
}
type WorkSummary struct {
	Task             string `json:"task"`
	Digest           string `json:"checkpoint"`
	ChangedFiles     int    `json:"savedChangedFileCount"`
	WorkspaceMatched bool   `json:"workspaceMatched"`
	ResumeAllowed    bool   `json:"mayLaunchOrReplay"` // Always false. Neither export nor comparison is a receive grant.
	Reason           string `json:"reason"`
}
type WorkCheck struct {
	WorkSummary
	Local *LocalWorkCheckpoint `json:"privateLocalEvidence,omitempty"`
}

func (s *Service) workLedger(ctx context.Context, tx *sql.Tx, id string) (WorkLedger, Spec, error) {
	var z WorkLedger
	v, e := s.readViewIn(ctx, tx, id)
	if e != nil {
		return z, Spec{}, e
	}
	m, e := readMeta(ctx, tx, id)
	if e != nil {
		return z, Spec{}, e
	}
	p := m.spec
	out := WorkLedger{PlanDigest: hash(p), Epoch: m.epoch, Phase: v.Phase, Run: v.RunID, SourceReceipt: v.SourceReceipt, DestinationReceipt: v.DestinationReceipt, SourceCap: *p.SourceLimitMicros, DestinationCap: *p.DestinationLimitMicros, ExpiresAt: p.ExpiresAt, Revoked: m.revoked}
	for _, g := range []WorkGrant{{"source", v.SourceApproved, m.src}, {"destination", v.DestinationApproved, m.dst}, {"automatic-api", v.APIAllowed, m.api}} {
		if !g.Approved {
			g.Proof = ""
		} else {
			var d string
			e := tx.QueryRowContext(ctx, "SELECT scope FROM relay_decisions WHERE task=? AND epoch=? AND kind=?", id, m.epoch, g.Role).Scan(&d)
			if e != nil || d != g.Proof {
				return z, Spec{}, ErrUncertain
			}
		}
		out.Grants = append(out.Grants, g)
	}
	return out, p, nil
}

const localWorkKind = "orbitrun.private-work-checkpoint.v1"

func (s *Service) SaveWorkCheckpoint(ctx context.Context, id, git, dir string, notes WorkNotes) (WorkSummary, error) {
	var z WorkSummary
	// Validate the real local draft before processing any workspace.
	v, e := s.Read(ctx, id)
	if e != nil {
		return z, e
	}
	if !notes.valid(v.Plan) {
		return z, ErrInput
	}
	observed, e := captureGit(ctx, git, dir)
	if e != nil {
		return z, e
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return z, e
	}
	defer tx.Rollback()
	// First explicit local save binds this task to its physical checkout. The
	// binding and checkpoint commit together; subsequent saves cannot switch it.
	_, e = tx.ExecContext(ctx, "INSERT OR IGNORE INTO relay_workspaces(task,physical_id) VALUES(?,?)", id, observed.Identity)
	if e != nil {
		return z, e
	}
	var bound string
	if e = tx.QueryRowContext(ctx, "SELECT physical_id FROM relay_workspaces WHERE task=?", id).Scan(&bound); e != nil {
		return z, e
	}
	if bound != observed.Identity {
		return z, ErrWorkChanged
	}
	l, p, e := s.workLedger(ctx, tx, id)
	if e != nil {
		return z, e
	}
	cp := LocalWorkCheckpoint{Kind: localWorkKind, Task: id, SourceTaskID: p.SourceTaskID, WorkspaceLabel: p.Workspace, Mode: p.Mode, Requirement: p.Goal, PlannedSteps: p.Steps, Source: p.Source, Destination: p.Destination, Notes: notes, Git: observed, Ledger: l}
	data, e := json.Marshal(cp)
	if e != nil || len(data) > maxCheckpoint {
		return z, ErrInput
	}
	d := sum(data)
	var count, exists, total int
	if e = tx.QueryRowContext(ctx, "SELECT count(*),count(CASE WHEN digest=? THEN 1 END),(SELECT count(*) FROM relay_work_checkpoints) FROM relay_work_checkpoints WHERE task=?", d, id).Scan(&count, &exists, &total); e != nil {
		return z, e
	}
	if exists == 0 && (count >= 16 || total >= 1024) {
		return z, ErrBlocked
	}
	if _, e = tx.ExecContext(ctx, "INSERT OR IGNORE INTO relay_work_checkpoints(task,digest,body) VALUES(?,?,?)", id, d, data); e != nil {
		return z, e
	}
	if e = tx.Commit(); e != nil {
		return z, e
	}
	return WorkSummary{Task: id, Digest: d, ChangedFiles: len(observed.Changes), WorkspaceMatched: true, Reason: "saved_locally_not_dispatched"}, nil
}

// CheckWorkCheckpoint is a read-only local handshake. It never starts/resumes
// a process, marks receipt delivery, copies files, or runs operator-written tests.
func (s *Service) CheckWorkCheckpoint(ctx context.Context, id, d, git, dir string) (WorkCheck, error) {
	z := WorkCheck{WorkSummary: WorkSummary{Task: id, Digest: d, Reason: "checkpoint_not_verified"}}
	if !hexTask.MatchString(id) || !hex64.MatchString(d) {
		return z, ErrInput
	}
	var raw []byte
	var bound string
	e := s.db.QueryRowContext(ctx, "SELECT c.body,w.physical_id FROM relay_work_checkpoints c JOIN relay_workspaces w ON w.task=c.task WHERE c.task=? AND c.digest=?", id, d).Scan(&raw, &bound)
	if errors.Is(e, sql.ErrNoRows) {
		return z, ErrInput
	}
	if e != nil {
		return z, e
	}
	var cp LocalWorkCheckpoint
	if !canonicalDecode(raw, &cp) || sum(raw) != d || cp.Kind != localWorkKind || cp.Task != id || cp.Git.Identity != bound {
		return z, ErrUncertain
	}
	z.ChangedFiles = len(cp.Git.Changes)
	observed, e := captureGit(ctx, git, dir)
	if e != nil {
		return z, e
	}
	if hash(observed) != hash(cp.Git) {
		z.Reason = "workspace_or_content_changed"
		return z, ErrWorkChanged
	}
	tx, e := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if e != nil {
		return z, e
	}
	defer tx.Rollback()
	l, p, e := s.workLedger(ctx, tx, id)
	if e != nil {
		return z, e
	}
	if hash(l) != hash(cp.Ledger) || p.SourceTaskID != cp.SourceTaskID || p.Workspace != cp.WorkspaceLabel || p.Mode != cp.Mode || p.Goal != cp.Requirement || hash(p.Steps) != hash(cp.PlannedSteps) || p.Source != cp.Source || p.Destination != cp.Destination || !cp.Notes.valid(p) {
		z.Reason = "local_ledger_changed"
		return z, ErrWorkChanged
	}
	z.Local = &cp
	z.ChangedFiles = len(observed.Changes)
	z.WorkspaceMatched = true
	switch {
	case l.Revoked || !l.ExpiresAt.After(s.now()):
		z.Reason = "permission_revoked_or_expired_no_replay"
	case l.SourceReceipt == nil || !l.SourceReceipt.Stopped:
		z.Reason = "source_stop_unverified_no_replay"
	case cp.Mode == "fixture":
		z.Reason = "fixture_stop_only_no_provider_replay"
	default:
		z.Reason = "local_evidence_only_requires_separate_destination_handshake"
	}
	return z, nil
}
