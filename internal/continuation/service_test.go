// SPDX-License-Identifier: AGPL-3.0-only
package continuation

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	_ "modernc.org/sqlite"
)

var testCtx = context.Background()

type checkedBroker struct {
	Broker
	binding                       func(Target, *binding)
	receipt                       func(key, string, *receipt) error
	before                        func(key)
	early                         func(key, string) error
	source, dest, stops, observes atomic.Int64
}

func (b *checkedBroker) bind(ctx context.Context, t Target, w string, c int64) (binding, error) {
	v, e := b.Broker.bind(ctx, t, w, c)
	if e == nil && b.binding != nil {
		b.binding(t, &v)
	}
	return v, e
}
func (b *checkedBroker) start(ctx context.Context, k key, raw []byte) (receipt, error) {
	if k.Role == "source" {
		b.source.Add(1)
	} else {
		b.dest.Add(1)
	}
	if b.before != nil {
		b.before(k)
	}
	if b.early != nil {
		if e := b.early(k, "start"); e != nil {
			return receipt{}, e
		}
	}
	v, e := b.Broker.start(ctx, k, raw)
	if e == nil && b.receipt != nil {
		e = b.receipt(k, "start", &v)
	}
	return v, e
}
func (b *checkedBroker) observe(ctx context.Context, k key) (receipt, error) {
	b.observes.Add(1)
	v, e := b.Broker.observe(ctx, k)
	if e == nil && b.receipt != nil {
		e = b.receipt(k, "observe", &v)
	}
	return v, e
}
func (b *checkedBroker) stop(ctx context.Context, k key, n string) (receipt, error) {
	b.stops.Add(1)
	if b.early != nil {
		if e := b.early(k, "stop"); e != nil {
			return receipt{}, e
		}
	}
	v, e := b.Broker.stop(ctx, k, n)
	if e == nil && b.receipt != nil {
		e = b.receipt(k, "stop", &v)
	}
	return v, e
}
func serviceDB(t *testing.T, path string) *sql.DB {
	t.Helper()
	db, e := sql.Open("sqlite", path)
	if e != nil {
		t.Fatal(e)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = db.Close() })
	return db
}
func fixtureService(t *testing.T) (*Service, *checkedBroker, string) {
	t.Helper()
	d := t.TempDir()
	p := filepath.Join(d, "controller.sqlite3")
	provider := serviceDB(t, filepath.Join(d, "provider.sqlite3"))
	b, e := NewFixture(testCtx, provider)
	if e != nil {
		t.Fatal(e)
	}
	mock := &checkedBroker{Broker: b}
	s, e := New(testCtx, serviceDB(t, p), mock)
	if e != nil {
		t.Fatal(e)
	}
	return s, mock, p
}
func draft(t *testing.T, s *Service, spec Spec) View {
	t.Helper()
	v, e := s.Draft(testCtx, spec)
	if e != nil {
		t.Fatal(e)
	}
	return v
}
func approveAll(t *testing.T, s *Service, v View) View {
	t.Helper()
	var e error
	if v, e = s.Approve(testCtx, v.ID, "source", v.SourceApproval); e != nil {
		t.Fatal(e)
	}
	if v, e = s.Approve(testCtx, v.ID, "destination", v.DestinationApproval); e != nil {
		t.Fatal(e)
	}
	if v, e = s.AllowAutoAPI(testCtx, v.ID, v.APIPermission); e != nil {
		t.Fatal(e)
	}
	return v
}

