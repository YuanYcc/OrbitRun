// SPDX-License-Identifier: AGPL-3.0-only
package web

import (
	"context"
	"log/slog"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestRelay142ProviderPlansBrowser(t *testing.T) {
	if os.Getenv("ORBITRUN_RELAY_PLANS_BROWSER") != "1" {
		t.Skip("ORBITRUN_RELAY_PLANS_BROWSER=1: existing Playwright + Chromium")
	}
	st := openRelayDesktopStore(t)
	cfg := createTestConfigWithCodex()
	const user = "relay-plans-fixture"
	const password = "relay-plans-local-isolated"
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
	script, e := filepath.Abs("../../tests/browser/relay142-provider-plans.spec.cjs")
	if e != nil {
		t.Fatal(e)
	}
	ctx, c := context.WithTimeout(context.Background(), time.Minute)
	defer c()
	cmd := exec.CommandContext(ctx, "node", script)
	cmd.Env = append(os.Environ(), "ORBITRUN_TEST_URL=http://"+ln.Addr().String(), "ORBITRUN_DESKTOP_TICKET="+ticket)
	out, e := cmd.CombinedOutput()
	if e != nil {
		t.Fatalf("%v\n%s", e, out)
	}
	t.Logf("%s", out)
}
