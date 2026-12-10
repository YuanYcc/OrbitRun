// SPDX-License-Identifier: AGPL-3.0-only
package web

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/onllm-dev/onwatch/v2/internal/continuation"
	"github.com/onllm-dev/onwatch/v2/internal/continuation/localstore"
	"github.com/onllm-dev/onwatch/v2/internal/handoff"
	"github.com/onllm-dev/onwatch/v2/internal/store"
)

// Match the real desktop's private profile. testing.TempDir may create its
// numbered child with 0755 even when the enclosing test directory is private.
func openRelayDesktopStore(t *testing.T) *store.Store {
	t.Helper()
	t.Setenv("SOUNDINGLINE_VAULT_BACKEND", "file")
	dir := filepath.Join(t.TempDir(), "DesktopProfile")
	if e := localstore.MkdirPrivate(dir); e != nil {
		t.Fatal(e)
	}
	// Compare the canonical path, not the Win32 temporary-directory alias.
	dir, e := filepath.EvalSymlinks(dir)
	if e != nil {
		t.Fatal(e)
	}
	root, _, e := localstore.OpenDir(dir)
	if e != nil {
		t.Fatalf("private desktop profile: %v", e)
	}
	root.Close()
	s, e := store.New(filepath.Join(dir, "onwatch.db"))
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

// This is a functioning MANUAL OpenAI-compatible route, not a dummy environment
// flag. One expressly manual request must work; not one relay operation may use it.
// It is a loopback-only test server, not a provider/account acceptance test.
func TestRelay142ManualAPIRouteNeverBecomesAutomatic(t *testing.T) {
	var calls atomic.Int32
	endpoint := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		var msg struct {
			Model    string
			Messages []json.RawMessage
		}
		if json.NewDecoder(r.Body).Decode(&msg) != nil || msg.Model != "dest-fixture-7" || len(msg.Messages) != 1 {
			t.Error("unexpected manual route request")
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"model":"dest-fixture-7","choices":[{"message":{"content":"local response"}}]}`))
	}))
	defer endpoint.Close()
	t.Setenv("ORBITRUN_HANDOFF_COMPAT_URL", endpoint.URL+"/v1/chat/completions")
	t.Setenv("ORBITRUN_HANDOFF_COMPAT_MODELS", "dest-fixture-7")
	h := &Handler{desktopUI: true, store: openRelayDesktopStore(t)}
	doc, e := handoff.ReadSource([]byte(localFixture))
	if e != nil {
		t.Fatal(e)
	}
	raw, _ := json.Marshal(transferRequest{Target: "OpenAI-compatible", Model: "dest-fixture-7", Conversation: doc, Source: doc.Sources[0]})
	w := httptest.NewRecorder()
	h.HandoffTransfer(w, httptest.NewRequest("POST", "/", bytes.NewReader(raw)))
	if w.Code != 200 || calls.Load() != 1 {
		t.Fatalf("isolated manual route not proven %d %s", w.Code, w.Body)
	}
	call := func(body any) (int, struct {
		View    continuation.View
		Preview continuation.Preview
		Error   string
	}) {
		t.Helper()
		b, _ := json.Marshal(body)
		req := httptest.NewRequest("POST", "http://127.0.0.1:8144/api/v1/relay142", bytes.NewReader(b))
		req.RemoteAddr = "127.0.0.1:3333"
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-OrbitRun-Relay", "1")
		req.Header.Set("Origin", "http://"+req.Host)
		rec := httptest.NewRecorder()
		h.Relay142(rec, req)
		var out struct {
			View    continuation.View
			Preview continuation.Preview
			Error   string
		}
		if e := json.Unmarshal(rec.Body.Bytes(), &out); e != nil {
			t.Fatal(rec.Code, e, rec.Body)
		}
		return rec.Code, out
	}
	spec := continuation.Example(time.Now())
	spec.Mode = "provider"
	spec.Source = continuation.Target{Platform: "Owner-Source", Account: "local-a", Model: "source-10"}
	spec.Destination = continuation.Target{Platform: "OpenAI-compatible", Account: "local-b", Model: "dest-fixture-7"}
	code, out := call(map[string]any{"action": "draft", "spec": spec})
	if code != 200 || out.View.ID == "" || out.View.APIAllowed || out.View.Plan.Destination != spec.Destination {
		t.Fatal(code, out)
	}
	act := func(action, digest string) (int, continuation.View) {
		payload := map[string]any{"action": action, "id": out.View.ID}
		if digest != "" {
			payload["digest"] = digest
		}
		c, r := call(payload)
		return c, r.View
	}
	for _, role := range []struct{ r, d string }{{"source", out.View.SourceApproval}, {"destination", out.View.DestinationApproval}} {
		if c, _ := act(role.r, role.d); c != 200 {
			t.Fatal(role.r, c)
		}
	}
	if c, v := act("run", ""); c != 409 || v.APIAllowed || v.RunID != "" || v.Reason != "automatic_api_permission_not_granted" {
		t.Fatal(c, v)
	}
	if c, v := act("allow-auto-api", out.View.APIPermission); c != 409 || v.APIAllowed || v.Reason != "no_supported_provider_contract" {
		t.Fatal(c, v)
	}
	if c, v := act("run", ""); c != 409 || v.RunID != "" || v.Reason != "automatic_api_permission_not_granted" {
		t.Fatal(c, v)
	}
	if calls.Load() != 1 {
		t.Fatal("the relay used a separately configured, working manual API")
	}
	if _, e = os.Stat(filepath.Join(h.store.Path()+".relay142", "fixture-provider.sqlite3")); !os.IsNotExist(e) {
		t.Fatal("real plan opened fixture ledger")
	}
}
func TestRelay142RejectedRequestsNeverTouchStorage(t *testing.T) {
	h := &Handler{desktopUI: true, store: openRelayDesktopStore(t)}
	for _, tc := range []struct {
		remote, origin, custom, body string
		forwarded                    bool
		want                         int
	}{
		{"127.0.0.1:1", "http://127.0.0.1:8844", "1", `{"action":"run","id":"0123456789abcdef0123456789abcdef","event":{}}`, false, 400},
		{"127.0.0.1:1", "http://127.0.0.1:8844", "1", `{"action":"run","Action":"draft","id":"abc"}`, false, 400},
		{"127.0.0.1:1", "http://127.0.0.1:8844", "", `{"action":"draft","spec":{}}`, false, 400},
		{"127.0.0.1:1", "http://wrong.invalid", "1", `{"action":"draft","spec":{}}`, false, 400},
		{"127.0.0.1:1", "http://127.0.0.1:8844", "1", `{"action":"draft","spec":{}}`, true, 404},
		{"192.0.2.1:33", "http://127.0.0.1:8844", "1", `{"action":"draft","spec":{}}`, false, 404},
	} {
		req := httptest.NewRequest("POST", "http://127.0.0.1:8844/api/v1/relay142", strings.NewReader(tc.body))
		req.RemoteAddr = tc.remote
		req.Header.Set("Origin", tc.origin)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-OrbitRun-Relay", tc.custom)
		if tc.forwarded {
			req.Header.Set("X-Forwarded-For", "192.0.2.1")
		}
		w := httptest.NewRecorder()
		h.Relay142(w, req)
		if w.Code != tc.want {
			t.Fatal(w.Code, tc.want)
		}
	}
	if _, e := os.Stat(h.store.Path() + ".relay142"); !os.IsNotExist(e) {
		t.Fatal("invalid requests touched state")
	}
}
