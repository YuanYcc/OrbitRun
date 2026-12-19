// SPDX-License-Identifier: AGPL-3.0-only
package dispatchapp_test

import (
	"bufio"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	a "github.com/onllm-dev/onwatch/v2/internal/dispatchadapter"
	app "github.com/onllm-dev/onwatch/v2/internal/dispatchapp"
	"github.com/onllm-dev/onwatch/v2/internal/dispatchflow"
	q "github.com/onllm-dev/onwatch/v2/internal/dispatchqueue"
	st "github.com/onllm-dev/onwatch/v2/internal/dispatchstate"
)

const fixtureText = "synthetic offline child exercise, not a vendor prompt"
const fixtureOutput = "offline harness wrote this marker, not model-produced code\n"
const fThread = "0199a213-81c0-7800-8aa1-bbab2a035a53"
const fSession = "5f585461-b2a2-4975-84f9-b78b6d04c99e"
const fTurn = "e448f249-bdc2-4977-9407-e95577b1ef62"

type fixtureHistory struct{ Model, Dir, Effort, Message, Text string }

func fixtureEmit(obj any) { b, _ := json.Marshal(obj); fmt.Println(string(b)) }
func fakeThread(r fixtureHistory, turns []any) map[string]any {
	return map[string]any{"id": fThread, "sessionId": fSession, "cwd": r.Dir, "modelProvider": "openai", "model": r.Model, "reasoningEffort": r.Effort, "ephemeral": false, "turns": turns}
}

