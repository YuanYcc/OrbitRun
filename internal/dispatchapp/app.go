// SPDX-License-Identifier: AGPL-3.0-only

// Package dispatchapp is the supervised, desktop-local native dispatch workbench.
// Input never supplies an executable, environment, quota sample or native receipt.
package dispatchapp

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/onllm-dev/onwatch/v2/internal/dispatchadapter"
	"github.com/onllm-dev/onwatch/v2/internal/dispatchflow"
	"github.com/onllm-dev/onwatch/v2/internal/dispatchplan"
	"github.com/onllm-dev/onwatch/v2/internal/dispatchqueue"
	"github.com/onllm-dev/onwatch/v2/internal/dispatchstate"
	"github.com/onllm-dev/onwatch/v2/internal/handoff"
)

var (
	ErrInput     = errors.New("invalid_dispatch_input")
	ErrBlocked   = errors.New("dispatch_blocked")
	ErrReview    = errors.New("review_required")
	ErrCapacity  = errors.New("local_task_capacity")
	ErrNoBinding = errors.New("verified execution profile unavailable")
)
var idPattern = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,95}$`)

type Choice struct {
	Platform  dispatchadapter.Platform `json:"platform"`
	Account   string                   `json:"account"`
	Model     string                   `json:"model"`
	Workspace string                   `json:"workspace"` // opaque authorization scope ID, never a filesystem path
}

func (c Choice) target() dispatchplan.Target {
	return dispatchplan.Target{Platform: string(c.Platform), Account: c.Account, Model: c.Model}
}
func (c Choice) valid() bool {
	if c.Platform != dispatchadapter.Codex && c.Platform != dispatchadapter.Claude || !idPattern.MatchString(c.Account) || !idPattern.MatchString(c.Workspace) || !idPattern.MatchString(c.Model) || !strings.ContainsAny(c.Model, "0123456789") {
		return false
	}
	for _, p := range strings.FieldsFunc(strings.ToLower(c.Model), func(ch rune) bool { return strings.ContainsRune("-_.:", ch) }) {
		if p == "latest" || p == "default" || p == "auto" || p == "inherit" {
			return false
		}
	}
	return true
}

type EvidenceView struct {
	Target        Choice                 `json:"target"`
	NativeSession string                 `json:"nativeSession"`
	Status        dispatchadapter.Status `json:"status"`
	ObservedModel string                 `json:"observedModel,omitempty"`
}
type Task struct {
	Coding       *CodingSnapshot     `json:"nativeCoding,omitempty"`
	Queue        *QueueStatus        `json:"queue,omitempty"`
	HasVerifier  bool                `json:"hasVerifier"`
	Evidence     *EvidenceView       `json:"evidence,omitempty"`
	ID           string              `json:"id"`
	Choice       Choice              `json:"choice"`
	Digest       string              `json:"inputDigest"`
	Phase        dispatchstate.Phase `json:"phase"`
	Revision     int64               `json:"revision"`
	RunID        string              `json:"runID,omitempty"`
	CheckpointID string              `json:"checkpointID,omitempty"`
}
type Readiness struct {
	Eligible bool                  `json:"eligible"`
	Reasons  []dispatchplan.Reason `json:"reasons"`
}
type Result struct {
	Task      Task      `json:"task"`
	Readiness Readiness `json:"readiness"`
}

// Profile must be created by a trusted LOCAL adapter that has positively bound the
// account, executable, isolated environment, model capability, workspace and the
// provider's full set of applicable limits. Never construct it from HTTP fields.
// A nil Resolver blocks real runs. Merely detecting a CLI is not a binding.
type Profile struct {
	// Optional, immutable attestation of this exact host-authorized Git working directory. No browser-supplied paths.
	QueueWorktree dispatchqueue.Worktree
	Blocks        []dispatchplan.Reason // required receipt-backed properties missing; never supplied by the browser
	Choice        Choice
	Binding       dispatchadapter.Binding
	Candidate     dispatchplan.Candidate
	// Explicit child environment. No implicit inheritance by this service.
	Environment []string
	// A -C/working directory or a read-only CLI flag alone does NOT confine reads,
	// inherited integrations, fallback charges or entitlements.
	WorkspaceIsolated, IncludedBillingOnly bool
}

// Resolve is a snapshot-only trusted local lookup. Inspect/GET must never trigger an outbound refresh.
type Resolver interface {
	Resolve(context.Context, Choice) (Profile, error)
}
type Service struct {
	db     *sql.DB
	states *dispatchstate.Store
	queue  *dispatchqueue.Store
	res    Resolver
}

func New(ctx context.Context, db *sql.DB, res Resolver) (*Service, error) {
	st, e := dispatchstate.NewStore(ctx, db)
	if e != nil {
		return nil, e
	}
	_, e = db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS dispatch_meta(id TEXT PRIMARY KEY, created INTEGER NOT NULL, choice BLOB NOT NULL,digest TEXT NOT NULL); CREATE TABLE IF NOT EXISTS dispatch_capacity(platform TEXT NOT NULL,account TEXT NOT NULL,run TEXT NOT NULL,finished_at INTEGER,PRIMARY KEY(platform,account)); CREATE TABLE IF NOT EXISTS dispatch_verifiers(task TEXT PRIMARY KEY,digest TEXT NOT NULL); CREATE TABLE IF NOT EXISTS dispatch_native_receipts(run TEXT PRIMARY KEY, task TEXT NOT NULL, target BLOB NOT NULL, receipt BLOB NOT NULL, start_receipt TEXT NOT NULL);`+codingSchema)
	if e != nil {
		return nil, e
	}
	queue, e := dispatchqueue.New(ctx, db, defaultQueueSlots)
	if e != nil {
		return nil, e
	}
	return &Service{db: db, states: st, queue: queue, res: res}, nil
}
func token() (string, error) {
	var b [16]byte
	_, e := rand.Read(b[:])
	return hex.EncodeToString(b[:]), e
}
func textValid(s string) bool {
	return len(s) <= 16384 && len(strings.TrimSpace(s)) > 0 && utf8.ValidString(s) && !handoff.ContainsSecret(s) && strings.IndexFunc(s, func(r rune) bool { return unicode.IsControl(r) && r != '\n' && r != '\r' && r != '\t' }) < 0
}
func (s *Service) Create(ctx context.Context, c Choice, prompt, expectedDigest string) (Task, error) {
	if expectedDigest != "" {
		d, e := hex.DecodeString(expectedDigest)
		if e != nil || len(d) != 32 || strings.ToLower(expectedDigest) != expectedDigest {
			return Task{}, ErrInput
		}
	}
	if !c.valid() || !textValid(prompt) {
		return Task{}, ErrInput
	}
	id, e := token()
	if e != nil {
		return Task{}, e
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return Task{}, e
	}
	defer tx.Rollback()
	var n int
	if e = tx.QueryRowContext(ctx, "SELECT count(*) FROM dispatch_meta").Scan(&n); e != nil {
		return Task{}, e
	}
	if n >= 2048 {
		return Task{}, ErrCapacity
	}
	digest := dispatchadapter.TextDigest(prompt)
	data, _ := json.Marshal(c)
	if _, e = tx.ExecContext(ctx, "INSERT INTO dispatch_meta VALUES(?,?,?,?)", id, time.Now().UnixNano(), data, digest); e != nil {
		return Task{}, e
	}
	// Same transaction as metadata: every remotely visible list item has a durable initial state.
	if e = s.states.CreateIn(ctx, tx, id); e != nil {
		return Task{}, e
	}
	if expectedDigest != "" {
		if _, e = tx.ExecContext(ctx, "INSERT INTO dispatch_verifiers VALUES(?,?)", id, expectedDigest); e != nil {
			return Task{}, e
		}
	}
	if e = tx.Commit(); e != nil {
		return Task{}, e
	}
	return s.Read(ctx, id)
}
func (s *Service) Read(ctx context.Context, id string) (Task, error) {
	var c Choice
	var blob []byte
	var digest string
	if len(id) != 32 {
		return Task{}, ErrInput
	}
	if e := s.db.QueryRowContext(ctx, "SELECT choice,digest FROM dispatch_meta WHERE id=?", id).Scan(&blob, &digest); e != nil {
		return Task{}, e
	}
	if e := json.Unmarshal(blob, &c); e != nil || !c.valid() {
		return Task{}, ErrInput
	}
	st, e := s.states.Read(ctx, id)
	if e != nil {
		return Task{}, e
	}
	t := Task{ID: id, Choice: c, Digest: digest, Phase: st.Phase, Revision: st.Revision, RunID: st.RunID, CheckpointID: st.CheckpointID}
	if e := s.db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM dispatch_verifiers WHERE task=?)", id).Scan(&t.HasVerifier); e != nil {
		return Task{}, e
	}
	if t.RunID != "" {
		cr, ce := s.codingRow(ctx, id, t.RunID)
		if ce == nil {
			t.Coding = cr.project(st.LaunchReceipt)
		} else if !errors.Is(ce, sql.ErrNoRows) {
			return Task{}, ce
		}
		r, d, _, err := s.receipt(ctx, t)
		if err == nil {
			t.Evidence = &EvidenceView{Target: Choice{Platform: d.Platform, Account: d.Account, Model: d.Model, Workspace: c.Workspace}, NativeSession: r.SessionID, Status: r.Status, ObservedModel: r.ObservedModel}
		} else if !errors.Is(err, sql.ErrNoRows) {
			return Task{}, err
		}
	}
	if err := s.readQueue(ctx, &t); err != nil {
		return Task{}, err
	}
	return t, nil
}
func (s *Service) List(ctx context.Context) ([]Task, error) {
	rows, e := s.db.QueryContext(ctx, "SELECT id FROM dispatch_meta ORDER BY created DESC,id LIMIT 60")
	if e != nil {
		return nil, e
	}
	var ids []string
	for rows.Next() {
		var id string
		if e = rows.Scan(&id); e != nil {
			rows.Close()
			return nil, e
		}
		ids = append(ids, id)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return nil, e
	}
	out := make([]Task, 0, len(ids))
	for _, id := range ids {
		t, e := s.Read(ctx, id)
		if e != nil {
			return nil, e
		}
		out = append(out, t)
	}
	return out, nil
}
func blocked(code string) Readiness { return Readiness{Reasons: []dispatchplan.Reason{{Code: code}}} }
func request(c Choice) dispatchplan.Request {
	return dispatchplan.Request{AuthorizedTargets: []dispatchplan.Target{c.target()}, MaxSampleAge: 2 * time.Minute, MaxChargeMicros: 0, Capabilities: []string{"read-only-native-turn"}}
}
func (s *Service) assess(ctx context.Context, c Choice) (Profile, Readiness) {
	if s.res == nil {
		return Profile{}, blocked("account_workspace_binding_unavailable")
	}
	p, e := s.res.Resolve(ctx, c)
	if errors.Is(e, ErrNoBinding) {
		return Profile{}, blocked("account_workspace_binding_unavailable")
	}
	if e == nil && p.Choice == c && p.Candidate.Target == c.target() && len(p.Blocks) > 0 {
		return p, Readiness{Reasons: p.Blocks}
	}
	if e != nil || p.Choice != c || p.Candidate.Target != c.target() || p.Binding.Platform != c.Platform || p.Binding.Account != c.Account || len(p.Environment) == 0 || !p.WorkspaceIsolated || !p.IncludedBillingOnly || !p.Candidate.ApplicableLimitsKnown || len(p.Candidate.Windows) == 0 {
		return Profile{}, blocked("verified_binding_or_limits_missing")
	}
	evaluated := dispatchplan.Evaluate(request(c), []dispatchplan.Candidate{p.Candidate}, time.Now()).Assessments[0]
	if evaluated.Eligible && !s.capacityReady(ctx, p.Candidate) {
		return p, blocked("account_capacity_or_new_measurement_required")
	}
	return p, Readiness{evaluated.Eligible, evaluated.Reasons}
}
func (s *Service) Inspect(ctx context.Context, id string) (Result, error) {
	t, e := s.Read(ctx, id)
	if e != nil {
		return Result{}, e
	}
	p, read := s.assess(ctx, t.Choice)
	read, e = s.queueReadiness(ctx, t, p, read)
	if e != nil {
		return Result{}, e
	}
	return Result{t, read}, nil
}
func (s *Service) Cancel(ctx context.Context, id string, rev int64) (Task, error) {
	if _, e := s.queue.AdvanceTerminal(ctx, id, rev, dispatchstate.CancelBeforeLaunch, dispatchstate.Evidence{}); e != nil {
		return Task{}, e
	}
	return s.Read(ctx, id)
}

