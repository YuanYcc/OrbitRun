// SPDX-License-Identifier: AGPL-3.0-only
package dispatchapp

import (
	"context"
	"database/sql"
	"errors"
	"github.com/onllm-dev/onwatch/v2/internal/dispatchqueue"
	"github.com/onllm-dev/onwatch/v2/internal/dispatchstate"
)

const defaultQueueSlots = 4

// QueueSpec binds an existing draft and other draft IDs, not executables or
// filesystem paths. Enrollment itself grants no permission to send a turn.
type QueueSpec struct {
	Task      string   `json:"task"`
	Priority  int      `json:"priority"`
	DependsOn []string `json:"dependsOn"`
}
type QueueStatus struct {
	WorkspaceBound    bool     `json:"workspaceBound"`
	DependsOn         []string `json:"dependsOn"`
	Priority          int      `json:"priority"`
	DependencyBlocked bool     `json:"dependencyBlocked"`
	WorkspaceBlocked  bool     `json:"workspaceBlocked"`
	CapacityBlocked   bool     `json:"capacityBlocked"`
	LeaseHeld         bool     `json:"leaseHeld"`
}

// Enqueue accepts only already-registered tasks in their original, host-verified
// workspaces. Missing credentials/quotas never become permissions here; even a
// successfully queued task cannot run until Confirm revalidates all P0 gates.
func (s *Service) Enqueue(ctx context.Context, specs []QueueSpec) error {
	if len(specs) == 0 || len(specs) > 256 {
		return ErrInput
	}
	if s.res == nil {
		return ErrNoBinding
	}
	entries := make([]dispatchqueue.Entry, 0, len(specs))
	for _, spec := range specs {
		if len(spec.Task) != 32 || spec.Priority < 0 || spec.Priority > 100 || len(spec.DependsOn) > 64 {
			return ErrInput
		}
		t, e := s.Read(ctx, spec.Task)
		if e != nil {
			return e
		}
		p, e := s.res.Resolve(ctx, t.Choice)
		if e != nil || p.Choice != t.Choice || p.Binding.Account != t.Choice.Account || p.Binding.Platform != t.Choice.Platform || !p.WorkspaceIsolated || !p.QueueWorktree.BoundTo(p.Binding.Workspace) {
			return ErrNoBinding
		}
		entries = append(entries, dispatchqueue.Entry{Task: t.ID, Priority: spec.Priority, DependsOn: spec.DependsOn, Worktree: p.QueueWorktree})
	}
	return s.queue.Enqueue(ctx, entries)
}

// PlanQueue is intentionally available offline, including with a nil resolver.
// It never calls providers, a command, or even the host resolver.
func (s *Service) PlanQueue(ctx context.Context, specs []QueueSpec) error {
	if len(specs) == 0 || len(specs) > 256 {
		return ErrInput
	}
	entries := make([]dispatchqueue.Entry, 0, len(specs))
	for _, spec := range specs {
		if len(spec.Task) != 32 || spec.Priority < 0 || spec.Priority > 100 || len(spec.DependsOn) > 64 {
			return ErrInput
		}
		for _, d := range spec.DependsOn {
			if len(d) != 32 {
				return ErrInput
			}
		}
		entries = append(entries, dispatchqueue.Entry{Task: spec.Task, Priority: spec.Priority, DependsOn: spec.DependsOn})
	}
	return s.queue.Plan(ctx, entries)
}

// BindQueue records the host's verified physical worktree for this exact draft
// after the user's explicit request. No command or provider turn is launched.
func (s *Service) BindQueue(ctx context.Context, id string, rev int64, reviewed bool) (Task, error) {
	if !reviewed {
		return Task{}, ErrReview
	}
	t, e := s.Read(ctx, id)
	if e != nil {
		return Task{}, e
	}
	if t.Revision != rev {
		return Task{}, dispatchstate.ErrRevision
	}
	if s.res == nil {
		return Task{}, ErrNoBinding
	}
	p, e := s.res.Resolve(ctx, t.Choice)
	if e != nil || p.Choice != t.Choice || p.Binding.Account != t.Choice.Account || p.Binding.Platform != t.Choice.Platform || !p.WorkspaceIsolated || !p.QueueWorktree.BoundTo(p.Binding.Workspace) {
		return Task{}, ErrNoBinding
	}
	if e = s.queue.Bind(ctx, id, rev, p.QueueWorktree); e != nil {
		return Task{}, e
	}
	return s.Read(ctx, id)
}

func (s *Service) readQueue(ctx context.Context, t *Task) error {
	v, e := s.queue.Inspect(ctx, t.ID)
	if errors.Is(e, sql.ErrNoRows) {
		return nil
	}
	if e != nil {
		return e
	}
	deps, e := s.queue.Dependencies(ctx, t.ID)
	if e != nil {
		return e
	}
	t.Queue = &QueueStatus{WorkspaceBound: v.WorkspaceBound, DependsOn: deps, Priority: v.Priority, DependencyBlocked: v.DependencyBlocked, WorkspaceBlocked: v.WorkspaceBlocked, CapacityBlocked: v.CapacityBlocked, LeaseHeld: v.HeldRun != ""}
	return nil
}

func queueReason(e error) string {
	switch {
	case errors.Is(e, dispatchqueue.ErrMixed):
		return "queue_legacy_run_active"
	case errors.Is(e, dispatchqueue.ErrWorkspace):
		return "queue_workspace_binding_changed"
	case errors.Is(e, dispatchqueue.ErrOverlap):
		return "queue_workspace_in_use"
	case errors.Is(e, dispatchqueue.ErrDependency):
		return "queue_dependency_not_verified"
	case errors.Is(e, dispatchqueue.ErrCapacity):
		return "queue_capacity_in_use"
	case errors.Is(e, dispatchqueue.ErrHeld):
		return "queue_lease_needs_evidence"
	}
	return ""
}
func (s *Service) queueReadiness(ctx context.Context, t Task, p Profile, previous Readiness) (Readiness, error) {
	// Preserve the P0 explanation and never turn a rejected or unknown target green.
	if !previous.Eligible {
		return previous, nil
	}
	if q := t.Queue; q != nil {
		if !q.WorkspaceBound {
			return blocked("queue_workspace_not_bound"), nil
		}
		if !p.QueueWorktree.BoundTo(p.Binding.Workspace) {
			return blocked("queue_workspace_binding_changed"), nil
		}
		if q.DependencyBlocked {
			return blocked("queue_dependency_not_verified"), nil
		}
		if q.WorkspaceBlocked {
			return blocked("queue_workspace_in_use"), nil
		}
		if q.CapacityBlocked {
			return blocked("queue_capacity_in_use"), nil
		}
	}
	mixed, e := s.queue.MixedBlocked(ctx, t.Queue != nil)
	if e != nil {
		return Readiness{}, e
	}
	if mixed {
		return blocked("queue_legacy_run_active"), nil
	}
	return previous, nil
}
