// SPDX-License-Identifier: AGPL-3.0-only
package web

import (
	"bytes"
	"context"
	"encoding/json"
	"github.com/onllm-dev/onwatch/v2/internal/dispatchadapter"
	"github.com/onllm-dev/onwatch/v2/internal/dispatchapp"
	"github.com/onllm-dev/onwatch/v2/internal/personalai"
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

type aiTestServer struct {
	base string
	c    *http.Client
	h    *Handler
}

func startAI(t *testing.T) aiTestServer {
	t.Helper()
	for _, k := range []string{"ORBITRUN_CODEX_PROBE_EXE", "ORBITRUN_CODEX_PROBE_SHA256", "ORBITRUN_CODEX_PROBE_HOME"} {
		t.Setenv(k, "")
	}
	st := openV1Store(t)
	hash, e := HashPassword("local-test-only")
	if e != nil {
		t.Fatal(e)
	}
	h := NewHandler(st, nil, slog.Default(), NewSessionStore("tester", hash, st), createTestConfigWithCodex())
	srv := NewServer(1234, h, slog.Default(), "tester", hash, "127.0.0.1", "", "", nil)
	ln, e := net.Listen("tcp4", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	base := "http://" + ln.Addr().String()
	ticket := strings.Repeat("d", 64)
	go func() { _ = srv.StartDesktop(ln, ticket, "tester", "local-test-only") }()
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = srv.httpServer.Shutdown(ctx)
	})
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar, Timeout: 6 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	f := aiTestServer{base, client, h}
	f.req(t, "GET", "/api/v1/personal-ai", nil, "", 401)
	f.req(t, "GET", desktopLoginPrefix+ticket, nil, "", 302)
	h.SetNativeDispatchResolver(nil)
	return f
}
func (f aiTestServer) req(t *testing.T, method, path string, body any, origin string, want int) []byte {
	t.Helper()
	var raw []byte
	if s, ok := body.(string); ok {
		raw = []byte(s)
	} else if body != nil {
		raw, _ = json.Marshal(body)
	}
	req, e := http.NewRequest(method, f.base+path, bytes.NewReader(raw))
	if e != nil {
		t.Fatal(e)
	}
	if method == "POST" {
		req.Header.Set("Origin", origin)
		req.Header.Set("Content-Type", "application/json")
		header := "OrbitRun-Personal-Plan"
		if path == "/api/v1/dispatch" {
			header = "OrbitRun-Dispatch"
		}
		req.Header.Set("X-Requested-With", header)
	}
	r, e := f.c.Do(req)
	if e != nil {
		t.Fatal(e)
	}
	defer r.Body.Close()
	raw, e = io.ReadAll(r.Body)
	if e != nil || r.StatusCode != want {
		t.Fatalf("%s %s status=%d want=%d %v: %.500s", method, path, r.StatusCode, want, e, raw)
	}
	return raw
}
func (f aiTestServer) draft(t *testing.T, platform dispatchadapter.Platform, model string) dispatchapp.Task {
	t.Helper()
	const marker = "private plain text stays out of the planner"
	raw := f.req(t, "POST", "/api/v1/dispatch", dispatchInput{Action: "create", Choice: dispatchapp.Choice{Platform: platform, Account: "test-account", Model: model, Workspace: "test-scope"}, Text: marker, ExpectedReplyDigest: dispatchadapter.TextDigest("fixture answer")}, f.base, 201)
	var v dispatchapp.Task
	if e := json.Unmarshal(raw, &v); e != nil {
		t.Fatal(e)
	}
	return v
}

type offlineAIProfiles struct{ fx *workbenchFixtures }

func (p offlineAIProfiles) Resolve(ctx context.Context, c dispatchapp.Choice) (dispatchapp.Profile, error) {
	v, e := p.fx.Resolve(ctx, c)
	v.Candidate.Capabilities = []string{"read-only-native-turn", "analysis", "verification", "editorial", "review"}
	v.Candidate.MaxContextTokens = 8000
	return v, e
}
func (p offlineAIProfiles) PlanQuote(_ context.Context, id string, c dispatchapp.Choice, input, verifier string) (dispatchapp.PlanQuote, error) {
	return dispatchapp.PlanQuote{Task: id, Choice: c, InputDigest: input, VerifierDigest: verifier, ChargeMicros: 0, RequiredContext: 200, ObservedAt: time.Now(), EstimatedBPS: map[string]int{"five_hour": 500, "seven_day": 500}}, nil
}

type brokenAIQuote struct {
	offlineAIProfiles
	fault string
}