type runDriver struct {
	svc      *Service
	p        Profile
	plan     dispatchadapter.Plan
	expected dispatchflow.Launch
}

func (d *runDriver) Start(ctx context.Context, l dispatchflow.Launch) (dispatchflow.Started, error) {
	if l != d.expected || l.Target != d.p.Candidate.Target || l.RunID != d.plan.RunID() {
		return dispatchflow.Started{}, ErrReview
	}
	if e := d.svc.queue.CheckCommittedRun(ctx, l.TaskID, l.RunID, d.p.QueueWorktree, d.plan.Target().Workspace); e != nil {
		return dispatchflow.Started{}, e
	}
	got, sessionProof, e := runNative(ctx, d.plan, d.p.Environment)
	if e != nil {
		return dispatchflow.Started{}, e
	}
	blob, _ := json.Marshal(got)
	target, _ := json.Marshal(d.plan.Target())
	// A returned/received CLI turn is not verified task completion. Persist its
	// safe evidence before telling the flow an invocation took place.
	save, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
	defer cancel()
	tx, e := d.svc.db.BeginTx(save, nil)
	if e != nil {
		return dispatchflow.Started{}, e
	}
	defer tx.Rollback()
	if _, e = tx.ExecContext(save, "INSERT INTO dispatch_native_receipts VALUES(?,?,?,?,?)", l.RunID, l.TaskID, target, blob, sessionProof); e != nil {
		return dispatchflow.Started{}, e
	}
	if e = finishSharedAccount(save, tx, l.Target, l.RunID, time.Now()); e != nil {
		return dispatchflow.Started{}, e
	}
	if e = tx.Commit(); e != nil {
		return dispatchflow.Started{}, e
	}
	return dispatchflow.Started{RunID: l.RunID, Target: l.Target, Receipt: sessionProof}, nil
}

