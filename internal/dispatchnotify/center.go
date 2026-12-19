// SPDX-License-Identifier: AGPL-3.0-only

// Package dispatchnotify maintains an in-app, local dispatch inbox. It has no
// delivery adapter, network client, provider, process or execution permission.
package dispatchnotify

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"regexp"
	"time"
	_ "time/tzdata"
)

type Source string

const (
	NativeTask    Source = "native-task"
	QuotaGate     Source = "quota-gate"
	HandoffSource Source = "handoff"
	ReviewSource  Source = "independent-review"
)

type Kind string

const BudgetBlocked Kind = "budget-blocked"
const ReviewDecision Kind = "review-merge-decision"

const (
	Approval        Kind = "approval-required"
	QuotaLow        Kind = "quota-blocked"
	QuotaUnknown    Kind = "quota-unverified"
	HandoffReview   Kind = "review-handoff"
	TaskFailed      Kind = "native-failure"
	VerifyFailed    Kind = "verification-failed"
	ReceiptUnknown  Kind = "original-receipt-needed"
	VerifyNeeded    Kind = "verification-required"
	Verified        Kind = "verified"
	ReviewEscalated Kind = "review-escalated"
)

type Severity string

const (
	Info      Severity = "info"
	Attention Severity = "attention"
	Critical  Severity = "critical"
)

type definition struct {
	level  Severity
	rank   int
	action string
}

func classify(k Kind) (definition, bool) {
	switch k {
	case Approval:
		return definition{Attention, 2, "review-approval"}, true
	case BudgetBlocked:
		return definition{Attention, 2, "inspect-budget"}, true
	case QuotaLow, QuotaUnknown:
		return definition{Attention, 2, "inspect-quota"}, true
	case HandoffReview:
		return definition{Attention, 2, "inspect-handoff"}, true
	case TaskFailed, VerifyFailed:
		return definition{Critical, 3, "inspect-failure"}, true
	case ReceiptUnknown:
		return definition{Critical, 3, "check-original-receipt"}, true
	case VerifyNeeded:
		return definition{Attention, 2, "inspect-verification"}, true
	case Verified:
		return definition{Info, 1, "view-result"}, true
	case ReviewDecision:
		return definition{Attention, 2, "decide-reviewed-merge"}, true
	case ReviewEscalated:
		return definition{Critical, 3, "inspect-review"}, true
	}
	return definition{}, false
}

