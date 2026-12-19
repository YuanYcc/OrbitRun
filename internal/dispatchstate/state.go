// SPDX-License-Identifier: AGPL-3.0-only

// Package dispatchstate describes the transitions for a supervised task.
// The state machine has no provider calls or filesystem permissions. A runner
// must persist each transition before performing the corresponding side effect.
package dispatchstate

import (
	"errors"
	"strings"
)

type Phase string

const (
	Pending       Phase = "pending"
	Planning      Phase = "planning"
	Assigned      Phase = "assigned"
	Starting      Phase = "starting"
	Running       Phase = "running"
	Paused        Phase = "paused"
	WaitingQuota  Phase = "waiting-for-quota"
	Approval      Phase = "waiting-for-approval"
	Handoff       Phase = "handoff"
	Resuming      Phase = "resuming"
	Verifying     Phase = "verifying"
	NeedsEvidence Phase = "needs-evidence"
	Completed     Phase = "completed"
	Failed        Phase = "failed"
	Cancelled     Phase = "cancelled"
)

type Event string

const (
	Plan                 Event = "plan"
	RequireApproval      Event = "require-approval"
	Assign               Event = "assign"
	Reserve              Event = "reserve-run"
	ConfirmStarted       Event = "confirm-started"
	CheckpointPaused     Event = "checkpoint-paused"
	CheckpointLowQuota   Event = "checkpoint-low-quota"
	PrepareHandoff       Event = "prepare-handoff"
	ReserveResume        Event = "reserve-resume"
	ObserveUncertainRun  Event = "observe-uncertain-run"
	ConfirmStopped       Event = "confirm-stopped"
	ConfirmNativeFailure Event = "confirm-native-failure"
	CheckpointAfterExit  Event = "checkpoint-after-exit"
	ConfirmExit          Event = "confirm-exit"
	PassVerification     Event = "pass-verification"
	FailVerification     Event = "fail-verification"
	CancelBeforeLaunch   Event = "cancel-before-launch"
	CancelUnsubmitted    Event = "cancel-confirmed-unsubmitted"
)

var ErrTransition = errors.New("task transition not permitted")

type Task struct {
	Phase         Phase
	RunID         string
	CheckpointID  string
	LaunchReceipt string
}

type Evidence struct {
	RunID        string
	CheckpointID string
	Receipt      string
}

func present(s string) bool { return strings.TrimSpace(s) != "" }

func (t Task) Advance(event Event, e Evidence) (Task, error) {
	next := t
	same := present(t.RunID) && t.RunID == e.RunID
	ack := same && present(e.Receipt)
	checkpoint := present(e.CheckpointID)
	switch {
	case t.Phase == Pending && event == Plan:
		next.Phase = Planning
	case t.Phase == Planning && event == RequireApproval:
		next.Phase = Approval
	case (t.Phase == Planning || t.Phase == Approval) && event == Assign:
		next.Phase = Assigned
	case t.Phase == Assigned && event == Reserve && present(e.RunID):
		next.Phase, next.RunID = Starting, e.RunID
	case (t.Phase == Starting || t.Phase == Resuming) && event == ConfirmStarted && ack:
		next.Phase, next.LaunchReceipt = Running, e.Receipt
	case t.Phase == Running && event == CheckpointPaused && ack && checkpoint:
		next.Phase, next.CheckpointID = Paused, e.CheckpointID
	case t.Phase == Running && event == CheckpointLowQuota && ack && checkpoint:
		next.Phase, next.CheckpointID = WaitingQuota, e.CheckpointID
	case (t.Phase == Paused || t.Phase == WaitingQuota) && event == PrepareHandoff && checkpoint && e.CheckpointID == t.CheckpointID:
		next.Phase = Handoff
	case (t.Phase == Paused || t.Phase == WaitingQuota || t.Phase == Handoff) && event == ReserveResume &&
		checkpoint && e.CheckpointID == t.CheckpointID && present(e.RunID) && e.RunID != t.RunID:
		next.Phase, next.RunID, next.LaunchReceipt = Resuming, e.RunID, ""
	case (t.Phase == Starting || t.Phase == Running || t.Phase == Resuming) && event == ObserveUncertainRun && same:
		next.Phase = NeedsEvidence
	case (t.Phase == NeedsEvidence || t.Phase == Running) && event == ConfirmStopped && ack && checkpoint:
		next.Phase, next.CheckpointID = Paused, e.CheckpointID
	case (t.Phase == Running || t.Phase == NeedsEvidence) && event == ConfirmExit && ack:
		next.Phase = Verifying
	case (t.Phase == Running || t.Phase == NeedsEvidence) && event == ConfirmNativeFailure && ack:
		next.Phase = Failed
	case t.Phase == Verifying && event == CheckpointAfterExit && ack && checkpoint:
		next.Phase, next.CheckpointID = Paused, e.CheckpointID
	case t.Phase == Verifying && event == PassVerification && ack:
		next.Phase = Completed
	case t.Phase == Verifying && event == FailVerification && ack:
		next.Phase = Failed
	case (t.Phase == Starting || t.Phase == Resuming || t.Phase == NeedsEvidence) && event == CancelUnsubmitted && ack && t.LaunchReceipt == "":
		next.Phase = Cancelled
	case (t.Phase == Pending || t.Phase == Planning || t.Phase == Approval || t.Phase == Assigned ||
		t.Phase == Paused || t.Phase == Handoff || t.Phase == WaitingQuota) && event == CancelBeforeLaunch:
		next.Phase = Cancelled
	default:
		return t, ErrTransition
	}
	return next, nil
}
