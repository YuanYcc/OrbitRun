// SPDX-License-Identifier: AGPL-3.0-only
package continuation

import (
	"encoding/json"
	"errors"

	"strings"
	"testing"
	"time"

	"github.com/onllm-dev/onwatch/v2/internal/dispatchadapter"
	"github.com/onllm-dev/onwatch/v2/internal/dispatchapp"
	"github.com/onllm-dev/onwatch/v2/internal/dispatchstate"
)

func notice(t *testing.T, s *Service, id string, lane NoticeLane) (NoticeFact, bool) {
	t.Helper()
	f, ok, e := s.RelayNotice(testCtx, id, lane)
	if e != nil {
		t.Fatal(e)
	}
	return f, ok
}

func checkNotice(t *testing.T, s *Service, id string, want NoticePhase) NoticeFact {
	t.Helper()
	f, ok := notice(t, s, id, RehearsalNotices)
	if !ok || f.PlanID != id || f.SourceTaskID != "" || f.Phase != want || f.Lane != RehearsalNotices || f.Revision < 2 {
		t.Fatalf("want isolated %s fact, got %#v (present %t)", want, f, ok)
	}
	if _, ok := notice(t, s, id, ProviderNotices); ok {
		t.Fatal("rehearsal became a provider notice")
	}
	return f
}

func TestRelayNoticeDraftPreviewAndUnavailableProviderRemainSilent(t *testing.T) {
	s, b, _ := fixtureService(t)
	fixture := Example(time.Now())
	fixture.Rules = Rules{Match: "any", Conditions: []Rule{{Kind: "milestone", Name: "backend-ready"}}}
	provider := fixture
	provider.Mode = "provider"
	provider.Source = Target{"codex", "only-local-draft-account", "codex-model-7"}
	provider.Destination = Target{"OpenAI-compatible", "destination-account-not-a-notice", "model-9"}
	provider.SourceTaskID = strings.Repeat("a", 32)
	for _, spec := range []Spec{fixture, provider} {
		v := draft(t, s, spec)
		p, err := s.DryRun(testCtx, v.ID, Facts{Source: spec.Source, ObservedAt: time.Now(), State: "stopped", Milestones: []string{"backend-ready"}})
		if err != nil || !p.Hypothetical || !p.Matched {
			t.Fatalf("want a matching hypothetical crossing as negative control: %+v %v", p, err)
		}
		for _, lane := range []NoticeLane{ProviderNotices, RehearsalNotices} {
			if _, ok := notice(t, s, v.ID, lane); ok {
				t.Fatal("draft or dry-run generated a fact")
			}
		}
		if spec.Mode == "provider" {
			for _, g := range []struct{ role, digest string }{{"source", v.SourceApproval}, {"destination", v.DestinationApproval}} {
				if _, err = s.Approve(testCtx, v.ID, g.role, g.digest); err != nil {
					t.Fatal(err)
				}
			}
			if _, err = s.AllowAutoAPI(testCtx, v.ID, v.APIPermission); !errors.Is(err, ErrBlocked) {
				t.Fatalf("live contract gate not enforced: %v", err)
			}
			if _, err = s.Run(testCtx, v.ID); !errors.Is(err, ErrApproval) {
				t.Fatalf("provider plan ran without permitted contract: %v", err)
			}
			if _, ok := notice(t, s, v.ID, ProviderNotices); ok {
				t.Fatal("rejected provider plan generated a notice")
			}
		}
	}
	if b.source.Load()+b.dest.Load()+b.stops.Load()+b.observes.Load() != 0 {
		t.Fatal("a notice reader or hypothetical plan touched its adapter")
	}
}

func pausedForNotices(t *testing.T, requireVerification ...bool) (*Service, *checkedBroker, string, string) {
	t.Helper()
	s, b, path := fixtureService(t)
	spec := Example(time.Now())
	if len(requireVerification) != 0 && !requireVerification[0] {
		spec.ExpectedResultSHA256 = ""
	}
	b.binding = func(target Target, got *binding) {
		if target == spec.Destination && b.stops.Load() > 0 {
			got.Isolated = false // A stops, but the real destination gate refuses.
		}
	}
	v := approveAll(t, s, draft(t, s, spec))
	view, err := s.Run(testCtx, v.ID)
	if !errors.Is(err, ErrBlocked) || view.Phase != string(dispatchstate.Paused) || view.SourceReceipt == nil || !view.SourceReceipt.Stopped || b.dest.Load() != 0 {
		t.Fatalf("expected exact durable source stop with no B start: %s %v", view.Phase, err)
	}
	return s, b, path, v.ID
}

func TestRelayNoticeReadyPersistsAndDoesNotLeakOrAct(t *testing.T) {
	s, b, path, id := pausedForNotices(t)
	var before, after int
	if err := s.db.QueryRow("SELECT total_changes()").Scan(&before); err != nil {
		t.Fatal(err)
	}
	observes, stops := b.observes.Load(), b.stops.Load()
	f := checkNotice(t, s, id, NoticeReady)
	if err := s.db.QueryRow("SELECT total_changes()").Scan(&after); err != nil || before != after ||
		b.observes.Load() != observes || b.stops.Load() != stops {
		t.Fatal("notice read wrote state or called adapter", before, after, err)
	}

	payload, err := json.Marshal(f)
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]any
	if err = json.Unmarshal(payload, &fields); err != nil || len(fields) != 5 {
		t.Fatalf("unexpected projection shape: %s", payload)
	}
	for _, field := range []string{"PlanID", "SourceTaskID", "Revision", "Phase", "Lane"} {
		if _, ok := fields[field]; !ok {
			t.Fatal("projection unintentionally stores " + field)
		}
	}
	reopened, err := New(testCtx, serviceDB(t, path), nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := checkNotice(t, reopened, id, NoticeReady); got != f {
		t.Fatal("reopen changed an identically persisted notice", got, f)
	}

	final, err := s.Cancel(testCtx, id)
	if err != nil || final.Phase != string(dispatchstate.Cancelled) {
		t.Fatalf("cancel after verified stop: %s %v", final.Phase, err)
	}
	quiet := checkNotice(t, reopened, id, NoticeInactive)
	if quiet.Revision <= f.Revision {
		t.Fatalf("cancel did not retire the older notice: %d <= %d", quiet.Revision, f.Revision)
	}
}