var (
	ErrInput   = errors.New("invalid local notification input")
	ErrChanged = errors.New("notification changed; reload")
	ErrFull    = errors.New("local notification history full")
)
var idPattern = regexp.MustCompile(`^[a-f0-9]{32}$`)
var zonePattern = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_+\-]*(?:/[A-Za-z][A-Za-z0-9_+\-]*){0,3}$`)

// Event deliberately has no free text, account, URL, path, native receipt,
// prompt, transcript, exception, balance, or email address. Seq is a durable
// source revision (zero is valid), not a random ID or wall clock.
type Event struct {
	Task   string
	Source Source
	Kind   Kind
	Seq    int64
}

func valid(e Event) bool {
	if !idPattern.MatchString(e.Task) || e.Seq < 0 || e.Seq > 1<<53 {
		return false
	}
	switch e.Source {
	case QuotaGate:
		return e.Kind == QuotaLow || e.Kind == QuotaUnknown || e.Kind == BudgetBlocked
	case HandoffSource:
		return e.Kind == HandoffReview || e.Kind == ReceiptUnknown
	case ReviewSource:
		return e.Kind == ReviewEscalated || e.Kind == ReceiptUnknown || e.Kind == ReviewDecision
	case NativeTask:
		return e.Kind == Approval || e.Kind == QuotaLow || e.Kind == HandoffReview || e.Kind == TaskFailed || e.Kind == VerifyFailed || e.Kind == ReceiptUnknown || e.Kind == VerifyNeeded || e.Kind == Verified
	}
	return false
}
func itemID(task string, src Source, k Kind) string {
	if k == QuotaLow && src == QuotaGate {
		src = NativeTask
	}
	h := sha256.Sum256([]byte(task + "\x00" + string(src) + "\x00" + string(k)))
	return hex.EncodeToString(h[:16])
}

type Preferences struct {
	Version     int64    `json:"version"`
	Highlights  bool     `json:"highlights"`
	Minimum     Severity `json:"minimum"`
	TimeZone    string   `json:"timeZone"`
	Quiet       bool     `json:"quiet"`
	StartMinute int      `json:"startMinute"`
	EndMinute   int      `json:"endMinute"`
	MaxPerHour  int      `json:"maxPerHour"`
}

func defaultPrefs() Preferences {
	return Preferences{Version: 1, Highlights: true, Minimum: Attention, TimeZone: "UTC", Quiet: false, StartMinute: 22 * 60, EndMinute: 8 * 60, MaxPerHour: 4}
}
func rank(s Severity) int {
	switch s {
	case Info:
		return 1
	case Attention:
		return 2
	case Critical:
		return 3
	}
	return 0
}
func (p Preferences) valid() bool {
	if p.Version < 1 || rank(p.Minimum) == 0 || !zonePattern.MatchString(p.TimeZone) || p.TimeZone == "Local" || len(p.TimeZone) > 80 || p.StartMinute < 0 || p.StartMinute >= 1440 || p.EndMinute < 0 || p.EndMinute >= 1440 || (p.Quiet && p.EndMinute == p.StartMinute) || p.MaxPerHour < 1 || p.MaxPerHour > 30 {
		return false
	}
	_, e := time.LoadLocation(p.TimeZone)
	return e == nil
}
func (p Preferences) quiet(t time.Time) bool {
	if !p.Quiet {
		return false
	}
	loc, e := time.LoadLocation(p.TimeZone)
	if e != nil {
		return true
	}
	v := t.In(loc)
	n := v.Hour()*60 + v.Minute()
	if p.StartMinute < p.EndMinute {
		return n >= p.StartMinute && n < p.EndMinute
	}
	return n >= p.StartMinute || n < p.EndMinute
}

type Center struct {
	db  *sql.DB
	now func() time.Time
}

const tables = `
CREATE TABLE IF NOT EXISTS dn_config(id INTEGER PRIMARY KEY CHECK(id=1), prefs BLOB NOT NULL, pos INTEGER NOT NULL DEFAULT 0, clock INTEGER NOT NULL DEFAULT 0);
CREATE TABLE IF NOT EXISTS dn_entries(id TEXT PRIMARY KEY NOT NULL,task TEXT NOT NULL,kind TEXT NOT NULL,source TEXT NOT NULL,rank INTEGER NOT NULL,version INTEGER NOT NULL,occ INTEGER NOT NULL,first_ms INTEGER NOT NULL,last_ms INTEGER NOT NULL,acked INTEGER NOT NULL,resolved INTEGER NOT NULL,pending INTEGER NOT NULL);
CREATE INDEX IF NOT EXISTS dn_list ON dn_entries(last_ms DESC,id);
CREATE INDEX IF NOT EXISTS dn_pending ON dn_entries(pending,rank,first_ms);
CREATE TABLE IF NOT EXISTS dn_seq(task TEXT NOT NULL,source TEXT NOT NULL,kind TEXT NOT NULL,seq INTEGER NOT NULL,PRIMARY KEY(task,source,kind));
CREATE TABLE IF NOT EXISTS dn_task_state(task TEXT PRIMARY KEY NOT NULL,rev INTEGER NOT NULL,terminal INTEGER NOT NULL);
CREATE TABLE IF NOT EXISTS dn_shows(seq INTEGER PRIMARY KEY,shown_ms INTEGER NOT NULL);
CREATE INDEX IF NOT EXISTS dn_shows_time ON dn_shows(shown_ms);
`

func Open(ctx context.Context, db *sql.DB) (*Center, error) {
	if db == nil {
		return nil, ErrInput
	}
	tx, e := db.BeginTx(ctx, nil)
	if e != nil {
		return nil, e
	}
	defer tx.Rollback()
	if _, e = tx.ExecContext(ctx, tables+reviewTables); e != nil {
		return nil, e
	}
	b, _ := json.Marshal(defaultPrefs())
	if _, e = tx.ExecContext(ctx, "INSERT OR IGNORE INTO dn_config(id,prefs) VALUES(1,?)", b); e != nil {
		return nil, e
	}
	if e = tx.Commit(); e != nil {
		return nil, e
	}
	return &Center{db: db, now: time.Now}, nil
}
func (c *Center) write(ctx context.Context, fn func(*sql.Tx) error) error {
	tx, e := c.db.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	if _, e = tx.ExecContext(ctx, "UPDATE dn_config SET pos=pos WHERE id=1"); e != nil {
		return e
	}
	if e = fn(tx); e != nil {
		return e
	}
	return tx.Commit()
}

type reader interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func prefs(ctx context.Context, db reader) (Preferences, error) {
	var p Preferences
	var b []byte
	if e := db.QueryRowContext(ctx, "SELECT prefs FROM dn_config WHERE id=1").Scan(&b); e != nil {
		return p, e
	}
	if len(b) > 1024 || json.Unmarshal(b, &p) != nil || !p.valid() {
		return Preferences{}, ErrInput
	}
	return p, nil
}
func (c *Center) Preferences(ctx context.Context) (Preferences, error) { return prefs(ctx, c.db) }
func (c *Center) SetPreferences(ctx context.Context, p Preferences) (Preferences, error) {
	if !p.valid() {
		return Preferences{}, ErrInput
	}
	e := c.write(ctx, func(tx *sql.Tx) error {
		old, e := prefs(ctx, tx)
		if e != nil {
			return e
		}
		if p.Version != old.Version {
			return ErrChanged
		}
		p.Version++
		b, e := json.Marshal(p)
		if e != nil {
			return e
		}
		_, e = tx.ExecContext(ctx, "UPDATE dn_config SET prefs=? WHERE id=1", b)
		return e
	})
	if e != nil {
		return Preferences{}, e
	}
	return p, nil
}

// ObserveIn makes a typed state event and its inbox change one transaction.
// Caller must roll back on error. Host must not convert arbitrary external
// strings into task IDs/seqs or treat a notice as dispatch authorization.
func (c *Center) ObserveIn(ctx context.Context, tx *sql.Tx, e Event) error {
	if tx == nil || !valid(e) || e.Kind == ReviewDecision {
		return ErrInput
	}
	if err := knownTask(ctx, tx, e.Task); err != nil {
		return err
	}
	return c.observe(ctx, tx, e, c.now().UTC().UnixMilli())
}
func (c *Center) Observe(ctx context.Context, e Event) error {
	if !valid(e) {
		return ErrInput
	}
	return c.write(ctx, func(tx *sql.Tx) error { return c.ObserveIn(ctx, tx, e) })
}
func (c *Center) observe(ctx context.Context, tx *sql.Tx, e Event, at int64) error {
	if !valid(e) {
		return ErrInput
	}
	if e.Source == QuotaGate {
		var retired bool
		if err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM dn_task_state WHERE task=? AND (terminal=1 OR rev>?))", e.Task, e.Seq).Scan(&retired); err != nil {
			return err
		}
		if retired {
			return nil
		}
	}
	fresh, err := newOccurrence(ctx, tx, e)
	if err != nil || !fresh {
		return err
	}
	return c.upsertEntry(ctx, tx, e, itemID(e.Task, e.Source, e.Kind), at)
}
func (c *Center) upsertEntry(ctx context.Context, tx *sql.Tx, e Event, id string, at int64) error {
	var err error
	d, _ := classify(e.Kind)
	var exists bool
	if err = tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM dn_entries WHERE id=?)", id).Scan(&exists); err != nil {
		return err
	}
	if !exists {
		var count int
		if err = tx.QueryRowContext(ctx, "SELECT count(*) FROM dn_entries").Scan(&count); err != nil {
			return err
		}
		if count >= 24576 {
			r, e := tx.ExecContext(ctx, "DELETE FROM dn_entries WHERE id IN (SELECT id FROM dn_entries WHERE acked=1 OR resolved=1 ORDER BY last_ms,id LIMIT 128)")
			if e != nil {
				return e
			}
			n, e := r.RowsAffected()
			if e != nil {
				return e
			}
			if n < 1 {
				return ErrFull
			}
		}
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO dn_entries(id,task,kind,source,rank,version,occ,first_ms,last_ms,acked,resolved,pending) VALUES(?,?,?,?,?,1,1,?,?,0,0,1)
 ON CONFLICT(id) DO UPDATE SET source=excluded.source,version=version+1,occ=CASE WHEN acked=1 OR resolved=1 THEN 1 ELSE min(occ+1,2147483647) END,
 first_ms=CASE WHEN acked=1 OR resolved=1 THEN max(last_ms,excluded.first_ms) ELSE first_ms END,last_ms=max(last_ms,excluded.last_ms),
 pending=CASE WHEN acked=1 OR resolved=1 THEN 1 ELSE pending END,acked=0,resolved=0`, id, e.Task, e.Kind, e.Source, d.rank, at, at)
	return err
}