// Confirm is deliberately synchronous and bounded. Store reserves before any child
// launch. Retrying a stale browser revision cannot spend a second turn.
func (s *Service) Confirm(ctx context.Context, id string, rev int64, c Choice, prompt string, ack bool) (Result, error) {
	t, e := s.Read(ctx, id)
	if e != nil {
		return Result{}, e
	}
	if t.Revision != rev {
		return Result{}, dispatchstate.ErrRevision
	}
	if !ack || c != t.Choice || !textValid(prompt) || dispatchadapter.TextDigest(prompt) != t.Digest {
		return Result{}, ErrReview
	}
	if t.Phase != dispatchstate.Pending && t.Phase != dispatchstate.Planning && t.Phase != dispatchstate.Assigned {
		return Result{}, dispatchstate.ErrTransition
	}
	return s.launch(ctx, t, t.Choice, prompt, dispatchadapter.New, dispatchadapter.Session{}, nil)
}
func (s *Service) launch(ctx context.Context, t Task, c Choice, text string, mode dispatchadapter.Mode, prior dispatchadapter.Session, exp *dispatchadapter.ReviewedExport) (Result, error) {
	now := time.Now()
	profile, readiness := s.assess(ctx, c)
	readiness, checkErr := s.queueReadiness(ctx, t, profile, readiness)
	if checkErr != nil {
		return Result{}, checkErr
	}
	if !readiness.Eligible {
		return s.rejectExplicit(ctx, t, readiness)
	}
	if mode != dispatchadapter.New && prior.Target.Workspace != profile.Binding.Workspace {
		return Result{}, ErrReview
	}
	rid, e := token()
	if e != nil {
		return Result{}, e
	}
	gid, e := token()
	if e != nil {
		return Result{}, e
	}
	native := dispatchadapter.Target{Platform: c.Platform, Account: c.Account, Model: c.Model, Workspace: profile.Binding.Workspace}
	r := dispatchadapter.Request{RunID: rid, GrantID: gid, BindingID: profile.Binding.ID, Mode: mode, Target: native, Text: text}
	if mode == dispatchadapter.Resume {
		r.Prior = prior
		profile.Binding.ClosedSessions = []dispatchadapter.Session{prior}
	}
	if mode == dispatchadapter.Handoff {
		r.Source = prior
		r.ReviewID = exp.ID
	}
	expires := now.Add(30 * time.Second)
	grant := dispatchadapter.Grant{ID: gid, RunID: rid, Digest: dispatchadapter.Commitment(r), ExpiresAt: expires, Export: exp}
	plan, e := dispatchadapter.Prepare(profile.Binding, grant, r, now)
	if e != nil {
		return Result{t, blocked("installed_profile_mismatch")}, ErrBlocked
	}
	apply := func(ev dispatchstate.Event) error {
		st, e := s.states.Apply(ctx, t.ID, t.Revision, ev, dispatchstate.Evidence{})
		if e == nil {
			t.Revision, t.Phase = st.Revision, st.Phase
		}
		return e
	}
	if t.Phase == dispatchstate.Pending {
		if e = apply(dispatchstate.Plan); e != nil {
			return Result{}, e
		}
	}
	if t.Phase == dispatchstate.Planning {
		if e = apply(dispatchstate.Assign); e != nil {
			return Result{}, e
		}
	}
	permit := dispatchflow.Permit{TaskID: t.ID, WorkspaceID: c.Workspace, Target: c.target(), ExpiresAt: expires, AllowStart: true, AllowHandoff: mode != dispatchadapter.New}
	l := dispatchflow.Launch{TaskID: t.ID, WorkspaceID: c.Workspace, RunID: rid, Target: c.target(), CheckpointID: t.CheckpointID, Resume: t.CheckpointID != ""}
	flow := dispatchflow.Flow{State: &capacityState{s: s, c: profile.Candidate, w: profile.QueueWorktree, dir: profile.Binding.Workspace}, Driver: &runDriver{s, profile, plan, l}}
	_, e = flow.Start(ctx, time.Now(), request(c), []dispatchplan.Candidate{profile.Candidate}, permit, t.ID, c.Workspace, rid, t.Revision, false, t.CheckpointID)
	if code := queueReason(e); code != "" {
		current, re := s.Read(ctx, t.ID)
		if re != nil {
			return Result{}, re
		}
		return Result{current, blocked(code)}, ErrBlocked
	}
	if errors.Is(e, errCapacityHeld) {
		current, re := s.Read(ctx, t.ID)
		if re != nil {
			return Result{}, re
		}
		return Result{current, blocked("account_capacity_or_new_measurement_required")}, ErrBlocked
	}
	if e != nil {
		return Result{}, e
	}
	save, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
	defer cancel()
	task, e := s.Reconcile(save, t.ID)
	return Result{task, readiness}, e
}
func (s *Service) receipt(ctx context.Context, t Task) (dispatchadapter.Receipt, dispatchadapter.Target, string, error) {
	var result dispatchadapter.Receipt
	var dest dispatchadapter.Target
	var b, c []byte
	var start string
	e := s.db.QueryRowContext(ctx, "SELECT receipt,target,start_receipt FROM dispatch_native_receipts WHERE run=? AND task=?", t.RunID, t.ID).Scan(&b, &c, &start)
	if e != nil {
		return result, dest, "", e
	}
	if json.Unmarshal(b, &result) != nil || json.Unmarshal(c, &dest) != nil || result.RunID != t.RunID || result.Platform != dest.Platform || !result.NativeSessionObserved || len(result.EvidenceID) != 64 || len(start) != 64 {
		return result, dest, "", dispatchadapter.ErrEvidence
	}
	return result, dest, start, nil
}

