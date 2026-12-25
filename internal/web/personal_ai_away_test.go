// SPDX-License-Identifier: AGPL-3.0-only

package web

import (
	"bytes"
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/onllm-dev/onwatch/v2/internal/dispatchadapter"
	"github.com/onllm-dev/onwatch/v2/internal/dispatchplan"
	"github.com/onllm-dev/onwatch/v2/internal/personalai"
)

func TestPersonalAwayDesktopBlocksWithoutTrustedHost(t *testing.T) {
	const path = "/api/v1/personal-ai"
	f := startAI(t)
	d := f.draft(t, dispatchadapter.Codex, "model-1")
	d2 := f.draft(t, dispatchadapter.Claude, "model-2")
	f.req(t, "POST", path, map[string]string{"action": "enable"}, f.base, 200)
	blue, _ := personalai.Template("investigate")
	policy := personalai.Policy{Drafts: map[string][]string{"inspect": {d.ID}, "verify": {d2.ID}}}
	var plan personalai.Saved
	create := f.req(t, "POST", path, personalInput{Action: "create", Blueprint: &blue, Policy: &policy}, f.base, 200)
	if err := json.Unmarshal(create, &plan); err != nil {
		t.Fatal(err)
	}
	zero := int64(0)
	in := personalInput{Action: "away-authorize", ID: plan.ID, Revision: plan.Revision, Fingerprint: plan.Fingerprint,
		Away: &personalAwayInput{BudgetMicros: &zero, ModelDraftIDs: []string{d.ID}, MaxMinutes: 5, MaxSteps: 2, StopOnFailure: true}}
	f.req(t, "POST", path, in, "http://example.invalid", 400)
	f.req(t, "POST", path, in, f.base, 409)
	in.Action, in.Away = "away-status", nil
	status := f.req(t, "POST", path, in, f.base, 200)
	var v personalAwayResponse
	if err := json.Unmarshal(status, &v); err != nil || v.Available || v.Away.State != "off" || v.Away.Started != 0 {
		t.Fatalf("%s", status)
	}
	page := f.req(t, "GET", "/personal-ai?lang=zh-CN", nil, "", 200)
	if !bytes.Contains(page, []byte("personal-ai.js?v=")) {
		t.Fatal("missing desktop planner")
	}
	home := f.req(t, "GET", "/", nil, "", 200)
	if !bytes.Contains(home, []byte("desktop-away-indicator")) || !bytes.Contains(home, []byte("away-indicator.js?v=")) || !bytes.Contains(home, []byte("</html>")) {
		t.Fatal("missing desktop-wide indicator")
	}
}

func TestPersonalAwayProjectionDistinguishesStartingAndRunning(t *testing.T) {
	a := personalai.AwayState{Status: "running", Steps: []personalai.AwayStep{{Step: "inspect", Status: "starting", Model: "only-planned"}}}
	v := projectAway(a, true)
	if v.Away.State != "starting" || v.Away.Steps[0].Model != "" || v.Away.Steps[0].SpentMicros != nil || v.Away.Steps[0].Verified != nil {
		t.Fatal(v)
	}
	a.Steps[0].Status, a.Steps[0].ActualModel = "running", "receipt-model"
	v = projectAway(a, true)
	if v.Away.State != "running" || v.Away.Steps[0].Model != "receipt-model" {
		t.Fatal(v)
	}
}

type personalAwayOfflineHost struct {
	offlineAIProfiles
	started chan string
}
type personalAwayOfflineLease struct {
	step    personalai.AwayStep
	started chan string
}

func (h personalAwayOfflineHost) Reserve(_ context.Context, s personalai.AwayStep, _ int64, _ time.Time) (personalai.AwayLease, error) {
	return personalAwayOfflineLease{s, h.started}, nil
}
func (l personalAwayOfflineLease) CapMicros() int64 { return 0 }
func (l personalAwayOfflineLease) Release()         {}
func (l personalAwayOfflineLease) Start(ctx context.Context, permit func() error, ack func(dispatchplan.Target) error) (personalai.AwayReceipt, error) {
	if err := permit(); err != nil {
		return personalai.AwayReceipt{}, err
	}
	if err := ack(l.step.Target); err != nil {
		return personalai.AwayReceipt{}, err
	}
	l.started <- l.step.Step
	<-ctx.Done()
	zero := int64(0)
	return personalai.AwayReceipt{Target: l.step.Target, VerifierDigest: l.step.VerifyHash, CostMicros: &zero, Terminal: true}, ctx.Err()
}