func (p brokenAIQuote) PlanQuote(ctx context.Context, id string, c dispatchapp.Choice, input, verifier string) (dispatchapp.PlanQuote, error) {
	q, e := p.offlineAIProfiles.PlanQuote(ctx, id, c, input, verifier)
	switch p.fault {
	case "draft":
		q.Task = "other"
	case "input":
		q.InputDigest = "other"
	case "verifier":
		q.VerifierDigest = "other"
	case "account":
		q.Choice.Account = "other"
	case "missing-window":
		delete(q.EstimatedBPS, "seven_day")
	case "stale":
		q.ObservedAt = time.Now().Add(-time.Hour)
	case "price":
		q.ChargeMicros = 1
	case "no-size":
		q.RequiredContext = 0
	}
	return q, e
}
func TestPersonalAIDesktopTransportAndAdmission(t *testing.T) {
	const path = "/api/v1/personal-ai"
	f := startAI(t)
	a := f.draft(t, dispatchadapter.Codex, "model-1")
	b := f.draft(t, dispatchadapter.Claude, "model-2")
	get := func(id string) []byte {
		if id != "" {
			id = "?id=" + id
		}
		return f.req(t, "GET", path+id, nil, "", 200)
	}
	post := func(in any, code int) []byte { return f.req(t, "POST", path, in, f.base, code) }
	if raw := get(""); bytes.Contains(raw, []byte(a.ID)) || !bytes.Contains(raw, []byte(`"enabled":false`)) {
		t.Fatal(string(raw))
	}
	f.req(t, "POST", path, map[string]string{"action": "enable"}, "http://example.invalid", 400)
	for _, bad := range []string{`{"action":"enable","Action":"disable"}`, `{"action":"enable","proof":true}`, `{"action":"enable"}{}`, `{"action":"enable","id":"abcd"}`, `{"action":"run"}`} {
		post(bad, 400)
	}
	blue, _ := personalai.Template("investigate")
	policy := personalai.Policy{Drafts: map[string][]string{"inspect": {a.ID}, "verify": {b.ID}}}
	in := personalInput{Action: "create", Blueprint: &blue, Policy: &policy}
	post(in, 409)
	post(map[string]string{"action": "enable"}, 200)
	if raw := get(""); !bytes.Contains(raw, []byte(a.ID)) || bytes.Contains(raw, []byte("private plain text")) || bytes.Contains(raw, []byte(a.Digest)) || bytes.Contains(raw, []byte("fixture answer")) {
		t.Fatal(string(raw))
	}
	// A proposal is allowed without API, credentials, or a resolvable model.
	var v personalai.Saved
	decode := func(raw []byte) {
		t.Helper()
		v = personalai.Saved{}
		if e := json.Unmarshal(raw, &v); e != nil {
			t.Fatal(e)
		}
	}
	decode(post(in, 200))
	if v.Report.Queueable || !v.Report.ManualQueueable {
		t.Fatal(v)
	}
	action := func(kind string) personalInput {
		return personalInput{Action: kind, ID: v.ID, Revision: v.Revision, Fingerprint: v.Fingerprint}
	}
	post(action("adopt"), 409)
	// Install a test-only in-memory attestation. Its executable does not exist:
	// even a fully eligible, adopted plan must never attempt to run the models.
	fixture := offlineAIProfiles{&workbenchFixtures{path: t.TempDir(), workspace: t.TempDir(), home: t.TempDir()}}
	for _, fault := range []string{"draft", "input", "verifier", "account", "missing-window", "stale", "price", "no-size"} {
		f.h.SetNativeDispatchResolver(brokenAIQuote{fixture, fault})
		raw := post(in, 200)
		var stopped personalai.Saved
		if e := json.Unmarshal(raw, &stopped); e != nil || stopped.Report.Queueable || !bytes.Contains(raw, []byte("task_estimate_missing")) {
			t.Fatalf("%s: %s", fault, raw)
		}
	}
	f.h.SetNativeDispatchResolver(fixture)
	post(action("adopt"), 409)
	decode(post(personalInput{Action: "refresh", ID: v.ID, Revision: v.Revision}, 200))
	if !v.Report.Queueable || v.Report.Steps[0].Selected != a.ID {
		t.Fatal(v)
	}
	fake := action("adopt")
	fake.Fingerprint = strings.Repeat("0", 64)
	post(fake, 409)
	decode(post(action("adopt"), 200))
	if !v.Adopted || v.Offline || v.Progress[0].State != "pending" {
		t.Fatal(v)
	}
	for _, d := range []dispatchapp.Task{a, b} {
		raw := f.req(t, "GET", "/api/v1/dispatch?id="+d.ID, nil, "", 200)
		var rr dispatchapp.Result
		if e := json.Unmarshal(raw, &rr); e != nil || rr.Task.Queue == nil || rr.Task.Queue.WorkspaceBound || rr.Task.Queue.LeaseHeld || rr.Task.RunID != "" {
			t.Fatal(rr, e)
		}
	}
	post(map[string]string{"action": "disable"}, 200)
	f.req(t, "GET", path+"?id="+v.ID, nil, "", 409)
	for _, lang := range []string{"zh-CN", "ko", "ja", "en"} {
		page := f.req(t, "GET", "/personal-ai?lang="+lang, nil, "", 200)
		if !bytes.Contains(page, []byte(`lang="`+lang+`"`)) || !bytes.Contains(page, []byte("personal-ai.js?v=")) {
			t.Fatal(lang)
		}
	}
}
func TestPersonalAIBrowser(t *testing.T) {
	exe := os.Getenv("ORBITRUN_PERSONAL_AI_BROWSER")
	if exe == "" {
		t.Skip("opt-in: set ORBITRUN_PERSONAL_AI_BROWSER for a local headless Chromium fixture")
	}
	py, e := exec.LookPath("python3")
	if e != nil {
		t.Fatal(e)
	}
	f := startAI(t)
	a := f.draft(t, dispatchadapter.Codex, "model-1")
	b := f.draft(t, dispatchadapter.Claude, "model-2")
	u, _ := url.Parse(f.base)
	var cookie string
	for _, c := range f.c.Jar.Cookies(u) {
		if c.Name == sessionCookieName {
			cookie = c.Value
		}
	}
	if cookie == "" {
		t.Fatal("synthetic session not created")
	}
	args, _ := json.Marshal(map[string]string{"base": f.base, "cookieName": sessionCookieName, "cookie": cookie, "a": a.ID, "b": b.ID, "chrome": exe, "evidence": os.Getenv("ORBITRUN_PERSONAL_AI_EVIDENCE")})
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, py, filepath.Join("testdata", "personal_ai_browser.py"))
	cmd.Stdin = bytes.NewReader(args)
	if out, e := cmd.CombinedOutput(); e != nil {
		t.Fatalf("%v: %s", e, out)
	} else {
		t.Logf("%s", out)
	}
}

