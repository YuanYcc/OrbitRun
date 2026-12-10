// SPDX-License-Identifier: AGPL-3.0-only

// Package dispatchflow is the local orchestration seam. It has no executable
// lookup, credential access or network client. Only a trusted adapter may
// produce receipts; the application does not register one yet.
package dispatchflow

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/onllm-dev/onwatch/v2/internal/dispatchplan"
	"github.com/onllm-dev/onwatch/v2/internal/dispatchstate"
)

var (
	ErrPermission = errors.New("dispatch requires authorization for the exact task, workspace and target")
	ErrBudget     = errors.New("fresh quota and task budget do not permit this target")
	ErrUncertain  = errors.New("start is unconfirmed; verify adapter evidence before retrying")
)

type Permit struct {
	TaskID       string
	WorkspaceID  string // already authorized by the workspace layer
	Target       dispatchplan.Target
	ExpiresAt    time.Time
	Auto         bool
	AllowStart   bool
	AllowHandoff bool
}

type Launch struct {
	TaskID       string
	WorkspaceID  string
	RunID        string
	Target       dispatchplan.Target
	CheckpointID string
	Resume       bool
}

type Started struct {
	RunID   string
	Target  dispatchplan.Target
	Receipt string
}

type Driver interface {
	Start(context.Context, Launch) (Started, error)
}

type State interface {
	Apply(context.Context, string, int64, dispatchstate.Event, dispatchstate.Evidence) (dispatchstate.Snapshot, error)
}

type Flow struct {
	State  State
	Driver Driver
}

// Start is scoped to an approved run. It will not try a second model when an
// attempted launch fails. A persisted reservation precedes the adapter call.
func (f Flow) Start(ctx context.Context, now time.Time, req dispatchplan.Request, targets []dispatchplan.Candidate,
	p Permit, taskID, workspaceID, runID string, expected int64, automatic bool, checkpointID string,
) (dispatchstate.Snapshot, error) {
	if f.State == nil || f.Driver == nil || !p.AllowStart || !p.ExpiresAt.After(now) ||
		taskID == "" || workspaceID == "" || strings.TrimSpace(runID) == "" ||
		p.TaskID != taskID || p.WorkspaceID != workspaceID || (automatic && !p.Auto) ||
		(checkpointID != "" && !p.AllowHandoff) {
		return dispatchstate.Snapshot{}, ErrPermission
	}
	plan := dispatchplan.Evaluate(req, targets, now)
	ok := false
	for _, a := range plan.Assessments {
		if a.Target == p.Target && a.Eligible {
			ok = true
			break
		}
	}
	if !ok {
		return dispatchstate.Snapshot{}, ErrBudget
	}
	event := dispatchstate.Reserve
	if checkpointID != "" {
		event = dispatchstate.ReserveResume
	}
	token := dispatchstate.Evidence{RunID: runID, CheckpointID: checkpointID}
	reserved, err := f.State.Apply(ctx, taskID, expected, event, token)
	if err != nil {
		return dispatchstate.Snapshot{}, err
	}
	receipt, err := f.Driver.Start(ctx, Launch{taskID, workspaceID, runID, p.Target, checkpointID, checkpointID != ""})
	if err != nil || receipt.RunID != runID || receipt.Target != p.Target || strings.TrimSpace(receipt.Receipt) == "" {
		// Do not reuse an already-cancelled request context for recording a
		// potentially started process. Even if writing this observation fails,
		// the earlier persisted reservation still prevents another start.
		saveCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 1500*time.Millisecond)
		defer cancel()
		uncertain, stateErr := f.State.Apply(saveCtx, taskID, reserved.Revision, dispatchstate.ObserveUncertainRun, token)
		if stateErr != nil {
			return reserved, errors.Join(ErrUncertain, stateErr)
		}
		return uncertain, ErrUncertain
	}
	token.Receipt = receipt.Receipt
	started, err := f.State.Apply(ctx, taskID, reserved.Revision, dispatchstate.ConfirmStarted, token)
	if err != nil {
		return reserved, errors.Join(ErrUncertain, err)
	}
	return started, nil
}
