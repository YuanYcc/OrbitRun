// SPDX-License-Identifier: AGPL-3.0-only
package web

import (
	"context"
	"encoding/json"
	"fmt"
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

func TestP1WorkspaceBrowser(t *testing.T) {
	if os.Getenv("ORBITRUN_BROWSER_TEST") != "1" {
		t.Skip("set ORBITRUN_BROWSER_TEST=1 for the P1 desktop web UI checks")
	}
	st := openV1Store(t)
	cfg := createTestConfigWithCodex()
	cfg.APIIntegrationsEnabled = true
	cfg.APIIntegrationsDir = t.TempDir()
	username, pass := "orbitrun-fixture", "local-development-only"
	hash, err := HashPassword(pass)
	if err != nil {
		t.Fatal(err)
	}
	var requests atomic.Int32
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var parsed struct {
			Model    string
			Messages []struct{ Content string }
		}
		if err := json.NewDecoder(r.Body).Decode(&parsed); err != nil || len(parsed.Messages) != 1 || parsed.Model != "model-fixture-1" ||
			!strings.Contains(parsed.Messages[0].Content, "Reviewed context from the fixture") ||
			!strings.Contains(parsed.Messages[0].Content, "Fixture instruction.") {
			t.Error("unexpected model, context or instruction")
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		requests.Add(1)
		respondJSON(w, 200, map[string]any{"model": parsed.Model, "choices": []any{map[string]any{"message": map[string]any{"content": "The selected fixture replied."}}}})
	}))
	defer target.Close()

	// Only the explicitly selected API fixture runs, and only on loopback.
	t.Setenv("ORBITRUN_HANDOFF_COMPAT_URL", target.URL+"/v1/chat/completions")
	t.Setenv("ORBITRUN_HANDOFF_COMPAT_MODELS", "model-fixture-1")
	h := NewHandler(st, nil, slog.Default(), NewSessionStore(username, hash, st), cfg)
	srv := NewServer(0, h, slog.Default(), username, hash, "127.0.0.1", "", "fixture-metrics", nil)
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ticket := strings.Repeat("b", 64)
	go func() { _ = srv.StartDesktop(ln, ticket, username, pass) }()
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		_ = srv.httpServer.Shutdown(ctx)
	}()
	script, err := filepath.Abs("../../tests/browser/p1-workspace.spec.cjs")
	if err != nil {
		t.Fatal(err)
	}
	run := func(stage string) {
		t.Helper()
		cmd := exec.Command("node", script)
		cmd.Env = append(os.Environ(), "ORBITRUN_TEST_URL=http://"+ln.Addr().String(), "ORBITRUN_DESKTOP_TICKET="+ticket, "ORBITRUN_P1_FIXTURE="+stage)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%v: %s", err, out)
		}
		t.Log(string(out))
	}
	run("empty")
	if got := requests.Load(); got != 1 {
		t.Fatalf("the controller should call the exact fixture once after confirm, got %d", got)
	}
	for _, sample := range []struct {
		age           time.Duration
		input, output int
	}{{45 * time.Minute, 17, 5}, {5 * time.Minute, 23, 11}} {
		line := fmt.Sprintf(`{"ts":"%s","integration":"fixture-integration","provider":"openai","model":"model-fixture-1","prompt_tokens":%d,"completion_tokens":%d,"cost_usd":0.001}`,
			time.Now().UTC().Add(-sample.age).Format(time.RFC3339), sample.input, sample.output)
		insertAPIIntegrationEventForTest(t, st, line, filepath.Join(cfg.APIIntegrationsDir, "fixture.jsonl"))
	}
	run("recorded")
}
