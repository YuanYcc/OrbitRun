// SPDX-License-Identifier: AGPL-3.0-only
package crossreview

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"slices"
	"time"
)

type Store struct {
	db     *sql.DB
	host   Host
	ledger Ledger
}

func New(ctx context.Context, db *sql.DB, host Host, ledger Ledger) (*Store, error) {
	if db == nil {
		return nil, ErrUnavailable
	}
	_, e := db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS crossreview_lock(id INTEGER PRIMARY KEY CHECK(id=1));
 INSERT OR IGNORE INTO crossreview_lock VALUES(1);
 CREATE TABLE IF NOT EXISTS crossreview_cases(id TEXT PRIMARY KEY NOT NULL,source_task TEXT NOT NULL, source_run TEXT NOT NULL, version INTEGER NOT NULL, data BLOB NOT NULL, UNIQUE(source_task,source_run));`)
	if e != nil {
		return nil, e
	}
	return &Store{db, host, ledger}, nil
}
func uuid() (string, error) {
	var a [16]byte
	_, e := rand.Read(a[:])
	return hex.EncodeToString(a[:]), e
}

type readConn interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func read(ctx context.Context, db readConn, id string) (Case, error) {
	var c Case
	var b []byte
	var v int64
	e := db.QueryRowContext(ctx, "SELECT data,version FROM crossreview_cases WHERE id=?", id).Scan(&b, &v)
	if e != nil {
		return c, e
	}
	if len(b) > 512<<10 || json.Unmarshal(b, &c) != nil || len(c.Rounds) < 1 || len(c.Rounds) > 3 || c.ID != id || c.Revision != v {
		return Case{}, ErrEvidence
	}
	return c, nil
}
func (s *Store) Read(ctx context.Context, id string) (Case, error) { return read(ctx, s.db, id) }
func (s *Store) write(ctx context.Context, fn func(*sql.Tx) error) error {
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	if _, e = tx.ExecContext(ctx, "UPDATE crossreview_lock SET id=id WHERE id=1"); e != nil {
		return e
	}
	if e = fn(tx); e != nil {
		return e
	}
	return tx.Commit()
}
func save(ctx context.Context, tx *sql.Tx, c *Case) error {
	prev := c.Revision
	c.Revision++
	b, e := json.Marshal(c)
	if e != nil {
		return e
	}
	if len(b) > 512<<10 {
		return ErrLimit
	}
	r, e := tx.ExecContext(ctx, "UPDATE crossreview_cases SET data=?,version=? WHERE id=? AND version=?", b, c.Revision, c.ID, prev)
	if e != nil {
		return e
	}
	n, e := r.RowsAffected()
	if e != nil {
		return e
	}
	if n != 1 {
		return ErrConflict
	}
	return nil
}

// Create is a trusted local product seam: the caller must validate provenance
// and workspace scope. Source material is not persisted, only file/evidence references.
func (s *Store) Create(ctx context.Context, src Source, reviewers []Target, maxRounds int, p Packet) (Case, error) {
	if !independent(src, reviewers, maxRounds) || !p.Valid() {
		return Case{}, ErrScope
	}
	id, e := uuid()
	if e != nil {
		return Case{}, e
	}
	c := Case{ID: id, Source: src, Files: slices.Clone(p.Files), MaxRounds: maxRounds, Rounds: []Round{newRound(p, reviewers, 1)}}
	e = s.write(ctx, func(tx *sql.Tx) error {
		var count int
		var dup bool
		if e := tx.QueryRowContext(ctx, "SELECT count(*),EXISTS(SELECT 1 FROM crossreview_cases WHERE source_task=? AND source_run=?) FROM crossreview_cases", src.Task, src.Run).Scan(&count, &dup); e != nil {
			return e
		}
		if dup {
			return ErrConflict
		}
		if count >= 512 {
			return ErrLimit
		}
		b, e := json.Marshal(c)
		if e != nil {
			return e
		}
		_, e = tx.ExecContext(ctx, "INSERT INTO crossreview_cases VALUES(?,?,?,?,?)", id, src.Task, src.Run, 0, b)
		return e
	})
	if e != nil {
		return Case{}, e
	}
	return c, nil
}
func (s *Store) Revision(ctx context.Context, id string, expected int64, p Packet) (Case, error) {
	if !p.Valid() {
		return Case{}, ErrScope
	}
	var c Case
	e := s.write(ctx, func(tx *sql.Tx) error {
		var e error
		c, e = read(ctx, tx, id)
		if e != nil {
			return e
		}
		if c.Revision != expected || c.Summary().State != Revise || len(c.Rounds) >= c.MaxRounds {
			return ErrConflict
		}
		if c.Rounds[0].Base != p.Base || !slices.Equal(c.Files, p.Files) {
			return ErrScope
		}
		for _, v := range c.Rounds {
			if v.Head == p.Head || v.Digest == p.Digest {
				return ErrScope
			}
		}
		var targets []Target
		for _, x := range c.Current().Slots {
			targets = append(targets, x.Reviewer)
		}
		c.Rounds = append(c.Rounds, newRound(p, targets, len(c.Rounds)+1))
		return save(ctx, tx, &c)
	})
	if e != nil {
		return Case{}, e
	}
	return c, nil
}
func slot(c *Case, t Target) *Slot {
	r := &c.Rounds[len(c.Rounds)-1]
	for i := range r.Slots {
		if r.Slots[i].Reviewer == t {
			return &r.Slots[i]
		}
	}
	return nil
}
func (s *Store) Confirm(ctx context.Context, g Grant, p Packet) (Case, error) {
	p.Files = slices.Clone(p.Files)
	p.Lines = slices.Clone(p.Lines)
	now := time.Now()
	if !g.Approved || !g.Expires.After(now) || g.Expires.After(now.Add(2*time.Minute)) || !p.Valid() || p.Digest != g.Digest || !known(g.Reviewer) {
		return Case{}, ErrApproval
	}
	if s.host == nil || s.ledger == nil {
		return Case{}, ErrUnavailable
	}
	// Refuse unapproved targets *before* contacting even the local capability registry.
	before, e := s.Read(ctx, g.Case)
	if e != nil {
		return Case{}, e
	}
	if !matches(&before, g) {
		return Case{}, ErrConflict
	}
	caps, e := s.host.Observe(ctx, g.Reviewer)
	if e != nil || !assessment(time.Now(), g.Reviewer, caps) {
		return Case{}, ErrUnavailable
	}
	run, e := uuid()
	if e != nil {
		return Case{}, e
	}
	e = s.write(ctx, func(tx *sql.Tx) error {
		c, e := read(ctx, tx, g.Case)
		if e != nil {
			return e
		}
		if !matches(&c, g) {
			return ErrConflict
		}
		if !g.Expires.After(time.Now()) || !assessment(time.Now(), g.Reviewer, caps) {
			return ErrUnavailable
		}
		if e = s.ledger.Reserve(ctx, tx, caps.Candidate, run); e != nil {
			return errors.Join(ErrUnavailable, e)
		}
		x := slot(&c, g.Reviewer)
		x.State = "claimed"
		x.Run = run
		return save(ctx, tx, &c)
	})
	if e != nil {
		return Case{}, e
	}
	// A slow lock/commit can outlive the grant. No adapter has been called yet;
	// record that independently, without fabricating a provider receipt or retry.
	if ctx.Err() != nil || !g.Expires.After(time.Now()) || !assessment(time.Now(), g.Reviewer, caps) {
		durable, end := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
		defer end()
		var c Case
		err := s.write(durable, func(tx *sql.Tx) error {
			var err error
			c, err = read(durable, tx, g.Case)
			if err != nil {
				return err
			}
			x := slot(&c, g.Reviewer)
			if x == nil || x.State != "claimed" || x.Run != run {
				return ErrConflict
			}
			x.State = "not-sent"
			if err = s.ledger.Finish(durable, tx, g.Reviewer, run, time.Now()); err != nil {
				return err
			}
			return save(durable, tx, &c)
		})
		if err != nil {
			return Case{}, err
		}
		return c, ErrApproval
	}
	// The provider only gets the allowlisted value copy, not the author, other
	// reviewers' reports, repository root, parent transcript or service handles.
	bounded, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	result, callErr := s.host.Review(bounded, Request{Run: run, Round: g.Round, Reviewer: g.Reviewer, Packet: p})
	saveCtx, end := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
	defer end()
	return s.finish(saveCtx, g.Case, g.Reviewer, run, result, callErr)
}
func matches(c *Case, g Grant) bool {
	x := slot(c, g.Reviewer)
	s := c.Summary().State
	return (s == Waiting || s == Reviewing) && c.Current().Digest == g.Digest && c.Current().Number == g.Round && x != nil && x.State == "waiting"
}
func (s *Store) finish(ctx context.Context, id string, t Target, run string, v Receipt, callErr error) (Case, error) {
	var c Case
	uncertain := false
	e := s.write(ctx, func(tx *sql.Tx) error {
		var e error
		c, e = read(ctx, tx, id)
		if e != nil {
			return e
		}
		r := c.Current()
		x := slot(&c, t)
		if x == nil || x.Run != run {
			return ErrConflict
		}
		if x.State == "reported" {
			return nil
		}
		if x.State != "claimed" && x.State != "uncertain" {
			return ErrConflict
		}
		session := SessionKey(t, v.Session)
		if callErr != nil || !v.Terminal || v.ObservedModel != t.Model || session == "" || v.Run != run || v.Reviewer != t || v.Round != r.Number || v.Digest != r.Digest || !digestID.MatchString(v.Proof) {
			uncertain = true
			if x.State == "uncertain" {
				return nil
			}
			x.State = "uncertain"
			return save(ctx, tx, &c)
		}
		reused := session == c.Source.SessionKey
		for _, rr := range c.Rounds {
			for _, ss := range rr.Slots {
				if ss.State == "reported" && (ss.SessionKey == session || ss.Proof == v.Proof) {
					reused = true
				}
			}
		}
		if reused {
			v.Report = Report{Verdict: Unable, Reason: "Independent reviewer session could not be established."}
		} else if !validReport(v.Report, r.Evidence) {
			v.Report = Report{Verdict: Unable, Reason: "Terminal review returned unsupported or out-of-scope findings."}
		}
		x.State = "reported"
		x.Proof = v.Proof
		x.SessionKey = session
		x.Result = &v.Report
		if e = s.ledger.Finish(ctx, tx, t, run, time.Now()); e != nil {
			return e
		}
		return save(ctx, tx, &c)
	})
	if e != nil {
		return Case{}, e
	}
	if uncertain {
		return c, ErrUncertain
	}
	return c, nil
}

// Reconcile only queries the ORIGINAL run's already-existing receipt. It
// never invokes Review and never releases a lease merely because time elapsed.
func (s *Store) Reconcile(ctx context.Context, id string, t Target) (Case, error) {
	c, e := s.Read(ctx, id)
	if e != nil {
		return Case{}, e
	}
	x := slot(&c, t)
	if x == nil || x.Run == "" {
		return Case{}, ErrConflict
	}
	if x.State == "reported" || x.State == "not-sent" {
		return c, nil
	}
	if s.host == nil || s.ledger == nil {
		return c, ErrUnavailable
	}
	bounded, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	v, lookupErr := s.host.Lookup(bounded, t, x.Run)
	saveCtx, end := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
	defer end()
	return s.finish(saveCtx, id, t, x.Run, v, lookupErr)
}

// Index exposes bounded metadata only, not other cases' evidence or reports.
type Index struct {
	ID         string `json:"id"`
	SourceTask string `json:"sourceTask"`
	Revision   int64  `json:"revision"`
}

func (s *Store) List(ctx context.Context) ([]Index, error) {
	rows, e := s.db.QueryContext(ctx, "SELECT id,source_task,version FROM crossreview_cases ORDER BY rowid DESC LIMIT 48")
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []Index{}
	for rows.Next() {
		var x Index
		if e = rows.Scan(&x.ID, &x.SourceTask, &x.Revision); e != nil {
			return nil, e
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

func (s *Store) TransportConfigured() bool { return s.host != nil && s.ledger != nil }