type Item struct {
	ID            string   `json:"id"`
	Task          string   `json:"task"`
	ReviewCase    string   `json:"caseId,omitempty"`
	Kind          Kind     `json:"kind"`
	Source        Source   `json:"source"`
	Severity      Severity `json:"severity"`
	Action        string   `json:"action"`
	Version       int64    `json:"version"`
	Occurrences   int      `json:"occurrences"`
	FirstObserved int64    `json:"firstObserved"`
	LastObserved  int64    `json:"lastObserved"`
	Acknowledged  bool     `json:"acknowledged"`
	Resolved      bool     `json:"resolved"`
}

const columns = "id,task,kind,source,version,occ,first_ms,last_ms,acked,resolved,coalesce((SELECT case_id FROM dn_review_target WHERE entry=dn_entries.id),'')"

func items(rows *sql.Rows) ([]Item, error) {
	defer rows.Close()
	out := []Item{}
	for rows.Next() {
		var i Item
		if e := rows.Scan(&i.ID, &i.Task, &i.Kind, &i.Source, &i.Version, &i.Occurrences, &i.FirstObserved, &i.LastObserved, &i.Acknowledged, &i.Resolved, &i.ReviewCase); e != nil {
			return nil, e
		}
		d, ok := classify(i.Kind)
		if !ok || !valid(Event{Task: i.Task, Source: i.Source, Kind: i.Kind}) || (i.ReviewCase != "" && (i.Source != ReviewSource || !idPattern.MatchString(i.ReviewCase))) {
			return nil, ErrInput
		}
		i.Severity = d.level
		i.Action = d.action
		out = append(out, i)
	}
	return out, rows.Err()
}

