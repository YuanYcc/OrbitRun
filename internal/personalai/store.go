// SPDX-License-Identifier: AGPL-3.0-only
package personalai

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"github.com/onllm-dev/onwatch/v2/internal/dispatchqueue"
	"time"
)

type Progress struct {
	Step  string `json:"step"`
	State string `json:"state"`
}
type Source interface {
	Snapshot(context.Context, string) (Draft, error)
	// Outcome must come from the durable, precommitted-verifier state machine.
	// A nil result means no conclusive verifier evidence (including native failure).
	Outcome(context.Context, string) (phase string, verified *bool, err error)
}
type Queue interface {
	PlanIn(context.Context, *sql.Tx, []dispatchqueue.Entry) error
}
type Store struct {
	db  *sql.DB
	src Source
	q   Queue
	now func() time.Time
}
type Saved struct {
	ID          string     `json:"id"`
	Revision    int        `json:"revision"`
	Replans     int        `json:"replans"`
	Adopted     bool       `json:"adopted"`
	Offline     bool       `json:"offline"`
	Fingerprint string     `json:"fingerprint"`
	Blueprint   Blueprint  `json:"blueprint"`
	Policy      Policy     `json:"policy"`
	Report      Report     `json:"report"`
	Progress    []Progress `json:"progress,omitempty"`
}
type Summary struct {
	ID       string `json:"id"`
	Revision int    `json:"revision"`
	Adopted  bool   `json:"adopted"`
}

