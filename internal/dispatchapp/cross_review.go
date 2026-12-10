// SPDX-License-Identifier: AGPL-3.0-only
package dispatchapp

import (
	"context"
	"database/sql"
	cr "github.com/onllm-dev/onwatch/v2/internal/crossreview"
	"github.com/onllm-dev/onwatch/v2/internal/dispatchadapter"
	"github.com/onllm-dev/onwatch/v2/internal/dispatchplan"
	"github.com/onllm-dev/onwatch/v2/internal/dispatchstate"
	"runtime"
	"time"
)

type reviewLedger struct{}

func (reviewLedger) Reserve(ctx context.Context, tx *sql.Tx, c dispatchplan.Candidate, run string) error {
	return reserveSharedAccount(ctx, tx, c, run)
}
func (reviewLedger) Finish(ctx context.Context, tx *sql.Tx, t dispatchplan.Target, run string, at time.Time) error {
	return finishSharedAccount(ctx, tx, t, run, at)
}

// ReviewWorkbench may have no host. Local inspection/planning never dispatches;
// a live adapter is not automatically registered from PATH or HTTP input.
type ReviewWorkbench struct {
	app   *Service
	store *cr.Store
	git   string
}

func (s *Service) CrossReviews(ctx context.Context, hostGit string, reviewHost cr.Host) (*ReviewWorkbench, error) {
	reviewHost = supportedReviewHost(runtime.GOOS, reviewHost)
	q, e := cr.New(ctx, s.db, reviewHost, reviewLedger{})
	if e != nil {
		return nil, e
	}
	return &ReviewWorkbench{s, q, hostGit}, nil
}
func (w *ReviewWorkbench) Read(ctx context.Context, id string) (cr.Case, error) {
	return w.store.Read(ctx, id)
}
func (w *ReviewWorkbench) Reconcile(ctx context.Context, id string, t cr.Target) (cr.Case, error) {
	return w.store.Reconcile(ctx, id, t)
}

// Preview only returns committed lines in explicitly named repo-relative files.
// The source account, provenance, checkout and executable come from the desktop
// host; the caller cannot nominate an arbitrary source directory at this seam.
func (w *ReviewWorkbench) Preview(ctx context.Context, task, base, head string, files []string) (cr.Source, cr.Packet, error) {
	z := cr.Source{}
	p := cr.Packet{}
	t, e := w.app.Read(ctx, task)
	if e != nil {
		return z, p, e
	}
	if w.app.res == nil || t.Evidence == nil || t.Queue == nil || !t.Queue.WorkspaceBound || (t.Phase != dispatchstate.Verifying && t.Phase != dispatchstate.Completed) || t.Evidence.Status != dispatchadapter.NativeTurnFinished || t.Evidence.NativeSession == "" {
		return z, p, cr.ErrUnavailable
	}
	author := t.Evidence.Target
	// An exact request alone is not observed execution identity. For example
	// current Codex JSONL without a model attestation cannot prove authorship.
	if t.Evidence.ObservedModel == "" || t.Evidence.ObservedModel != author.Model {
		return z, p, cr.ErrUnavailable
	}
	prof, e := w.app.res.Resolve(ctx, author)
	if e != nil || prof.Choice != author || !prof.WorkspaceIsolated || prof.Binding.Platform != author.Platform || prof.Binding.Account != author.Account {
		return z, p, cr.ErrUnavailable
	}
	if e = w.app.queue.RegisteredScope(ctx, t.ID, prof.QueueWorktree, prof.Binding.Workspace); e != nil {
		return z, p, cr.ErrUnavailable
	}
	packet, e := cr.BuildPacket(ctx, w.git, prof.Binding.Workspace, base, head, files)
	if e != nil {
		return z, p, e
	}
	return cr.Source{Task: t.ID, Run: t.RunID, Workspace: author.Workspace, Author: author.target(), SessionKey: cr.SessionKey(author.target(), t.Evidence.NativeSession)}, packet, nil
}

type ReviewDraft struct {
	Task, Base, Head string
	Files            []string
	Reviewers        []cr.Target
	MaxRounds        int
	Digest           string
	Reviewed         bool
}

// The explicit human-approved digest ties the local commit selection to the
// source task. It is not a claim Git itself proves the model authored that commit.
func (w *ReviewWorkbench) Create(ctx context.Context, d ReviewDraft) (cr.Case, error) {
	if !d.Reviewed {
		return cr.Case{}, cr.ErrApproval
	}
	src, p, e := w.Preview(ctx, d.Task, d.Base, d.Head, d.Files)
	if e != nil {
		return cr.Case{}, e
	}
	if p.Digest != d.Digest {
		return cr.Case{}, cr.ErrApproval
	}
	return w.store.Create(ctx, src, d.Reviewers, d.MaxRounds, p)
}
func (w *ReviewWorkbench) Confirm(ctx context.Context, g cr.Grant) (cr.Case, error) {
	if !g.Approved {
		return cr.Case{}, cr.ErrApproval
	}
	c, e := w.store.Read(ctx, g.Case)
	if e != nil {
		return cr.Case{}, e
	}
	r := c.Current()
	src, p, e := w.Preview(ctx, c.Source.Task, r.Base, r.Head, c.Files)
	if e != nil {
		return cr.Case{}, e
	}
	if src != c.Source || g.Round != r.Number || p.Digest != g.Digest {
		return cr.Case{}, cr.ErrApproval
	}
	return w.store.Confirm(ctx, g, p)
}
func (w *ReviewWorkbench) Revise(ctx context.Context, id string, expected int64, head, digest string, reviewed bool) (cr.Case, error) {
	if !reviewed {
		return cr.Case{}, cr.ErrApproval
	}
	c, e := w.store.Read(ctx, id)
	if e != nil {
		return cr.Case{}, e
	}
	src, p, e := w.Preview(ctx, c.Source.Task, c.Current().Base, head, c.Files)
	if e != nil {
		return cr.Case{}, e
	}
	if src != c.Source || p.Digest != digest {
		return cr.Case{}, cr.ErrApproval
	}
	return w.store.Revision(ctx, id, expected, p)
}
func (w *ReviewWorkbench) List(ctx context.Context) ([]cr.Index, error) { return w.store.List(ctx) }

// No Windows review-process confinement has been accepted. The shipped desktop
// can inspect plans on Windows but must never dispatch from this path yet.
func supportedReviewHost(goos string, h cr.Host) cr.Host {
	if goos != "linux" {
		return nil
	}
	return h
}
func (w *ReviewWorkbench) TransportConfigured() bool { return w.store.TransportConfigured() }