func TestRelayApprovalAndActualDurableHandoff(t *testing.T) {
	s, b, path := fixtureService(t)
	spec := Example(time.Now())
	v := draft(t, s, spec)
	original := v
	for _, wrong := range []struct{ role, digest string }{{"source", v.DestinationApproval}, {"destination", v.SourceApproval}} {
		if _, e := s.Approve(testCtx, v.ID, wrong.role, wrong.digest); !errors.Is(e, ErrApproval) {
			t.Fatal("wrong role accepted", e)
		}
	}
	if _, e := s.Approve(testCtx, v.ID, "source", v.SourceApproval); e != nil {
		t.Fatal(e)
	}
	if blocked, e := s.Run(testCtx, v.ID); !errors.Is(e, ErrApproval) || blocked.Reason != "source_and_destination_automatic_permission_required" {
		t.Fatal("destination consent bypass", blocked.Reason, e)
	}
	if _, e := s.Approve(testCtx, v.ID, "destination", v.DestinationApproval); e != nil {
		t.Fatal(e)
	}
	if blocked, e := s.Run(testCtx, v.ID); !errors.Is(e, ErrApproval) || blocked.Reason != "automatic_api_permission_not_granted" {
		t.Fatal("API consent bypass", blocked.Reason, e)
	}
	if _, e := s.AllowAutoAPI(testCtx, v.ID, v.SourceApproval); !errors.Is(e, ErrApproval) {
		t.Fatal("unscoped API accepted", e)
	}
	if _, e := s.AllowAutoAPI(testCtx, v.ID, v.APIPermission); e != nil {
		t.Fatal(e)
	}
	p, e := s.DryRun(testCtx, v.ID, Facts{Source: spec.Source, ObservedAt: time.Now(), State: "stopped", Milestones: []string{"backend-ready"}})
	if e != nil || !p.Hypothetical || b.source.Load() != 0 || b.dest.Load() != 0 {
		t.Fatal("dry-run touched providers", e)
	}
	edited, e := s.EditRules(testCtx, v.ID, Rules{Match: "any", Conditions: []Rule{{Kind: "milestone", Name: "backend-ready"}}})
	if e != nil || edited.SourceApproved || edited.DestinationApproved || edited.APIAllowed {
		t.Fatal("edit kept a pre-change grant", e)
	}
	for role, key := range map[string]string{"source": original.SourceApproval, "destination": original.DestinationApproval} {
		if _, e = s.Approve(testCtx, v.ID, role, key); !errors.Is(e, ErrApproval) {
			t.Fatal("stale grant accepted", e)
		}
	}
	if _, e = s.AllowAutoAPI(testCtx, v.ID, original.APIPermission); !errors.Is(e, ErrApproval) {
		t.Fatal("stale API permission accepted", e)
	}
	approveAll(t, s, edited)
	done, e := s.Run(testCtx, v.ID)
	if e != nil || done.Phase != "completed" || done.Reason != "verified_exact_result" || done.ResultDigest != spec.ExpectedResultSHA256 || done.SourceReceipt == nil || !done.SourceReceipt.Stopped || done.DestinationReceipt == nil || done.DestinationReceipt.State != "returned" {
		t.Fatalf("not a verified A→B transfer: %+v %v", done, e)
	}
	if b.source.Load() != 1 || b.dest.Load() != 1 || b.stops.Load() != 1 {
		t.Fatal("not one start/one stop per role")
	}
	reopen, e := New(testCtx, serviceDB(t, path), b)
	if e != nil {
		t.Fatal(e)
	}
	again, e := reopen.Run(testCtx, v.ID)
	if e != nil || again.Phase != done.Phase || again.RunID != done.RunID || b.source.Load() != 1 || b.dest.Load() != 1 {
		t.Fatal("terminal run mutated after restart", e)
	}
	packet, e := reopen.Render(testCtx, v.ID, "json")
	if e != nil {
		t.Fatal(e)
	}
	env, e := ExtractEnvelope(packet)
	if e != nil || env.SHA256 != done.CheckpointDigest || bytes.Contains(packet, []byte("fixture-account")) || env.Checkpoint.Steps[0].Status != "completed" {
		t.Fatal("handoff envelope mismatch", e)
	}
}