func TestPersonalAwayDesktopAuthorizesOnceAndRevokesOffline(t *testing.T) {
	const path = "/api/v1/personal-ai"
	f := startAI(t)
	a := f.draft(t, dispatchadapter.Codex, "model-1")
	b := f.draft(t, dispatchadapter.Claude, "model-2")
	started := make(chan string, 2)
	f.h.SetNativeDispatchResolver(personalAwayOfflineHost{
		offlineAIProfiles{&workbenchFixtures{path: t.TempDir(), workspace: t.TempDir(), home: t.TempDir()}}, started,
	})
	post := func(i personalInput, code int) []byte { return f.req(t, "POST", path, i, f.base, code) }
	post(personalInput{Action: "enable"}, 200)
	blue, _ := personalai.Template("investigate")
	policy := personalai.Policy{Drafts: map[string][]string{"inspect": {a.ID}, "verify": {b.ID}}}
	var plan personalai.Saved
	if err := json.Unmarshal(post(personalInput{Action: "create", Blueprint: &blue, Policy: &policy}, 200), &plan); err != nil {
		t.Fatal(err)
	}
	zero := int64(0)
	in := personalInput{ID: plan.ID, Revision: plan.Revision, Fingerprint: plan.Fingerprint}
	in.Action, in.Away = "away-authorize", &personalAwayInput{
		BudgetMicros: &zero, ModelDraftIDs: []string{a.ID, b.ID}, MaxMinutes: 5, MaxSteps: 2, StopOnFailure: true,
	}
	var v personalAwayResponse
	if err := json.Unmarshal(post(in, 200), &v); err != nil || !v.Available || v.Away.State != "queued" {
		t.Fatal(v, err)
	}
	select {
	case got := <-started:
		if got != "inspect" {
			t.Fatal(got)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("offline runner was not started")
	}
	in.Action, in.Away = "away-status", nil
	if err := json.Unmarshal(post(in, 200), &v); err != nil || v.Away.State != "running" || v.Away.Steps[0].Model != "model-1" || v.Away.Steps[0].SpentMicros != nil {
		t.Fatal(v, err)
	}
	before := f.req(t, "GET", path+"?away=overview", nil, "", 200)
	if !bytes.Contains(before, []byte(`"running":true`)) {
		t.Fatalf("running indicator %s", before)
	}
	in.Action = "away-revoke"
	post(in, 200)
	in.Action = "away-status"
	for deadline := time.Now().Add(3 * time.Second); ; {
		if err := json.Unmarshal(post(in, 200), &v); err != nil {
			t.Fatal(err)
		}
		if v.Away.State == "stopped" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal(v)
		}
		time.Sleep(15 * time.Millisecond)
	}
	after := f.req(t, "GET", path+"?away=overview", nil, "", 200)
	if !bytes.Contains(after, []byte(`"running":false`)) {
		t.Fatalf("revoked indicator %s", after)
	}
	if v.Away.Started != 1 || v.Away.Reason != "revoked" || len(started) != 0 {
		t.Fatal(v)
	}
}

// Legacy false has no conclusive evidence; current false with proof is shown
// as actual failure (even when plan status says stopped).
func TestPersonalAwayProjectionVerifierTriState(t *testing.T) {
	a := personalai.AwayState{Status: "stopped", Steps: []personalai.AwayStep{
		{Step: "a", Status: "stopped", VerificationKnown: true},
		{Step: "b", Status: "stopped"},
		{Step: "c", Status: "verified", Verified: true},
	}}
	steps := projectAway(a, true).Away.Steps
	if steps[0].Verified == nil || *steps[0].Verified || steps[1].Verified != nil || steps[2].Verified == nil || !*steps[2].Verified {
		t.Fatal(steps)
	}
}
