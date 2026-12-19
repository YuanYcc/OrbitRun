// SPDX-License-Identifier: AGPL-3.0-only
package web

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"github.com/onllm-dev/onwatch/v2/internal/api"
	"github.com/onllm-dev/onwatch/v2/internal/dispatchadapter"
	"github.com/onllm-dev/onwatch/v2/internal/dispatchapp"
	"github.com/onllm-dev/onwatch/v2/internal/dispatchplan"
	"github.com/onllm-dev/onwatch/v2/internal/dispatchstate"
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

type workbenchFixtures struct {
	path, workspace, home string
	depleted, broken      atomic.Bool
}

func (f *workbenchFixtures) Resolve(_ context.Context, c dispatchapp.Choice) (dispatchapp.Profile, error) {
	dir := f.path
	name := string(c.Platform)
	if c.Platform == dispatchadapter.Claude {
		name = "claude"
	}
	now := time.Now()
	target := dispatchplan.Target{Platform: string(c.Platform), Account: c.Account, Model: c.Model}
	rem := 8000
	if f.depleted.Load() {
		rem = 0
	}
	candidate := dispatchplan.Candidate{Target: target, Healthy: true, CanStart: true, Capabilities: []string{"read-only-native-turn"}, ApplicableLimitsKnown: true, ChargeKnown: true}
	for _, id := range []string{"five_hour", "seven_day"} {
		left := 8000
		if id == "seven_day" {
			left = rem
		}
		candidate.Windows = append(candidate.Windows, dispatchplan.WindowRule{ID: id, FloorBPS: 1000, EstimatedBPS: 500, EstimateKnown: true})
		candidate.Samples = append(candidate.Samples, dispatchplan.WindowSample{ID: id, Target: target, RemainingBPS: left, ObservedAt: now, ResetsAt: now.Add(time.Hour)})
	}
	env := []string{"HOME=" + f.home, "COUNT=" + filepath.Join(f.home, "runs"), "EXPECTED_MODEL=" + c.Model}
	if f.broken.Load() {
		env = append(env, "BROKEN=1")
	}
	return dispatchapp.Profile{Choice: c, Candidate: candidate, WorkspaceIsolated: true, IncludedBillingOnly: true, Binding: dispatchadapter.Binding{ID: "fixture-" + name, Platform: c.Platform, Account: c.Account, ExactModels: []string{c.Model}, Executable: filepath.Join(dir, name), Workspace: f.workspace}, Environment: env}, nil
}
func TestNativeDispatchDesktopEntry(t *testing.T) {
	for _, k := range []string{"ORBITRUN_CODEX_PROBE_EXE", "ORBITRUN_CODEX_PROBE_SHA256", "ORBITRUN_CODEX_PROBE_HOME"} {
		t.Setenv(k, "")
	}
	if runtime.GOOS == "windows" {
		t.Skip("Linux fixture children; Windows native acceptance is separate")
	}
	py, e := exec.LookPath("python3")
	if e != nil {
		t.Fatal(e)
	}
	py, e = filepath.EvalSymlinks(py)
	if e != nil {
		t.Fatal(e)
	}
	// Test-only native substitutes use stdlib and isolated locations. No real CLI, account or network.
	fx := &workbenchFixtures{path: testhome.CanonicalTempDir(t), workspace: testhome.CanonicalTempDir(t), home: testhome.CanonicalTempDir(t)}
	child := "#!" + py + `
import sys,os,json
f=open(os.environ['COUNT'],'a');f.write(os.path.basename(sys.argv[0])+'\n');f.close()
assert not os.environ.get('ORBITRUN_TEST_MUST_NOT_LEAK')
if os.getenv('BROKEN'): print('unstructured status');sys.exit(0)
args=sys.argv[1:]; model=args[args.index('--model')+1];assert model==os.environ['EXPECTED_MODEL']
sess='0199a213-81c0-7800-8aa1-bbab2a035a53';stdin=sys.stdin.read()
def emit(o):print(json.dumps(o))
if os.path.basename(sys.argv[0])=='codex':
 assert args[args.index('--sandbox')+1]=='read-only' and args[-1]=='-' and '--dangerously-bypass-approvals-and-sandbox' not in args and stdin=='safe local fixture'
 emit({'type':'thread.started','thread_id':sess});emit({'type':'turn.started'});emit({'type':'item.completed','item':{'type':'agent_message','text':'fixture report'}});emit({'type':'turn.completed','usage':{'input_tokens':4,'output_tokens':2}})
else:
 x=json.loads(stdin);assert x['message']['content']=='reviewed synthetic continuation' and '--restricted' in args and '--strict-mcp-config' in args and '--resume' not in args
 sess='f572a901-caf0-4321-8333-62ab6ea911b2'
 emit({'type':'system','subtype':'init','session_id':sess,'model':model});emit({'type':'assistant','session_id':sess,'message':{'model':model,'content':[{'type':'text','text':'fixture result'}]}});emit({'type':'result','session_id':sess,'subtype':'success','user_message_uuid':x['uuid'],'is_error':False,'result':'fixture result'})
`
	for _, n := range []string{"codex", "claude"} {
		if e = os.WriteFile(filepath.Join(fx.path, n), []byte(child), 0700); e != nil {
			t.Fatal(e)
		}
	}
	t.Setenv("ORBITRUN_TEST_MUST_NOT_LEAK", "hidden-marker")
	st := openV1Store(t)
	hash, e := HashPassword("short-test-login")
	if e != nil {
		t.Fatal(e)
	}
	sessions := NewSessionStore("tester", hash, st)
	cfg := createTestConfigWithCodex()
	h := NewHandler(st, nil, slog.Default(), sessions, cfg)
	srv := NewServer(1234, h, slog.Default(), "tester", hash, "127.0.0.1", "", "", nil)
	ln, e := net.Listen("tcp4", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	ticket := strings.Repeat("a", 64)
	base := "http://" + ln.Addr().String()
	go func() { _ = srv.StartDesktop(ln, ticket, "tester", "short-test-login") }()
	t.Cleanup(func() {
		ctx, done := context.WithTimeout(context.Background(), 2*time.Second)
		defer done()
		_ = srv.httpServer.Shutdown(ctx)
	})
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar, Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	api := func(method, path string, input any, origin string) (int, []byte) {
		var raw []byte
		if input != nil {
			raw, _ = json.Marshal(input)
		}
		req, e := http.NewRequest(method, base+path, bytes.NewReader(raw))
		if e != nil {
			t.Error(e)
			return 0, nil
		}
		if method == "POST" {
			req.Header.Set("Origin", origin)
			req.Header.Set("X-Requested-With", "OrbitRun-Dispatch")
			req.Header.Set("Content-Type", "application/json")
		}
		out, e := client.Do(req)
		if e != nil {
			t.Error(e)
			return 0, nil
		}
		defer out.Body.Close()
		raw, e = io.ReadAll(out.Body)
		if e != nil {
			t.Error(e)
		}
		return out.StatusCode, raw
	}
	post := func(in dispatchInput, want int) []byte {
		t.Helper()
		code, raw := api("POST", "/api/v1/dispatch", in, base)
		if code != want {
			t.Fatalf("action %s: %d want %d: %s", in.Action, code, want, raw)
		}
		return raw
	}
	parse := func(raw []byte) dispatchapp.Task {
		t.Helper()
		var v dispatchapp.Task
		if e := json.Unmarshal(raw, &v); e != nil {
			t.Fatal(e)
		}
		return v
	}
	result := func(raw []byte) dispatchapp.Result {
		t.Helper()
		var v dispatchapp.Result
		if e := json.Unmarshal(raw, &v); e != nil {
			t.Fatal(e)
		}
		return v
	}
	code, _ := api("GET", "/api/v1/dispatch", nil, "")
	if code == 200 {
		t.Fatal("unauthenticated desktop API accessible")
	}
	code, _ = api("GET", desktopLoginPrefix+ticket, nil, "")
	if code != 302 {
		t.Fatal(code)
	}
	code, page := api("GET", "/dispatch", nil, "")
	if code != 200 || !bytes.Contains(page, []byte("native-dispatch.js")) {
		t.Fatalf("no workbench: %d %.80s", code, page)
	}
	code, raw := api("GET", "/", nil, "")
	if code != 200 || !bytes.Contains(raw, []byte("native-dispatch-link")) {
		t.Fatalf("dashboard has no workbench link: %d", code)
	}
	// The standard host installs a passive production registry; no executable is selected here.
	observeInput := dispatchInput{Action: "observe-codex", Choice: dispatchapp.Choice{Platform: dispatchadapter.Codex, Model: "fixture-1"}}
	post(observeInput, 400)
	observeInput.Reviewed = true
	if raw := post(observeInput, 409); !bytes.Contains(raw, []byte("probe_requires_pinned_cli_and_dedicated_profile")) {
		t.Fatalf("production probe registry: %s", raw)
	}
	observeInput.Choice.Workspace = "never-a-probe-scope"
	post(observeInput, 400)
	a := dispatchapp.Choice{Platform: dispatchadapter.Codex, Account: "local-a", Model: "gpt-fixture-1", Workspace: "approved-tree"}
	b := dispatchapp.Choice{Platform: dispatchadapter.Claude, Account: "local-b", Model: "claude-fixture-1", Workspace: a.Workspace}
	// The real desktop route defaults LOCKED even after a fresh explicit coding
	// decision. No provider is contacted and the ordinary read-only grant is unchanged.
	codingTask := parse(post(dispatchInput{Action: "create", Choice: a, Text: "offline coding gate only"}, 201))
	codingAttempt := dispatchInput{Action: "codex-coding-fresh", ID: codingTask.ID, Choice: a, Text: "offline coding gate only", Reviewed: true, CodingEffort: "high"}
	post(codingAttempt, 400)
	codingAttempt.CodingScope = "fresh-workspace-write-no-extra-charge"
	if raw := post(codingAttempt, 409); !bytes.Contains(raw, []byte("verified_native_coding_authority_unavailable")) {
		t.Fatal(string(raw))
	}
	if got := parse(post(dispatchInput{Action: "cancel", ID: codingTask.ID, Revision: codingTask.Revision}, 200)); got.Phase != dispatchstate.Cancelled || got.RunID != "" {
		t.Fatal("locked coding attempted a reservation")
	}
	input := dispatchInput{Action: "create", ExpectedReplyDigest: dispatchadapter.TextDigest("fixture result"), Choice: a, Text: "safe local fixture"}
	code, _ = api("POST", "/api/v1/dispatch", input, "https://elsewhere.invalid")
	if code != 400 {
		t.Fatal("origin guard", code)
	}
	code, _ = api("POST", "/api/v1/dispatch", map[string]any{"action": "create", "executable": "/tmp/no", "remaining": 100}, base)
	if code != 400 {
		t.Fatal("untrusted facts accepted", code)
	}
	task := parse(post(input, 201))
	if task.ID == "" || task.Phase != dispatchstate.Pending || strings.Contains(string(postRead(t, client, base, task.ID)), input.Text) {
		t.Fatal("bad draft")
	}
	run := dispatchInput{Action: "run", ID: task.ID, Revision: task.Revision, Choice: a, Text: input.Text, Reviewed: true}
	denied := result(post(run, 409))
	if len(denied.Readiness.Reasons) != 1 || denied.Readiness.Reasons[0].Code != "account_workspace_binding_unavailable" {
		t.Fatal(denied)
	}
	h.SetNativeDispatchResolver(fx)
	fx.depleted.Store(true)
	denied = result(post(run, 409))
	if denied.Readiness.Reasons[0].Code != "window_exhausted" {
		t.Fatal(denied)
	}
	if _, e = os.Stat(filepath.Join(fx.home, "runs")); !os.IsNotExist(e) {
		t.Fatal("child started despite blocked quota")
	}
	fx.depleted.Store(false)
	bad := run
	bad.Text += " changed"
	post(bad, 400)
	bad = run
	bad.Choice = b
	post(bad, 400)
	done := result(post(run, 200)).Task
	if done.Phase != dispatchstate.Verifying || done.Evidence == nil || done.Evidence.ObservedModel != "" {
		t.Fatal(done)
	}
	post(run, 409)
	paused := parse(post(dispatchInput{Action: "checkpoint", ID: task.ID, Revision: done.Revision}, 200))
	if paused.Phase != dispatchstate.Paused {
		t.Fatal(paused)
	}
	cont := dispatchInput{Action: "continue", ID: task.ID, Revision: paused.Revision, Text: "reviewed synthetic continuation", Choice: b, Reviewed: true}
	changed := cont
	changed.Choice.Workspace = "other"
	post(changed, 400)
	done = result(post(cont, 200)).Task
	if done.Phase != dispatchstate.Verifying || done.Evidence == nil || done.Evidence.Target != b || done.Evidence.ObservedModel != b.Model {
		t.Fatal(done)
	}
	verified := parse(post(dispatchInput{Action: "verify", ID: task.ID, Revision: done.Revision}, 200))
	if verified.Phase != dispatchstate.Completed {
		t.Fatal(verified)
	}
	data, e := os.ReadFile(filepath.Join(fx.home, "runs"))
	if e != nil || string(data) != "codex\nclaude\n" {
		t.Fatal(string(data), e)
	}
	// A double click at the same revision admits at most one child.
	fx.broken.Store(false)
	fresh := parse(post(input, 201))
	run.ID = fresh.ID
	var ok atomic.Int32
	var wg sync.WaitGroup
	for range 6 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			c, _ := api("POST", "/api/v1/dispatch", run, base)
			if c == 200 {
				ok.Add(1)
			}
		}()
	}
	wg.Wait()
	if ok.Load() != 1 {
		t.Fatal("simultaneous admissions", ok.Load())
	}
	data, _ = os.ReadFile(filepath.Join(fx.home, "runs"))
	if string(data) != "codex\nclaude\ncodex\n" {
		t.Fatalf("duplicates: %q", data)
	}
	if os.Getenv("ORBITRUN_DISPATCH_BROWSER") == "1" {
		u, _ := url.Parse(base)
		var cookie *http.Cookie
		for _, item := range jar.Cookies(u) {
			if item.Name == sessionCookieName {
				cookie = item
			}
		}
		if cookie == nil {
			t.Fatal("test-only bootstrap did not issue a cookie")
		}
		script, _ := filepath.Abs("../../tests/browser/native-dispatch.spec.cjs")
		cmd := exec.Command("node", script)
		cmd.Env = append(os.Environ(), "ORBITRUN_TEST_URL="+base)
		input, _ := json.Marshal(map[string]string{"name": cookie.Name, "value": cookie.Value})
		cmd.Stdin = bytes.NewReader(input)
		out, e := cmd.CombinedOutput()
		if e != nil {
			t.Fatalf("desktop web UI %v: %s", e, out)
		}
		t.Log(string(out))
	}
	badRun := parse(post(input, 201))
	fx.broken.Store(true)
	run.ID = badRun.ID
	post(run, 409)
	snapshot := result(postRead(t, client, base, run.ID)).Task
	if snapshot.Phase != dispatchstate.NeedsEvidence {
		t.Fatal(snapshot)
	}
	post(dispatchInput{Action: "reconcile", ID: run.ID}, 409)
	post(run, 409)
	fresh = parse(post(input, 201))
	run.ID = fresh.ID
	blockedRun := result(post(run, 409))
	if len(blockedRun.Readiness.Reasons) == 0 || blockedRun.Readiness.Reasons[0].Code != "account_capacity_or_new_measurement_required" {
		t.Fatal("uncertain prior turn should hold its shared account capacity", blockedRun)
	}
	t.Log("PASS authenticated native desktop routes: default unbound, exhausted week, immutable reviewed input, exact target, reservation, Codex fixture receipt, verified-stop checkpoint, separately reviewed Claude fixture new-session handoff, separate exact-output verification, uncertain-state reconciliation and concurrent replay protection. No real provider contact.")
}
func postRead(t *testing.T, c *http.Client, base, id string) []byte {
	t.Helper()
	r, e := c.Get(fmt.Sprintf("%s/api/v1/dispatch?id=%s", base, id))
	if e != nil {
		t.Fatal(e)
	}
	defer r.Body.Close()
	b, e := io.ReadAll(r.Body)
	if e != nil {
		t.Fatal(e)
	}
	return b
}