func TestRelayBlocksEveryUnverifiedBindingBeforeSourceLaunch(t *testing.T) {
	config := []struct {
		name, reason string
		mutate       func(*binding)
	}{
		{"no-window", "unverified_contract_identity_scope_or_hard_cap", func(b *binding) { b.Candidate.Windows = nil }},
		{"unknown-applicable", "unverified_contract_identity_scope_or_hard_cap", func(b *binding) { b.Candidate.ApplicableLimitsKnown = false }},
		{"missing-sample", "sample_unknown", func(b *binding) { b.Candidate.Samples = nil }},
		{"stale-sample", "sample_stale", func(b *binding) { b.Candidate.Samples[0].ObservedAt = time.Now().Add(-time.Hour) }},
		{"corrupt-sample", "sample_unknown", func(b *binding) { b.Candidate.Samples[0].RemainingBPS = 20001 }},
		{"ambiguous-sample", "sample_unknown", func(b *binding) { b.Candidate.Samples = append(b.Candidate.Samples, b.Candidate.Samples[0]) }},
		{"low-quota", "below_window_floor", func(b *binding) { b.Candidate.Samples[0].RemainingBPS = 100 }},
		{"exhausted-week", "window_exhausted", func(b *binding) { b.Candidate.Samples[1].RemainingBPS = 0 }},
		{"account-changed", "unverified_contract_identity_scope_or_hard_cap", func(b *binding) { b.Target.Account = "wrong" }},
		{"model-changed", "unverified_contract_identity_scope_or_hard_cap", func(b *binding) { b.Target.Model = "wrong" }},
		{"sample-from-other-account", "sample_unknown", func(b *binding) { b.Candidate.Samples[0].Target.Account = "wrong" }},
		{"unisolated", "unverified_contract_identity_scope_or_hard_cap", func(b *binding) { b.Isolated = false }},
		{"unknown-charge", "charge_unknown", func(b *binding) { b.Candidate.ChargeKnown = false }},
		{"hard-cap-not-enforced", "unverified_contract_identity_scope_or_hard_cap", func(b *binding) { b.HardEnforced = false }},
		{"hard-cap-not-zero", "unverified_contract_identity_scope_or_hard_cap", func(b *binding) { b.HardCapMicros = 1 }},
		{"hard-cost-positive", "charge_exceeds_budget", func(b *binding) { b.Candidate.EstimatedChargeMicros = 1 }},
		{"unrecognized-adapter", "unverified_contract_identity_scope_or_hard_cap", func(b *binding) { b.Contract = "manual-route-is-not-adapter" }},
	}
	for _, role := range []string{"source", "destination"} {
		t.Run(role, func(t *testing.T) {
			for _, m := range config {
				t.Run(m.name, func(t *testing.T) {
					s, b, _ := fixtureService(t)
					spec := Example(time.Now())
					b.binding = func(target Target, bind *binding) {
						if role == "source" && target == spec.Source || role == "destination" && target == spec.Destination {
							m.mutate(bind)
						}
					}
					v := approveAll(t, s, draft(t, s, spec))
					got, e := s.Run(testCtx, v.ID)
					if !errors.Is(e, ErrBlocked) || got.Reason != m.reason || b.source.Load() != 0 || b.dest.Load() != 0 {
						t.Fatalf("binding unsafe or ambiguous: reason %s err %v calls %d/%d", got.Reason, e, b.source.Load(), b.dest.Load())
					}
				})
			}
		})
	}
	s, b, _ := fixtureService(t)
	spec := Example(time.Now())
	spec.SourceLimitMicros = nil
	if _, e := s.Draft(testCtx, spec); !errors.Is(e, ErrInput) {
		t.Fatal("missing ceiling inferred zero", e)
	}
	spec = Example(time.Now())
	spec.Mode = "provider"
	v := draft(t, s, spec)
	if _, e := s.Approve(testCtx, v.ID, "source", v.SourceApproval); e != nil {
		t.Fatal(e)
	}
	if _, e := s.Approve(testCtx, v.ID, "destination", v.DestinationApproval); e != nil {
		t.Fatal(e)
	}
	if got, e := s.AllowAutoAPI(testCtx, v.ID, v.APIPermission); !errors.Is(e, ErrBlocked) || got.APIAllowed || got.Reason != "no_supported_provider_contract" {
		t.Fatal("unbound real plan minted an executable API grant", got, e)
	}
	if got, e := s.Run(testCtx, v.ID); !errors.Is(e, ErrApproval) || got.RunID != "" || b.source.Load() != 0 || b.dest.Load() != 0 {
		t.Fatal("provider mode used fixture grant", got.Reason, e)
	}

}