// An actual OS child using the official wire shape, but NOT a provider, auth
// source, AI model, sandbox enforcement proof, or case A/C vendor acceptance.
func codingFixturePeer() int {
	h := os.Getenv("CODEX_HOME")
	b, e := os.ReadFile(filepath.Join(h, "offline-fixture-mode"))
	if e != nil {
		return 91
	}
	mode := string(b)
	if os.Getenv("ORBIT_CODING_PRIVATE_MARKER") != "" {
		return 92
	}
	var history fixtureHistory
	logf, e := os.OpenFile(filepath.Join(h, "methods"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if e != nil {
		return 90
	}
	defer logf.Close()
	scan := bufio.NewScanner(os.Stdin)
	for scan.Scan() {
		var r struct {
			ID     int
			Method string
			Params json.RawMessage
		}
		if json.Unmarshal(scan.Bytes(), &r) != nil {
			return 93
		}
		fmt.Fprintln(logf, r.Method)
		reply := func(v any) { fixtureEmit(map[string]any{"id": r.ID, "result": v}) }
		emitTurn := func(th, id, status string) {
			fixtureEmit(map[string]any{"method": "turn/completed", "params": map[string]any{"threadId": th, "turn": map[string]any{"id": id, "items": []any{}, "status": status}}})
		}
		policy := map[string]any{"type": "workspaceWrite", "networkAccess": false, "excludeSlashTmp": true, "excludeTmpdirEnvVar": true, "writableRoots": []string{}}
		switch r.Method {
		case "initialize":
			reply(map[string]string{"userAgent": "local-unpaid-fixture"})
		case "initialized":
		case "thread/start":
			var p struct {
				Model, ModelProvider, Cwd, ApprovalPolicy, Sandbox string
				Ephemeral                                          *bool
				Config                                             struct {
					Effort string `json:"model_reasoning_effort"`
				}
			}
			if json.Unmarshal(r.Params, &p) != nil || p.Ephemeral == nil || *p.Ephemeral || p.ModelProvider != "openai" || p.Sandbox != "workspace-write" || p.ApprovalPolicy != "never" || p.Config.Effort != "high" {
				return 94
			}
			history = fixtureHistory{Model: p.Model, Dir: p.Cwd, Effort: p.Config.Effort}
			if mode == "lost-thread-ack" {
				return 0
			}
			if mode == "wait-thread-ack" {
				deadline := time.Now().Add(3 * time.Second)
				for time.Now().Before(deadline) {
					if _, e := os.Stat(filepath.Join(h, "return-thread-ack")); e == nil {
						break
					}
					time.Sleep(5 * time.Millisecond)
				}
			}
			if mode == "bad-sandbox" {
				policy["networkAccess"] = true
			}
			th := fakeThread(history, []any{})
			if mode == "contradictory-inner" {
				th["model"] = "another-1"
			}
			reply(map[string]any{"thread": th, "model": p.Model, "modelProvider": "openai", "cwd": p.Cwd, "reasoningEffort": p.Config.Effort, "approvalPolicy": "never", "sandbox": policy, "instructionSources": []any{}})
		case "turn/start":
			var p struct {
				ThreadID, ClientUserMessageID, Model, Cwd, Effort, ApprovalPolicy string
				SandboxPolicy                                                     map[string]any
				Input                                                             []struct{ Type, Text string }
			}
			if json.Unmarshal(r.Params, &p) != nil || p.ThreadID != fThread || len(p.ClientUserMessageID) != 32 || len(p.Input) != 1 || p.Input[0].Text != fixtureText || p.Model != history.Model || p.Effort != history.Effort || p.Cwd != history.Dir || p.ApprovalPolicy != "never" || p.SandboxPolicy["networkAccess"] != false || p.SandboxPolicy["excludeSlashTmp"] != true || p.SandboxPolicy["excludeTmpdirEnvVar"] != true {
				return 95
			}
			history.Message = p.ClientUserMessageID
			history.Text = p.Input[0].Text
			rec, _ := json.Marshal(history)
			if os.WriteFile(filepath.Join(h, "synthetic-peer-history.json"), rec, 0600) != nil {
				return 96
			}
			if os.WriteFile(filepath.Join(p.Cwd, "fixture-only.txt"), []byte(fixtureOutput), 0600) != nil {
				return 97
			}
			if mode == "lost-turn-ack" || mode == "lost-wrong-user" || mode == "lost-wrong-digest" || mode == "lost-ambiguous" {
				return 0
			}
			if mode == "recover-active-delayed-ack" {
				deadline := time.Now().Add(6 * time.Second)
				for {
					if _, e := os.Stat(filepath.Join(h, "release-synthetic-ack")); e == nil {
						break
					}
					if time.Now().After(deadline) {
						return 76
					}
					time.Sleep(5 * time.Millisecond)
				}
			}
			if mode == "early-terminal" {
				emitTurn(fThread, fTurn, "completed")
			}
			reply(map[string]any{"turn": map[string]any{"id": fTurn, "status": "inProgress", "items": []any{}}})
			switch mode {
			case "lost-tracking":
				return 0
			case "stop-ack", "stop-verified", "crash-client":
				continue
			case "reroute":
				fixtureEmit(map[string]any{"method": "model/rerouted", "params": map[string]any{"threadId": fThread, "turnId": fTurn}})
				continue
			case "wrong-terminal":
				emitTurn("wrong-thread", fTurn, "completed")
				return 0
			case "early-terminal":
				return 0
			}
			fixtureEmit(map[string]any{"method": "item/completed", "params": map[string]any{"threadId": fThread, "turnId": fTurn, "item": map[string]string{"type": "agentMessage", "id": "item-1", "text": "OFFLINE-DO-NOT-STORE-MESSAGE"}}})
			emitTurn(fThread, fTurn, "completed")
			if mode == "linger-after-terminal" {
				time.Sleep(8 * time.Second)
			}
			if mode == "nonzero-after-terminal" {
				return 7
			}
			return 0
		case "turn/interrupt":
			var p struct{ ThreadID, TurnID string }
			if json.Unmarshal(r.Params, &p) != nil || p.ThreadID != fThread || p.TurnID != fTurn {
				return 98
			}
			reply(map[string]any{})
			if mode == "stop-verified" {
				emitTurn(fThread, fTurn, "interrupted")
			}
			return 0
		case "thread/read":
			var p struct {
				ThreadID     string
				IncludeTurns bool
			}
			if json.Unmarshal(r.Params, &p) != nil || p.ThreadID != fThread || !p.IncludeTurns {
				return 99
			}
			b, e := os.ReadFile(filepath.Join(h, "synthetic-peer-history.json"))
			if e != nil || json.Unmarshal(b, &history) != nil {
				return 89
			}
			if mode == "lost-wrong-user" {
				history.Message = "another-client-id"
			}
			if mode == "lost-wrong-digest" {
				history.Text += " changed"
			}
			one := map[string]any{"id": fTurn, "status": "completed", "items": []any{map[string]any{"type": "userMessage", "id": "item-user", "clientId": history.Message, "content": []any{map[string]string{"type": "text", "text": history.Text}}}}}
			if strings.HasPrefix(mode, "recover-active") {
				one["status"] = "inProgress"
				switch mode {
				case "recover-active-wrong-input":
					one["items"] = []any{map[string]any{"type": "userMessage", "clientId": history.Message, "content": []any{map[string]string{"type": "text", "text": "not original"}}}}
				case "recover-active-other-turn":
					one["id"] = "different-native-turn"
				case "recover-active-error":
					one["error"] = map[string]any{"message": "not a running observation"}
				}
			}
			turns := []any{one}
			if mode == "lost-ambiguous" {
				turns = append(turns, one)
			}
			reply(map[string]any{"thread": fakeThread(history, turns)})
			return 0
		default:
			return 88
		}
	}
	return 0
}
func TestMain(m *testing.M) {
	if slices.Equal(os.Args[1:], []string{"app-server", "--listen", "stdio://"}) {
		os.Exit(codingFixturePeer())
	}
	if len(os.Args) == 3 && os.Args[1] == "--orbitrun-local-coding-fixture-owner" {
		os.Exit(codingFixtureOwner(os.Args[2]))
	}
	os.Exit(m.Run())
}

type codingFX struct {
	*profiles
	home, hash        string
	unusable, exhaust bool
	identitySuffix    string
}

func (p *codingFX) Resolve(ctx context.Context, c app.Choice) (app.Profile, error) {
	v, e := p.profiles.Resolve(ctx, c)
	v.Candidate.Capabilities = append(v.Candidate.Capabilities, "codex-coding-app-server-v1", "effort:high")
	if p.exhaust {
		v.Candidate.Samples[0].RemainingBPS = 0
	}
	return v, e
}
func (p *codingFX) CheckCodingAuthority(ctx context.Context, s app.CodingScope, readOnly bool) (app.CodingAuthority, error) {
	proof := app.CodingAuthority{Scope: s.Digest(), AccountAndModel: a.TextDigest("offline-account" + p.identitySuffix), WorktreeIsolation: a.TextDigest("offline-physical-target"), ExecutableSHA256: p.hash, Expires: time.Now().Add(5 * time.Minute)}
	if !readOnly && !p.unusable && !p.exhaust {
		proof.NoExtraCharge = a.TextDigest("test-only-no-spend")
		proof.HardQuotaReserve = a.TextDigest("test-only-not-a-real-quota")
	}
	return proof, nil
}
func (p *codingFX) CodingCommand(ctx context.Context, sc app.CodingScope) (*exec.Cmd, error) {
	c := exec.CommandContext(ctx, p.exe, "app-server", "--listen", "stdio://")
	c.Env = []string{"PATH=/usr/bin:/bin", "HOME=" + p.home, "CODEX_HOME=" + p.home}
	c.Dir = p.home
	return c, nil
}

type codeFixture struct {
	p    *codingFX
	svc  *app.Service
	db   *sql.DB
	task app.Task
}

func copyFixtureSelf(dest string) (string, error) {
	src, e := os.Executable()
	if e != nil {
		return "", e
	}
	f, e := os.Open(src)
	if e != nil {
		return "", e
	}
	defer f.Close()
	dst, e := os.OpenFile(dest, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0500)
	if e != nil {
		return "", e
	}
	hs := sha256.New()
	_, e = io.Copy(io.MultiWriter(dst, hs), f)
	ce := dst.Close()
	if e != nil || ce != nil {
		return "", errors.Join(e, ce)
	}
	return hex.EncodeToString(hs.Sum(nil)), nil
}
func newCodingFixture(t *testing.T, mode string) codeFixture {
	t.Helper()
	if runtime.GOOS != "linux" {
		t.Skip("native subprocess fixture requires Linux; no Windows runtime claim")
	}
	ctx := context.Background()
	fx := appFixture(t)
	dir := t.TempDir()
	home := t.TempDir()
	exe := filepath.Join(dir, "codex")
	hash, e := copyFixtureSelf(exe)
	if e != nil {
		t.Fatal(e)
	}
	p := &codingFX{profiles: fx.p, home: home, hash: hash}
	p.exe = exe
	if e = os.WriteFile(filepath.Join(home, "offline-fixture-mode"), []byte(mode), 0600); e != nil {
		t.Fatal(e)
	}
	s, e := app.New(ctx, fx.db, p)
	if e != nil {
		t.Fatal(e)
	}
	d, e := s.Create(ctx, app.Choice{Platform: a.Codex, Account: "local-fixture", Model: "gpt-fixture-1", Workspace: "scratch"}, fixtureText, "")
	if e != nil {
		t.Fatal(e)
	}
	if e = s.Enqueue(ctx, []app.QueueSpec{{Task: d.ID}}); e != nil {
		t.Fatal(e)
	}
	return codeFixture{p, s, fx.db, d}
}
func (f codeFixture) run(ctx context.Context) (app.Task, error) {
	return f.svc.ConfirmCodexCoding(ctx, f.task.ID, f.task.Revision, f.task.Choice, "high", fixtureText, true)
}
func (f codeFixture) calls(t *testing.T, method string) int {
	t.Helper()
	b, e := os.ReadFile(filepath.Join(f.p.home, "methods"))
	if e != nil && !errors.Is(e, os.ErrNotExist) {
		t.Fatal(e)
	}
	total := 0
	for _, m := range strings.Fields(string(b)) {
		if m == method {
			total++
		}
	}
	return total
}
func (f codeFixture) reopen(t *testing.T) *app.Service {
	t.Helper()
	s, e := app.New(context.Background(), f.db, f.p)
	if e != nil {
		t.Fatal(e)
	}
	return s
}
func TestCodingRealSubprocessFixtureSingleCommitCrashBoundaries(t *testing.T) {
	t.Setenv("ORBIT_CODING_PRIVATE_MARKER", "must-not-be-in-child")
	for _, m := range []string{"completed", "early-terminal", "lost-thread-ack", "bad-sandbox", "contradictory-inner", "lost-turn-ack", "lost-tracking", "lost-wrong-user", "lost-wrong-digest", "lost-ambiguous", "wrong-terminal", "reroute"} {
		t.Run(m, func(t *testing.T) {
			ctx := context.Background()
			f := newCodingFixture(t, m)
			got, runErr := f.run(ctx)
			var n int
			if m != "lost-thread-ack" && m != "bad-sandbox" && m != "contradictory-inner" {
				n = 1
			}
			if got.Coding == nil || f.calls(t, "turn/start") != n || got.Queue == nil || !got.Queue.LeaseHeld {
				t.Fatalf("lost reservation: mode %s got=%+v error=%v", m, got, runErr)
			}
			if n == 1 {
				b, e := os.ReadFile(filepath.Join(f.p.root, "fixture-only.txt"))
				if e != nil || string(b) != fixtureOutput {
					t.Fatal("no real fixture write", e)
				}
			}
			saved := got.Coding.Receipt
			var expectedRead int
			switch m {
			case "completed", "early-terminal":
				if runErr != nil || got.Phase != st.Verifying || got.Coding.Thread != fThread || got.Coding.Session != fSession || got.Coding.Turn != fTurn || got.Coding.Terminal != "completed" || len(saved) != 64 || got.Coding.ObservedMS <= 0 {
					t.Fatalf("no native turn receipt %+v %v", got.Coding, runErr)
				}
				if m == "completed" && got.Coding.Items != 1 {
					t.Fatal("missing streamed item progress", got.Coding)
				}
			case "lost-thread-ack", "bad-sandbox", "contradictory-inner":
				if !errors.Is(runErr, dispatchflow.ErrUncertain) || got.Coding.Turn != "" || got.Coding.Stage != "thread-requested" {
					t.Fatal(runErr, got.Coding)
				}
			case "reroute":
				if runErr == nil || got.Coding.Stage != "scope-conflict" {
					t.Fatal(runErr, got.Coding)
				}
			default:
				expectedRead = 1
				if runErr == nil || got.Phase != st.NeedsEvidence || got.Coding.Receipt != "" {
					t.Fatal(runErr, got.Coding)
				}
			}
			reopened := f.reopen(t)
			f.p.exhaust = true // reading old exact turn is independent of permission to spend again
			after, e := reopened.ReconcileCodexCoding(ctx, got.ID)
			switch m {
			case "completed", "early-terminal", "lost-turn-ack", "lost-tracking", "wrong-terminal":
				if e != nil || after.Phase != st.Verifying || after.Coding.Terminal != "completed" || after.Coding.Turn != fTurn || saved != "" && after.Coding.Receipt != saved {
					t.Fatalf("recovery %s: %+v %v", m, after.Coding, e)
				}
				if _, e = reopened.Verify(ctx, got.ID, after.Revision); e == nil {
					t.Fatal("native turn accepted as independent code verification")
				}
			default:
				if !errors.Is(e, dispatchflow.ErrUncertain) || after.Coding.Terminal != "" {
					t.Fatal("uncertain lost fence:", e, after.Coding)
				}
			}
			if _, e = f.run(ctx); e == nil || f.calls(t, "turn/start") != n || f.calls(t, "thread/read") != expectedRead || f.calls(t, "thread/resume") != 0 {
				t.Fatal("replay or discovery", m, n, expectedRead, e)
			}
		})
	}
}
func TestCodingRealSubprocessFixtureExplicitInterrupt(t *testing.T) {
	for _, mode := range []string{"stop-verified", "stop-ack"} {
		t.Run(mode, func(t *testing.T) {
			f := newCodingFixture(t, mode)
			ctx, cancel := context.WithTimeout(context.Background(), 7*time.Second)
			defer cancel()
			type result struct {
				t app.Task
				e error
			}
			done := make(chan result, 1)
			go func() { t, e := f.run(ctx); done <- result{t, e} }()
			var d app.Task
			var e error
			for ctx.Err() == nil {
				d, e = f.svc.Read(ctx, f.task.ID)
				if e == nil && d.Coding != nil && d.Coding.Stage == "tracking" {
					break
				}
				time.Sleep(10 * time.Millisecond)
			}
			if d.Coding == nil || d.Coding.Turn != fTurn {
				t.Fatal(d, e)
			}
			r, e := f.reopen(t).RequestCodexInterrupt(ctx, d.ID, d.RunID)
			if e != nil || !r.Coding.StopRequested {
				t.Fatal(r, e)
			}
			end := <-done
			if end.t.Coding == nil || !end.t.Queue.LeaseHeld || f.calls(t, "turn/interrupt") != 1 {
				t.Fatal(end)
			}
			if mode == "stop-verified" {
				if end.e != nil || end.t.Coding.Terminal != "interrupted" || end.t.CheckpointID != "" {
					t.Fatal(end)
				}
			} else if end.e == nil || end.t.Coding.Terminal != "" || end.t.Phase != st.NeedsEvidence {
				t.Fatal("ack wrongly certified stop", end)
			}
		})
	}
}
func TestCodingFixtureGatesAndConcurrentConfirm(t *testing.T) {
	ctx := context.Background()
	f := newCodingFixture(t, "completed")
	metaOnly, e := app.New(ctx, f.db, f.p.profiles)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = metaOnly.ConfirmCodexCoding(ctx, f.task.ID, 0, f.task.Choice, "high", fixtureText, true); !errors.Is(e, app.ErrCodingLocked) {
		t.Fatal("read-only silently promoted", e)
	}
	f.p.unusable = true
	if _, e = f.run(ctx); !errors.Is(e, app.ErrCodingLocked) {
		t.Fatal("missing hard quota authority accepted", e)
	}
	f.p.unusable = false
	if _, e = f.svc.ConfirmCodexCoding(ctx, f.task.ID, 0, f.task.Choice, "high", fixtureText, false); !errors.Is(e, app.ErrReview) {
		t.Fatal(e)
	}
	if _, e = f.svc.ConfirmCodexCoding(ctx, f.task.ID, 0, f.task.Choice, "ultra", fixtureText, true); !errors.Is(e, app.ErrCodingLocked) {
		t.Fatal("model effort not advertised", e)
	}
	if f.calls(t, "initialize") != 0 {
		t.Fatal("a denied gate opened a child")
	}
	var wg sync.WaitGroup
	for i := 0; i < 6; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); _, _ = f.run(ctx) }()
	}
	wg.Wait()
	d, e := f.svc.Read(ctx, f.task.ID)
	if e != nil || d.Phase != st.Verifying || f.calls(t, "turn/start") != 1 || f.calls(t, "thread/start") != 1 {
		t.Fatal("duplicate attempts", d, e)
	}
}

