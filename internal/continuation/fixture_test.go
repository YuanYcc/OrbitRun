// SPDX-License-Identifier: AGPL-3.0-only
package continuation

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"reflect"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	_ "modernc.org/sqlite"
)

func TestFixtureDurableIsolatedTwoAgentReceipts(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "independent-fixture.db")
	open := func() (*sql.DB, Broker) {
		db, e := sql.Open("sqlite", path)
		if e != nil {
			t.Fatal(e)
		}
		db.SetMaxOpenConns(1)
		b, e := NewFixture(ctx, db)
		if e != nil {
			db.Close()
			t.Fatal(e)
		}
		return db, b
	}
	db, b := open()
	defer func() { db.Close() }()
	spec := Example(time.Now())
	if e := spec.validate(); e != nil || !hex64.MatchString(spec.ExpectedResultSHA256) {
		t.Fatal("example invalid", e)
	}
	sb, e := b.bind(ctx, spec.Source, spec.Workspace, 0)
	if e != nil || !sb.API || len(sb.Candidate.Samples) != 2 {
		t.Fatalf("source bind %+v %v", sb, e)
	}
	if ok, why := checkBinding(sb, spec, spec.Source, 0, time.Now()); !ok {
		t.Fatal(why)
	}
	dest, e := b.bind(ctx, spec.Destination, spec.Workspace, 0)
	if e != nil || dest.ID == sb.ID {
		t.Fatal("dest binding", e)
	}
	if ok, why := checkBinding(dest, spec, spec.Destination, 0, time.Now()); !ok {
		t.Fatal(why)
	}
	wrong := spec.Destination
	wrong.Account = spec.Source.Account
	if _, e = b.bind(ctx, wrong, spec.Workspace, 0); !errors.Is(e, ErrBlocked) {
		t.Fatal("wrong account not blocked", e)
	}
	if _, e = b.bind(ctx, spec.Source, "wrong-workspace", 0); !errors.Is(e, ErrBlocked) {
		t.Fatal("wrong workspace not blocked", e)
	}
	first, e := sourceInput(spec)
	if e != nil {
		t.Fatal(e)
	}
	makeKey := func(role string, v binding, raw []byte) key {
		return key{Task: "task-1", Run: "same-run-1", Role: role, Target: v.Target, Workspace: v.Workspace, Binding: v.ID, InputDigest: sum(raw), Cap: 0}
	}
	sk := makeKey("source", sb, first)
	if _, e = b.observe(ctx, sk); !errors.Is(e, ErrUncertain) {
		t.Fatal("observe created job", e)
	}
	if _, e = b.stop(ctx, sk, "stop-1"); !errors.Is(e, ErrUncertain) {
		t.Fatal("stop created job", e)
	}
	var wg sync.WaitGroup
	var count atomic.Int32
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, e := b.start(ctx, sk, first)
			if e == nil {
				count.Add(1)
			} else if !errors.Is(e, ErrConflict) {
				t.Errorf("unexpected duplicate err %v", e)
			}
		}()
	}
	wg.Wait()
	if count.Load() != 1 {
		t.Fatalf("expected only one source start, got %d", count.Load())
	}
	a, e := b.observe(ctx, sk)
	if e != nil || !validateReceipt(a, sk) || a.Seq != 1 || a.Facts.State != "running" || len(a.Completed) != 1 {
		t.Fatal("no valid source result", e)
	}
	if p := judge(spec, a.Facts, time.Now()); !p.Matched {
		t.Fatalf("source simulation did not match both windows and observed milestone: %+v", p)
	}
	if _, e = b.start(ctx, makeKey("destination", dest, first), first); !errors.Is(e, ErrInput) {
		t.Fatal("destination accepted original source input", e)
	}
	if _, e = b.start(ctx, makeKey("destination", dest, []byte(a.Session)), []byte(a.Session)); !errors.Is(e, ErrInput) {
		t.Fatal("destination accepted source session", e)
	}
	aStop, e := b.stop(ctx, sk, "stop-1")
	if e != nil || aStop.StopID != "stop-1" || aStop.Seq != 2 || aStop.Facts.State != "stopped" {
		t.Fatal("stop ack not exact", e)
	}
	if r, e := b.stop(ctx, sk, "stop-1"); e != nil || !reflect.DeepEqual(r, aStop) {
		t.Fatal("explicit same stop not stable", e)
	}
	if _, e = b.stop(ctx, sk, "other-stop"); !errors.Is(e, ErrConflict) {
		t.Fatal("wrong stop superseded selected stop", e)
	}
	packet, _, e := makeEnvelope(spec, aStop.Completed)
	if e != nil {
		t.Fatal(e)
	}
	dk := makeKey("destination", dest, packet)
	if _, e = b.observe(ctx, dk); !errors.Is(e, ErrUncertain) {
		t.Fatal("cross-role lookup found source despite same run ID", e)
	}
	dirty := bytes.Replace(packet, []byte("completed"), []byte("pending"), 1)
	if _, e = b.start(ctx, makeKey("destination", dest, dirty), dirty); !errors.Is(e, ErrInput) {
		t.Fatal("destination accepted dirty bytes", e)
	}
	r, e := b.start(ctx, dk, packet)
	if e != nil || !validateReceipt(r, dk) || r.Facts.State != "returned" || r.Session == a.Session || r.ResultDigest != spec.ExpectedResultSHA256 {
		t.Fatal("wrong synthetic destination", e)
	}
	if raw, e := b.stop(ctx, dk, "dest-stop"); e != nil || raw.Facts.State != "returned" || raw.Seq != 2 || raw.StopID != "dest-stop" {
		t.Fatal("terminal state lost", e)
	}
	other := spec
	other.Steps = append([]Step(nil), spec.Steps...)
	other.Steps[1].Text = "Different reviewed instruction."
	alternate, _, e := makeEnvelope(other, aStop.Completed)
	if e != nil {
		t.Fatal(e)
	}
	altKey := makeKey("destination", dest, alternate)
	altKey.Run = "different-run"
	alt, e := b.start(ctx, altKey, alternate)
	if e != nil || alt.ResultDigest == r.ResultDigest {
		t.Fatal("destination ignored reviewed content or echoed expected", e)
	}
	if e = db.Close(); e != nil {
		t.Fatal(e)
	}
	db, b = open()
	aReload, e := b.observe(ctx, sk)
	if e != nil || !reflect.DeepEqual(aReload, aStop) {
		t.Fatal("source not durable or mutated", e)
	}
	dReload, e := b.observe(ctx, dk)
	if e != nil || dReload.ResultDigest != r.ResultDigest || dReload.StopID != "dest-stop" || dReload.Seq != 2 {
		t.Fatal("destination not durable", e)
	}
	if _, e = b.start(ctx, dk, packet); !errors.Is(e, ErrConflict) {
		t.Fatal("duplicate replay after process reload accepted", e)
	}
}