func TestPersonalAIAdvisorRevalidatesAndNeverStages(t *testing.T) {
	const path = "/api/v1/personal-ai"
	f := startAI(t)
	fx := &workbenchFixtures{path: t.TempDir(), workspace: t.TempDir(), home: t.TempDir()}
	f.h.SetNativeDispatchResolver(offlineAIProfiles{fx})
	a := f.draft(t, dispatchadapter.Codex, "model-1")
	b := f.draft(t, dispatchadapter.Claude, "model-2")
	post := func(in personalInput, code int) []byte { return f.req(t, "POST", path, in, f.base, code) }
	post(personalInput{Action: "enable"}, 200)
	bp := personalai.Blueprint{Version: 1, Steps: []personalai.Step{{ID: "inspect", Role: "analyze", ContextTokens: 128, Priority: 50}}}
	p := personalai.Policy{Drafts: map[string][]string{"inspect": {a.ID, b.ID}}}
	var v personalai.Saved
	if e := json.Unmarshal(post(personalInput{Action: "create", Blueprint: &bp, Policy: &p}, 200), &v); e != nil || !v.Report.Queueable {
		t.Fatal(v, e)
	}
	in := personalInput{Action: "advise", ID: v.ID, Revision: v.Revision, Fingerprint: v.Fingerprint, AdviceStep: "inspect"}
	out := post(in, 200)
	for _, label := range []string{`"role":"analyze"`, `"alias":1`, `"alias":2`, `"model-1"`, `"model-2"`} {
		if !bytes.Contains(out, []byte(label)) {
			t.Fatalf("missing %s: %s", label, out)
		}
	}
	for _, private := range []string{a.ID, b.ID, v.Fingerprint, "test-account", "test-scope", "private plain text", "quoteMicros", fx.workspace} {
		if bytes.Contains(out, []byte(private)) {
			t.Fatalf("advisor leaked %s: %s", private, out)
		}
	}
	for _, invalid := range [][]int{{2, 2}, {2, 4}, {1, 2, 3}} {
		in.AdviceOrder = invalid
		post(in, 400)
	}
	in.AdviceOrder = []int{2, 1}
	if raw := post(in, 200); !bytes.Contains(raw, []byte(`"order":[2,1]`)) {
		t.Fatal(string(raw))
	}
	fx.depleted.Store(true)
	post(in, 409)
	fx.depleted.Store(false)
	raw := f.req(t, "GET", path+"?id="+v.ID, nil, "", 200)
	var after personalai.Saved
	if e := json.Unmarshal(raw, &after); e != nil || after.Adopted || after.Fingerprint != v.Fingerprint ||
		after.Revision != v.Revision || after.Report.Steps[0].Selected != v.Report.Steps[0].Selected {
		t.Fatal(after, e)
	}
	for _, task := range []dispatchapp.Task{a, b} {
		var vv dispatchapp.Result
		if e := json.Unmarshal(f.req(t, "GET", "/api/v1/dispatch?id="+task.ID, nil, "", 200), &vv); e != nil || vv.Task.Queue != nil || vv.Task.RunID != "" {
			t.Fatal(vv, e)
		}
	}
	if page := f.req(t, "GET", "/personal-ai?lang=zh-CN", nil, "", 200); !bytes.Contains(page, []byte(`id="advisorPrepare"`)) {
		t.Fatal("advisor controls not served")
	}
}