type Page struct {
	Items  []Item `json:"items"`
	Unread int    `json:"unread"`
}

// List is non-consuming. It returns at most the requested recent events and
// does not spend a highlight slot or mark anything acknowledged.
func (c *Center) List(ctx context.Context, limit int, unreadOnly bool) (Page, error) {
	if limit < 1 || limit > 100 {
		return Page{}, ErrInput
	}
	tx, e := c.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if e != nil {
		return Page{}, e
	}
	defer tx.Rollback()
	var v Page
	if e = tx.QueryRowContext(ctx, "SELECT count(*) FROM dn_entries WHERE acked=0 AND resolved=0").Scan(&v.Unread); e != nil {
		return Page{}, e
	}
	query := "SELECT " + columns + " FROM dn_entries"
	if unreadOnly {
		query += " WHERE acked=0 AND resolved=0"
	}
	rows, e := tx.QueryContext(ctx, query+" ORDER BY last_ms DESC,id LIMIT ?", limit)
	if e != nil {
		return Page{}, e
	}
	v.Items, e = items(rows)
	if e != nil {
		return Page{}, e
	}
	return v, tx.Commit()
}
func (c *Center) Ack(ctx context.Context, id string, version int64) error {
	if !idPattern.MatchString(id) || version < 1 {
		return ErrInput
	}
	return c.write(ctx, func(tx *sql.Tx) error {
		r, e := tx.ExecContext(ctx, "UPDATE dn_entries SET acked=1,pending=0 WHERE id=? AND version=?", id, version)
		if e != nil {
			return e
		}
		n, e := r.RowsAffected()
		if e != nil {
			return e
		}
		if n != 1 {
			return ErrChanged
		}
		return nil
	})
}

