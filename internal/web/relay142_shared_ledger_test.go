// SPDX-License-Identifier: AGPL-3.0-only
package web

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/onllm-dev/onwatch/v2/internal/continuation"
	"github.com/onllm-dev/onwatch/v2/internal/dispatchqueue"
)

func TestRelay142SharesDesktopDispatchLease(t *testing.T) {
	ctx := context.Background()
	h := &Handler{desktopUI: true, store: openRelayDesktopStore(t)}
	call := func(fields map[string]any) (int, continuation.View) {
		t.Helper()
		b, e := json.Marshal(fields)
		if e != nil {
			t.Fatal(e)
		}
		r := httptest.NewRequest("POST", "http://127.0.0.1:8144/api/v1/relay142", bytes.NewReader(b))
		r.RemoteAddr = "127.0.0.1:3333"
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("X-OrbitRun-Relay", "1")
		r.Header.Set("Origin", "http://"+r.Host)
		w := httptest.NewRecorder()
		h.Relay142(w, r)
		var result struct{ View continuation.View }
		if e := json.Unmarshal(w.Body.Bytes(), &result); e != nil {
			t.Fatalf("unexpected response %d: %s", w.Code, w.Body.String())
		}
		return w.Code, result.View
	}
	spec := continuation.Example(time.Now().UTC())
	spec.Rules = continuation.Rules{Match: "all", Conditions: []continuation.Rule{{Kind: "milestone", Name: "fixture-milestone-not-reached"}}}
	code, v := call(map[string]any{"action": "draft", "spec": spec})
	if code != 200 || v.ID == "" {
		t.Fatalf("draft failed: %d %+v", code, v)
	}
	id := v.ID
	if _, e := os.Stat(filepath.Join(h.store.Path()+".relay142", "relay.sqlite3")); !os.IsNotExist(e) {
		t.Fatalf("desktop unexpectedly created a second capacity ledger: %v", e)
	}
	db, e := h.openDispatchDB()
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	for _, item := range []struct{ action, digest string }{{"source", v.SourceApproval}, {"destination", v.DestinationApproval}, {"allow-auto-api", v.APIPermission}} {
		if code, _ := call(map[string]any{"action": item.action, "id": id, "digest": item.digest}); code != 200 {
			t.Fatalf("%s failed: %d", item.action, code)
		}
	}
	// Seed precisely the reservation already owned by a trusted desktop task.
	// The relay HTTP endpoint cannot supply or create it on the caller's behalf.
	if _, e := db.ExecContext(ctx, "INSERT INTO dispatch_capacity(platform,account,run,finished_at) VALUES (?,?,?,NULL)", spec.Source.Platform, spec.Source.Account, "existing-desktop-run"); e != nil {
		t.Fatal(e)
	}
	if code, v := call(map[string]any{"action": "run", "id": id}); code != 409 || v.RunID != "" {
		t.Fatalf("relay bypassed desktop lease: %d %+v", code, v)
	}
	var owner string
	if e := db.QueryRowContext(ctx, "SELECT run FROM dispatch_capacity WHERE platform=? AND account=?", spec.Source.Platform, spec.Source.Account).Scan(&owner); e != nil || owner != "existing-desktop-run" {
		t.Fatalf("relay touched existing lease: %s %v", owner, e)
	}
	var n int
	if e := db.QueryRowContext(ctx, "SELECT count(*) FROM relay_runs WHERE task=?", id).Scan(&n); e != nil || n != 0 {
		t.Fatalf("blocked relay emitted run: %d %v", n, e)
	}
	if _, e := db.ExecContext(ctx, "DELETE FROM dispatch_capacity WHERE run=?", owner); e != nil {
		t.Fatal(e)
	}
	code, v = call(map[string]any{"action": "run", "id": id})
	if code != 200 || v.RunID == "" || v.ID != id || string(v.Phase) != "running" {
		t.Fatalf("authorized fixture did not advance after lease clearance: %d %+v", code, v)
	}
	q, e := dispatchqueue.New(ctx, db, 1)
	if e != nil {
		t.Fatal(e)
	}
	if held, e := q.MixedBlocked(ctx, true); e != nil || held {
		t.Fatalf("an isolated fixture blocked the global ordinary-workspace fence: %t %v", held, e)
	}
	// Genuine old/unclassified runs still take the conservative workspace fence.
	if _, e := db.ExecContext(ctx, "INSERT INTO dispatch_tasks(id,snapshot,revision) VALUES(?,?,1)", "unclassified-local", `{"Phase":"running","RunID":"legacy-local-run"}`); e != nil {
		t.Fatal(e)
	}
	if held, e := q.MixedBlocked(ctx, true); e != nil || !held {
		t.Fatalf("unknown native run was incorrectly exempted: %t %v", held, e)
	}
}
