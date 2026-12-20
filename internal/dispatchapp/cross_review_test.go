// SPDX-License-Identifier: AGPL-3.0-only
package dispatchapp_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	cr "github.com/onllm-dev/onwatch/v2/internal/crossreview"
	a "github.com/onllm-dev/onwatch/v2/internal/dispatchadapter"
	app "github.com/onllm-dev/onwatch/v2/internal/dispatchapp"
	dp "github.com/onllm-dev/onwatch/v2/internal/dispatchplan"
	q "github.com/onllm-dev/onwatch/v2/internal/dispatchqueue"
	st "github.com/onllm-dev/onwatch/v2/internal/dispatchstate"
	"github.com/onllm-dev/onwatch/v2/internal/testutil/testhome"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

type reviewProfiles struct {
	base      *profiles
	exe, root string
	tree      q.Worktree
}

func (r *reviewProfiles) Resolve(ctx context.Context, c app.Choice) (app.Profile, error) {
	p, e := r.base.Resolve(ctx, c)
	if e != nil {
		return p, e
	}
	p.Binding.Executable = r.exe
	p.Binding.Workspace = r.root
	p.QueueWorktree = r.tree
	p.Environment = []string{"MODEL=" + c.Model}
	return p, nil
}

type workbenchReviewer struct{ calls int }

