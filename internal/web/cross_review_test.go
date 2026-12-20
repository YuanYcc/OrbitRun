// SPDX-License-Identifier: AGPL-3.0-only
package web

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	cr "github.com/onllm-dev/onwatch/v2/internal/crossreview"
	da "github.com/onllm-dev/onwatch/v2/internal/dispatchadapter"
	app "github.com/onllm-dev/onwatch/v2/internal/dispatchapp"
	n "github.com/onllm-dev/onwatch/v2/internal/dispatchnotify"
	dp "github.com/onllm-dev/onwatch/v2/internal/dispatchplan"
	q "github.com/onllm-dev/onwatch/v2/internal/dispatchqueue"
	"github.com/onllm-dev/onwatch/v2/internal/testutil/testhome"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type reviewResolver struct {
	*workbenchFixtures
	scope q.Worktree
}

func (r *reviewResolver) Resolve(ctx context.Context, c app.Choice) (app.Profile, error) {
	p, e := r.workbenchFixtures.Resolve(ctx, c)
	p.QueueWorktree = r.scope
	return p, e
}

type browserReviewHost struct {
	calls, lookups atomic.Int32
	held           bool
	allAgree       bool
	receipts       sync.Map
}

func (h *browserReviewHost) Observe(_ context.Context, t cr.Target) (cr.Capabilities, error) {
	n := time.Now()
	c := dp.Candidate{Target: t, Healthy: true, CanStart: true, Capabilities: []string{"scoped-packet-review"}, ApplicableLimitsKnown: true, ChargeKnown: true, Windows: []dp.WindowRule{{ID: "included", EstimateKnown: true, EstimatedBPS: 20}}, Samples: []dp.WindowSample{{Target: t, ID: "included", RemainingBPS: 8000, ObservedAt: n, ResetsAt: n.Add(time.Hour)}}}
	return cr.Capabilities{Exact: t, Candidate: c, FreshSession: true, PacketOnly: true, NoTools: true, IncludedOnly: true}, nil
}
func (h *browserReviewHost) Review(_ context.Context, r cr.Request) (cr.Receipt, error) {
	h.calls.Add(1)
	rep := cr.Report{Verdict: cr.Approve}
	if r.Reviewer.Model == "fixture-3" && !h.allAgree {
		rep = cr.Report{Verdict: cr.Changes, Findings: []cr.Finding{{Evidence: r.Packet.Lines[1].ID, Severity: "major", Category: "tests", Message: "Add a boundary check for the second value."}}}
	}
	p := sha256.Sum256([]byte("test:" + r.Run))
	receipt := cr.Receipt{Terminal: true, ObservedModel: r.Reviewer.Model, Session: "session-" + r.Run, Reviewer: r.Reviewer, Run: r.Run, Round: r.Round, Digest: r.Packet.Digest, Proof: hex.EncodeToString(p[:]), Report: rep}
	if h.held && r.Reviewer.Model == "fixture-3" {
		h.receipts.Store(r.Run, receipt)
		return cr.Receipt{}, cr.ErrUncertain
	}
	return receipt, nil
}
func (h *browserReviewHost) Lookup(_ context.Context, target cr.Target, id string) (cr.Receipt, error) {
	h.lookups.Add(1)
	if v, ok := h.receipts.Load(id); ok {
		r := v.(cr.Receipt)
		if r.Reviewer == target {
			return r, nil
		}
	}
	return cr.Receipt{}, cr.ErrUncertain
}
func TestCrossReviewAuthenticatedDesktopEntry(t *testing.T) { testReviewWorkbench(t, false, false) }
func TestCrossReviewNotificationDesktopEntry(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Run("no-notice-without-dispatch", func(t *testing.T) { testReviewWorkbench(t, true, false) })
		return
	}
	t.Run("disagreement", func(t *testing.T) { testReviewWorkbench(t, true, false) })
	t.Run("consensus-still-needs-human", func(t *testing.T) { testReviewWorkbench(t, true, true) })
}
func testReviewWorkbench(t *testing.T, notice, allAgree bool) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX local child is a fixture, not a Windows acceptance test")
	}
	ctx := context.Background()
	store := openV1Store(t)
	hash, e := HashPassword("review-test-password")
	if e != nil {
		t.Fatal(e)
	}
	h := NewHandler(store, nil, slog.Default(), NewSessionStore("tester", hash, store), createTestConfigWithCodex())
	server := NewServer(1234, h, slog.Default(), "tester", hash, "127.0.0.1", "", "", nil)
	ln, e := net.Listen("tcp4", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	urlBase := "http://" + ln.Addr().String()
	ticket := strings.Repeat("d", 64)
	go func() { _ = server.StartDesktop(ln, ticket, "tester", "review-test-password") }()
	t.Cleanup(func() {
		c, cancel := context.WithTimeout(ctx, 2*time.Second)
		defer cancel()
		_ = server.httpServer.Shutdown(c)
	})
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar, Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	get := func(path string, want int) []byte {
		t.Helper()
		r, e := client.Get(urlBase + path)
		if e != nil {
			t.Fatal(e)
		}
		defer r.Body.Close()
		b, _ := io.ReadAll(r.Body)
		if r.StatusCode != want {
			t.Fatalf("%s: %d want %d: %.100s", path, r.StatusCode, want, b)
		}
		return b
	}
	// Unauthenticated cross-review data must not be readable.
	r, e := client.Get(urlBase + "/api/v1/cross-review")
	if e != nil {
		t.Fatal(e)
	}
	_ = r.Body.Close()
	if r.StatusCode == 200 {
		t.Fatal("unauthenticated review API accessible")
	}
	get(desktopLoginPrefix+ticket, 302)
	if !bytes.Contains(get("/dispatch", 200), []byte("crossReviewWorkbench")) {
		t.Fatal("no workbench entry")
	}
	page := get("/cross-review", 200)
	if !bytes.Contains(page, []byte("cross-review.js?v=")) || !bytes.Contains(page, []byte("cross-review-manual.js?v=")) || !bytes.Contains(page, []byte(`id="manualConsent"`)) {
		t.Fatal("review page or manual beta entry missing")
	}
	if !bytes.Contains(get("/static/cross-review-manual.js", 200), []byte("Manual second opinion")) {
		t.Fatal("manual beta asset missing")
	}
	post := func(body any, origin string, want int) []byte {
		t.Helper()
		b, _ := json.Marshal(body)
		req, e := http.NewRequest("POST", urlBase+"/api/v1/cross-review", bytes.NewReader(b))
		if e != nil {
			t.Fatal(e)
		}
		req.Header.Set("Origin", origin)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Requested-With", "OrbitRun-CrossReview")
		res, e := client.Do(req)
		if e != nil {
			t.Fatal(e)
		}
		defer res.Body.Close()
		out, _ := io.ReadAll(res.Body)
		if res.StatusCode != want {
			t.Fatalf("review action %d want %d: %s", res.StatusCode, want, out)
		}
		return out
	}
	post(map[string]any{"Action": "preview"}, "https://foreign.invalid", 400)
	post(map[string]any{"Action": "confirm", "Host": "malicious-bin", "Reviewed": true}, urlBase, 400)
	post(map[string]any{"Action": "confirm", "Report": map[string]bool{"approve": true}}, urlBase, 400)
	fx := &workbenchFixtures{path: testhome.CanonicalTempDir(t), workspace: testhome.CanonicalTempDir(t), home: testhome.CanonicalTempDir(t)}
	git, e := exec.LookPath("git")
	if e != nil {
		t.Fatal(e)
	}
	g := func(args ...string) string {
		t.Helper()
		cmd := exec.Command(git, append([]string{"-C", fx.workspace}, args...)...)
		cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=" + os.DevNull}
		out, e := cmd.CombinedOutput()
		if e != nil {
			t.Fatalf("%s %v", out, e)
		}
		return strings.TrimSpace(string(out))
	}
	g("init", "-q")
	write := func(name, body string) {
		if e := os.WriteFile(filepath.Join(fx.workspace, name), []byte(body), 0600); e != nil {
			t.Fatal(e)
		}
	}
	commit := func() string {
		g("add", ".")
		g("-c", "user.name=Local", "-c", "user.email=fake@invalid.example", "-c", "commit.gpgsign=false", "commit", "-qm", "fixture")
		return g("rev-parse", "HEAD")
	}
	write("math.txt", "not-for-review unchanged\nvalue = 1\n")
	write("hidden.txt", "private source baseline\n")
	base := commit()
	write("math.txt", "not-for-review unchanged\nvalue = 2\n")
	write("hidden.txt", "private source changed\n")
	head := commit()
	gitScope, e := q.InspectGit(ctx, git, fx.workspace)
	if e != nil {
		t.Fatal(e)
	}
	py, e := exec.LookPath("python3")
	if e != nil {
		t.Fatal(e)
	}
	script := "#!" + py + `
import json,sys,os
v=json.loads(sys.stdin.read());s="f572a901-caf0-4321-8333-62ab6ea911b2";m=os.environ["EXPECTED_MODEL"]
for d in [{"type":"system","subtype":"init","session_id":s,"model":m},{"type":"assistant","session_id":s,"message":{"model":m,"content":[{"type":"text","text":"fixture report"}]}},{"type":"result","session_id":s,"subtype":"success","user_message_uuid":v["uuid"],"is_error":False,"result":"fixture report"}]: print(json.dumps(d))
`
	if e = os.WriteFile(filepath.Join(fx.path, "claude"), []byte(script), 0700); e != nil {
		t.Fatal(e)
	}
	h.SetNativeDispatchResolver(&reviewResolver{fx, gitScope})
	fake := &browserReviewHost{held: notice, allAgree: allAgree}
	h.SetCrossReviewHost(git, fake)
	svc, closeDB, e := h.openNativeDispatchService(ctx)
	if e != nil {
		t.Fatal(e)
	}
	ch := app.Choice{Platform: da.Claude, Account: "owner", Model: "author-1", Workspace: "sample"}
	source, e := svc.Create(ctx, ch, "offline fixture", da.TextDigest("fixture report"))
	if e != nil {
		t.Fatal(e)
	}
	if e = svc.Enqueue(ctx, []app.QueueSpec{{Task: source.ID}}); e != nil {
		t.Fatal(e)
	}
	run, e := svc.Confirm(ctx, source.ID, 0, ch, "offline fixture", true)
	if e != nil {
		t.Fatal(e)
	}
	_, e = svc.Verify(ctx, source.ID, run.Task.Revision)
	closeDB()
	if e != nil {
		t.Fatal(e)
	}
	preview := map[string]any{"Action": "preview", "Task": source.ID, "Base": base, "Head": head, "Files": []string{"math.txt"}}
	out := post(preview, urlBase, 200)
	if !bytes.Contains(out, []byte("value = 2")) || bytes.Contains(out, []byte("not-for-review")) || bytes.Contains(out, []byte("hidden.txt")) || bytes.Contains(out, []byte(fx.workspace)) {
		t.Fatal("scope leak or missing diff", string(out))
	}
	var packet struct{ Packet cr.Packet }
	if e = json.Unmarshal(out, &packet); e != nil {
		t.Fatal(e)
	}
	// Both browser scenarios require a working review transport.
	browser := (!notice && os.Getenv("ORBITRUN_CROSSREVIEW_BROWSER") == "1") || (notice && os.Getenv("ORBITRUN_REVIEW_NOTICE_BROWSER") == "1")
	if runtime.GOOS == "linux" && browser {
		u, _ := url.Parse(urlBase)
		cookie := ""
		for _, x := range jar.Cookies(u) {
			if x.Name == sessionCookieName {
				cookie = x.Value
			}
		}
		if cookie == "" {
			t.Fatal("no test session")
		}
		meta, _ := json.Marshal(map[string]string{"name": sessionCookieName, "value": cookie, "source": source.ID, "base": base, "head": head, "allAgree": fmt.Sprint(allAgree)})
		script, _ := filepath.Abs("../../tests/browser/cross-review.spec.cjs")
		if notice {
			script, _ = filepath.Abs("../../tests/browser/cross-review-notices.spec.cjs")
		}
		cmd := exec.Command("node", script)
		cmd.Env = append(os.Environ(), "ORBITRUN_TEST_URL="+urlBase)
		cmd.Stdin = bytes.NewReader(meta)
		b, e := cmd.CombinedOutput()
		if e != nil {
			t.Fatal(e, string(b))
		}
		t.Log(string(b))
	} else {
		targets := []cr.Target{{Platform: "codex", Account: "ra", Model: "fixture-2"}, {Platform: "gemini", Account: "rb", Model: "fixture-3"}}
		create := map[string]any{"Action": "create", "Task": source.ID, "Base": base, "Head": head, "Files": []string{"math.txt"}, "Reviewers": targets, "MaxRounds": 2, "Reviewed": true, "Digest": packet.Packet.Digest}
		var o struct {
			Case                cr.Case
			Summary             cr.Summary
			TransportConfigured bool
		}
		if e = json.Unmarshal(post(create, urlBase, 200), &o); e != nil {
			t.Fatal(e)
		}
		if o.TransportConfigured != (runtime.GOOS == "linux") {
			t.Fatalf("unexpected transportConfigured=%t on %s", o.TransportConfigured, runtime.GOOS)
		}
		confirm := func(to cr.Target) map[string]any {
			return map[string]any{"Action": "confirm", "ID": o.Case.ID, "Round": 1, "Digest": packet.Packet.Digest, "Reviewer": to, "Reviewed": true}
		}
		if !o.TransportConfigured {
			var denied struct{ Error string }
			out := post(confirm(targets[0]), urlBase, http.StatusConflict)
			if err := json.Unmarshal(out, &denied); err != nil || denied.Error != "review_scope_or_reviewer_unavailable" {
				t.Fatal("expected unavailable reviewer", err, denied)
			}
			if notice {
				var ans struct{ Inbox n.Page }
				if err := json.Unmarshal(get("/api/v1/dispatch-notices", 200), &ans); err != nil {
					t.Fatal(err)
				}
				for _, item := range ans.Inbox.Items {
					if item.Source == n.ReviewSource {
						t.Fatal("refused dispatch produced a review notification", item)
					}
				}
			}
			if fake.calls.Load() != 0 || fake.lookups.Load() != 0 {
				t.Fatal("refused dispatch contacted a reviewer")
			}
			return
		}
		for i, to := range targets {
			var checkIndependentCommit func()
			body := confirm(to)
			if notice && i == 1 {
				post(body, urlBase, 409)
				var answer struct{ Inbox n.Page }
				if e = json.Unmarshal(get("/api/v1/dispatch-notices", 200), &answer); e != nil {
					t.Fatal(e)
				}
				held := false
				for _, v := range answer.Inbox.Items {
					if v.ReviewCase == o.Case.ID && v.Kind == n.ReceiptUnknown && !v.Resolved {
						held = true
					}
				}
				if !held || fake.lookups.Load() != 0 {
					t.Fatal("lost actual held state or triggered lookup by reading")
				}
				// Fail only the derived notification insert; the real original-
				// receipt reconcile must still durably finish exactly once.
				db, err := h.openDispatchDB()
				if err != nil {
					t.Fatal(err)
				}
				if _, err = db.Exec("CREATE TRIGGER break_only_test_notice BEFORE INSERT ON dn_entries WHEN NEW.source='independent-review' BEGIN SELECT RAISE(FAIL,'test sink unavailable'); END"); err != nil {
					t.Fatal(err)
				}
				checkIndependentCommit = func() {
					t.Helper()
					get("/api/v1/dispatch-notices", 503)
					var current struct{ Summary cr.Summary }
					if err := json.Unmarshal(get("/api/v1/cross-review?id="+o.Case.ID, 200), &current); err != nil || current.Summary.State != o.Summary.State || fake.calls.Load() != 2 || fake.lookups.Load() != 1 {
						t.Fatal("sink changed committed source review", err, current.Summary)
					}
					if _, err := db.Exec("DROP TRIGGER break_only_test_notice"); err != nil {
						t.Fatal(err)
					}
					db.Close()
				}
				body = map[string]any{"Action": "reconcile", "ID": o.Case.ID, "Reviewer": to}
			}
			if e = json.Unmarshal(post(body, urlBase, 200), &o); e != nil {
				t.Fatal(e)
			}
			if checkIndependentCommit != nil {
				checkIndependentCommit()
			}
		}
		want := cr.Escalated
		if allAgree {
			want = cr.Ready
		}
		if o.Summary.State != want {
			t.Fatal(o.Summary)
		}
	}
	if notice {
		var ans struct{ Inbox n.Page }
		raw := get("/api/v1/dispatch-notices?unread=1", 200)
		if e = json.Unmarshal(raw, &ans); e != nil {
			t.Fatal(e)
		}
		for _, private := range []string{"fixture-3", "fixture report", "Add a boundary", "hidden.txt", "math.txt", "private source", fx.workspace} {
			if bytes.Contains(raw, []byte(private)) {
				t.Fatal("notification data leaked private scope")
			}
		}
		want := n.ReviewEscalated
		if allAgree {
			want = n.ReviewDecision
		}
		count := 0
		for _, v := range ans.Inbox.Items {
			if v.Source == n.ReviewSource {
				count++
				if v.Kind != want || v.Task != source.ID || len(v.ReviewCase) != 32 {
					t.Fatal(v)
				}
			}
		}
		if count != 1 || fake.lookups.Load() != 1 {
			t.Fatal("extraneous or missing review notification / original lookup", count, fake.lookups.Load())
		}
	}
	if fake.calls.Load() != 2 || g("status", "--porcelain") != "" {
		t.Fatal("unexpected run count or author writes", fake.calls.Load())
	}
	if b := get("/api/v1/cross-review", 200); !bytes.Contains(b, []byte(source.ID)) || bytes.Contains(b, []byte("value =")) {
		t.Fatal(string(b))
	}
	t.Log(fmt.Sprintf("authorized product routes: 2 separately confirmed synthetic reviewers, no external access, author tree clean; source %s", source.ID[:8]))
}