func New(ctx context.Context, db *sql.DB, src Source, q Queue) (*Store, error) {
	if db == nil || src == nil || q == nil {
		return nil, ErrInput
	}
	_, e := db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS personal_ai_settings(id INTEGER PRIMARY KEY CHECK(id=1),enabled INTEGER NOT NULL);
 INSERT OR IGNORE INTO personal_ai_settings VALUES(1,0);
 CREATE TABLE IF NOT EXISTS personal_ai_plans(seq INTEGER PRIMARY KEY AUTOINCREMENT,id TEXT UNIQUE NOT NULL,rev INTEGER NOT NULL,replans INTEGER NOT NULL,adopted INTEGER NOT NULL,offline INTEGER NOT NULL DEFAULT 0,digest TEXT NOT NULL,blue BLOB NOT NULL,policy BLOB NOT NULL,report BLOB NOT NULL);`)
	s := &Store{db: db, src: src, q: q, now: time.Now}
	if e == nil {
		e = s.awayInit(ctx)
	}
	return s, e
}
func (s *Store) Enabled(ctx context.Context) (on bool, e error) {
	e = s.db.QueryRowContext(ctx, "SELECT enabled FROM personal_ai_settings WHERE id=1").Scan(&on)
	return
}
func (s *Store) SetEnabled(ctx context.Context, on bool) error {
	_, e := s.db.ExecContext(ctx, "UPDATE personal_ai_settings SET enabled=? WHERE id=1", on)
	return e
}
func (s *Store) check(ctx context.Context) error {
	on, e := s.Enabled(ctx)
	if e != nil {
		return e
	}
	if !on {
		return ErrOff
	}
	return nil
}
func (s *Store) List(ctx context.Context) ([]Summary, error) {
	if e := s.check(ctx); e != nil {
		return nil, e
	}
	rows, e := s.db.QueryContext(ctx, `SELECT id,rev,adopted FROM personal_ai_plans WHERE (SELECT enabled FROM personal_ai_settings WHERE id=1)=1 ORDER BY seq DESC LIMIT 64`)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []Summary{}
	for rows.Next() {
		var x Summary
		if e = rows.Scan(&x.ID, &x.Revision, &x.Adopted); e != nil {
			return nil, e
		}
		out = append(out, x)
	}
	return out, rows.Err()
}
func (s *Store) build(ctx context.Context, b Blueprint, p Policy) (Report, error) {
	if e := s.check(ctx); e != nil {
		return Report{}, e
	}
	if _, e := ordered(b, p); e != nil {
		return Report{}, e
	}
	drafts := map[string]Draft{}
	for _, vs := range p.Drafts {
		for _, id := range vs {
			d, e := s.src.Snapshot(ctx, id)
			if errors.Is(e, sql.ErrNoRows) {
				return Report{}, ErrInput
			}
			if e != nil {
				return Report{}, e
			}
			drafts[id] = d
		}
	}
	return Evaluate(b, p, drafts, s.now())
}
func (s *Store) Create(ctx context.Context, b Blueprint, p Policy) (Saved, error) {
	r, e := s.build(ctx, b, p)
	if e != nil {
		return Saved{}, e
	}
	var token [16]byte
	if _, e = rand.Read(token[:]); e != nil {
		return Saved{}, e
	}
	v := Saved{ID: hex.EncodeToString(token[:]), Revision: 1, Blueprint: b, Policy: p, Report: r}
	v.Fingerprint = fingerprint(v.ID, v.Revision, b, p, r)
	bb, _ := json.Marshal(b)
	pp, _ := json.Marshal(p)
	rr, _ := json.Marshal(r)
	x, e := s.db.ExecContext(ctx, `INSERT INTO personal_ai_plans(id,rev,replans,adopted,digest,blue,policy,report) SELECT ?,1,0,0,?,?,?,? WHERE (SELECT enabled FROM personal_ai_settings WHERE id=1)=1 AND (SELECT count(*) FROM personal_ai_plans)<?`, v.ID, v.Fingerprint, bb, pp, rr, MaxPlans)
	if e != nil {
		return Saved{}, e
	}
	n, e := x.RowsAffected()
	if e != nil {
		return Saved{}, e
	}
	if n != 1 {
		return Saved{}, ErrLimit
	}
	return v, nil
}
func (s *Store) load(ctx context.Context, id string) (Saved, error) {
	if !draftRE.MatchString(id) {
		return Saved{}, ErrInput
	}
	if e := s.check(ctx); e != nil {
		return Saved{}, e
	}
	var v Saved
	var b, p, r []byte
	v.ID = id
	e := s.db.QueryRowContext(ctx, `SELECT rev,replans,adopted,offline,digest,blue,policy,report FROM personal_ai_plans WHERE id=? AND (SELECT enabled FROM personal_ai_settings WHERE id=1)=1`, id).Scan(&v.Revision, &v.Replans, &v.Adopted, &v.Offline, &v.Fingerprint, &b, &p, &r)
	if e != nil {
		return Saved{}, e
	}
	if json.Unmarshal(b, &v.Blueprint) != nil || json.Unmarshal(p, &v.Policy) != nil || json.Unmarshal(r, &v.Report) != nil {
		return Saved{}, ErrState
	}
	return v, nil
}
func (s *Store) Read(ctx context.Context, id string) (Saved, error) {
	v, e := s.load(ctx, id)
	if e != nil || !v.Adopted {
		return v, e
	}
	for _, d := range v.Report.Steps {
		selected := d.Selected
		if v.Offline {
			selected = d.Manual
		}
		phase, verified, e := s.src.Outcome(ctx, selected)
		if e != nil {
			return Saved{}, e
		}
		state := "evidence_required"
		switch phase {
		case "pending", "planning", "assigned":
			state = "pending"
		case "paused":
			state = "paused"
		case "waiting-for-quota":
			state = "waiting_quota"
		case "waiting-for-approval":
			state = "waiting_approval"
		case "handoff":
			state = "handoff_pending"
		case "completed":
			if verified != nil && *verified {
				state = "verified"
			} else {
				state = "evidence_required"
			}
		case "failed", "cancelled":
			state = "stopped"
		case "needs-evidence", "verifying":
			state = "evidence_required"
		case "running", "starting", "resuming":
			state = "in_progress"
		}
		v.Progress = append(v.Progress, Progress{d.ID, state})
	}
	return v, nil
}
func (s *Store) Replan(ctx context.Context, id string, rev int) (Saved, error) {
	v, e := s.load(ctx, id)
	if e != nil {
		return Saved{}, e
	}
	if v.Adopted || v.Revision != rev {
		return Saved{}, ErrState
	}
	if v.Replans >= MaxReplans {
		return Saved{}, ErrLimit
	}
	r, e := s.build(ctx, v.Blueprint, v.Policy)
	if e != nil {
		return Saved{}, e
	}
	v.Revision++
	v.Replans++
	v.Report = r
	v.Fingerprint = fingerprint(v.ID, v.Revision, v.Blueprint, v.Policy, r)
	rr, _ := json.Marshal(r)
	x, e := s.db.ExecContext(ctx, `UPDATE personal_ai_plans SET rev=rev+1,replans=replans+1,digest=?,report=? WHERE id=? AND rev=? AND adopted=0 AND replans<? AND (SELECT enabled FROM personal_ai_settings WHERE id=1)=1`, v.Fingerprint, rr, id, rev, MaxReplans)
	if e != nil {
		return Saved{}, e
	}
	n, e := x.RowsAffected()
	if e != nil {
		return Saved{}, e
	}
	if n != 1 {
		return Saved{}, ErrState
	}
	return v, nil
}

// Adopt re-evaluates the chosen drafts against current host snapshots. The
// reviewed result and the non-running queue DAG are committed together. Even
// successful adoption leaves every node unbound and without execution grants.
func (s *Store) Adopt(ctx context.Context, id string, rev int, digest string, offline bool) (Saved, error) {
	v, e := s.load(ctx, id)
	if e != nil {
		return Saved{}, e
	}
	if v.Revision != rev || v.Adopted {
		return Saved{}, ErrState
	}
	if !digestRE.MatchString(digest) || digest != v.Fingerprint {
		return Saved{}, ErrReview
	}
	r, e := s.build(ctx, v.Blueprint, v.Policy)
	if e != nil {
		return Saved{}, e
	}
	if offline && !r.ManualQueueable || !offline && (!r.Queueable || r.EstimatedMicros != 0) {
		return Saved{}, ErrBlocked
	}
	if fingerprint(v.ID, v.Revision, v.Blueprint, v.Policy, r) != digest {
		return Saved{}, ErrState
	}
	assigned := map[string]string{}
	var entries []dispatchqueue.Entry
	priorities := map[string]int{}
	for _, s := range v.Blueprint.Steps {
		priorities[s.ID] = s.Priority
	}
	for _, d := range r.Steps {
		selected := d.Selected
		if offline {
			selected = d.Manual
		}
		assigned[d.ID] = selected
		x := dispatchqueue.Entry{Task: selected, Priority: priorities[d.ID]}
		for _, k := range d.DependsOn {
			x.DependsOn = append(x.DependsOn, assigned[k])
		}
		entries = append(entries, x)
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return Saved{}, e
	}
	defer tx.Rollback()
	x, e := tx.ExecContext(ctx, `UPDATE personal_ai_plans SET adopted=1,offline=?,rev=rev+1 WHERE id=? AND rev=? AND digest=? AND adopted=0 AND (SELECT enabled FROM personal_ai_settings WHERE id=1)=1`, offline, id, rev, digest)
	if e != nil {
		return Saved{}, e
	}
	n, e := x.RowsAffected()
	if e != nil {
		return Saved{}, e
	}
	if n != 1 {
		return Saved{}, ErrState
	}
	for _, d := range r.Steps {
		selected, revision := d.Selected, d.Revision
		if offline {
			selected, revision = d.Manual, d.ManualRevision
		}
		var match bool
		e = tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM dispatch_tasks WHERE id=? AND revision=?)", selected, revision).Scan(&match)
		if e != nil {
			return Saved{}, e
		}
		if !match {
			return Saved{}, ErrState
		}
	}
	if e = s.q.PlanIn(ctx, tx, entries); e != nil {
		return Saved{}, e
	}
	if e = tx.Commit(); e != nil {
		return Saved{}, e
	}
	return s.Read(ctx, id)
}

// Deleting a planning record never cancels or deletes an existing queue task.
func (s *Store) Forget(ctx context.Context, id string, rev int) error {
	if !draftRE.MatchString(id) || rev < 1 {
		return ErrInput
	}
	x, e := s.db.ExecContext(ctx, `DELETE FROM personal_ai_plans WHERE id=? AND rev=? AND (SELECT enabled FROM personal_ai_settings WHERE id=1)=1`, id, rev)
	if e != nil {
		return e
	}
	n, e := x.RowsAffected()
	if e != nil {
		return e
	}
	if n != 1 {
		return ErrState
	}
	return nil
}