// Reconcile only uses terminal evidence from the reserved process; never starts it.
func (s *Service) Reconcile(ctx context.Context, id string) (Task, error) {
	t, e := s.Read(ctx, id)
	if e != nil {
		return Task{}, e
	}
	if t.Phase != dispatchstate.Starting && t.Phase != dispatchstate.Resuming && t.Phase != dispatchstate.Running && t.Phase != dispatchstate.NeedsEvidence {
		return t, nil
	}
	r, _, start, e := s.receipt(ctx, t)
	if e != nil {
		return t, dispatchflow.ErrUncertain
	}
	ev := dispatchstate.Evidence{RunID: t.RunID, Receipt: start}
	if t.Phase == dispatchstate.Starting || t.Phase == dispatchstate.Resuming {
		st, e := s.states.Apply(ctx, id, t.Revision, dispatchstate.ConfirmStarted, ev)
		if e != nil {
			return Task{}, e
		}
		t.Revision = st.Revision
	}
	ev.Receipt = r.EvidenceID
	action := dispatchstate.ConfirmExit
	if r.Status == dispatchadapter.NativeFailure {
		action = dispatchstate.ConfirmNativeFailure
	} else if r.Status != dispatchadapter.NativeTurnFinished {
		return t, dispatchflow.ErrUncertain
	}
	if action == dispatchstate.ConfirmNativeFailure {
		_, e = s.queue.AdvanceTerminal(ctx, id, t.Revision, action, ev)
	} else {
		_, e = s.states.Apply(ctx, id, t.Revision, action, ev)
	}
	if e != nil {
		return Task{}, e
	}
	return s.Read(ctx, id)
}

