// SPDX-License-Identifier: AGPL-3.0-only
package web

import (
	"bytes"
	"context"
	"encoding/json"
	"github.com/onllm-dev/onwatch/v2/internal/dispatchadapter"
	"github.com/onllm-dev/onwatch/v2/internal/dispatchapp"
	n "github.com/onllm-dev/onwatch/v2/internal/dispatchnotify"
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

func TestLocalNotificationCenterDesktopEntry(t *testing.T) {
	ctx := context.Background()
	db := openV1Store(t)
	hash, e := HashPassword("notices-test-pass")
	if e != nil {
		t.Fatal(e)
	}
	h := NewHandler(db, nil, slog.Default(), NewSessionStore("tester", hash, db), createTestConfigWithCodex())
	sv := NewServer(1234, h, slog.Default(), "tester", hash, "127.0.0.1", "", "", nil)
	ln, e := net.Listen("tcp4", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	base := "http://" + ln.Addr().String()
	ticket := strings.Repeat("d", 64)
	go func() { _ = sv.StartDesktop(ln, ticket, "tester", "notices-test-pass") }()
	t.Cleanup(func() { c, end := context.WithTimeout(ctx, 2*time.Second); defer end(); _ = sv.httpServer.Shutdown(c) })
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
			t.Fatalf("GET %s: %d want %d, %.100s", path, r.StatusCode, want, b)
		}
		return b
	}
	post := func(path, origin string, input any, want int) []byte {
		t.Helper()
		var payload []byte
		if str, ok := input.(string); ok {
			payload = []byte(str)
		} else {
			payload, _ = json.Marshal(input)
		}
		req, e := http.NewRequest("POST", base+path, bytes.NewReader(payload))
		if e != nil {
			t.Fatal(e)
		}
		req.Header.Set("Origin", origin)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Requested-With", "OrbitRun-Dispatch")
		res, e := client.Do(req)
		if e != nil {
			t.Fatal(e)
		}
		defer res.Body.Close()
		b, _ := io.ReadAll(res.Body)
		if res.StatusCode != want {
			t.Fatalf("POST %s: %d want %d: %.200s", path, res.StatusCode, want, b)
		}
		return b
	}
	const api = "/api/v1/dispatch-notices"
	r, e := client.Get(base + api)
	if e != nil {
		t.Fatal(e)
	}
	r.Body.Close()
	if r.StatusCode == 200 {
		t.Fatal("unauthenticated inbox")
	}
	get(desktopLoginPrefix+ticket, 302)
	if !bytes.Contains(get("/dispatch", 200), []byte("dispatchNoticesLink")) || !bytes.Contains(get("/dispatch-notifications", 200), []byte("dispatch-notices.js?v=")) {
		t.Fatal("center UI not reachable")
	}
	post(api, "https://elsewhere.invalid", map[string]any{"action": "highlights"}, 400)
	post(api, base, map[string]any{"action": "observe", "task": "x", "prompt": "no"}, 400)
	post(api, base, map[string]any{"action": "highlights", "email": "no@example.invalid"}, 400)
	post(api, base, `{"action":"ack","Action":"highlights"}`, 400)
	post(api, base, map[string]any{"action": "preferences", "timeZone": "UTC"}, 400)
	fx := &workbenchFixtures{path: t.TempDir(), workspace: t.TempDir(), home: t.TempDir()}
	fx.depleted.Store(true)
	h.SetNativeDispatchResolver(fx)
	choice := dispatchapp.Choice{Platform: dispatchadapter.Codex, Account: "private-account-marker", Model: "fixture-1", Workspace: "private-workspace-marker"}
	prompt := "not to be included in local notifications"
	b := post("/api/v1/dispatch", base, dispatchInput{Action: "create", Choice: choice, Text: prompt}, 201)
	var task dispatchapp.Task
	if e = json.Unmarshal(b, &task); e != nil || task.ID == "" {
		t.Fatal(e)
	}
	get("/api/v1/dispatch?id="+task.ID, 200)
	page := func() n.Page {
		t.Helper()
		raw := get(api, 200)
		for _, private := range []string{prompt, choice.Account, choice.Workspace, fx.workspace, "seven_day"} {
			if bytes.Contains(raw, []byte(private)) {
				t.Fatalf("sensitive detail in inbox: %q", private)
			}
		}
		var v struct{ Inbox n.Page }
		if e := json.Unmarshal(raw, &v); e != nil {
			t.Fatal(e)
		}
		return v.Inbox
	}
	if v := page(); v.Unread != 0 || len(v.Items) != 0 {
		t.Fatal("read-only inspect emitted a notice", v)
	}
	run := dispatchInput{Action: "run", ID: task.ID, Revision: 0, Choice: choice, Text: prompt, Reviewed: true}
	for range 2 {
		b = post("/api/v1/dispatch", base, run, 409)
		if !bytes.Contains(b, []byte("window_exhausted")) {
			t.Fatal(string(b))
		}
	}
	v := page()
	if v.Unread != 1 || len(v.Items) != 1 || v.Items[0].Occurrences != 1 || v.Items[0].Task != task.ID || v.Items[0].Kind != n.QuotaLow {
		t.Fatal(v)
	}
	item := v.Items[0]
	post(api, base, map[string]any{"action": "ack", "id": item.ID, "version": item.Version + 1}, 409)
	if os.Getenv("ORBITRUN_NOTICES_BROWSER") == "1" {
		u, _ := url.Parse(base)
		var cookie string
		for _, c := range jar.Cookies(u) {
			if c.Name == sessionCookieName {
				cookie = c.Value
			}
		}
		if cookie == "" {
			t.Fatal("no session")
		}
		script, _ := filepath.Abs("../../tests/browser/dispatch-notices.spec.cjs")
		cmd := exec.Command("node", script)
		cmd.Env = append(os.Environ(), "ORBITRUN_TEST_URL="+base)
		meta, _ := json.Marshal(map[string]string{"name": sessionCookieName, "value": cookie, "task": task.ID})
		cmd.Stdin = bytes.NewReader(meta)
		b, e = cmd.CombinedOutput()
		if e != nil {
			t.Fatal(e, string(b))
		}
		t.Log(string(b))
	} else {
		b = post(api, base, map[string]any{"action": "highlights"}, 200)
		if !bytes.Contains(b, []byte("in-app")) {
			t.Fatal(string(b))
		}
		post(api, base, map[string]any{"action": "ack", "id": item.ID, "version": item.Version}, 200)
	}
	if v = page(); v.Unread != 0 || !v.Items[0].Acknowledged {
		t.Fatal(v)
	}
	if _, e = os.Stat(filepath.Join(fx.home, "runs")); !os.IsNotExist(e) {
		t.Fatal("reading a notification ran an agent", e)
	}
}
