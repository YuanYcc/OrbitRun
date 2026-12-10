// SPDX-License-Identifier: AGPL-3.0-only

// Package dispatchqueue adds scheduling metadata and workspace leases to the
// existing dispatchstate store. A queue candidate is not a grant to launch.
package dispatchqueue

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"

	"github.com/onllm-dev/onwatch/v2/internal/dispatchstate"
)

var (
	ErrInput      = errors.New("invalid queue specification")
	ErrDuplicate  = errors.New("task already in queue")
	ErrDependency = errors.New("dependency does not exist or is not verified complete")
	ErrCycle      = errors.New("dependency cycle")
	ErrOverlap    = errors.New("worktree or overlapping ancestor is already reserved")
	ErrCapacity   = errors.New("queue concurrency limit reached")
	ErrHeld       = errors.New("reservation cannot be replaced or released without matching task evidence")
	ErrMixed      = errors.New("a non-queued run and a queued worktree lease cannot overlap without a verified workspace mapping")
	ErrConfig     = errors.New("queue configuration differs from persisted configuration")
)
var identifier = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,95}$`)

type Store struct {
	db     *sql.DB
	states *dispatchstate.Store
}

const ddl = `
CREATE TABLE IF NOT EXISTS dispatchq_config(singleton INTEGER PRIMARY KEY CHECK(singleton=1),slots INTEGER NOT NULL CHECK(slots BETWEEN 1 AND 128));
CREATE TABLE IF NOT EXISTS dispatchq_entries(seq INTEGER PRIMARY KEY AUTOINCREMENT,task TEXT NOT NULL UNIQUE,priority INTEGER NOT NULL,rootkey TEXT NOT NULL,gitkey TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS dispatchq_scopes(task TEXT PRIMARY KEY NOT NULL,scopekey TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS dispatchq_ancestors(task TEXT NOT NULL,filekey TEXT NOT NULL,PRIMARY KEY(task,filekey));
CREATE TABLE IF NOT EXISTS dispatchq_deps(task TEXT NOT NULL,prerequisite TEXT NOT NULL,PRIMARY KEY(task,prerequisite),CHECK(task<>prerequisite));
CREATE TABLE IF NOT EXISTS dispatchq_leases(task TEXT PRIMARY KEY NOT NULL,run TEXT NOT NULL UNIQUE,revision INTEGER NOT NULL);
CREATE INDEX IF NOT EXISTS dispatchq_order ON dispatchq_entries(priority DESC,seq);
`

// New uses the existing P0 database, not another execution state machine.
// All processes sharing this database must agree on the persisted limit.
func New(ctx context.Context, db *sql.DB, slots int) (*Store, error) {
	if db == nil || slots < 1 || slots > 128 {
		return nil, ErrInput
	}
	st, e := dispatchstate.NewStore(ctx, db)
	if e != nil {
		return nil, e
	}
	tx, e := db.BeginTx(ctx, nil)
	if e != nil {
		return nil, e
	}
	defer tx.Rollback()
	if _, e = tx.ExecContext(ctx, ddl); e != nil {
		return nil, e
	}
	if _, e = tx.ExecContext(ctx, "INSERT INTO dispatchq_config VALUES(1,?) ON CONFLICT(singleton) DO NOTHING", slots); e != nil {
		return nil, e
	}
	var n int
	if e = tx.QueryRowContext(ctx, "SELECT slots FROM dispatchq_config WHERE singleton=1").Scan(&n); e != nil {
		return nil, e
	}
	if n != slots {
		return nil, ErrConfig
	}
	if e = tx.Commit(); e != nil {
		return nil, e
	}
	return &Store{db, st}, nil
}

// Entry refers to an already-created pending P0 task and registered local
// checkout; neither commands nor prompts are stored. The DAG becomes immutable
// on insertion. A failed batch leaves no entries, edges or reservations.
type Entry struct {
	Task      string
	Priority  int
	Worktree  Worktree
	DependsOn []string
}

func graph(entries []Entry) error {
	if len(entries) == 0 || len(entries) > 256 {
		return ErrInput
	}
	by := map[string][]string{}
	for _, e := range entries {
		if !identifier.MatchString(e.Task) || e.Priority < 0 || e.Priority > 100 || len(e.DependsOn) > 64 {
			return ErrInput
		}
		if _, ok := by[e.Task]; ok {
			return ErrDuplicate
		}
		seen := map[string]bool{}
		for _, d := range e.DependsOn {
			if !identifier.MatchString(d) || seen[d] {
				return ErrInput
			}
			seen[d] = true
		}
		by[e.Task] = e.DependsOn
	}
	color := map[string]byte{}
	var visit func(string) bool
	visit = func(id string) bool {
		switch color[id] {
		case 1:
			return false
		case 2:
			return true
		}
		color[id] = 1
		for _, d := range by[id] {
			if _, local := by[d]; local && !visit(d) {
				return false
			}
		}
		color[id] = 2
		return true
	}
	for id := range by {
		if !visit(id) {
			return ErrCycle
		}
	}
	return nil
}

// writeLock is the first statement in a write transaction. Don't first read
// with a deferred SQLite transaction and then attempt a stale WAL snapshot upgrade.
func writeLock(ctx context.Context, tx *sql.Tx) error {
	_, e := tx.ExecContext(ctx, "UPDATE dispatchq_config SET slots=slots WHERE singleton=1")
	return e
}

func (s *Store) Enqueue(ctx context.Context, entries []Entry) error { return s.add(ctx, entries, true) }

// Plan records a local draft DAG. It performs no workspace lookup and grants
// no lease. A separate explicit Bind is mandatory before any planned run.
func (s *Store) Plan(ctx context.Context, entries []Entry) error { return s.add(ctx, entries, false) }

func (s *Store) add(ctx context.Context, entries []Entry, bound bool) error {
	if e := graph(entries); e != nil {
		return e
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	if e = s.addIn(ctx, tx, entries, bound); e != nil {
		return e
	}
	return tx.Commit()
}

// PlanIn records an unbound DAG in the caller's transaction, e.g. with the
// approval of its exact plan. It never grants a lease or calls an adapter.
func (s *Store) PlanIn(ctx context.Context, tx *sql.Tx, entries []Entry) error {
	if tx == nil {
		return ErrInput
	}
	if e := graph(entries); e != nil {
		return e
	}
	return s.addIn(ctx, tx, entries, false)
}
func (s *Store) addIn(ctx context.Context, tx *sql.Tx, entries []Entry, bound bool) error {
	var e error
	if e = writeLock(ctx, tx); e != nil {
		return e
	}
	var total int
	if e = tx.QueryRowContext(ctx, "SELECT count(*) FROM dispatchq_entries").Scan(&total); e != nil {
		return e
	}
	if total+len(entries) > 2048 {
		return ErrCapacity
	}
	for _, v := range entries {
		var err error
		var exists int
		if err = tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM dispatchq_entries WHERE task=?)", v.Task).Scan(&exists); err != nil {
			return err
		}
		if exists != 0 {
			return ErrDuplicate
		}
		var phase dispatchstate.Phase
		if err = tx.QueryRowContext(ctx, "SELECT json_extract(CAST(snapshot AS TEXT),'$.Phase') FROM dispatch_tasks WHERE id=?", v.Task).Scan(&phase); err != nil {
			return err
		}
		if phase != dispatchstate.Pending {
			return dispatchstate.ErrTransition
		}
		if _, err = tx.ExecContext(ctx, "INSERT INTO dispatchq_entries(task,priority,rootkey,gitkey) VALUES(?,?,?,?)", v.Task, v.Priority, "", ""); err != nil {
			return err
		}
		if bound {
			if err = bindIn(ctx, tx, v.Task, v.Worktree); err != nil {
				return err
			}
		}
	}
	for _, v := range entries {
		for _, d := range v.DependsOn {
			r, err := tx.ExecContext(ctx, "INSERT INTO dispatchq_deps(task,prerequisite) SELECT ?,task FROM dispatchq_entries WHERE task=?", v.Task, d)
			if err != nil {
				return err
			}
			n, err := r.RowsAffected()
			if err != nil {
				return err
			}
			if n != 1 {
				return ErrDependency
			}
		}
	}
	return nil
}

const blockers = `
EXISTS(SELECT 1 FROM dispatchq_deps d LEFT JOIN dispatch_tasks p ON p.id=d.prerequisite WHERE d.task=e.task AND COALESCE(json_extract(CAST(p.snapshot AS TEXT),'$.Phase'),'')<>'completed'),
EXISTS(SELECT 1 FROM dispatchq_leases l JOIN dispatchq_entries h ON l.task=h.task WHERE h.task<>e.task AND
  (h.gitkey=e.gitkey OR EXISTS(SELECT 1 FROM dispatchq_ancestors a WHERE a.task=e.task AND a.filekey=h.rootkey)
   OR EXISTS(SELECT 1 FROM dispatchq_ancestors a WHERE a.task=h.task AND a.filekey=e.rootkey))),
(SELECT count(*) FROM dispatchq_leases l WHERE l.task<>e.task)>=(SELECT slots FROM dispatchq_config WHERE singleton=1)`

const viewSQL = "SELECT e.task,e.priority,e.seq,json_extract(CAST(p.snapshot AS TEXT),'$.Phase'),p.revision,COALESCE(l.run,''),EXISTS(SELECT 1 FROM dispatchq_scopes s WHERE s.task=e.task)," + blockers + `
 FROM dispatchq_entries e JOIN dispatch_tasks p ON p.id=e.task LEFT JOIN dispatchq_leases l ON l.task=e.task `

// View contains no executable, file path, prompt or secret.
type View struct {
	Task                                                 string
	Priority                                             int
	Sequence, Revision                                   int64
	Phase                                                dispatchstate.Phase
	HeldRun                                              string
	WorkspaceBound                                       bool
	DependencyBlocked, WorkspaceBlocked, CapacityBlocked bool
}

func scan(row interface{ Scan(...any) error }) (View, error) {
	var v View
	err := row.Scan(&v.Task, &v.Priority, &v.Sequence, &v.Phase, &v.Revision, &v.HeldRun, &v.WorkspaceBound, &v.DependencyBlocked, &v.WorkspaceBlocked, &v.CapacityBlocked)
	return v, err
}
func (v View) Candidate() bool {
	return v.WorkspaceBound && (v.Phase == dispatchstate.Pending || v.Phase == dispatchstate.Planning || v.Phase == dispatchstate.Assigned) && v.HeldRun == "" && !v.DependencyBlocked && !v.WorkspaceBlocked && !v.CapacityBlocked
}
func (s *Store) Inspect(ctx context.Context, task string) (View, error) {
	return scan(s.db.QueryRowContext(ctx, viewSQL+"WHERE e.task=?", task))
}

// Next lists advisory candidates in priority/FIFO order. Approval, budget and
// launch remain the caller's P0 responsibility. The transaction rechecks all gates.
func (s *Store) Next(ctx context.Context, n int) ([]View, error) {
	if n < 1 || n > 128 {
		return nil, ErrInput
	}
	rows, e := s.db.QueryContext(ctx, viewSQL+"ORDER BY e.priority DESC,e.seq")
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	var out []View
	for rows.Next() {
		v, err := scan(rows)
		if err != nil {
			return nil, err
		}
		if v.Candidate() {
			out = append(out, v)
			if len(out) == n {
				break
			}
		}
	}
	return out, rows.Err()
}

// ReserveIn REPLACES (does not precede) dispatchstate.Store.ApplyIn for a
// registered task's Reserve/ReserveResume. The host must already have verified
// P0 permissions/identity/budget and commit its account-capacity claim in THIS
// transaction. On ANY error the caller must roll back before sending anything.
func (s *Store) ReserveIn(ctx context.Context, tx *sql.Tx, task string, rev int64, event dispatchstate.Event, ev dispatchstate.Evidence, w Worktree) (dispatchstate.Snapshot, error) {
	var empty dispatchstate.Snapshot
	if tx == nil || !identifier.MatchString(ev.RunID) || (event != dispatchstate.Reserve && event != dispatchstate.ReserveResume) {
		return empty, ErrInput
	}
	keys, e := fresh(w)
	if e != nil {
		return empty, e
	}
	if e = writeLock(ctx, tx); e != nil {
		return empty, e
	}
	v, e := scan(tx.QueryRowContext(ctx, viewSQL+"WHERE e.task=?", task))
	if e != nil {
		return empty, e
	}
	if v.Revision != rev {
		return empty, dispatchstate.ErrRevision
	}
	var root, admin, scope string
	if e = tx.QueryRowContext(ctx, "SELECT e.rootkey,e.gitkey,COALESCE(s.scopekey,'') FROM dispatchq_entries e LEFT JOIN dispatchq_scopes s ON s.task=e.task WHERE e.task=?", task).Scan(&root, &admin, &scope); e != nil {
		return empty, e
	}
	if keys[0] != root || admin != w.gitKey || scope != w.scopeKey {
		return empty, ErrWorkspace
	}
	// Verify registered ancestry too, not just the leaf: a moved directory must be re-reviewed.
	var match int
	if e = tx.QueryRowContext(ctx, "SELECT count(*) FROM dispatchq_ancestors WHERE task=?", task).Scan(&match); e != nil {
		return empty, e
	}
	unique := map[string]struct{}{}
	for _, k := range keys {
		unique[k] = struct{}{}
	}
	if match != len(unique) {
		return empty, ErrWorkspace
	}
	for k := range unique {
		var ok bool
		if e = tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM dispatchq_ancestors WHERE task=? AND filekey=?)", task, k).Scan(&ok); e != nil {
			return empty, e
		}
		if !ok {
			return empty, ErrWorkspace
		}
	}
	if v.DependencyBlocked {
		return empty, ErrDependency
	}
	if v.WorkspaceBlocked {
		return empty, ErrOverlap
	}
	if v.CapacityBlocked {
		return empty, ErrCapacity
	}
	if event == dispatchstate.Reserve {
		if v.HeldRun != "" {
			return empty, ErrHeld
		}
	} else {
		var prev string
		if e = tx.QueryRowContext(ctx, "SELECT json_extract(CAST(snapshot AS TEXT),'$.RunID') FROM dispatch_tasks WHERE id=?", task).Scan(&prev); e != nil {
			return empty, e
		}
		if prev == "" || v.HeldRun != prev {
			return empty, ErrHeld
		}
	}
	next, e := s.states.ApplyIn(ctx, tx, task, rev, event, ev)
	if e != nil {
		return empty, e
	}
	_, e = tx.ExecContext(ctx, `INSERT INTO dispatchq_leases(task,run,revision) VALUES(?,?,?)
 ON CONFLICT(task) DO UPDATE SET run=excluded.run,revision=excluded.revision`, task, ev.RunID, next.Revision)
	if e != nil {
		return empty, e
	}
	return next, nil
}

// Release clears only a matching lease in a terminal P0 state with a durable
// stop/verification event after its last reservation. There is no timeout,
// "worker disconnected", force-release or automatic retry operation.
func (s *Store) Release(ctx context.Context, task, run string) error {
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	if e = writeLock(ctx, tx); e != nil {
		return e
	}
	if e = s.releaseIn(ctx, tx, task, run); e != nil {
		return e
	}
	return tx.Commit()
}
func (s *Store) releaseIn(ctx context.Context, tx *sql.Tx, task, run string) error {
	var start, revision int64
	var active string
	var raw []byte
	e := tx.QueryRowContext(ctx, `SELECT l.run,l.revision,p.snapshot,p.revision FROM dispatchq_leases l JOIN dispatch_tasks p ON p.id=l.task WHERE l.task=?`, task).Scan(&active, &start, &raw, &revision)
	if e != nil {
		return e
	}
	var t dispatchstate.Task
	if e = json.Unmarshal(raw, &t); e != nil {
		return e
	}
	if active != run || t.RunID != run {
		return ErrHeld
	}
	switch t.Phase {
	case dispatchstate.Completed, dispatchstate.Failed, dispatchstate.Cancelled:
	default:
		return ErrHeld
	}
	var stopped bool
	e = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM dispatch_events WHERE task_id=? AND revision>? AND revision<=? AND event IN (?,?,?,?,?))`, task, start, revision, dispatchstate.ConfirmExit, dispatchstate.ConfirmNativeFailure, dispatchstate.ConfirmStopped, dispatchstate.CheckpointPaused, dispatchstate.CheckpointLowQuota).Scan(&stopped)
	if e != nil {
		return e
	}
	if !stopped {
		return ErrHeld
	}
	if _, e = tx.ExecContext(ctx, "DELETE FROM dispatchq_leases WHERE task=? AND run=?", task, run); e != nil {
		return fmt.Errorf("release queue lease: %w", e)
	}
	return nil
}

// Prune forgets only queue metadata for a finished, unleased task with no
// dependants. The original P0 task and its audit entries remain untouched.
func (s *Store) Prune(ctx context.Context, id string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = writeLock(ctx, tx); err != nil {
		return err
	}
	v, err := scan(tx.QueryRowContext(ctx, viewSQL+"WHERE e.task=?", id))
	if err != nil {
		return err
	}
	if v.HeldRun != "" || (v.Phase != dispatchstate.Completed && v.Phase != dispatchstate.Failed && v.Phase != dispatchstate.Cancelled) {
		return ErrHeld
	}
	var used bool
	if err = tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM dispatchq_deps WHERE prerequisite=?)", id).Scan(&used); err != nil {
		return err
	}
	if used {
		return ErrDependency
	}
	for _, q := range []string{"DELETE FROM dispatchq_deps WHERE task=?", "DELETE FROM dispatchq_ancestors WHERE task=?", "DELETE FROM dispatchq_scopes WHERE task=?", "DELETE FROM dispatchq_entries WHERE task=?"} {
		if _, err = tx.ExecContext(ctx, q, id); err != nil {
			return err
		}
	}
	return tx.Commit()
}