// Checkpoint records an already observed completed TURN, not a fabricated running-process stop.
func (s *Service) Checkpoint(ctx context.Context, id string, rev int64) (Task, error) {
	t, e := s.Read(ctx, id)
	if e != nil {
		return Task{}, e
	}
	if t.Revision != rev {
		return Task{}, dispatchstate.ErrRevision
	}
	if t.Phase != dispatchstate.Verifying {
		return Task{}, dispatchstate.ErrTransition
	}
	r, _, _, e := s.receipt(ctx, t)
	if e != nil || r.Status != dispatchadapter.NativeTurnFinished {
		return Task{}, dispatchflow.ErrUncertain
	}
	cp, e := token()
	if e != nil {
		return Task{}, e
	}
	if _, e = s.states.Apply(ctx, id, rev, dispatchstate.CheckpointAfterExit, dispatchstate.Evidence{RunID: t.RunID, CheckpointID: cp, Receipt: r.EvidenceID}); e != nil {
		return Task{}, e
	}
	return s.Read(ctx, id)
}

// Continue accepts only an already-checkpointed native turn. Same-target mode pins the
// native session; cross-target mode sends only exact, user-reviewed text to a new session.
func (s *Service) Continue(ctx context.Context, id string, rev int64, c Choice, prompt string, ack bool) (Result, error) {
	t, e := s.Read(ctx, id)
	if e != nil {
		return Result{}, e
	}
	if t.Revision != rev {
		return Result{}, dispatchstate.ErrRevision
	}
	if !ack || !textValid(prompt) || !c.valid() || c.Workspace != t.Choice.Workspace {
		return Result{}, ErrReview
	}
	if t.Phase != dispatchstate.Paused || t.CheckpointID == "" {
		return Result{}, dispatchstate.ErrTransition
	}
	r, dest, _, e := s.receipt(ctx, t)
	if e != nil || r.Status != dispatchadapter.NativeTurnFinished {
		return Result{}, dispatchflow.ErrUncertain
	}
	prior := dispatchadapter.Session{Target: dest, ID: r.SessionID}
	if c.Platform == dest.Platform && c.Account == dest.Account && c.Model == dest.Model {
		return s.launch(ctx, t, c, prompt, dispatchadapter.Resume, prior, nil)
	}
	if c.Platform == dest.Platform && c.Account != dest.Account {
		return Result{}, ErrReview
	} // never permit subscription account rotation
	p, assess := s.assess(ctx, c)
	if !assess.Eligible {
		return s.rejectExplicit(ctx, t, assess)
	}
	reviewID, e := token()
	if e != nil {
		return Result{}, e
	}
	ex := &dispatchadapter.ReviewedExport{ID: reviewID, CheckpointID: t.CheckpointID, TextDigest: dispatchadapter.TextDigest(prompt), Source: prior, Destination: dispatchadapter.Target{Platform: c.Platform, Account: c.Account, Model: c.Model, Workspace: p.Binding.Workspace}}
	return s.launch(ctx, t, c, prompt, dispatchadapter.Handoff, prior, ex)
}