func TestDispatchReadingsRetainSourceAndNeverCrossAccounts(t *testing.T) {
	st := openV1Store(t)
	h := &Handler{store: st}
	now := time.Now().UTC()
	reset := now.Add(time.Hour)
	c := dispatchapp.Choice{Platform: dispatchadapter.Codex, Account: "db:1", Model: "gpt-fixture-1", Workspace: "demo"}
	if _, e := st.InsertCodexSnapshot(&api.CodexSnapshot{AccountID: 1, CapturedAt: now, Quotas: []api.CodexQuota{{Name: "five_hour", Utilization: 24, ResetsAt: &reset}, {Name: "seven_day", Utilization: 100, ResetsAt: &reset}}}); e != nil {
		t.Fatal(e)
	}
	a := h.observeNative(c, now)
	if a.AccountScope != "db:1" || len(a.Windows) != 2 || a.Windows[0].Remaining != 76 || a.Windows[1].Remaining != 0 || !a.Windows[0].Fresh {
		t.Fatal(a)
	}
	c.Account = "db:999"
	if b := h.observeNative(c, now); len(b.Windows) != 0 {
		t.Fatal("mixed account samples", b)
	}
	c.Account = "db:1"
	if a = h.observeNative(c, now.Add(3*time.Minute)); a.Windows[0].Fresh {
		t.Fatal("stale evidence")
	}
}
