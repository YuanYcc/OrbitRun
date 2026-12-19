// SPDX-License-Identifier: AGPL-3.0-only

package web

import (
	"context"
	"testing"
	"time"
)

// A worker can be committing a status update when the dashboard initializes
// the dispatch queue (schema read followed by a write in a new transaction).
func TestPersonalAIDispatchWriterContention(t *testing.T) {
	h := &Handler{store: openV1Store(t)}
	runner, err := h.openDispatchDB()
	if err != nil {
		t.Fatal(err)
	}
	defer runner.Close()
	ui, err := h.openDispatchDB()
	if err != nil {
		t.Fatal(err)
	}
	defer ui.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	if _, err := runner.ExecContext(ctx, "CREATE TABLE counters(n INTEGER); INSERT INTO counters VALUES(0)"); err != nil {
		t.Fatal(err)
	}
	if err := ui.PingContext(ctx); err != nil {
		t.Fatal(err)
	}
	active, err := runner.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer active.Rollback()
	if _, err := active.ExecContext(ctx, "UPDATE counters SET n=n+1"); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	timer := time.AfterFunc(100*time.Millisecond, func() { done <- active.Commit() })
	defer timer.Stop()
	request, err := ui.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer request.Rollback()
	var before int
	if err := request.QueryRowContext(ctx, "SELECT n FROM counters").Scan(&before); err != nil {
		t.Fatal(err)
	}
	if _, err := request.ExecContext(ctx, "UPDATE counters SET n=n+1"); err != nil {
		t.Fatalf("worker update should not prevent the UI transaction: %v", err)
	}
	if err := request.Commit(); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil || before != 1 {
		t.Fatalf("first commit: %v, read %d, want 1", err, before)
	}
}
