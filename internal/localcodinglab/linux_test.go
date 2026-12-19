//go:build linux

// SPDX-License-Identifier: AGPL-3.0-only
package localcodinglab

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type fakeHost struct {
	pre   error
	calls int
	fn    func(string, Plan, Attempt) error
}

func (f *fakeHost) preflight() error { return f.pre }
func (f *fakeHost) execute(_ context.Context, j string, p Plan, a Attempt) error {
	f.calls++
	return f.fn(j, p, a)
}
func localPlan(t *testing.T) (string, Plan) {
	t.Helper()
	r := filepath.Join(t.TempDir(), "state")
	p, e := planIn(r)
	if e != nil {
		t.Fatal(e)
	}
	if p.Scope != scope(p) || !isID(p.TaskID, 32) || !isID(p.Runtime, 64) {
		t.Fatal("invalid saved plan")
	}
	return r, p
}
func bindData(p Plan, a Attempt, st string) map[string]any {
	return map[string]any{"reservation_issued": false, "inference_returned": false, "provider_calls_attempted": 0, "schema": "orbitrun.product-python-evidence/v2", "classification": "product-local-python-fixture-not-original-go-A", "task_id": p.TaskID, "run_id": a.RunID, "scope": p.Scope, "model_id": Model, "model_revision": Revision, "status": st, "native_A_pass": false}
}