func (h *workbenchReviewer) Observe(_ context.Context, t cr.Target) (cr.Capabilities, error) {
	now := time.Now()
	c := dp.Candidate{Target: t, Healthy: true, CanStart: true, Capabilities: []string{"scoped-packet-review"}, ApplicableLimitsKnown: true, ChargeKnown: true, Windows: []dp.WindowRule{{ID: "short", EstimateKnown: true, EstimatedBPS: 30}}, Samples: []dp.WindowSample{{Target: t, ID: "short", RemainingBPS: 7000, ObservedAt: now, ResetsAt: now.Add(time.Hour)}}}
	return cr.Capabilities{Exact: t, Candidate: c, FreshSession: true, PacketOnly: true, NoTools: true, IncludedOnly: true}, nil
}
func (h *workbenchReviewer) Review(_ context.Context, r cr.Request) (cr.Receipt, error) {
	h.calls++
	p := sha256.Sum256([]byte(r.Run))
	return cr.Receipt{Terminal: true, ObservedModel: r.Reviewer.Model, Session: "session-" + r.Run, Run: r.Run, Round: r.Round, Digest: r.Packet.Digest, Reviewer: r.Reviewer, Proof: hex.EncodeToString(p[:]), Report: cr.Report{Verdict: cr.Approve}}, nil
}
func (h *workbenchReviewer) Lookup(context.Context, cr.Target, string) (cr.Receipt, error) {
	return cr.Receipt{}, cr.ErrUncertain
}
func TestP1AuthorToIndependentReviewUsesRealTaskReceiptSameAccountLedger(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("author fixture requires a POSIX executable")
	}
	ctx := context.Background()
	f := appFixture(t)
	py, e := exec.LookPath("python3")
	if e != nil {
		t.Fatal(e)
	}
	prog := filepath.Join(testhome.CanonicalTempDir(t), "claude")
	script := "#!" + py + `
import sys,json,os
m=json.loads(sys.stdin.read());s='f572a901-caf0-4321-8333-62ab6ea911b2';model=os.environ['MODEL']
for v in [{'type':'system','subtype':'init','session_id':s,'model':model},{'type':'assistant','session_id':s,'message':{'model':model,'content':[{'type':'text','text':'fixture output'}]}},{'type':'result','session_id':s,'subtype':'success','user_message_uuid':m['uuid'],'is_error':False,'result':'fixture output'}]: print(json.dumps(v))
`
	if e = os.WriteFile(prog, []byte(script), 0700); e != nil {
		t.Fatal(e)
	}
	dir := f.p.root
	git := f.p.git
	g := func(args ...string) string {
		t.Helper()
		cmd := exec.Command(git, append([]string{"-C", dir}, args...)...)
		cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=" + os.DevNull}
		v, e := cmd.CombinedOutput()
		if e != nil {
			t.Fatal(e, string(v))
		}
		return strings.TrimSpace(string(v))
	}
	file := filepath.Join(dir, "math.txt")
	write := func(v string) {
		if e := os.WriteFile(file, []byte(v), 0600); e != nil {
			t.Fatal(e)
		}
	}
	commit := func() string {
		g("add", "math.txt")
		g("-c", "user.name=Fixture", "-c", "user.email=fixture@invalid.example", "-c", "commit.gpgsign=false", "commit", "-qm", "local")
		return g("rev-parse", "HEAD")
	}
	write("sum = 1\n")
	base := commit()
	write("sum = 2\n")
	head := commit()
	profiles := &reviewProfiles{f.p, prog, dir, f.p.tree}
	svc, e := app.New(ctx, f.db, profiles)
	if e != nil {
		t.Fatal(e)
	}
	target := app.Choice{Platform: a.Claude, Account: "author", Model: "claude-fixture-1", Workspace: "local-math"}
	task, e := svc.Create(ctx, target, "local fixture", a.TextDigest("fixture output"))
	if e != nil {
		t.Fatal(e)
	}
	host := &workbenchReviewer{}
	wb, e := svc.CrossReviews(ctx, git, host)
	if e != nil {
		t.Fatal(e)
	}
	if _, _, e = wb.Preview(ctx, task.ID, base, head, []string{"math.txt"}); !errors.Is(e, cr.ErrUnavailable) {
		t.Fatal("unbound draft provenance accepted", e)
	}
	if e = svc.Enqueue(ctx, []app.QueueSpec{{Task: task.ID}}); e != nil {
		t.Fatal(e)
	}
	run, e := svc.Confirm(ctx, task.ID, 0, target, "local fixture", true)
	if e != nil || run.Task.Phase != st.Verifying || run.Task.Evidence.ObservedModel != target.Model {
		t.Fatal(e, run)
	}
	task, e = svc.Verify(ctx, task.ID, run.Task.Revision)
	if e != nil {
		t.Fatal(e)
	}
	src, p, e := wb.Preview(ctx, task.ID, base, head, []string{"math.txt"})
	if e != nil || src.Run != task.RunID || src.Author.Model != target.Model || len(p.Lines) != 2 {
		t.Fatal(e, src, p)
	}
	reviewer := cr.Target{Platform: "codex", Account: "review-account", Model: "review-fixture-2"}
	d := app.ReviewDraft{Task: task.ID, Base: base, Head: head, Files: []string{"math.txt"}, Reviewers: []cr.Target{reviewer}, MaxRounds: 1, Reviewed: true, Digest: p.Digest}
	c, e := wb.Create(ctx, d)
	if e != nil {
		t.Fatal(e)
	}
	gr := cr.Grant{Case: c.ID, Round: 1, Digest: p.Digest, Reviewer: reviewer, Expires: time.Now().Add(time.Minute), Approved: true}
	// A trusted Git reader permits local drafts on macOS, but only Linux
	// supports dispatch to a registered reviewer.
	if runtime.GOOS != "linux" {
		if wb.TransportConfigured() {
			t.Fatal("review transport enabled on an unsupported platform")
		}
		if _, err := wb.Confirm(ctx, gr); !errors.Is(err, cr.ErrUnavailable) || host.calls != 0 {
			t.Fatal("expected dispatch to be refused", err, host.calls)
		}
		saved, err := wb.Read(ctx, c.ID)
		if err != nil || saved.Revision != c.Revision || saved.Summary().State != cr.Waiting {
			t.Fatal("refused dispatch changed the draft", err, saved)
		}
		return
	}
	if _, e = f.db.Exec("INSERT INTO dispatch_capacity VALUES(?,?,?,NULL)", reviewer.Platform, reviewer.Account, "ordinary-active"); e != nil {
		t.Fatal(e)
	}
	if _, e = wb.Confirm(ctx, gr); !errors.Is(e, cr.ErrUnavailable) || host.calls != 0 {
		t.Fatal("review bypassed native account reservation", e, host.calls)
	}
	if _, e = f.db.Exec("UPDATE dispatch_capacity SET finished_at=? WHERE run='ordinary-active'", time.Now().Add(-time.Minute).UnixNano()); e != nil {
		t.Fatal(e)
	}
	c, e = wb.Confirm(ctx, gr)
	if e != nil || c.Summary().State != cr.Ready || host.calls != 1 {
		t.Fatal(e, c)
	}
	var fin int64
	if e = f.db.QueryRow("SELECT finished_at FROM dispatch_capacity WHERE platform=? AND account=? AND run=?", reviewer.Platform, reviewer.Account, c.Current().Slots[0].Run).Scan(&fin); e != nil || fin <= 0 {
		t.Fatal(e, fin)
	}
	if b, e := os.ReadFile(file); e != nil || string(b) != "sum = 2\n" || g("status", "--porcelain") != "" {
		t.Fatal("review edited the author's files", e)
	}
}
