// SPDX-License-Identifier: AGPL-3.0-only
package web

import (
	"bytes"
	"context"
	"encoding/json"
	"github.com/onllm-dev/onwatch/v2/internal/handoff"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestManualDesktopGateAndFormat(t *testing.T) {
	cfg := createTestConfigWithCodex()
	cfg.Experimental = false
	h := &Handler{store: openV1Store(t), config: cfg, desktopUI: true}
	const host = "127.0.0.1:8081"
	call := func(method, url, body, origin string, fn http.HandlerFunc) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, "http://"+host+url, strings.NewReader(body))
		req.RemoteAddr = "127.0.0.1:8089"
		req.Header.Set("Origin", origin)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Requested-With", "soundingline")
		w := httptest.NewRecorder()
		fn(w, req)
		return w
	}
	const url = "/api/v1/handoff/export-source?mode=manual"
	const origin = "http://" + host
	payload := `{"source":{"provider":"Codex","model":"fixture-1"},"destination":{"provider":"Gemini","model":"fixture-2"},"text":"Owner redacted, manually approved note."}`
	w := call("POST", url, payload, origin, h.HandoffExportSource)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	var packet handoff.Manual
	if e := json.Unmarshal(w.Body.Bytes(), &packet); e != nil || packet.Kind != handoff.ManualKind {
		t.Fatal(e, packet)
	}
	if w = call("POST", "/api/v1/handoff/read", packet.Document, origin, h.HandoffRead); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	for _, v := range []string{strings.Replace(payload, "Owner redacted", "password: entirelyfakefixture", 1), strings.Replace(payload, `"text":`, `"route":"foo","text":`, 1), strings.Replace(payload, `"model":"fixture-2"`, `"model":"fixture-2","Model":"fixture-2"`, 1)} {
		if w = call("POST", url, v, origin, h.HandoffExportSource); w.Code != 400 {
			t.Fatal("unsafe input", w.Code)
		}
	}
	if w = call("POST", url, payload, "https://elsewhere.invalid", h.HandoffExportSource); w.Code != 404 {
		t.Fatal("origin guard", w.Code)
	}
	for _, dest := range []string{"Claude Code", "claude-code", "Claude", "Anthropic"} {
		v := strings.Replace(payload, `"Gemini"`, "\""+dest+"\"", 1)
		if w = call("POST", url, v, origin, h.HandoffExportSource); w.Code != 403 {
			t.Fatal("Claude off", dest, w.Code)
		}
	}
	if w = call("POST", url, strings.Replace(payload, "fixture-2", "claude-fixture-2", 1), origin, h.HandoffExportSource); w.Code != 403 {
		t.Fatal("Claude alias", w.Code)
	}
	// Re-importing a manually owned file is an integrity check, not a Claude opt-in or send.
	owned, _ := handoff.NewManual(packet.Source, handoff.Source{Provider: "Claude Code", Model: "claude-fixture-1"}, packet.Text)
	if w = call("POST", "/api/v1/handoff/read", owned.Document, origin, h.HandoffRead); w.Code != 200 {
		t.Fatal("read-only import under disabled Claude option", w.Code)
	}
	if w = call("POST", "/api/v1/handoff/read", strings.Replace(packet.Document, "fixture-2", "other-2", 1), origin, h.HandoffRead); w.Code != 400 {
		t.Fatal("tampered metadata allowed", w.Code)
	}
	h.desktopUI = false
	if w = call("POST", url, payload, origin, h.HandoffExportSource); w.Code != 404 {
		t.Fatal("remote website accepted private package")
	}
	if w = call("POST", "/api/v1/handoff/read", packet.Document, origin, h.HandoffRead); w.Code != 404 {
		t.Fatal("non desktop read")
	}

}
func TestManualDesktopBrowserRoundTrip(t *testing.T) {
	if os.Getenv("ORBITRUN_MANUAL_BROWSER") != "1" {
		t.Skip("set ORBITRUN_MANUAL_BROWSER=1 to run two real desktop services and Chromium")
	}
	t.Setenv("ORBITRUN_DSH_HOME", "")
	for _, k := range []string{"ORBITRUN_CODEX_PROBE_EXE", "ORBITRUN_CODEX_PROBE_HOME", "ORBITRUN_CODEX_PROBE_SHA256"} {
		t.Setenv(k, "")
	}
	var calls atomic.Int32
	trap := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		http.Error(w, "no provider may receive manual content", http.StatusForbidden)
	}))
	defer trap.Close()
	t.Setenv("ORBITRUN_HANDOFF_COMPAT_URL", trap.URL+"/v1/chat/completions")
	t.Setenv("ORBITRUN_HANDOFF_COMPAT_MODELS", "fixture-only-2")
	boot := func(ch string) (string, string) {
		st := openV1Store(t)
		cfg := createTestConfigWithCodex()
		cfg.Experimental = ch == "a"
		hsh, e := HashPassword("fixture-private-only")
		if e != nil {
			t.Fatal(e)
		}
		h := NewHandler(st, nil, slog.Default(), NewSessionStore("fixture", hsh, st), cfg)
		server := NewServer(0, h, slog.Default(), "fixture", hsh, "127.0.0.1", "", "", nil)
		ln, e := net.Listen("tcp4", "127.0.0.1:0")
		if e != nil {
			t.Fatal(e)
		}
		ticket := strings.Repeat(ch, 64)
		go func() { _ = server.StartDesktop(ln, ticket, "fixture", "fixture-private-only") }()
		t.Cleanup(func() {
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			_ = server.httpServer.Shutdown(ctx)
		})
		return "http://" + ln.Addr().String(), ticket
	}
	a, ta := boot("a")
	b, tb := boot("b")
	script, e := filepath.Abs("../../tests/browser/manual-handoff.spec.cjs")
	if e != nil {
		t.Fatal(e)
	}
	cmd := exec.Command("node", script)
	cmd.Env = append(os.Environ(), "MANUAL_APP_A="+a, "MANUAL_TICKET_A="+ta, "MANUAL_APP_B="+b, "MANUAL_TICKET_B="+tb)
	output, e := cmd.CombinedOutput()
	if e != nil {
		t.Fatalf("%v: %s", e, bytes.TrimSpace(output))
	}
	if calls.Load() != 0 {
		t.Fatalf("%d unexpected provider calls", calls.Load())
	}
	t.Log(string(output))
}