func TestRelayCancelAndVerificationTruthfulness(t *testing.T) {
	for _, sc := range []string{"before", "accepted", "wrong-verifier", "no-verifier"} {
		t.Run(sc, func(t *testing.T) {
			s, b, _ := fixtureService(t)
			spec := Example(time.Now())
			if sc == "accepted" {
				spec.Rules = Rules{Match: "all", Conditions: []Rule{{Kind: "milestone", Name: "never-observed"}}}
			}
			if sc == "wrong-verifier" {
				spec.ExpectedResultSHA256 = strings.Repeat("8", 64)
			}
			if sc == "no-verifier" {
				spec.ExpectedResultSHA256 = ""
			}
			v := approveAll(t, s, draft(t, s, spec))
			switch sc {
			case "before", "accepted":
				if sc == "accepted" {
					running, e := s.Run(testCtx, v.ID)
					if e != nil || running.Phase != "running" || b.source.Load() != 1 || b.dest.Load() != 0 {
						t.Fatal("source did not start alone", e)
					}
				}
				got, e := s.Cancel(testCtx, v.ID)
				if e != nil || got.Phase != "cancelled" || !got.CancelRequested || got.SourceApproved || got.DestinationApproved || got.APIAllowed || got.CheckpointDigest != "" || b.dest.Load() != 0 {
					t.Fatalf("wrong cancel %+v %v", got, e)
				}
				if sc == "accepted" && (got.SourceReceipt == nil || !got.SourceReceipt.Stopped || b.stops.Load() != 1) {
					t.Fatal("no confirmed cancellation stop")
				}
				if sc == "before" && b.source.Load() != 0 {
					t.Fatal("pending cancel launched")
				}
			default:
				got, e := s.Run(testCtx, v.ID)
				expect := "failed"
				if sc == "no-verifier" {
					expect = "verifying"
				}
				if e != nil || got.Phase != expect || got.ResultDigest == "" || got.Reason == "verified_exact_result" {
					t.Fatalf("task falsely completed %+v %v", got, e)
				}
			}
		})
	}
}

func TestRelayReconcilesLostAcceptanceWithoutResending(t *testing.T) {
	for _, loss := range []string{"source:start", "source:stop", "destination:start"} {
		t.Run(loss, func(t *testing.T) {
			s, b, path := fixtureService(t)
			b.receipt = func(k key, operation string, _ *receipt) error {
				if k.Role+":"+operation == loss {
					return errors.New("simulated lost reply after durable provider acceptance")
				}
				return nil
			}
			v := approveAll(t, s, draft(t, s, Example(time.Now())))
			first, e := s.Run(testCtx, v.ID)
			if !errors.Is(e, ErrUncertain) || first.Phase != "needs-evidence" {
				t.Fatalf("unknown acceptance incorrectly represented: %s %v", first.Phase, e)
			}
			s, e = New(testCtx, serviceDB(t, path), b)
			if e != nil {
				t.Fatal(e)
			}
			done, e := s.Run(testCtx, v.ID)
			if e != nil || done.Phase != "completed" || b.source.Load() != 1 || b.stops.Load() != 1 || b.dest.Load() != 1 {
				t.Fatalf("replay or no read-only recovery: %s %v counts %d/%d/%d", done.Phase, e, b.source.Load(), b.stops.Load(), b.dest.Load())
			}
		})
	}
}

func TestRelayRejectsWrongObservedRouteOrStopAcknowledgment(t *testing.T) {
	for _, wrong := range []string{"false-start", "wrong-model", "wrong-account", "charge", "wrong-stop", "unknown-quota"} {
		t.Run(wrong, func(t *testing.T) {
			s, b, _ := fixtureService(t)
			b.receipt = func(k key, operation string, v *receipt) error {
				if k.Role != "source" {
					return nil
				}
				switch wrong {
				case "false-start":
					v.InputAccepted = false
				case "wrong-model":
					v.Facts.Source.Model = "bad"
				case "wrong-account":
					v.Facts.Source.Account = "bad"
				case "charge":
					v.ChargeMicros = 1
				case "wrong-stop":
					if v.StopID != "" {
						v.StopID = "wrong-nonce"
					}
				case "unknown-quota":
					v.Facts.Quota = nil
				}
				return nil
			}
			v := approveAll(t, s, draft(t, s, Example(time.Now())))
			_, e := s.Run(testCtx, v.ID)
			want := ErrUncertain
			if wrong == "unknown-quota" {
				want = ErrBlocked
			}
			if !errors.Is(e, want) || b.source.Load() != 1 || b.dest.Load() != 0 {
				t.Fatalf("unverified evidence started destination: %v", e)
			}
			if _, e = s.Run(testCtx, v.ID); !errors.Is(e, want) || b.source.Load() != 1 || b.dest.Load() != 0 || b.stops.Load() > 1 {
				t.Fatalf("replay under permanent bad evidence: %v", e)
			}
		})
	}
}
func TestRelayConcurrentAdvancesStartExactlyOnce(t *testing.T) {
	s, b, _ := fixtureService(t)
	v := approveAll(t, s, draft(t, s, Example(time.Now())))
	var pool sync.WaitGroup
	for range 10 {
		pool.Add(1)
		go func() { defer pool.Done(); _, _ = s.Run(testCtx, v.ID) }()
	}
	pool.Wait()
	final, e := s.Run(testCtx, v.ID)
	if e != nil || final.Phase != "completed" || b.source.Load() != 1 || b.dest.Load() != 1 || b.stops.Load() != 1 {
		t.Fatalf("unsafe concurrency: %s %v counts %d/%d/%d", final.Phase, e, b.source.Load(), b.dest.Load(), b.stops.Load())
	}
}

