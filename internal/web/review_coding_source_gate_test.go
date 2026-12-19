// SPDX-License-Identifier: AGPL-3.0-only
package web

import (
	"bytes"
	"context"
	"encoding/json"
	a "github.com/onllm-dev/onwatch/v2/internal/dispatchadapter"
	app "github.com/onllm-dev/onwatch/v2/internal/dispatchapp"
	q "github.com/onllm-dev/onwatch/v2/internal/dispatchqueue"
	st "github.com/onllm-dev/onwatch/v2/internal/dispatchstate"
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

func TestDDesktopListsBoundNativeSourceWithNoReviewer(t *testing.T) {
	ctx := context.Background()
	db := openV1Store(t)
	const user, pass = "tester", "isolated-review-test"
	hash, e := HashPassword(pass)
	if e != nil {
		t.Fatal(e)
	}
	h := NewHandler(db, nil, slog.Default(), NewSessionStore(user, hash, db), createTestConfigWithCodex())
	server := NewServer(1234, h, slog.Default(), user, hash, "127.0.0.1", "", "", nil)
	git, e := exec.LookPath("git")
	if e != nil {
		t.Fatal(e)
	}
	// Bind the fixture and its synthetic receipt to the same canonical directory
	// as InspectGit. TempDir can retain an 8.3 name on Windows or a symlink.
	workspace, e := filepath.EvalSymlinks(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	fx := &workbenchFixtures{path: t.TempDir(), workspace: workspace, home: t.TempDir()}
	g := func(args ...string) string {
		t.Helper()
		cmd := exec.Command(git, append([]string{"-C", fx.workspace, "-c", "user.name=Offline", "-c", "user.email=offline@invalid.example", "-c", "commit.gpgsign=false"}, args...)...)
		cmd.Env = []string{"LC_ALL=C", "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=" + os.DevNull}
		b, e := cmd.CombinedOutput()
		if e != nil {
			t.Fatal(string(b), e)
		}
		return strings.TrimSpace(string(b))
	}
	g("init", "-q")
	commit := func(v string) string {
		if e := os.WriteFile(filepath.Join(fx.workspace, "sample.txt"), []byte(v+"\n"), 0600); e != nil {
			t.Fatal(e)
		}
		g("add", "sample.txt")
		g("commit", "-qm", "fixture")
		return g("rev-parse", "HEAD")
	}
	base, head := commit("old value"), commit("new value")
	scope, e := q.InspectGit(ctx, git, fx.workspace)
	if e != nil {
		t.Fatal(e)
	}
	h.SetNativeDispatchResolver(&reviewResolver{fx, scope})
	h.SetCrossReviewHost(git, nil)
	raw, e := h.openDispatchDB()
	if e != nil {
		t.Fatal(e)
	}
	defer raw.Close()
	svc, e := app.New(ctx, raw, &reviewResolver{fx, scope})
	if e != nil {
		t.Fatal(e)
	}
	ledger, e := st.NewStore(ctx, raw)
	if e != nil {
		t.Fatal(e)
	}
	target := app.Choice{Platform: a.Codex, Account: "sample-owner", Model: "sample-model-1", Workspace: "demo"}
	task, e := svc.Create(ctx, target, "private marker", "")
	if e != nil {
		t.Fatal(e)
	}
	if e = svc.Enqueue(ctx, []app.QueueSpec{{Task: task.ID}}); e != nil {
		t.Fatal(e)
	}
	run := strings.Repeat("c", 32)
	th, turn, session := "private-thread-record", "private-turn-record", "private-session-record"
	sc := (app.CodingScope{Task: task.ID, Run: run, Choice: target, Directory: fx.workspace, Effort: "high", InputDigest: task.Digest}).Digest()
	ack := a.TextDigest("codex-turn-ack:" + sc + ":" + th + ":" + turn)
	receipt := a.TextDigest("orbitrun:codex-native-terminal-v1\x00" + sc + "\x00" + th + "\x00" + turn + "\x00completed")
	var rev int64
	for _, ev := range []st.Event{st.Plan, st.Assign, st.Reserve, st.ConfirmStarted, st.ConfirmExit} {
		proof := ack
		if ev == st.ConfirmExit {
			proof = receipt
		}
		v, e := ledger.Apply(ctx, task.ID, rev, ev, st.Evidence{RunID: run, Receipt: proof})
		if e != nil {
			t.Fatal(e)
		}
		rev = v.Revision
	}
	_, e = raw.ExecContext(ctx, `INSERT INTO dispatch_coding_v1(task,run,scope,effort,message,thread,turn,stage,terminal,receipt,items,session,observed_ms,binding,terminal_source,reserved_ms,fenced_ms) VALUES(?,?,?,'high',?,?,?,'terminal','completed',?,1,?,3,?,'turn/completed',1,2)`, task.ID, run, sc, strings.Repeat("1", 32), th, turn, receipt, session, a.TextDigest("offline-placeholder"))
	if e != nil {
		t.Fatal(e)
	}
	ln, e := net.Listen("tcp4", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	host := "http://" + ln.Addr().String()
	ticket := strings.Repeat("d", 64)
	go func() { _ = server.StartDesktop(ln, ticket, user, pass) }()
	t.Cleanup(func() {
		c, stop := context.WithTimeout(context.Background(), 2*time.Second)
		defer stop()
		_ = server.httpServer.Shutdown(c)
	})
	jar, _ := cookiejar.New(nil)
	cli := http.Client{Jar: jar, Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	get := func(path string, status int) *http.Response {
		t.Helper()
		r, e := cli.Get(host + path)
		if e != nil || r.StatusCode != status {
			if r != nil {
				r.Body.Close()
				t.Fatal(r.StatusCode, e)
			}
			t.Fatal(e)
		}
		return r
	}
	get(desktopLoginPrefix+ticket, 302).Body.Close()
	r := get("/api/v1/cross-review?sources=1", 200)
	var v struct {
		Sources             []app.ReviewSourceName
		TransportConfigured bool
	}
	e = json.NewDecoder(r.Body).Decode(&v)
	r.Body.Close()
	if e != nil || v.TransportConfigured || len(v.Sources) != 1 || v.Sources[0].Task != task.ID {
		t.Fatal(v, e)
	}
	get("/api/v1/cross-review?sources=1&id="+task.ID, 400).Body.Close()
	if os.Getenv("ORBITRUN_D_SOURCE_BROWSER") == "1" {
		u, _ := url.Parse(host)
		var cv string
		for _, k := range jar.Cookies(u) {
			if k.Name == sessionCookieName {
				cv = k.Value
			}
		}
		if cv == "" {
			t.Fatal("no test session")
		}
		script, _ := filepath.Abs("../../tests/browser/review-coding-source-gate.spec.cjs")
		cmd := exec.Command("node", script)
		cmd.Env = append(os.Environ(), "ORBITRUN_TEST_URL="+host)
		m, _ := json.Marshal(map[string]string{"name": sessionCookieName, "value": cv, "task": task.ID, "base": base, "head": head})
		cmd.Stdin = bytes.NewReader(m)
		out, e := cmd.CombinedOutput()
		if e != nil {
			t.Fatal(string(out), e)
		}
		t.Log(string(out))
	}
}
