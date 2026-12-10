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
	"slices"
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

// SourceName is presentation metadata, not an execution or acceptance receipt.
type ReviewSourceName struct {
	Task   string `json:"task"`
	Model  string `json:"model"`
	Origin string `json:"origin"`
}
type reviewSource struct {
	source  cr.Source
	profile Profile
	kind    string
}

func (w *ReviewWorkbench) source(ctx context.Context, t Task) (reviewSource, error) {
	var z reviewSource
	if w.app.res == nil || t.Queue == nil || !t.Queue.WorkspaceBound || t.RunID == "" || (t.Phase != dispatchstate.Verifying && t.Phase != dispatchstate.Completed) {
		return z, cr.ErrUnavailable
	}
	// The caller's strings never select an executable, repository or actual
	// model. Resolve is a local snapshot lookup, not a probe or provider call.
	author := t.Choice
	p, e := w.app.res.Resolve(ctx, author)
	if e != nil || p.Choice != author || !p.WorkspaceIsolated || p.Binding.Platform != author.Platform || p.Binding.Account != author.Account || !slices.Contains(p.Binding.ExactModels, author.Model) {
		return z, cr.ErrUnavailable
	}
	if e = w.app.queue.RegisteredScope(ctx, t.ID, p.QueueWorktree, p.Binding.Workspace); e != nil {
		return z, cr.ErrUnavailable
	}
	session := ""
	kind := "observed-native-turn"
	if t.Coding != nil {
		// A coding row takes precedence; never "rescue" an interrupted,
		// uncertain or mismatched coding turn with a different legacy receipt.
		n := t.Coding
		if author.Platform != dispatchadapter.Codex || !n.TerminalIdentityVerified || n.Stage != "terminal" || n.Terminal != "completed" || !nativeID(n.Session) || !nativeID(n.Thread) || !nativeID(n.Turn) || n.FencedMS == nil || *n.FencedMS < n.ReservedMS || n.ObservedMS < *n.FencedMS || !validEffort(n.Effort) {
			return z, cr.ErrUnavailable
		}
		r, e := w.app.codingRow(ctx, t.ID, t.RunID)
		sc := CodingScope{Task: t.ID, Run: t.RunID, Choice: author, Directory: p.Binding.Workspace, Effort: n.Effort, InputDigest: t.Digest}
		if e != nil || !digestOK(r.binding) || r.scope != sc.Digest() || n.Receipt != codingTerminalReceipt(sc.Digest(), n.Thread, n.Turn, "completed") {
			return z, cr.ErrUnavailable
		}
		session = n.Session
		kind = "codex-bound-completed-turn"
	} else {
		n := t.Evidence
		if n == nil || n.Target != author || n.Status != dispatchadapter.NativeTurnFinished || n.ObservedModel == "" || n.ObservedModel != author.Model {
			return z, cr.ErrUnavailable
		}
		session = n.NativeSession
	}
	key := cr.SessionKey(author.target(), session)
	if key == "" {
		return z, cr.ErrUnavailable
	}
	return reviewSource{cr.Source{Task: t.ID, Run: t.RunID, Workspace: author.Workspace, Author: author.target(), SessionKey: key}, p, kind}, nil
}

// Sources only lists actually bound, inspectable source snapshots; never
// serializes paths, native session IDs, prompts, provider receipts or reports.
func (w *ReviewWorkbench) Sources(ctx context.Context) ([]ReviewSourceName, error) {
	rows, e := w.app.List(ctx)
	if e != nil {
		return nil, e
	}
	out := []ReviewSourceName{}
	for _, t := range rows {
		x, e := w.source(ctx, t)
		if e == nil {
			out = append(out, ReviewSourceName{t.ID, x.source.Author.Model, x.kind})
		} else if ctx.Err() != nil {
			return nil, ctx.Err()
		}
	}
	return out, nil
}

// Preview only returns committed, allowlisted lines. Native completion is
// not a test result, author/commit signature or real reviewer attestation.
func (w *ReviewWorkbench) Preview(ctx context.Context, task, base, head string, files []string) (cr.Source, cr.Packet, error) {
	z := cr.Source{}
	empty := cr.Packet{}
	t, e := w.app.Read(ctx, task)
	if e != nil {
		return z, empty, e
	}
	x, e := w.source(ctx, t)
	if e != nil {
		return z, empty, e
	}
	git := w.git
	if git == "" {
		git = cr.SystemPacketGit()
	}
	if git == "" {
		return z, empty, cr.ErrPacketReader
	}
	packet, e := cr.BuildPacket(ctx, git, x.profile.Binding.Workspace, base, head, files)
	if e != nil {
		return z, empty, e
	}
	// Recheck the registered physical checkout and original source after Git.
	now, e := w.app.Read(ctx, task)
	if e != nil {
		return z, empty, cr.ErrUnavailable
	}
	again, e := w.source(ctx, now)
	if e != nil || again.source != x.source || again.profile.Binding.Workspace != x.profile.Binding.Workspace {
		return z, empty, cr.ErrUnavailable
	}
	return x.source, packet, nil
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
	// Even a hand-crafted confirm on a planning-only desktop must not start
	// a new Git inspection (let alone probe an account or reviewer).
	if !w.TransportConfigured() {
		return cr.Case{}, cr.ErrUnavailable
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
