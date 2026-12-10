// SPDX-License-Identifier: AGPL-3.0-only
package dispatchstate

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
)

var ErrRevision = errors.New("dispatch state changed; reload before continuing")

// Store runs in an isolated, caller-owned database at this stage. The active
// application database and queue are deliberately not migrated by this package.
type Store struct{ db *sql.DB }

type Snapshot struct {
	Task
	Revision int64
}

func NewStore(ctx context.Context, db *sql.DB) (*Store, error) {
	_, err := db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS dispatch_tasks (
		id TEXT PRIMARY KEY NOT NULL, snapshot BLOB NOT NULL, revision INTEGER NOT NULL);
		CREATE TABLE IF NOT EXISTS dispatch_events (
		task_id TEXT NOT NULL, revision INTEGER NOT NULL, event TEXT NOT NULL,
		PRIMARY KEY(task_id, revision));
		CREATE TABLE IF NOT EXISTS dispatch_task_domains (
		task_id TEXT PRIMARY KEY NOT NULL, domain TEXT NOT NULL CHECK (domain IN ('relay-fixture','relay-provider')));`)
	if err != nil {
		return nil, err
	}
	return &Store{db}, nil
}

func (s *Store) Create(ctx context.Context, id string) error {
	return s.create(ctx, s.db, id)
}
func (s *Store) CreateIn(ctx context.Context, tx *sql.Tx, id string) error {
	return s.create(ctx, tx, id)
}

// CreateRelayIn tags the origin inside the same app-owned transaction. Only
// the isolated fixture lane can be excluded from the legacy workspace fence.
func (s *Store) CreateRelayIn(ctx context.Context, tx *sql.Tx, id string, fixture bool) error {
	if tx == nil {
		return ErrTransition
	}
	if e := s.CreateIn(ctx, tx, id); e != nil {
		return e
	}
	domain := "relay-provider"
	if fixture {
		domain = "relay-fixture"
	}
	_, e := tx.ExecContext(ctx, "INSERT INTO dispatch_task_domains(task_id,domain) VALUES(?,?)", id, domain)
	return e
}

func (s *Store) create(ctx context.Context, db interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}, id string) error {
	if !present(id) {
		return ErrTransition
	}
	raw, err := json.Marshal(Task{Phase: Pending})
	if err != nil {
		return err
	}
	_, err = db.ExecContext(ctx, "INSERT INTO dispatch_tasks(id,snapshot,revision) VALUES(?,?,0)", id, raw)
	return err
}

func snapshot(row *sql.Row) (Snapshot, error) {
	var snap Snapshot
	var raw []byte
	if err := row.Scan(&raw, &snap.Revision); err != nil {
		return Snapshot{}, err
	}
	if err := json.Unmarshal(raw, &snap.Task); err != nil {
		return Snapshot{}, err
	}
	return snap, nil
}

func (s *Store) Read(ctx context.Context, id string) (Snapshot, error) {
	return snapshot(s.db.QueryRowContext(ctx, "SELECT snapshot, revision FROM dispatch_tasks WHERE id=?", id))
}

// ReadIn returns the transition and its revision from an existing transaction.
func (s *Store) ReadIn(ctx context.Context, tx *sql.Tx, id string) (Snapshot, error) {
	return snapshot(tx.QueryRowContext(ctx, "SELECT snapshot,revision FROM dispatch_tasks WHERE id=?", id))
}

func (s *Store) Apply(ctx context.Context, id string, expected int64, event Event, evidence Evidence) (Snapshot, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Snapshot{}, err
	}
	defer tx.Rollback()
	next, err := s.ApplyIn(ctx, tx, id, expected, event, evidence)
	if err != nil {
		return Snapshot{}, err
	}
	if err := tx.Commit(); err != nil {
		return Snapshot{}, err
	}
	return next, nil
}

// ApplyIn lets the application reserve shared account capacity in the exact same transaction.
func (s *Store) ApplyIn(ctx context.Context, tx *sql.Tx, id string, expected int64, event Event, evidence Evidence) (Snapshot, error) {
	snap, err := snapshot(tx.QueryRowContext(ctx, "SELECT snapshot, revision FROM dispatch_tasks WHERE id=?", id))
	if err != nil {
		return Snapshot{}, err
	}
	if snap.Revision != expected {
		return Snapshot{}, ErrRevision
	}
	next, err := snap.Task.Advance(event, evidence)
	if err != nil {
		return Snapshot{}, err
	}
	raw, err := json.Marshal(next)
	if err != nil {
		return Snapshot{}, err
	}
	res, err := tx.ExecContext(ctx, "UPDATE dispatch_tasks SET snapshot=?, revision=? WHERE id=? AND revision=?", raw, expected+1, id, expected)
	if err != nil {
		return Snapshot{}, err
	}
	if count, err := res.RowsAffected(); err != nil {
		return Snapshot{}, err
	} else if count != 1 {
		return Snapshot{}, ErrRevision
	}
	if _, err := tx.ExecContext(ctx, "INSERT INTO dispatch_events(task_id,revision,event) VALUES(?,?,?)", id, expected+1, string(event)); err != nil {
		return Snapshot{}, err
	}
	return Snapshot{Task: next, Revision: expected + 1}, nil
}