func TestRelayNoticeUnconfirmedAfterRevocationStillRequiresOriginalReceipt(t *testing.T) {
	s, b, _ := fixtureService(t)
	b.early = func(k key, action string) error {
		if k.Role == "source" && action == "start" {
			return errors.New("lost fixture acknowledgement")
		}
		return nil
	}
	v := approveAll(t, s, draft(t, s, Example(time.Now())))
	if got, err := s.Run(testCtx, v.ID); !errors.Is(err, ErrUncertain) || got.Phase != string(dispatchstate.NeedsEvidence) {
		t.Fatalf("want lost, never retried A receipt: %s %v", got.Phase, err)
	}
	prior := checkNotice(t, s, v.ID, NoticeReceiptUnknown)
	st, err := s.states.Read(testCtx, v.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := s.Cancel(testCtx, v.ID); !errors.Is(err, ErrUncertain) || !got.CancelRequested {
		t.Fatalf("cancel of an unconfirmed operation must not say stopped: %s %v", got.Phase, err)
	}
	next, err := s.states.Read(testCtx, v.ID)
	if err != nil || next.Revision != st.Revision {
		t.Fatalf("the original uncertain audit event should still be current: %v", err)
	}
	current := checkNotice(t, s, v.ID, NoticeReceiptUnknown)
	if current.Revision != prior.Revision+1 || b.source.Load() != 1 || b.dest.Load() != 0 {
		t.Fatalf("durable revoke did not advance safely without restarting: %#v -> %#v", prior, current)
	}
}

func TestRelayNoticeConfirmedExitRetiresAndRejectsStaleOrForeignEvidence(t *testing.T) {
	t.Run("exit is not task verification", func(t *testing.T) {
		s, b, _, id := pausedForNotices(t, false)
		prior := checkNotice(t, s, id, NoticeReady)
		// No verifier was pre-committed. Observed exit goes to verifying,
		// not completed, and is not a readiness reminder.
		b.binding = nil
		v, err := s.Run(testCtx, id)
		if err != nil || v.Phase != string(dispatchstate.Verifying) || v.DestinationReceipt == nil {
			t.Fatalf("end-to-end local fixture did not exit: %s %v", v.Phase, err)
		}
		f := checkNotice(t, s, id, NoticeInactive)
		if f.Revision <= prior.Revision {
			t.Fatal("destination exit failed to retire the ready fact")
		}
	})
	t.Run("generic state or changed scope alone is never enough", func(t *testing.T) {
		s, _, _, id := pausedForNotices(t)
		if _, err := s.db.Exec("UPDATE relay_runs SET scope=json_set(CAST(scope AS TEXT),'$.Role','destination') WHERE task=?", id); err != nil {
			t.Fatal(err)
		}
		if _, ok := notice(t, s, id, RehearsalNotices); ok {
			t.Fatal("notice accepted an event outside its persisted reservation scope")
		}
		s2, _, _, id2 := pausedForNotices(t)
		if _, err := s2.db.Exec("DELETE FROM dispatch_events WHERE task_id=? AND revision=(SELECT revision FROM dispatch_tasks WHERE id=?)", id2, id2); err != nil {
			t.Fatal(err)
		}
		if _, ok := notice(t, s2, id2, RehearsalNotices); ok {
			t.Fatal("stale event replay or unaudited snapshot created a notice")
		}
	})
}

func TestRelayNoticeSourceReferenceRequiresExactProductTask(t *testing.T) {
	s, _, _ := fixtureService(t)
	app, err := dispatchapp.New(testCtx, s.db, nil)
	if err != nil {
		t.Fatal(err)
	}
	choice := dispatchapp.Choice{Platform: dispatchadapter.Codex, Account: "source-target-label", Model: "codex-7", Workspace: "fixture-workspace-9"}
	src, err := app.Create(testCtx, choice, "private input never part of a notice", "")
	if err != nil {
		t.Fatal(err)
	}
	spec := Example(time.Now())
	spec.Mode, spec.SourceTaskID, spec.Workspace = "provider", src.ID, choice.Workspace
	spec.Source = Target{string(choice.Platform), choice.Account, choice.Model}
	v := draft(t, s, spec)
	spec.Source.Model = "not-the-source-23"
	other := draft(t, s, spec) // Internal Create does not compare the opaque source metadata.
	tx, err := s.db.BeginTx(testCtx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	for _, tt := range []struct {
		plan, source string
		want         bool
	}{
		{v.ID, src.ID, true}, {other.ID, src.ID, false}, {v.ID, strings.Repeat("f", 32), false},
	} {
		if got, err := noticeSourceMatches(testCtx, tx, tt.plan, tt.source); err != nil || got != tt.want {
			t.Fatalf("scope checked incorrectly: %t, %v; want %t", got, err, tt.want)
		}
	}
	tx.Rollback()
	if _, ok := notice(t, s, v.ID, ProviderNotices); ok {
		t.Fatal("verified identity of a linked draft was confused with execution")
	}
}
