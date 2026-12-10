// SPDX-License-Identifier: AGPL-3.0-only
package continuation

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"github.com/onllm-dev/onwatch/v2/internal/dispatchflow"
	"github.com/onllm-dev/onwatch/v2/internal/dispatchstate"
)

type Service struct {
	db     *sql.DB
	states *dispatchstate.Store
	broker Broker
	now    func() time.Time
}

func New(ctx context.Context, db *sql.DB, b Broker) (*Service, error) {
	if db == nil {
		return nil, ErrInput
	}
	st, e := dispatchstate.NewStore(ctx, db)
	if e != nil {
		return nil, e
	}
	_, e = db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS relay_plans(
 id TEXT PRIMARY KEY,spec BLOB NOT NULL,epoch INTEGER NOT NULL DEFAULT 1,
 source_grant TEXT NOT NULL DEFAULT '',destination_grant TEXT NOT NULL DEFAULT '',api_grant TEXT NOT NULL DEFAULT '',
 revoked INTEGER NOT NULL DEFAULT 0,checkpoint BLOB,checksum TEXT NOT NULL DEFAULT '',result TEXT NOT NULL DEFAULT '');
 CREATE TABLE IF NOT EXISTS relay_runs(
 task TEXT NOT NULL,role TEXT NOT NULL,run TEXT NOT NULL UNIQUE,scope BLOB NOT NULL,
 observation BLOB,stop_id TEXT NOT NULL DEFAULT '',trigger_fact BLOB,PRIMARY KEY(task,role));
 CREATE TABLE IF NOT EXISTS relay_b_source_pins(task TEXT PRIMARY KEY REFERENCES relay_plans(id), digest TEXT NOT NULL);
 CREATE TABLE IF NOT EXISTS relay_workspaces(task TEXT PRIMARY KEY REFERENCES relay_plans(id), physical_id TEXT NOT NULL);
 CREATE TABLE IF NOT EXISTS relay_work_checkpoints(task TEXT NOT NULL REFERENCES relay_workspaces(task), digest TEXT NOT NULL, body BLOB NOT NULL, PRIMARY KEY(task,digest));
 CREATE TABLE IF NOT EXISTS relay_decisions(task TEXT NOT NULL,epoch INTEGER NOT NULL,kind TEXT NOT NULL,scope TEXT NOT NULL,at INTEGER NOT NULL,PRIMARY KEY(task,epoch,kind));
 CREATE TABLE IF NOT EXISTS relay_send_fences(run TEXT PRIMARY KEY,claimed INTEGER NOT NULL DEFAULT 0);
 CREATE TABLE IF NOT EXISTS dispatch_capacity(platform TEXT NOT NULL,account TEXT NOT NULL,run TEXT NOT NULL,finished_at INTEGER,PRIMARY KEY(platform,account));`)
	if e == nil {
		_, e = db.ExecContext(ctx, b3Schema)
	}
	if e != nil {
		return nil, e
	}
	return &Service{db: db, states: st, broker: b, now: time.Now}, nil
}

type reader interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}
type meta struct {
	spec             Spec
	epoch            int64
	src, dst, api    string
	revoked          bool
	envelope         []byte
	checksum, result string
}

func readMeta(ctx context.Context, db reader, id string) (m meta, e error) {
	if len(id) != 32 || !slug.MatchString(id) {
		return m, ErrInput
	}
	var b []byte
	e = db.QueryRowContext(ctx, `SELECT spec,epoch,source_grant,destination_grant,api_grant,revoked,checkpoint,checksum,result FROM relay_plans WHERE id=?`, id).Scan(&b, &m.epoch, &m.src, &m.dst, &m.api, &m.revoked, &m.envelope, &m.checksum, &m.result)
	if e == nil && (json.Unmarshal(b, &m.spec) != nil || m.spec.validate() != nil || m.epoch < 1) {
		e = ErrInput
	}
	return
}

type runner struct {
	k       key
	proof   receipt
	stopID  string
	trigger []byte
}

func readRun(ctx context.Context, db reader, task, rid string) (r runner, e error) {
	var b, raw []byte
	e = db.QueryRowContext(ctx, "SELECT scope,observation,stop_id,trigger_fact FROM relay_runs WHERE task=? AND run=?", task, rid).Scan(&b, &raw, &r.stopID, &r.trigger)
	if e != nil {
		return
	}
	if json.Unmarshal(b, &r.k) != nil || r.k.Task != task || r.k.Run != rid {
		return r, ErrInput
	}
	if len(raw) > 0 && (json.Unmarshal(raw, &r.proof) != nil || !validateReceipt(r.proof, r.k)) {
		return r, ErrInput
	}
	return
}
func grant(id, role string, m meta) string {
	// Never let a future contract upgrade consume approval from an unbound plan.
	contract := "unbound-no-execution"
	if m.spec.Mode == "fixture" {
		contract = fixtureContract
	}
	return hash([]any{"orbitrun.relay.permission.v1", id, m.epoch, role, contract, m.spec})
}
func authorized(id string, m meta, now time.Time, api bool) error {
	if m.revoked || !m.spec.ExpiresAt.After(now) || len(m.spec.Rules.Conditions) == 0 || m.src != grant(id, "source", m) || m.dst != grant(id, "destination", m) || api && m.api != grant(id, "automatic-api", m) {
		return ErrApproval
	}
	return nil
}
func (s *Service) Draft(ctx context.Context, spec Spec) (View, error) {
	now := s.now()
	if e := spec.validate(); e != nil || !spec.ExpiresAt.After(now) || spec.ExpiresAt.Sub(now) > 24*time.Hour {
		return View{}, ErrInput
	}
	id, e := nonce()
	if e != nil {
		return View{}, e
	}
	b, _ := json.Marshal(spec)
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return View{}, e
	}
	defer tx.Rollback()
	var n int
	if e = tx.QueryRowContext(ctx, "SELECT count(*) FROM relay_plans").Scan(&n); e != nil {
		return View{}, e
	}
	if n >= 2048 {
		return View{}, ErrBlocked
	}
	if _, e = tx.ExecContext(ctx, "INSERT INTO relay_plans(id,spec) VALUES(?,?)", id, b); e != nil {
		return View{}, e
	}
	if e = s.states.CreateRelayIn(ctx, tx, id, spec.Mode == "fixture"); e != nil {
		return View{}, e
	}
	if e = tx.Commit(); e != nil {
		return View{}, e
	}
	return s.Read(ctx, id)
}
func (s *Service) Read(ctx context.Context, id string) (View, error) {
	tx, e := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if e != nil {
		return View{}, e
	}
	defer tx.Rollback()
	return s.readViewIn(ctx, tx, id)
}

func (s *Service) readViewIn(ctx context.Context, tx *sql.Tx, id string) (View, error) {
	m, e := readMeta(ctx, tx, id)
	if e != nil {
		return View{}, e
	}
	st, e := s.states.ReadIn(ctx, tx, id)
	if e != nil {
		return View{}, e
	}
	v := View{ID: id, Phase: string(st.Phase), Mode: m.spec.Mode, Plan: m.spec, SourceApproval: grant(id, "source", m), DestinationApproval: grant(id, "destination", m), APIPermission: grant(id, "automatic-api", m), CancelRequested: m.revoked, CheckpointDigest: m.checksum, ResultDigest: m.result, RunID: st.RunID}
	v.SourceApproved = !m.revoked && m.src == v.SourceApproval
	v.DestinationApproved = !m.revoked && m.dst == v.DestinationApproval
	v.APIAllowed = !m.revoked && m.api == v.APIPermission
	switch {
	case st.Phase == dispatchstate.Completed:
		v.Reason = "verified_exact_result"
	case st.Phase == dispatchstate.Cancelled:
		v.Reason = "cancelled_no_outstanding_run"
	case m.revoked:
		v.Reason = "cancel_requested_stop_requires_ack"
	case len(m.spec.Rules.Conditions) == 0:
		v.Reason = "rules_off"
	case !m.spec.ExpiresAt.After(s.now()):
		v.Reason = "permission_expired"
	case !v.SourceApproved || !v.DestinationApproved:
		v.Reason = "source_and_destination_automatic_permission_required"
	case !v.APIAllowed:
		v.Reason = "automatic_api_permission_not_granted"
	case st.Phase == dispatchstate.NeedsEvidence:
		v.Reason = "unconfirmed_do_not_replay"
	case st.Phase == dispatchstate.Verifying && m.spec.ExpectedResultSHA256 == "":
		v.Reason = "returned_no_task_verifier"
	}
	for _, role := range []string{"source", "destination"} {
		var rid string
		err := tx.QueryRowContext(ctx, "SELECT run FROM relay_runs WHERE task=? AND role=?", id, role).Scan(&rid)
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			return View{}, err
		}
		r, err := readRun(ctx, tx, id, rid)
		if err != nil {
			return View{}, err
		}
		rv := &ReceiptView{Run: rid, State: "reserved_unconfirmed"}
		if r.proof.Seq > 0 {
			rv.State = r.proof.Facts.State
			rv.Accepted = true
			rv.Stopped = r.stopID != "" && r.proof.StopID == r.stopID
			rv.Model = r.proof.Facts.Source.Model
			rv.ObservedAt = r.proof.Facts.ObservedAt
		}
		if role == "source" {
			v.SourceReceipt = rv
		} else {
			v.DestinationReceipt = rv
		}
	}
	return v, nil
}
func (s *Service) Approve(ctx context.Context, id, role, digest string) (View, error) {
	if role != "source" && role != "destination" {
		return View{}, ErrInput
	}
	return s.approve(ctx, id, role, digest)
}
func (s *Service) AllowAutoAPI(ctx context.Context, id, digest string) (View, error) {
	return s.approve(ctx, id, "automatic-api", digest)
}
func (s *Service) approve(ctx context.Context, id, role, digest string) (View, error) {
	if !hex64.MatchString(digest) {
		return View{}, ErrApproval
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return View{}, e
	}
	defer tx.Rollback()
	m, e := readMeta(ctx, tx, id)
	if e != nil {
		return View{}, e
	}
	if m.revoked || !m.spec.ExpiresAt.After(s.now()) || len(m.spec.Rules.Conditions) == 0 || grant(id, role, m) != digest {
		return View{}, ErrApproval
	}
	// A key, manual route or plan naming an unverified provider cannot issue an
	// executable automatic-API grant, even when the operator explicitly requests
	// one. A future live adapter must pin its actual contract and get fresh consent.
	if role == "automatic-api" && m.spec.Mode != "fixture" {
		tx.Rollback()
		return s.reply(ctx, id, "no_supported_provider_contract", ErrBlocked)
	}
	// No grants can be added once a run is reserved. Changing a route, cost or
	// rule requires review of a new immutable scope; edits before start bump epoch.
	col := map[string]string{"source": "source_grant", "destination": "destination_grant", "automatic-api": "api_grant"}[role]
	r, e := tx.ExecContext(ctx, "UPDATE relay_plans SET "+col+"=? WHERE id=? AND epoch=? AND revoked=0 AND NOT EXISTS(SELECT 1 FROM relay_runs WHERE task=?)", digest, id, m.epoch, id)
	if e != nil {
		return View{}, e
	}
	if n, _ := r.RowsAffected(); n != 1 {
		return View{}, ErrConflict
	}
	if _, e = tx.ExecContext(ctx, "INSERT OR IGNORE INTO relay_decisions VALUES(?,?,?,?,?)", id, m.epoch, role, digest, s.now().UnixNano()); e != nil {
		return View{}, e
	}
	if e = tx.Commit(); e != nil {
		return View{}, e
	}
	return s.Read(ctx, id)
}
func (s *Service) EditRules(ctx context.Context, id string, rules Rules) (View, error) {
	if e := rules.validate(); e != nil {
		return View{}, e
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return View{}, e
	}
	defer tx.Rollback()
	m, e := readMeta(ctx, tx, id)
	if e != nil {
		return View{}, e
	}
	prior := hash(m.spec)
	m.spec.Rules = rules
	b, _ := json.Marshal(m.spec)
	r, e := tx.ExecContext(ctx, "UPDATE relay_plans SET spec=?,epoch=epoch+1,source_grant='',destination_grant='',api_grant='' WHERE id=? AND epoch=? AND revoked=0 AND NOT EXISTS(SELECT 1 FROM relay_runs WHERE task=?)", b, id, m.epoch, id)
	if e != nil {
		return View{}, e
	}
	if n, _ := r.RowsAffected(); n != 1 {
		return View{}, ErrConflict
	}
	if _, e = tx.ExecContext(ctx, "INSERT INTO relay_decisions VALUES(?,?,?,?,?)", id, m.epoch, "edited-and-invalidated", prior, s.now().UnixNano()); e != nil {
		return View{}, e
	}
	if e = tx.Commit(); e != nil {
		return View{}, e
	}
	return s.Read(ctx, id)
}
func (s *Service) DryRun(ctx context.Context, id string, f Facts) (Preview, error) {
	m, e := readMeta(ctx, s.db, id)
	if e != nil {
		return Preview{}, e
	}
	p := judge(m.spec, f, s.now())
	p.Hypothetical = true
	return p, nil
}
func (s *Service) Preview(ctx context.Context, id string) (Preview, error) {
	m, e := readMeta(ctx, s.db, id)
	if e != nil {
		return Preview{}, e
	}
	var raw []byte
	var triggered []byte
	e = s.db.QueryRowContext(ctx, "SELECT observation,trigger_fact FROM relay_runs WHERE task=? AND role='source'", id).Scan(&raw, &triggered)
	if e == nil && len(triggered) > 0 {
		var old struct {
			Observed Facts
			Decision Preview
		}
		if json.Unmarshal(triggered, &old) != nil || !old.Decision.Matched {
			return Preview{}, ErrUncertain
		}
		old.Decision.Historical = true
		return old.Decision, nil
	}
	if e != nil && !errors.Is(e, sql.ErrNoRows) {
		return Preview{}, e
	}
	var r receipt
	if len(raw) > 0 && json.Unmarshal(raw, &r) != nil {
		return Preview{}, ErrInput
	}
	return judge(m.spec, r.Facts, s.now()), nil
}
func (s *Service) Render(ctx context.Context, id, format string) ([]byte, error) {
	m, e := readMeta(ctx, s.db, id)
	if e != nil {
		return nil, e
	}
	if len(m.envelope) == 0 || m.checksum == "" {
		return nil, ErrBlocked
	}
	env, er := ExtractEnvelope(m.envelope)
	if er != nil || env.SHA256 != m.checksum || env.Checkpoint.Source != m.spec.Source.label() || env.Checkpoint.Destination != m.spec.Destination.label() {
		return nil, ErrUncertain
	}
	return renderEnvelope(m.envelope, format)
}

// Once the controller receives two different observations for the same serial,
// or a different session under one run, neither is permission to proceed.
func (s *Service) remember(ctx context.Context, k key, new receipt) error {
	if !validateReceipt(new, k) || new.Facts.ObservedAt.After(s.now()) {
		return ErrUncertain
	}
	b, _ := json.Marshal(new)
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	cur, e := readRun(ctx, tx, k.Task, k.Run)
	if e != nil {
		return e
	}
	old := cur.proof
	if old.Seq != 0 {
		prev, _ := json.Marshal(old)
		if old.Session != new.Session || new.Seq < old.Seq || new.Seq == old.Seq && !bytes.Equal(prev, b) || old.StopID != "" && old.StopID != new.StopID || new.ChargeMicros < old.ChargeMicros || new.Facts.ObservedAt.Before(old.Facts.ObservedAt) || old.Facts.State != "running" && old.Facts.State != new.Facts.State {
			return ErrUncertain
		}
	}
	if new.StopID != "" && cur.stopID != new.StopID {
		return ErrUncertain
	}
	if _, e = tx.ExecContext(ctx, "UPDATE relay_runs SET observation=? WHERE task=? AND run=?", b, k.Task, k.Run); e != nil {
		return e
	}
	return tx.Commit()
}

type reservation struct {
	s *Service
	b binding
	k key
}

func (x reservation) Apply(ctx context.Context, id string, rev int64, event dispatchstate.Event, ev dispatchstate.Evidence) (dispatchstate.Snapshot, error) {
	if event != dispatchstate.Reserve && event != dispatchstate.ReserveResume {
		return x.s.states.Apply(ctx, id, rev, event, ev)
	}
	none := dispatchstate.Snapshot{}
	tx, e := x.s.db.BeginTx(ctx, nil)
	if e != nil {
		return none, e
	}
	defer tx.Rollback()
	m, e := readMeta(ctx, tx, id)
	if e != nil {
		return none, e
	}
	now := x.s.now()
	if e = authorized(id, m, now, x.b.API); e != nil {
		return none, e
	}
	if ok, _ := checkBinding(x.b, m.spec, x.k.Target, x.k.Cap, now); !ok {
		return none, ErrBlocked
	}
	if x.k.Role == "destination" && (m.checksum == "" || ev.CheckpointID != m.checksum || sum(m.envelope) != x.k.InputDigest) {
		return none, ErrApproval
	}
	var oldest int64
	for _, w := range x.b.Candidate.Windows {
		for _, a := range x.b.Candidate.Samples {
			if a.ID == w.ID && a.Target == x.b.Candidate.Target && (oldest == 0 || a.ObservedAt.UnixNano() < oldest) {
				oldest = a.ObservedAt.UnixNano()
			}
		}
	}
	if oldest <= 0 {
		return none, ErrBlocked
	}
	r, e := tx.ExecContext(ctx, `INSERT INTO dispatch_capacity(platform,account,run,finished_at) VALUES(?,?,?,NULL) ON CONFLICT(platform,account) DO UPDATE SET run=excluded.run,finished_at=NULL WHERE dispatch_capacity.finished_at IS NOT NULL AND dispatch_capacity.finished_at<?`, x.k.Target.Platform, x.k.Target.Account, ev.RunID, oldest)
	if e != nil {
		return none, e
	}
	if n, _ := r.RowsAffected(); n != 1 {
		return none, ErrBlocked
	}
	raw, _ := json.Marshal(x.k)
	if _, e = tx.ExecContext(ctx, "INSERT INTO relay_runs(task,role,run,scope) VALUES(?,?,?,?)", id, x.k.Role, ev.RunID, raw); e != nil {
		return none, e
	}
	if _, e = tx.ExecContext(ctx, "INSERT INTO relay_send_fences(run,claimed) VALUES(?,0)", ev.RunID); e != nil {
		return none, e
	}
	st, e := x.s.states.ApplyIn(ctx, tx, id, rev, event, ev)
	if e != nil {
		return none, e
	}
	if e = tx.Commit(); e != nil {
		return none, e
	}
	return st, nil
}

type starter struct {
	s     *Service
	b     binding
	k     key
	input []byte
}

func (x starter) Start(ctx context.Context, l dispatchflow.Launch) (dispatchflow.Started, error) {
	k := x.k
	if l.RunID != k.Run || l.TaskID != k.Task || l.Target != k.Target.t() || l.WorkspaceID != k.Workspace {
		return dispatchflow.Started{}, ErrApproval
	}
	// This transaction is the final irreversible local send decision. It is
	// serialized with Cancel across desktop processes. Earlier cancellation can
	// definitively cancel an unsubmitted reservation; later cancellation must
	// assume the committed call may already have reached the exact provider.
	tx, e := x.s.db.BeginTx(ctx, nil)
	if e != nil {
		return dispatchflow.Started{}, e
	}
	defer tx.Rollback()
	m, e := readMeta(ctx, tx, k.Task)
	if e != nil {
		return dispatchflow.Started{}, e
	}
	if e = authorized(k.Task, m, x.s.now(), x.b.API); e != nil {
		return dispatchflow.Started{}, e
	}
	if ok, _ := checkBinding(x.b, m.spec, k.Target, k.Cap, x.s.now()); !ok {
		return dispatchflow.Started{}, ErrBlocked
	}
	res, e := tx.ExecContext(ctx, "UPDATE relay_send_fences SET claimed=1 WHERE run=? AND claimed=0 AND EXISTS(SELECT 1 FROM relay_plans WHERE id=? AND revoked=0)", k.Run, k.Task)
	if e != nil {
		return dispatchflow.Started{}, e
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return dispatchflow.Started{}, ErrConflict
	}
	if e = tx.Commit(); e != nil {
		return dispatchflow.Started{}, e
	}
	r, e := x.s.broker.start(ctx, k, x.input)
	if e != nil {
		return dispatchflow.Started{}, ErrUncertain
	}
	save, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
	defer cancel()
	if e = x.s.remember(save, k, r); e != nil {
		return dispatchflow.Started{}, e
	}
	return dispatchflow.Started{RunID: k.Run, Target: k.Target.t(), Receipt: hash(r)}, nil
}
