// SPDX-License-Identifier: AGPL-3.0-only
package continuation

import (
	"context"
	"database/sql"
	"errors"

	"github.com/onllm-dev/onwatch/v2/internal/dispatchstate"
)

// NoticeLane is explicit. The zero value is the real-product lane; synthetic
// runs can only be read in the separate rehearsal lane.
type NoticeLane uint8

const (
	ProviderNotices NoticeLane = iota
	RehearsalNotices
)

type NoticePhase string

const (
	// NoticeReady means a verified source stop and a scoped checkpoint are
	// present. It is not authorization and does not mean B accepted anything.
	NoticeReady NoticePhase = "ready-for-handoff"
	// NoticeReceiptUnknown means only the original reservation may be
	// reconciled. Revoking permission cannot establish that it stopped.
	NoticeReceiptUnknown NoticePhase = "receipt-unknown"
	// NoticeInactive retires any previous notice for this plan; it is not
	// presented as a notification on its own or proof of task completion.
	NoticeInactive NoticePhase = "inactive"
)

// NoticeFact contains no plan, request, run ID, credentials, receipt,
// checkpoint contents, account/model labels or hypothetical decisions.
type NoticeFact struct {
	PlanID       string
	SourceTaskID string
	Revision     int64
	Phase        NoticePhase
	Lane         NoticeLane
}

// RelayNotice projects the latest audited fact from one read-only view of the
// sidecar. It never advances the relay, observes a broker, contacts an adapter,
// or accepts a client-provided phase. A draft with no reserved run has no fact.
// Current provider mode cannot execute, so it has no provider-lane facts.
func (s *Service) RelayNotice(ctx context.Context, id string, lane NoticeLane) (NoticeFact, bool, error) {
	empty := NoticeFact{}
	if !hexTask.MatchString(id) || lane != ProviderNotices && lane != RehearsalNotices {
		return empty, false, ErrInput
	}
	domain, mode := "relay-provider", "provider"
	if lane == RehearsalNotices {
		domain, mode = "relay-fixture", "fixture"
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return empty, false, err
	}
	defer tx.Rollback()

	var sourceID, role string
	var revision int64
	var revoked, checkpoint bool
	var phase dispatchstate.Phase
	var event dispatchstate.Event
	// Read bounded scalars only. ConfirmStopped is appended in the same
	// transaction that validates the source stop receipt and saves the
	// checkpoint. Checking the persisted scope and marker prevents an
	// unrelated task's generic event from standing in for that transition.
	err = tx.QueryRowContext(ctx, `
SELECT t.revision, e.event, json_extract(CAST(t.snapshot AS TEXT),'$.Phase'),
       p.revoked, coalesce(json_extract(CAST(p.spec AS TEXT),'$.sourceTaskId'),''),
       r.role, (p.checkpoint IS NOT NULL AND length(p.checksum)=64
                 AND p.checksum=json_extract(CAST(t.snapshot AS TEXT),'$.CheckpointID')
                 AND r.stop_id<>'' AND r.trigger_fact IS NOT NULL)
  FROM dispatch_tasks t
  JOIN dispatch_task_domains d ON d.task_id=t.id AND d.domain=?
  JOIN dispatch_events e ON e.task_id=t.id AND e.revision=t.revision
  JOIN relay_plans p ON p.id=t.id
       AND json_extract(CAST(p.spec AS TEXT),'$.mode')=?
  JOIN relay_runs r ON r.task=t.id AND r.run=json_extract(CAST(t.snapshot AS TEXT),'$.RunID')
 WHERE t.id=? AND r.role IN ('source','destination')
   AND json_extract(CAST(r.scope AS TEXT),'$.Task')=t.id
   AND json_extract(CAST(r.scope AS TEXT),'$.Run')=r.run
   AND json_extract(CAST(r.scope AS TEXT),'$.Role')=r.role
   AND json_extract(CAST(r.scope AS TEXT),'$.Workspace')=json_extract(CAST(p.spec AS TEXT),'$.workspace')
   AND json_extract(CAST(r.scope AS TEXT),'$.Target.platform')=json_extract(CAST(p.spec AS TEXT),'$.'||r.role||'.platform')
   AND json_extract(CAST(r.scope AS TEXT),'$.Target.account')=json_extract(CAST(p.spec AS TEXT),'$.'||r.role||'.account')
   AND json_extract(CAST(r.scope AS TEXT),'$.Target.model')=json_extract(CAST(p.spec AS TEXT),'$.'||r.role||'.model')
   AND json_extract(CAST(r.scope AS TEXT),'$.Cap')=json_extract(CAST(p.spec AS TEXT),'$.'||r.role||'LimitMicros')`,
		domain, mode, id).Scan(&revision, &event, &phase, &revoked, &sourceID, &role, &checkpoint)
	if errors.Is(err, sql.ErrNoRows) {
		return empty, false, nil
	}
	if err != nil {
		return empty, false, err
	}
	if revision < 1 || revision > (1<<52)-1 {
		return empty, false, ErrInput
	}
	if sourceID != "" {
		if lane != ProviderNotices || sourceID == id || !hexTask.MatchString(sourceID) {
			return empty, false, nil
		}
		ok, err := noticeSourceMatches(ctx, tx, id, sourceID)
		if err != nil || !ok {
			return empty, false, err
		}
	}

	var state NoticePhase
	switch {
	case phase == dispatchstate.NeedsEvidence && event == dispatchstate.ObserveUncertainRun:
		state = NoticeReceiptUnknown // Keep visible even after durable revocation.
	case phase == dispatchstate.Paused && event == dispatchstate.ConfirmStopped && role == "source" && checkpoint:
		state = NoticeReady
		if revoked {
			state = NoticeInactive
		}
	case phase == dispatchstate.Starting && event == dispatchstate.Reserve,
		phase == dispatchstate.Resuming && event == dispatchstate.ReserveResume,
		phase == dispatchstate.Running && event == dispatchstate.ConfirmStarted,
		phase == dispatchstate.Verifying && event == dispatchstate.ConfirmExit,
		phase == dispatchstate.Paused && event == dispatchstate.CheckpointAfterExit,
		phase == dispatchstate.Completed && event == dispatchstate.PassVerification,
		phase == dispatchstate.Failed && (event == dispatchstate.ConfirmNativeFailure || event == dispatchstate.FailVerification),
		phase == dispatchstate.Cancelled && (event == dispatchstate.CancelBeforeLaunch || event == dispatchstate.CancelUnsubmitted):
		state = NoticeInactive
	default:
		return empty, false, nil
	}
	// Cancel persists revocation before attempting the stop. That durable bit
	// advances this snapshot even if no new audit event was possible yet, while
	// still ordering it before the next dispatch transition.
	sequence := 2 * revision
	if revoked {
		sequence++
	}
	return NoticeFact{PlanID: id, SourceTaskID: sourceID, Revision: sequence, Phase: state, Lane: lane}, true, nil
}