func TestPlanCannotBeReboundToOtherModelOrPath(t *testing.T) {
	r, p := localPlan(t)
	s, e := statusIn(r, p.TaskID)
	if e != nil || s.State != "planned-no-run" || s.ProviderReturned {
		t.Fatal(s, e)
	}
	f := &fakeHost{pre: ErrHost}
	_, e = runIn(context.Background(), r, p.TaskID, strings.Repeat("5", 64), f)
	if !errors.Is(e, ErrScope) || f.calls != 0 {
		t.Fatal(e)
	}
	_, e = runIn(context.Background(), r, p.TaskID, p.Scope, f)
	if !errors.Is(e, ErrHost) || f.calls != 0 {
		t.Fatal(e)
	}
	s, e = statusIn(r, p.TaskID)
	if e != nil || s.RunID != "" {
		t.Fatal(s, e)
	}
	p.Model = "an-unapproved-alternative"
	p.Scope = scope(p)
	b, _ := json.Marshal(p)
	if e = os.WriteFile(filepath.Join(r, p.TaskID, "plan.json"), b, 0600); e != nil {
		t.Fatal(e)
	}
	if _, e = statusIn(r, p.TaskID); e == nil {
		t.Fatal("rebound model accepted")
	}
	if _, e = statusIn(r, "../state"); e == nil {
		t.Fatal("path accepted")
	}
	for _, cmd := range [][]string{{"run", "--task", p.TaskID, "--scope", p.Scope, "--confirm", "yes"}, {"plan", "--case", Case, "--model", Model, "--revision", "main"}, {"run", "--task", p.TaskID, "--scope", p.Scope, "--python", "x"}} {
		if CLI(context.Background(), cmd, io.Discard) == nil {
			t.Fatal(cmd)
		}
	}
}
func TestPreGenerationFailureHasNoReturnedModelOrReplay(t *testing.T) {
	r, p := localPlan(t)
	f := &fakeHost{fn: func(j string, p Plan, a Attempt) error {
		t.Cleanup(func() { os.RemoveAll(j) })
		return put(filepath.Join(j, "evidence.json"), bindData(p, a, "blocked-before-generation"))
	}}
	out, e := runIn(context.Background(), r, p.TaskID, p.Scope, f)
	if e == nil || out.State != "blocked-before-generation" || out.ProviderReturned || out.NativeCodex || f.calls != 1 {
		t.Fatal(out, e)
	}
	s, e := statusIn(r, p.TaskID)
	if e != nil || s.RunID == "" || s.End < s.Started || s.ProviderReturned || s.State != out.State {
		t.Fatal(s, e)
	}
	if _, e = runIn(context.Background(), r, p.TaskID, p.Scope, f); !errors.Is(e, ErrReplay) || f.calls != 1 {
		t.Fatal(e)
	}
	if e = os.WriteFile(filepath.Join(s.WorkerDirectory, "evidence.json"), []byte("{}"), 0600); e != nil {
		t.Fatal(e)
	}
	s, e = statusIn(r, p.TaskID)
	if e == nil || s.ProviderReturned {
		t.Fatal(s, e)
	}
}
func TestInterruptedWorkerOrBogusCompletionCannotSucceed(t *testing.T) {
	for _, state := range []string{"lost", "wrong-task", "forged-green"} {
		t.Run(state, func(t *testing.T) {
			r, p := localPlan(t)
			f := &fakeHost{fn: func(j string, p Plan, a Attempt) error {
				t.Cleanup(func() { os.RemoveAll(j) })
				if state == "lost" {
					return errors.New("fixture disconnect")
				}
				v := bindData(p, a, "isolated-case-passed-not-native-A")
				if state == "wrong-task" {
					v["task_id"] = strings.Repeat("c", 32)
				}
				return put(filepath.Join(j, "evidence.json"), v)
			}}
			out, e := runIn(context.Background(), r, p.TaskID, p.Scope, f)
			if e == nil || out.ProviderReturned || out.State == "local-synthetic-case-passed-not-codex" {
				t.Fatal(out, e)
			}
			s, e := statusIn(r, p.TaskID)
			if e != nil || s.State != "reserved-no-terminal-evidence-no-replay" || s.ProviderReturned {
				t.Fatal(s, e)
			}
			if _, e = runIn(context.Background(), r, p.TaskID, p.Scope, f); !errors.Is(e, ErrReplay) || f.calls != 1 {
				t.Fatal(e, f.calls)
			}
		})
	}
}
func TestParallelConfirmFencesBeforeWorker(t *testing.T) {
	r, p := localPlan(t)
	entered, release := make(chan struct{}), make(chan struct{})
	done := make(chan error, 1)
	f := &fakeHost{fn: func(j string, _ Plan, _ Attempt) error {
		t.Cleanup(func() { os.RemoveAll(j) })
		close(entered)
		<-release
		return errors.New("fixture missing acknowledgment")
	}}
	go func() { _, e := runIn(context.Background(), r, p.TaskID, p.Scope, f); done <- e }()
	<-entered
	g := &fakeHost{pre: errors.New("not allowed to begin second preparation")}
	_, e := runIn(context.Background(), r, p.TaskID, p.Scope, g)
	close(release)
	if !errors.Is(e, ErrReplay) || (<-done) == nil || f.calls != 1 || g.calls != 0 {
		t.Fatal(e)
	}
}
func TestTerminalWithoutAttemptUnknown(t *testing.T) {
	r, p := localPlan(t)
	if e := put(filepath.Join(r, p.TaskID, "terminal.json"), endInfo{}); e != nil {
		t.Fatal(e)
	}
	s, e := statusIn(r, p.TaskID)
	if e == nil || s.ProviderReturned {
		t.Fatal(s, e)
	}
}

func TestFinalContradictionBoundToCurrentProductTask(t *testing.T) {
	r, p := localPlan(t)
	f := &fakeHost{fn: func(j string, p Plan, a Attempt) error {
		t.Cleanup(func() { os.RemoveAll(j) })
		v := bindData(p, a, "blocked-before-generation")
		v["inference_returned"] = true
		v["provider_calls_attempted"] = 1
		return put(filepath.Join(j, "evidence.json"), v)
	}}
	out, e := runIn(context.Background(), r, p.TaskID, p.Scope, f)
	if e == nil || out.ProviderReturned {
		t.Fatal(out, e)
	}
	s, e := statusIn(r, p.TaskID)
	if e != nil || s.State != "reserved-no-terminal-evidence-no-replay" {
		t.Fatal(s, e)
	}
}