type ownerInfo struct {
	SQL, ID, Checkout, Git, Exe, Home, Hash string
	Choice                                  app.Choice
	Revision                                int64
}

func codingFixtureOwner(file string) int {
	b, e := os.ReadFile(file)
	if e != nil {
		return 80
	}
	var o ownerInfo
	if json.Unmarshal(b, &o) != nil {
		return 81
	}
	ctx := context.Background()
	tree, e := q.InspectGit(ctx, o.Git, o.Checkout)
	if e != nil {
		return 82
	}
	p := &codingFX{profiles: &profiles{git: o.Git, root: o.Checkout, exe: o.Exe, tree: tree}, home: o.Home, hash: o.Hash}
	db, e := sql.Open("sqlite", o.SQL+"?_pragma=busy_timeout(1000)")
	if e != nil {
		return 83
	}
	defer db.Close()
	s, e := app.New(ctx, db, p)
	if e != nil {
		return 84
	}
	_, _ = s.ConfirmCodexCoding(ctx, o.ID, o.Revision, o.Choice, "high", fixtureText, true)
	return 0
}
func TestCodingLinuxFixtureAbruptClientProcessDeath(t *testing.T) {
	f := newCodingFixture(t, "crash-client")
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	var seq int
	var name, dbPath string
	if e := f.db.QueryRow("PRAGMA database_list").Scan(&seq, &name, &dbPath); e != nil {
		t.Fatal(e)
	}
	info := ownerInfo{dbPath, f.task.ID, f.p.root, f.p.git, f.p.exe, f.p.home, f.p.hash, f.task.Choice, f.task.Revision}
	b, _ := json.Marshal(info)
	fn := filepath.Join(t.TempDir(), "owner-fixture")
	if e := os.WriteFile(fn, b, 0600); e != nil {
		t.Fatal(e)
	}
	self, e := os.Executable()
	if e != nil {
		t.Fatal(e)
	}
	// Private TMPDIR lets the test clean the killed owner's staged runner binary.
	proc := exec.CommandContext(ctx, self, "--orbitrun-local-coding-fixture-owner", fn)
	proc.Env = []string{"PATH=/usr/bin:/bin", "HOME=" + f.p.home, "TMPDIR=" + t.TempDir(), "GIT_CONFIG_NOSYSTEM=1"}
	proc.Stderr = io.Discard
	if e = proc.Start(); e != nil {
		t.Fatal(e)
	}
	defer func() { _ = proc.Process.Kill(); _ = proc.Wait() }()
	seen := false
	for ctx.Err() == nil {
		d, e := f.svc.Read(ctx, f.task.ID)
		if e == nil && d.Coding != nil && d.Coding.Stage == "tracking" {
			seen = true
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if !seen {
		t.Fatal("fixture client never reached persisted tracking")
	}
	if e = proc.Process.Kill(); e != nil {
		t.Fatal(e)
	}
	if e = proc.Wait(); e == nil {
		t.Fatal("fixture owner was not killed")
	}
	r, e := f.reopen(t).ReconcileCodexCoding(ctx, f.task.ID)
	if e != nil || r.Phase != st.Verifying || r.Coding.Terminal != "completed" || f.calls(t, "turn/start") != 1 || f.calls(t, "thread/read") != 1 {
		t.Fatal("crashed owner was not reconciled on exact native turn", r, e)
	}
}

func TestCodingFixtureRejectsIdentityOrSamePathWorktreeReplacement(t *testing.T) {
	for _, mode := range []string{"account-profile", "physical-clone", "different-cli"} {
		t.Run(mode, func(t *testing.T) {
			f := newCodingFixture(t, "lost-turn-ack")
			_, _ = f.run(context.Background())
			switch mode {
			case "account-profile":
				f.p.identitySuffix = "different-profile"
			case "different-cli":
				f.p.hash = a.TextDigest("different-binary")
			case "physical-clone":
				if e := os.Rename(f.p.root, f.p.root+"-old"); e != nil {
					t.Fatal(e)
				}
				g := exec.Command(f.p.git, "init", "-q", f.p.root)
				g.Env = []string{"GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=" + os.DevNull}
				if e := g.Run(); e != nil {
					t.Fatal(e)
				}
				tree, e := q.InspectGit(context.Background(), f.p.git, f.p.root)
				if e != nil {
					t.Fatal(e)
				}
				f.p.tree = tree
			}
			got, e := f.reopen(t).ReconcileCodexCoding(context.Background(), f.task.ID)
			if !errors.Is(e, app.ErrCodingLocked) || got.Coding.Terminal != "" || f.calls(t, "thread/read") != 0 || f.calls(t, "turn/start") != 1 {
				t.Fatal("changed binding accepted", e, got.Coding)
			}
		})
	}
}
func TestCodingFixtureCancelWinsBeforeFirstTurnBytes(t *testing.T) {
	f := newCodingFixture(t, "wait-thread-ack")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	done := make(chan error, 1)
	go func() { _, e := f.run(ctx); done <- e }()
	var current app.Task
	for ctx.Err() == nil {
		current, _ = f.svc.Read(ctx, f.task.ID)
		if current.Coding != nil && current.Coding.Stage == "thread-requested" && f.calls(t, "thread/start") == 1 {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	d, e := f.reopen(t).RequestCodexInterrupt(ctx, f.task.ID, current.RunID)
	if e != nil || d.Phase != st.Cancelled || d.Coding.Stage != "no-turn-submitted" || d.Coding.Terminal != "" || d.Queue.LeaseHeld {
		t.Fatal(d, e)
	}
	if e = os.WriteFile(filepath.Join(f.p.home, "return-thread-ack"), nil, 0600); e != nil {
		t.Fatal(e)
	}
	if e = <-done; e != nil {
		t.Fatal(e)
	}
	if f.calls(t, "turn/start") != 0 {
		t.Fatal("prompt transmitted after local fence")
	}
	r, e := f.reopen(t).ReconcileCodexCoding(ctx, f.task.ID)
	if e != nil || r.Phase != st.Cancelled || f.calls(t, "thread/read") != 0 {
		t.Fatal(r, e)
	}
}

func TestCodingFixtureLocalWaitAndNoTranscriptInLedger(t *testing.T) {
	f := newCodingFixture(t, "completed")
	r, e := f.run(context.Background())
	if e != nil || r.Coding.LocalExitCode == nil || *r.Coding.LocalExitCode != 0 || r.Coding.ReservedMS == 0 || r.Coding.FencedMS == nil || r.Coding.TerminalSource != "turn/completed" {
		t.Fatal(r.Coding, e)
	}
	var seq int
	var name, path string
	if e = f.db.QueryRow("PRAGMA database_list").Scan(&seq, &name, &path); e != nil {
		t.Fatal(e)
	}
	for _, suffix := range []string{"", "-wal", "-journal"} {
		b, e := os.ReadFile(path + suffix)
		if e != nil && !errors.Is(e, os.ErrNotExist) {
			t.Fatal(e)
		}
		if strings.Contains(string(b), fixtureText) || strings.Contains(string(b), "OFFLINE-DO-NOT-STORE-MESSAGE") {
			t.Fatal("private text in run database")
		}
	}
}

func TestCodingFixtureLocalKillOrNonzeroNeverMeansProviderFailure(t *testing.T) {
	for _, mode := range []string{"nonzero-after-terminal", "linger-after-terminal"} {
		t.Run(mode, func(t *testing.T) {
			f := newCodingFixture(t, mode)
			within, cancel := context.WithTimeout(context.Background(), 12*time.Second)
			defer cancel()
			r, e := f.run(within)
			if e != nil || r.Coding == nil || r.Coding.Terminal != "completed" || r.Coding.TerminalSource != "turn/completed" || r.Phase != st.Verifying || r.Coding.StopRequested {
				t.Fatal(r.Coding, e)
			}
			if mode == "nonzero-after-terminal" {
				if r.Coding.LocalExitCode == nil || *r.Coding.LocalExitCode != 7 || r.Coding.LocalWait != "wait-after-stdio-close" {
					t.Fatal("missing actual wait status 7", r.Coding)
				}
			} else if r.Coding.LocalExitCode != nil || r.Coding.LocalWait != "forced-local-kill-no-numeric-exit" {
				t.Fatal("hang was not separately killed", r.Coding)
			}
		})
	}
}