// Verify checks only an explicit exact-reply acceptance criterion committed before first execution.
// It never treats process exit, nonempty prose, or a user-provided "pass" as task verification.
func (s *Service) Verify(ctx context.Context, id string, rev int64) (Task, error) {
	t, e := s.Read(ctx, id)
	if e != nil {
		return Task{}, e
	}
	if t.Revision != rev {
		return Task{}, dispatchstate.ErrRevision
	}
	if t.Phase != dispatchstate.Verifying || !t.HasVerifier {
		return Task{}, dispatchstate.ErrTransition
	}
	var expected string
	if e = s.db.QueryRowContext(ctx, "SELECT digest FROM dispatch_verifiers WHERE task=?", id).Scan(&expected); e != nil {
		return Task{}, e
	}
	r, _, _, e := s.receipt(ctx, t)
	if e != nil || r.Status != dispatchadapter.NativeTurnFinished || len(r.OutputDigest) != 64 {
		return Task{}, dispatchflow.ErrUncertain
	}
	event := dispatchstate.FailVerification
	if r.OutputDigest == expected {
		event = dispatchstate.PassVerification
	}
	if _, e = s.queue.AdvanceTerminal(ctx, id, rev, event, dispatchstate.Evidence{RunID: t.RunID, Receipt: dispatchadapter.TextDigest("reply-digest:" + r.EvidenceID + ":" + expected + ":" + r.OutputDigest)}); e != nil {
		return Task{}, e
	}
	return s.Read(ctx, id)
}
