// SPDX-License-Identifier: AGPL-3.0-only
package web

import (
	"context"
	"log/slog"
	"net"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/onllm-dev/onwatch/v2/internal/store"
)

func TestClaudeManualRequiresLocalDesktop(t *testing.T) {
	h := &Handler{store: openV1Store(t)}
	try := func(want int, desktop bool, method, remote, origin, fwd, body string) {
		t.Helper()
		h.desktopUI = desktop
		r := httptest.NewRequest(method, "http://127.0.0.1:8788/api/v1/ui-claude-manual", strings.NewReader(body))
		r.RemoteAddr = remote
		r.Header.Set("Origin", origin)
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("X-Requested-With", "OrbitRun-Claude-Manual")
		if fwd != "" {
			r.Header.Set("X-Forwarded-For", fwd)
		}
		w := httptest.NewRecorder()
		h.DesktopClaudeManual(w, r)
		if w.Code != want {
			t.Fatalf("status = %d, want %d: %s", w.Code, want, w.Body)
		}
	}
	const local = "127.0.0.1:4400"
	const sameOrigin = "http://127.0.0.1:8788"
	ack := `{"enabled":true,"suppressTip":false,"acknowledged":true,"riskVersion":"1"}`
	try(404, false, "GET", local, "", "", "")
	try(404, true, "GET", "192.0.2.18:4400", "", "", "")
	try(404, true, "GET", local, "", "192.0.2.18", "")
	try(403, true, "PUT", local, "https://outside.invalid", "", ack)
	try(400, true, "PUT", local, sameOrigin, "", strings.Replace(ack, `"1"`, `"unknown"`, 1))
	try(400, true, "PUT", local, sameOrigin, "", strings.Replace(ack, `"suppressTip":false`, `"suppressTip":true`, 1))
	try(400, true, "PUT", local, sameOrigin, "", strings.Replace(ack, `"acknowledged":true`, `"acknowledged":false`, 1))
	try(400, true, "PUT", local, sameOrigin, "", strings.TrimSuffix(ack, "}")+`,"account":"never accepted"}`)
	try(200, true, "PUT", local, sameOrigin, "", ack)
	got, err := h.currentClaudeManualPreference()
	if err != nil || !got.Enabled || got.SuppressTip {
		t.Fatalf("preference = %+v, %v", got, err)
	}
	if err := h.store.SetSetting(claudeManualSettingKey, `{"enabled":true,"suppressTip":true,"riskVersion":"stale"}`); err != nil {
		t.Fatal(err)
	}
	got, err = h.currentClaudeManualPreference()
	if err != nil || got.Enabled || got.SuppressTip {
		t.Fatalf("stale acknowledgment permitted: %+v, %v", got, err)
	}
}

func TestClaudeManualDesktopBrowserRestart(t *testing.T) {
	if os.Getenv("ORBITRUN_BROWSER_TEST") != "1" {
		t.Skip("set ORBITRUN_BROWSER_TEST=1 for Chromium desktop-profile restart acceptance")
	}
	t.Setenv("SOUNDINGLINE_VAULT_BACKEND", "file")
	db := filepath.Join(t.TempDir(), "profile.db")
	const username, password = "fixture", "local-test-profile"
	hash, err := HashPassword(password)
	if err != nil {
		t.Fatal(err)
	}
	script, err := filepath.Abs("../../tests/browser/claude-manual.spec.cjs")
	if err != nil {
		t.Fatal(err)
	}
	run := func(stage, ticket string) string {
		t.Helper()
		st, err := store.New(db)
		if err != nil {
			t.Fatal(err)
		}
		defer st.Close()
		h := NewHandler(st, nil, slog.Default(), NewSessionStore(username, hash, st), createTestConfigWithCodex())
		srv := NewServer(0, h, slog.Default(), username, hash, "127.0.0.1", "", "fixture-metrics", nil)
		ln, err := net.Listen("tcp4", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		go func() { _ = srv.StartDesktop(ln, ticket, username, password) }()
		defer func() {
			ctx, cancel := context.WithTimeout(context.Background(), time.Second)
			defer cancel()
			_ = srv.httpServer.Shutdown(ctx)
		}()
		base := "http://" + ln.Addr().String()
		cmd := exec.Command("node", script)
		cmd.Env = append(os.Environ(), "ORBITRUN_TEST_URL="+base, "ORBITRUN_DESKTOP_TICKET="+ticket, "ORBITRUN_CLAUDE_FIXTURE="+stage)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%v: %s", err, out)
		}
		t.Log(string(out))
		return base
	}
	first := run("initial", strings.Repeat("c", 64))
	next := run("restart", strings.Repeat("d", 64))
	if first == next {
		t.Fatal("test requires a distinct loopback origin after restart")
	}
}