type Highlights struct {
	Items  []Item `json:"items"`
	Reason string `json:"reason"`
}

// ClaimHighlights is a local UI presentation reservation, not SMTP, push or
// proof of delivery. Quiet hours and caps only defer highlights; List always
// includes the event. A collapsed, still-open incident is highlighted once.
func (c *Center) ClaimHighlights(ctx context.Context, limit int) (Highlights, error) {
	if limit < 1 || limit > 10 {
		return Highlights{}, ErrInput
	}
	out := Highlights{Items: []Item{}}
	err := c.write(ctx, func(tx *sql.Tx) error {
		p, e := prefs(ctx, tx)
		if e != nil {
			return e
		}
		more, e := hasBacklog(ctx, tx)
		if e != nil {
			return e
		}
		if !more {
			more, e = reviewBacklog(ctx, tx)
			if e != nil {
				return e
			}
		}
		if more {
			out.Reason = "sync-pending"
			return nil
		}
		now := c.now().UTC()
		at := now.UnixMilli()
		var clock int64
		if e = tx.QueryRowContext(ctx, "SELECT clock FROM dn_config WHERE id=1").Scan(&clock); e != nil {
			return e
		}
		if at < clock {
			out.Reason = "clock-backward"
			return nil
		}
		if _, e = tx.ExecContext(ctx, "UPDATE dn_config SET clock=? WHERE id=1", at); e != nil {
			return e
		}
		if !p.Highlights {
			out.Reason = "disabled"
			return nil
		}
		if p.quiet(now) {
			out.Reason = "quiet-hours"
			return nil
		}
		if _, e = tx.ExecContext(ctx, "DELETE FROM dn_shows WHERE shown_ms<=?", now.Add(-time.Hour).UnixMilli()); e != nil {
			return e
		}
		var used int
		if e = tx.QueryRowContext(ctx, "SELECT count(*) FROM dn_shows").Scan(&used); e != nil {
			return e
		}
		n := min(limit, p.MaxPerHour-used)
		if n < 1 {
			out.Reason = "hourly-limit"
			return nil
		}
		rows, e := tx.QueryContext(ctx, "SELECT "+columns+" FROM dn_entries WHERE acked=0 AND resolved=0 AND pending=1 AND rank>=? ORDER BY rank DESC,first_ms ASC,id LIMIT ?", rank(p.Minimum), n)
		if e != nil {
			return e
		}
		out.Items, e = items(rows)
		if e != nil {
			return e
		}
		if len(out.Items) == 0 {
			out.Reason = "no-matching-items"
			return nil
		}
		for _, v := range out.Items {
			if _, e = tx.ExecContext(ctx, "UPDATE dn_entries SET pending=0 WHERE id=? AND version=?", v.ID, v.Version); e != nil {
				return e
			}
			if _, e = tx.ExecContext(ctx, "INSERT INTO dn_shows(shown_ms) VALUES(?)", at); e != nil {
				return e
			}
		}
		out.Reason = "in-app"
		return nil
	})
	if err != nil {
		return Highlights{}, err
	}
	return out, nil
}