func TestRelayCancellationBeforeDestinationDispatchIsAuthoritative(t *testing.T) {
	s, b, _ := fixtureService(t)
	spec := Example(time.Now())
	reached, release := make(chan struct{}), make(chan struct{})
	var once sync.Once
	b.binding = func(which Target, _ *binding) {
		if which != spec.Destination || b.stops.Load() == 0 {
			return
		}
		once.Do(func() { close(reached); <-release })
	}
	v := approveAll(t, s, draft(t, s, spec))
	advanced := make(chan error, 1)
	go func() { _, e := s.Run(testCtx, v.ID); advanced <- e }()
	select {
	case <-reached:
	case err := <-advanced:
		t.Fatalf("expected source to stop before reaching destination: %v", err)
	case <-time.After(5 * time.Second):
		close(release)
		t.Fatal("destination preparation was never reached")
	}
	cancelled, e := s.Cancel(testCtx, v.ID)
	close(release)
	if e != nil || cancelled.Phase != "cancelled" || !cancelled.CancelRequested {
		t.Fatal("revocation did not win before B authorization", e)
	}
	select {
	case <-advanced:
	case <-time.After(5 * time.Second):
		t.Fatal("advance did not exit")
	}
	v, e = s.Run(testCtx, v.ID)
	if e != nil || v.Phase != "cancelled" || b.source.Load() != 1 || b.dest.Load() != 0 || b.stops.Load() != 1 {
		t.Fatalf("source->destination raced cancel: %s %v counts %d/%d/%d", v.Phase, e, b.source.Load(), b.stops.Load(), b.dest.Load())
	}
}

func TestRelayDisabledRuleCannotBeAuthorized(t *testing.T) {
	s, b, _ := fixtureService(t)
	spec := Example(time.Now())
	spec.Rules = Rules{}
	v := draft(t, s, spec)
	if _, e := s.Approve(testCtx, v.ID, "source", v.SourceApproval); !errors.Is(e, ErrApproval) {
		t.Fatal("source enabled for disabled rule", e)
	}
	if _, e := s.AllowAutoAPI(testCtx, v.ID, v.APIPermission); !errors.Is(e, ErrApproval) {
		t.Fatal("API enabled for disabled rule", e)
	}
	got, e := s.Run(testCtx, v.ID)
	if !errors.Is(e, ErrApproval) || got.Reason != "rules_off" || b.source.Load() != 0 || b.dest.Load() != 0 {
		t.Fatal("not disabled", got.Reason, e)
	}
}

func TestRelayUnacceptedStartOrStopStaysUnconfirmedWithoutReplay(t *testing.T) {
	for _, failure := range []string{"start", "stop"} {
		t.Run(failure, func(t *testing.T) {
			s, b, path := fixtureService(t)
			b.early = func(k key, op string) error {
				if k.Role == "source" && op == failure {
					return errors.New("missing provider acknowledgment with no receipt")
				}
				return nil
			}
			v := approveAll(t, s, draft(t, s, Example(time.Now())))
			got, e := s.Run(testCtx, v.ID)
			if !errors.Is(e, ErrUncertain) || got.Phase != "needs-evidence" {
				t.Fatalf("false confirmation: %s %v", got.Phase, e)
			}
			s, e = New(testCtx, serviceDB(t, path), b)
			if e != nil {
				t.Fatal(e)
			}
			for range 3 {
				got, e = s.Run(testCtx, v.ID)
				if !errors.Is(e, ErrUncertain) || got.Phase != "needs-evidence" || got.CheckpointDigest != "" {
					t.Fatalf("false recovery: %s %v", got.Phase, e)
				}
			}
			stops := int64(0)
			if failure == "stop" {
				stops = 1
			}
			if b.source.Load() != 1 || b.dest.Load() != 0 || b.stops.Load() != stops || b.observes.Load() == 0 {
				t.Fatal("uncertain start/stop was retried or not reconciled")
			}
		})
	}
}
