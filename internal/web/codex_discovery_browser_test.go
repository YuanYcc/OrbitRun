// SPDX-License-Identifier: AGPL-3.0-only
package web

import (
	"context"
	"log/slog"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestCodexDesktopDiscoveryBrowser(t *testing.T) {
	if os.Getenv("ORBITRUN_CODEX_DISCOVERY_BROWSER") != "1" {
		t.Skip("ORBITRUN_CODEX_DISCOVERY_BROWSER=1: existing Playwright + Chromium")
	}
	// The Chromium test runs on Linux. The Windows candidate matcher has separate fixtures.
	if runtime.GOOS != "linux" {
		t.Skip("POSIX marker shim test")
	}
	node, e := exec.LookPath("node")
	if e != nil {
		t.Fatal(e)
	}
	home, bin := t.TempDir(), filepath.Join(t.TempDir(), "external tools")
	for _, k := range []string{"HOME", "USERPROFILE", "LOCALAPPDATA", "APPDATA", "CODEX_HOME", "DSH_HOME", "XDG_CACHE_HOME"} {
		t.Setenv(k, home)
	}
	for _, k := range []string{"ORBITRUN_DSH_HOME", "ORBITRUN_DSH_READ_LOCAL", "ORBITRUN_DSH_WALLET_FILE"} {
		t.Setenv(k, "")
	}
	if e := os.Mkdir(bin, 0700); e != nil {
		t.Fatal(e)
	}
	marker := filepath.Join(home, "executed")
	t.Setenv("CODEX_DETECTION_MARKER", marker)
	shim := filepath.Join(bin, "codex")
	if e := os.WriteFile(shim, []byte("#!/bin/sh\n: > \"$CODEX_DETECTION_MARKER\"\n"), 0700); e != nil {
		t.Fatal(e)
	}
	// The isolated preview retains the host's installation PATH, not its profile.
	t.Setenv("PATH", bin)
	st := openRelayDesktopStore(t)
	cfg := createTestConfigWithCodex()
	const user = "codex-fixture"
	const password = "codex-local-isolated"
	hash, e := HashPassword(password)
	if e != nil {
		t.Fatal(e)
	}
	h := NewHandler(st, nil, slog.Default(), NewSessionStore(user, hash, st), cfg)
	server := NewServer(0, h, slog.Default(), user, hash, "127.0.0.1", "", "", nil)
	ln, e := net.Listen("tcp4", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	ticket := strings.Repeat("e", 64)
	go func() { _ = server.StartDesktop(ln, ticket, user, password) }()
	defer func() {
		ctx, c := context.WithTimeout(context.Background(), time.Second)
		defer c()
		_ = server.httpServer.Shutdown(ctx)
	}()
	script, e := filepath.Abs("../../tests/browser/codex-discovery.spec.cjs")
	if e != nil {
		t.Fatal(e)
	}
	ctx, c := context.WithTimeout(context.Background(), time.Minute)
	defer c()
	cmd := exec.CommandContext(ctx, node, script)
	cmd.Env = append(os.Environ(), "ORBITRUN_TEST_URL=http://"+ln.Addr().String(), "ORBITRUN_DESKTOP_TICKET="+ticket, "ORBITRUN_FIXTURE_SHIM="+shim, "PATH=/usr/local/bin:/usr/bin:/bin")
	out, e := cmd.CombinedOutput()
	if e != nil {
		t.Fatalf("%v\n%s", e, out)
	}
	if _, e := os.Stat(marker); !os.IsNotExist(e) {
		t.Fatal("Codex was executed")
	}
	t.Logf("%s", out)
}
