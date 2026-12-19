// SPDX-License-Identifier: AGPL-3.0-only
package web

import (
	"bytes"
	"context"
	"encoding/json"
	"github.com/onllm-dev/onwatch/v2/internal/dispatchadapter"
	"github.com/onllm-dev/onwatch/v2/internal/dispatchapp"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestNativeQueueDesktopEntry(t *testing.T) {
	// No registered execution provider. This entire project plan must remain local.
	st := openV1Store(t)
	hash, e := HashPassword("queue-test-password")
	if e != nil {
		t.Fatal(e)
	}
	h := NewHandler(st, nil, slog.Default(), NewSessionStore("tester", hash, st), createTestConfigWithCodex())
	srv := NewServer(1234, h, slog.Default(), "tester", hash, "127.0.0.1", "", "", nil)
	ln, e := net.Listen("tcp4", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	ticket := strings.Repeat("b", 64)
	base := "http://" + ln.Addr().String()
	go func() { _ = srv.StartDesktop(ln, ticket, "tester", "queue-test-password") }()
	t.Cleanup(func() {
		ctx, end := context.WithTimeout(context.Background(), time.Second)
		defer end()
		_ = srv.httpServer.Shutdown(ctx)
	})
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar, Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	get := func(path string, want int) []byte {
		t.Helper()
		r, e := client.Get(base + path)
		if e != nil {
			t.Fatal(e)
		}
		defer r.Body.Close()
		b, _ := io.ReadAll(r.Body)
		if r.StatusCode != want {
			t.Fatalf("GET %s -> %d want %d", path, r.StatusCode, want)
		}
		return b
	}
	get(desktopLoginPrefix+ticket, 302)
	if !bytes.Contains(get("/dispatch", 200), []byte("native-dispatch-queue.js?v=")) {
		t.Fatal("new panel or fingerprint missing")
	}
	api := func(input any, origin string, want int) []byte {
		t.Helper()
		b, _ := json.Marshal(input)
		r, e := http.NewRequest("POST", base+"/api/v1/dispatch", bytes.NewReader(b))
		if e != nil {
			t.Fatal(e)
		}
		r.Header.Set("Origin", origin)
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("X-Requested-With", "OrbitRun-Dispatch")
		res, e := client.Do(r)
		if e != nil {
			t.Fatal(e)
		}
		defer res.Body.Close()
		out, _ := io.ReadAll(res.Body)
		if res.StatusCode != want {
			t.Fatalf("%v %d want %d -> %s", input, res.StatusCode, want, out)
		}
		return out
	}
	choice := dispatchapp.Choice{Platform: dispatchadapter.Codex, Account: "local-draft", Model: "fixture-1", Workspace: "draft-tree"}
	mk := func() dispatchapp.Task {
		t.Helper()
		out := api(dispatchInput{Action: "create", Choice: choice, Text: "prepared locally only"}, base, 201)
		var v dispatchapp.Task
		if json.Unmarshal(out, &v) != nil || v.ID == "" {
			t.Fatal(string(out))
		}
		return v
	}
	parent, child, third := mk(), mk(), mk()
	fifty := 50
	plan := dispatchInput{Action: "queue-plan", ID: parent.ID, Priority: &fifty}
	api(plan, "https://foreign.invalid", 400)
	poisoned := plan
	poisoned.Text = "never a provider prompt"
	api(poisoned, base, 400)
	poisoned = plan
	poisoned.Reviewed = true
	api(poisoned, base, 400)
	api(map[string]any{"action": "queue-plan", "id": parent.ID, "priority": 50, "path": "/tmp/forbidden"}, base, 400)
	got := api(plan, base, 200)
	var p dispatchapp.Task
	if json.Unmarshal(got, &p) != nil || p.Queue == nil || p.Queue.WorkspaceBound || p.Queue.LeaseHeld || p.RunID != "" {
		t.Fatal(string(got))
	}
	if !bytes.Contains(api(plan, base, 409), []byte("already_planned")) {
		t.Fatal("duplicate not rejected")
	}
	plan.ID = child.ID
	plan.DependsOn = []string{parent.ID}
	var c dispatchapp.Task
	got = api(plan, base, 200)
	if json.Unmarshal(got, &c) != nil || len(c.Queue.DependsOn) != 1 || c.Queue.DependsOn[0] != parent.ID || !c.Queue.DependencyBlocked {
		t.Fatal(string(got))
	}
	plan.ID = third.ID
	plan.DependsOn = []string{third.ID}
	if !bytes.Contains(api(plan, base, 400), []byte("cycle")) {
		t.Fatal("self cycle accepted")
	}
	api(dispatchInput{Action: "queue-bind", ID: parent.ID}, base, 400)
	if !bytes.Contains(api(dispatchInput{Action: "queue-bind", ID: parent.ID, Reviewed: true}, base, 409), []byte("workspace_not_bound")) {
		t.Fatal("unverified workspace bound")
	}
	if !bytes.Contains(api(dispatchInput{Action: "run", ID: parent.ID, Choice: choice, Text: "prepared locally only", Reviewed: true}, base, 409), []byte("binding_unavailable")) {
		t.Fatal("unbound plan ran a turn")
	}
	if !bytes.Contains(get("/api/v1/dispatch?id="+child.ID, 200), []byte(parent.ID)) {
		t.Fatal("local relationship lost")
	}
	if os.Getenv("ORBITRUN_QUEUE_BROWSER") == "1" {
		u, _ := url.Parse(base)
		var cookie *http.Cookie
		for _, c := range jar.Cookies(u) {
			if c.Name == sessionCookieName {
				cookie = c
			}
		}
		if cookie == nil {
			t.Fatal("missing test session")
		}
		script, _ := filepath.Abs("../../tests/browser/native-dispatch-queue.spec.cjs")
		cmd := exec.Command("node", script)
		cmd.Env = append(os.Environ(), "ORBITRUN_TEST_URL="+base)
		metadata, _ := json.Marshal(map[string]string{"name": cookie.Name, "value": cookie.Value, "parent": parent.ID, "child": child.ID, "third": third.ID})
		cmd.Stdin = bytes.NewReader(metadata)
		out, e := cmd.CombinedOutput()
		if e != nil {
			t.Fatalf("queue Chromium: %v: %s", e, out)
		}
		t.Log(string(out))
	}
}
