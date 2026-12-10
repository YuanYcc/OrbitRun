// SPDX-License-Identifier: AGPL-3.0-only
package web

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/onllm-dev/onwatch/v2/internal/agents"
	"github.com/onllm-dev/onwatch/v2/internal/api"
)

func TestRetiredConditionalHandoffCannotReadOrDispatch(t *testing.T) {
	var calls atomic.Int64
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusBadGateway)
	}))
	defer provider.Close()
	const fakeKey = "dummy-key-for-local-test"
	endpoint := provider.URL + "/chat/completions"
	t.Setenv("ORBITRUN_HANDOFF_COMPAT_URL", endpoint)
	t.Setenv("ORBITRUN_HANDOFF_COMPAT_MODELS", "claude-test")
	t.Setenv("ORBITRUN_HANDOFF_COMPAT_API_KEY", fakeKey)
	t.Setenv("ORBITRUN_EXPERIMENTAL", "1")
	t.Setenv("ONWATCH_EXPERIMENTAL", "1")
	hashText := func(x string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(x))) }
	tok := strings.Repeat("8", 64)
	// Use the exact old on-disk format, key hash, route stamp and matching event.
	const key = "orbitrun_auto_handoff_one_shot_v1"
	const spec = `{"fullAuto":true,"autoForward":true,"project":"orbit","source":{"provider":"codex","model":"gpt-test"},"milestone":"backend-ready","target":"OpenAI-compatible","model":"claude-test","task":"legacy private project task"}`
	const event = `{"project":"orbit","source":{"provider":"codex","model":"gpt-test"},"milestone":"backend-ready","completed":["Backend compiled"],"interfaces":["POST /build"]}`
	old := fmt.Sprintf(`{"rule":%s,"status":"armed","keyHash":%q,"routeStamp":%q,"receipt":"old-proof","result":"legacy private model reply"}`, spec, hashText(tok), hashText("OpenAI-compatible\x00"+endpoint+"\x00"+fakeKey))
	db := openV1Store(t)
	if err := db.SetSetting(key, old); err != nil {
		t.Fatal(err)
	}
	pw, err := HashPassword("fixture-password-only")
	if err != nil {
		t.Fatal(err)
	}
	const prefix = "/nested"
	const rule = prefix + "/api/v1/handoff/auto-rule"
	const receiver = prefix + "/api/v1/handoff/auto-event"
	for _, experiment := range []bool{true, false, true} {
		cfg := createTestConfigWithCodex()
		cfg.Experimental = experiment
		h := NewHandler(db, nil, slog.Default(), nil, cfg)
		srv := NewServer(9211, h, slog.Default(), "fixture", pw, "127.0.0.1", prefix, "", nil)
		for _, tc := range []struct {
			method, path, body string
			login              bool
			status             int
		}{
			{"GET", rule, "", true, 410}, {"PUT", rule, spec, true, 410}, {"DELETE", rule, "", true, 410}, {"POST", receiver, event, true, 410},
			{"GET", rule, "", false, 401}, {"POST", receiver, event, false, 401},
		} {
			r := httptest.NewRequest(tc.method, "http://127.0.0.1:9211"+tc.path, strings.NewReader(tc.body))
			r.RemoteAddr = "127.0.0.1:28341"
			r.Header.Set("X-Requested-With", "soundingline")
			if tc.login {
				r.SetBasicAuth("fixture", "fixture-password-only")
			} else {
				r.Header.Set("Authorization", "Bearer "+tok)
			}
			w := httptest.NewRecorder()
			srv.httpServer.Handler.ServeHTTP(w, r)
			if w.Code != tc.status {
				t.Fatalf("experimental %v %s %s: HTTP %d, want %d", experiment, tc.method, tc.path, w.Code, tc.status)
			}
			if tc.status == 410 {
				var msg map[string]any
				err := json.Unmarshal(w.Body.Bytes(), &msg)
				if err != nil || len(msg) != 1 || msg["error"] != "legacy_automatic_handoff_retired" || w.Header().Get("Cache-Control") != "no-store" {
					t.Fatalf("not a deterministic tombstone (status %d)", w.Code)
				}
			}
			for _, secret := range []string{tok, fakeKey, "legacy private project task", "legacy private model reply", "old-proof", "routeStamp", "keyHash"} {
				if strings.Contains(w.Body.String(), secret) {
					t.Fatal("legacy data was exposed")
				}
			}
		}
	}
	after, err := db.GetSetting(key)
	if err != nil || after != old {
		t.Fatal("retired handler touched legacy state", err)
	}
	if calls.Load() != 0 {
		t.Fatalf("retired HTTP relay made %d provider calls", calls.Load())
	}
}

func TestSeparateFiveHourAndWeeklyReadings(t *testing.T) {
	db := openV1Store(t)
	now := time.Now().UTC().Truncate(time.Second)
	reset := now.Add(24 * time.Hour)
	for _, spec := range []struct {
		id         int64
		age        time.Duration
		five, week float64
	}{{2, -2 * time.Minute, 80, 10}, {1, -time.Minute, 0, 100}} {
		_, err := db.InsertCodexSnapshot(&api.CodexSnapshot{CapturedAt: now.Add(spec.age), AccountID: spec.id, Quotas: []api.CodexQuota{{Name: "five_hour", Utilization: spec.five, ResetsAt: &reset}, {Name: "seven_day", Utilization: spec.week, ResetsAt: &reset}}})
		if err != nil {
			t.Fatal(err)
		}
	}
	r := agents.StoreReader{DB: db}
	w, err := r.Window("codex")
	if err != nil {
		t.Fatal(err)
	}
	out := r.NamedWindows("codex", w, now)
	five, week := out["five_hour"], out["seven_day"]
	if !five.Fresh || !week.Fresh || five.Percent == nil || week.Percent == nil || *five.Percent != 100 || *week.Percent != 0 {
		t.Fatalf("unexpected actual separate windows: %+v", out)
	}
}