func noticeSourceMatches(ctx context.Context, tx *sql.Tx, plan, source string) (bool, error) {
	var exists, match bool
	if err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM sqlite_master WHERE type='table' AND name='dispatch_meta')").Scan(&exists); err != nil || !exists {
		return false, err
	}
	// Check the draft's opaque product task link and the exact same
	// identity/workspace as the desktop draft guard, without exporting them.
	err := tx.QueryRowContext(ctx, `SELECT EXISTS(
 SELECT 1 FROM dispatch_meta q
 JOIN dispatch_tasks t ON t.id=q.id
 JOIN relay_plans p ON p.id=?
 WHERE q.id=? AND NOT EXISTS(SELECT 1 FROM dispatch_task_domains d WHERE d.task_id=q.id)
   AND json_extract(CAST(q.choice AS TEXT),'$.platform')=json_extract(CAST(p.spec AS TEXT),'$.source.platform')
   AND json_extract(CAST(q.choice AS TEXT),'$.account')=json_extract(CAST(p.spec AS TEXT),'$.source.account')
   AND json_extract(CAST(q.choice AS TEXT),'$.model')=json_extract(CAST(p.spec AS TEXT),'$.source.model')
   AND json_extract(CAST(q.choice AS TEXT),'$.workspace')=json_extract(CAST(p.spec AS TEXT),'$.workspace')
)`, plan, source).Scan(&match)
	return match, err
}
