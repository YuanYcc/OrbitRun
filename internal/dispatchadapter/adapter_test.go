// SPDX-License-Identifier: AGPL-3.0-only
package dispatchadapter

import (
	"bytes"
	"context"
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
	"testing"
	"time"
)

const sess = "0199a213-81c0-7800-8aa1-bbab2a035a53"
const another = "dc59d6be-55c7-4ef7-b5c5-72691bcb2e80"
const codexResult = "{\"type\":\"thread.started\",\"thread_id\":\"" + sess + "\"}\n{\"type\":\"turn.started\"}\n{\"type\":\"item.completed\",\"item\":{\"type\":\"agent_message\",\"text\":\"ready\"}}\n{\"type\":\"turn.completed\",\"usage\":{\"input_tokens\":4,\"output_tokens\":1}}\n"

func claudeResult(model, inputID string) string {
	return fmt.Sprintf("{\"type\":\"system\",\"subtype\":\"init\",\"session_id\":%q,\"model\":%q}\n{\"type\":\"assistant\",\"session_id\":%q,\"message\":{\"model\":%q,\"content\":[{\"type\":\"text\",\"text\":\"ready\"}]}}\n{\"type\":\"result\",\"session_id\":%q,\"subtype\":\"success\",\"user_message_uuid\":%q,\"is_error\":false,\"result\":\"ready\"}\n", sess, model, sess, model, sess, inputID)
}
func TestMain(m *testing.M) {
	if os.Getenv("ORBITRUN_ADAPTER_FIXTURE") != "1" {
		os.Exit(m.Run())
	}
	// Only a private copy of this test binary is launched. No real CLI/profile.
	var args []string
	if e := json.Unmarshal([]byte(os.Getenv("ORBITRUN_EXPECT_ARGS")), &args); e != nil || !slices.Equal(args, os.Args[1:]) {
		os.Exit(18)
	}
	wd, _ := os.Getwd()
	b, e := io.ReadAll(io.LimitReader(os.Stdin, 32769))
	if e != nil || wd != os.Getenv("ORBITRUN_EXPECT_DIR") {
		os.Exit(19)
	}
	if strings.HasPrefix(filepath.Base(os.Args[0]), "claude") {
		var msg struct {
			Type, UUID, Session_ID string
			Message                struct{ Role, Content string }
		}
		if json.Unmarshal(b, &msg) != nil || msg.Type != "user" || !validSessionID(msg.UUID) || msg.Message.Role != "user" || msg.Message.Content != "write a release note; keep --flags literally" {
			os.Exit(20)
		}
		if slices.Contains(args, "--resume") {
			if msg.Session_ID != sess {
				os.Exit(21)
			}
		} else if msg.Session_ID != "default" {
			os.Exit(22)
		}
		fmt.Print(claudeResult("claude-fixture-1", msg.UUID))
	} else {
		if string(b) != "write a release note; keep --flags literally" {
			os.Exit(19)
		}
		fmt.Print(codexResult)
	}
	os.Exit(0)
}
func fixture(t *testing.T, p Platform) (Binding, Request, Grant, time.Time) {
	t.Helper()
	bin, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	wd, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	name, model := "codex", "gpt-fixture-1"
	if p == Claude {
		name, model = "claude", "claude-fixture-1"
	}
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	prog := filepath.Join(bin, name)
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	// On Windows a hard link to the running test image cannot be removed
	// by TempDir cleanup, even when the child has exited or never started.
	src, err := os.Open(exe)
	if err != nil {
		t.Fatal(err)
	}
	dst, err := os.OpenFile(prog, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0700)
	if err != nil {
		t.Fatal(errors.Join(err, src.Close()))
	}
	_, copyErr := io.Copy(dst, src)
	if err := errors.Join(copyErr, dst.Close(), src.Close()); err != nil {
		t.Fatal(err)
	}
	target := Target{p, "account-a", model, wd}
	binding := Binding{ID: "known-native", Platform: p, Account: target.Account, Workspace: wd, Executable: prog, ExactModels: []string{model}, ClosedSessions: []Session{{target, sess}}}
	r := Request{RunID: "r-1", GrantID: "grant-1", BindingID: binding.ID, Target: target, Mode: New, Text: "write a release note; keep --flags literally"}
	now := time.Now()
	g := Grant{r.GrantID, r.RunID, Commitment(r), now.Add(time.Hour), nil}
	return binding, r, g, now
}

func TestFixtureOwnsExecutableWhileTestRunnerIsActive(t *testing.T) {
	b, _, _, _ := fixture(t, Codex)
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	runner, err := os.Stat(self)
	if err != nil {
		t.Fatal(err)
	}
	program, err := os.Stat(b.Executable)
	if err != nil {
		t.Fatal(err)
	}
	if os.SameFile(runner, program) {
		t.Fatal("fixture must not share a file with the running test executable")
	}
}

func TestMockProcessesRunNewResumeAndHandoff(t *testing.T) {
	for _, platform := range []Platform{Codex, Claude} {
		t.Run(string(platform), func(t *testing.T) {
			b, r, g, now := fixture(t, platform)
			for _, mode := range []Mode{New, Resume, Handoff} {
				t.Run(string(mode), func(t *testing.T) {
					req := r
					req.Mode = mode
					if mode == Resume {
						req.Prior = b.ClosedSessions[0]
					}
					if mode == Handoff {
						src := r.Target
						if platform == Codex {
							src.Platform = Claude
							src.Model = "claude-test-7"
						} else {
							src.Platform = Codex
							src.Model = "gpt-test-7"
						}
						req.Source = Session{src, another}
						req.ReviewID = "review-9"
					}
					auth := g
					auth.Digest = Commitment(req)
					if mode == Handoff {
						auth.Export = &ReviewedExport{req.ReviewID, "chk-7", TextDigest(req.Text), req.Source, req.Target}
					}
					p, e := Prepare(b, auth, req, now)
					if e != nil {
						t.Fatal(e)
					}
					args := []string{"--ask-for-approval", "never", "exec", "--json", "--sandbox", "read-only", "--model", r.Target.Model, "-C", r.Target.Workspace}
					if platform == Claude {
						args = []string{"-p", "--input-format", "stream-json", "--output-format", "stream-json", "--verbose", "--model", r.Target.Model, "--permission-mode", "default", "--restricted", "--tools", "", "--strict-mcp-config", "--disallowedTools", "mcp__*", "--max-turns", "1"}
					}
					if mode == Resume {
						kw := "resume"
						if platform == Claude {
							kw = "--resume"
						}
						args = append(args, kw, sess)
					}
					if platform == Codex {
						args = append(args, "-")
					}
					a := p.Invocation()
					if !slices.Equal(a.Args, args) || a.Dir != b.Workspace || a.Program != b.Executable || slices.Contains(a.Args, req.Text) || slices.Contains(a.Args, another) {
						t.Fatal("unsafe invocation")
					}
					argJSON, _ := json.Marshal(args)
					ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
					defer cancel()
					cmd := exec.CommandContext(ctx, a.Program, a.Args...)
					cmd.Dir = a.Dir
					cmd.Stdin = strings.NewReader(a.Stdin)
					cmd.Env = []string{"ORBITRUN_ADAPTER_FIXTURE=1", "ORBITRUN_EXPECT_DIR=" + a.Dir, "ORBITRUN_EXPECT_ARGS=" + string(argJSON)}
					out, e := cmd.Output()
					if e != nil {
						t.Fatal(e)
					}
					progress := []Receipt{}
					got, e := p.Watch(Observation{r.RunID, true, 0, bytes.NewReader(out)}, func(r Receipt) { progress = append(progress, r) })
					if e != nil || len(got.EvidenceID) != 64 || got.EvidenceID == progress[0].EvidenceID || got.Status != NativeTurnFinished || got.SessionID != sess || !got.AssistantOutputObserved || len(progress) != 2 || !progress[0].NativeSessionObserved || progress[0].AssistantOutputObserved || !progress[1].AssistantOutputObserved {
						t.Fatalf("receipt %#v / %#v / %v", got, progress, e)
					}
					if platform == Codex && got.ObservedModel != "" || platform == Claude && got.ObservedModel != r.Target.Model {
						t.Fatal("invented or lost model provenance")
					}
				})
			}
		})
	}
}
func TestRefusesEscapesAliasesAndScopeChanges(t *testing.T) {
	b, r, g, now := fixture(t, Codex)
	for _, v := range []struct {
		name    string
		edit    func(*Binding, *Request, *Grant)
		refresh bool
	}{
		{"different grant", func(b *Binding, r *Request, g *Grant) { g.ID = "other" }, false},
		{"expired", func(b *Binding, r *Request, g *Grant) { g.ExpiresAt = now }, false},
		{"changed payload", func(b *Binding, r *Request, g *Grant) { r.Text += "!" }, false},
		{"wrong reservation", func(b *Binding, r *Request, g *Grant) { g.RunID = "other" }, false},
		{"account changed", func(b *Binding, r *Request, g *Grant) { b.Account = "other" }, true},
		{"model fallback", func(b *Binding, r *Request, g *Grant) { r.Target.Model = "other-6" }, true},
		{"model alias", func(b *Binding, r *Request, g *Grant) {
			r.Target.Model = "gpt-7-latest"
			b.ExactModels = []string{r.Target.Model}
		}, true},
		{"scope", func(b *Binding, r *Request, g *Grant) { r.Target.Workspace = filepath.Dir(b.Workspace) }, true},
		{"invalid program", func(b *Binding, r *Request, g *Grant) { b.Executable = "codex" }, true},
		{"unknown session", func(b *Binding, r *Request, g *Grant) { r.Mode = Resume; r.Prior = Session{r.Target, another} }, true},
		{"resume different agent", func(b *Binding, r *Request, g *Grant) {
			r.Mode = Resume
			r.Prior = b.ClosedSessions[0]
			r.Prior.Target.Platform = Claude
		}, true},
		{"last disallowed", func(b *Binding, r *Request, g *Grant) { r.Mode = Resume; r.Prior = Session{r.Target, "--last"} }, true},
		{"no reviewed summary", func(b *Binding, r *Request, g *Grant) {
			r.Mode = Handoff
			r.Source = b.ClosedSessions[0]
			r.Source.Target.Platform = Claude
		}, true},
		{"bad text", func(b *Binding, r *Request, g *Grant) { r.Text = "\x00oops" }, true},
		{"oversize", func(b *Binding, r *Request, g *Grant) { r.Text = strings.Repeat("x", 32769) }, true},
	} {
		t.Run(v.name, func(t *testing.T) {
			bb, rr, gg := b, r, g
			v.edit(&bb, &rr, &gg)
			if v.refresh {
				gg.Digest = Commitment(rr)
			}
			if _, e := Prepare(bb, gg, rr, now); e == nil {
				t.Fatal("allowed invalid request")
			}
		})
	}
}
func TestUncertainEvidenceIsNotSuccess(t *testing.T) {
	for _, kind := range []Platform{Codex, Claude} {
		t.Run(string(kind), func(t *testing.T) {
			b, r, g, now := fixture(t, kind)
			r.Mode = Resume
			r.Prior = b.ClosedSessions[0]
			g.Digest = Commitment(r)
			p, e := Prepare(b, g, r, now)
			if e != nil {
				t.Fatal(e)
			}
			good := codexResult
			if kind == Claude {
				good = claudeResult(r.Target.Model, p.MessageID())
			}
			lines := strings.Split(strings.TrimSpace(good), "\n")
			samples := []string{"", lines[0] + "\n", lines[len(lines)-1], "{\"type\":\"unknown\"}", strings.ReplaceAll(good, sess, another), good + "{}\n", good + strings.Repeat(" ", maxLine+1), strings.Replace(good, "\"type\":", "\"TYPE\":\"wrong\",\"type\":", 1), strings.Join(lines[:len(lines)-1], "\n") + "\n", "server said OK", strings.Repeat("\n", maxTotal+1) + good}
			if kind == Claude {
				samples = append(samples, strings.ReplaceAll(good, p.MessageID(), another), strings.Replace(good, "\"is_error\":false", "\"modelUsage\":{\"other-model-9\":{}},\"is_error\":false", 1), strings.ReplaceAll(good, r.Target.Model, "unapproved-model-1"), strings.Replace(good, "\"is_error\":false,", "", 1))
			} else {
				samples = append(samples, strings.Replace(good, "\"output_tokens\":1", "\"output_tokens\":0", 1))
			}
			for i, s := range samples {
				got, e := p.Observe(Observation{r.RunID, true, 0, strings.NewReader(s)})
				if !errors.Is(e, ErrEvidence) || got.Status != NeedsEvidence {
					t.Fatalf("bad observation %d %+v %v", i, got, e)
				}
			}
			for _, o := range []Observation{{r.RunID, false, 0, strings.NewReader(good)}, {r.RunID, true, 1, strings.NewReader(good)}, {"other", true, 0, strings.NewReader(good)}} {
				got, e := p.Observe(o)
				if e == nil || got.Status != NeedsEvidence {
					t.Fatal("wrong exit/ownership")
				}
			}
			failed := lines[0] + "\n"
			if kind == Codex {
				failed += lines[1] + "\n{\"type\":\"turn.failed\"}\n"
			} else {
				failed += fmt.Sprintf("{\"type\":\"result\",\"subtype\":\"error_during_execution\",\"user_message_uuid\":%q,\"session_id\":%q,\"is_error\":true}\n", p.MessageID(), sess)
			}
			if got, e := p.Observe(Observation{r.RunID, true, 1, strings.NewReader(failed)}); e != nil || got.Status != NativeFailure {
				t.Fatal("lost explicit failure")
			}
		})
	}
}

func TestHandoffCannotBePassedOffAsReviewed(t *testing.T) {
	b, r, g, now := fixture(t, Claude)
	r.Mode = Handoff
	r.Source = Session{Target{Codex, "codex-local", "gpt-demo-1", "/prior-worktree-that-was-removed"}, sess}
	r.ReviewID = "export-1"
	g.Digest = Commitment(r)
	e := ReviewedExport{"export-1", "checked-42", TextDigest(r.Text), r.Source, r.Target}
	g.Export = &e
	if _, err := Prepare(b, g, r, now); err != nil {
		t.Fatal(err)
	}
	e.TextDigest = TextDigest("different input")
	if _, err := Prepare(b, g, r, now); !errors.Is(err, ErrScope) {
		t.Fatal("wrong approved export digest")
	}
	e.TextDigest = TextDigest(r.Text)
	e.Destination.Account = "other-account"
	if _, err := Prepare(b, g, r, now); !errors.Is(err, ErrScope) {
		t.Fatal("unapproved recipient")
	}
}
