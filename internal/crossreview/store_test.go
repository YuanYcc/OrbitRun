// SPDX-License-Identifier: AGPL-3.0-only
package crossreview

import (
	"context"
	"database/sql"
	"errors"
	"github.com/onllm-dev/onwatch/v2/internal/dispatchplan"
	_ "modernc.org/sqlite"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"
)

var author = Target{Platform: "codex", Account: "a", Model: "author-1"}
var r1 = Target{Platform: "claude", Account: "c", Model: "reviewer-2"}
var r2 = Target{Platform: "gemini", Account: "g", Model: "reviewer-3"}

type testLedger struct{}

func (testLedger) Reserve(ctx context.Context, tx *sql.Tx, c dispatchplan.Candidate, run string) error {
	_, e := tx.ExecContext(ctx, "INSERT INTO test_capacity(platform,account,run) VALUES(?,?,?)", c.Platform, c.Account, run)
	return e
}
func (testLedger) Finish(ctx context.Context, tx *sql.Tx, t Target, run string, _ time.Time) error {
	r, e := tx.ExecContext(ctx, "DELETE FROM test_capacity WHERE platform=? AND account=? AND run=?", t.Platform, t.Account, run)
	if e != nil {
		return e
	}
	n, e := r.RowsAffected()
	if e != nil || n != 1 {
		return ErrEvidence
	}
	return nil
}

type testHost struct {
	mu         sync.Mutex
	calls      int
	query      int
	lookups    int
	mode       string
	decisions  map[string]Report
	receipts   map[string]Receipt
	seen       []Request
	packetOnly bool
	stale      bool
	charged    bool
	actual     func(Request) error
}

func (h *testHost) Observe(_ context.Context, t Target) (Capabilities, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.query++
	n := time.Now()
	at := n
	if h.stale {
		at = at.Add(-time.Hour)
	}
	cost := int64(0)
	if h.charged {
		cost = 1
	}
	c := dispatchplan.Candidate{Target: t, Healthy: true, CanStart: true, Capabilities: []string{"scoped-packet-review"}, ApplicableLimitsKnown: true, ChargeKnown: true, EstimatedChargeMicros: cost, Windows: []dispatchplan.WindowRule{{ID: "week", EstimateKnown: true, FloorBPS: 100, EstimatedBPS: 20}}, Samples: []dispatchplan.WindowSample{{Target: t, ID: "week", RemainingBPS: 7000, ObservedAt: at, ResetsAt: n.Add(time.Hour)}}}
	return Capabilities{Exact: t, Candidate: c, FreshSession: true, PacketOnly: h.packetOnly, NoTools: true, IncludedOnly: true}, nil
}
func (h *testHost) Review(_ context.Context, q Request) (Receipt, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.calls++
	h.seen = append(h.seen, q)
	if h.actual != nil {
		if e := h.actual(q); e != nil {
			return Receipt{}, e
		}
	}
	rep := h.decisions[q.Reviewer.Model]
	if rep.Verdict == "" {
		rep = Report{Verdict: Approve}
	}
	if h.mode == "changes" {
		rep = Report{Verdict: Changes, Findings: []Finding{{q.Packet.Lines[1].ID, "major", "tests", "Please test the inclusive boundary."}}}
	}
	r := Receipt{Terminal: true, Session: "session-" + q.Run, ObservedModel: q.Reviewer.Model, Run: q.Run, Round: q.Round, Reviewer: q.Reviewer, Digest: q.Packet.Digest, Proof: hash([]string{"local", q.Run}), Report: rep}
	h.receipts[q.Run] = r
	switch h.mode {
	case "lost":
		return Receipt{}, errors.New("receipt delayed")
	case "wrong":
		r.Reviewer = author
	case "unobserved-model":
		r.ObservedModel = ""
	case "partial":
		r.Terminal = false
	case "bad-evidence":
		r.Report = Report{Verdict: Changes, Findings: []Finding{{strings.Repeat("a", 64), "major", "tests", "never persist this unsupported observation"}}}
	}
	return r, nil
}
func (h *testHost) Lookup(_ context.Context, _ Target, run string) (Receipt, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.lookups++
	r, ok := h.receipts[run]
	if !ok {
		return Receipt{}, ErrUncertain
	}
	return r, nil
}
func openDB(t *testing.T, path string) *sql.DB {
	t.Helper()
	db, e := sql.Open("sqlite", path+"?_pragma=busy_timeout(4000)")
	if e != nil {
		t.Fatal(e)
	}
	db.SetMaxOpenConns(1)
	if _, e = db.Exec("CREATE TABLE IF NOT EXISTS test_capacity(platform TEXT NOT NULL,account TEXT NOT NULL,run TEXT NOT NULL UNIQUE,PRIMARY KEY(platform,account))"); e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { db.Close() })
	return db
}
func testSetup(t *testing.T, rounds int, reviewers ...Target) (*Store, *testHost, Case, Packet, string) {
	t.Helper()
	git, repo, b, h := gitFixture(t)
	p, e := BuildPacket(context.Background(), git, repo, b, h, []string{"counter.go"})
	if e != nil {
		t.Fatal(e)
	}
	path := filepath.Join(t.TempDir(), "review.sqlite")
	db := openDB(t, path)
	host := &testHost{packetOnly: true, receipts: map[string]Receipt{}, decisions: map[string]Report{}}
	s, e := New(context.Background(), db, host, testLedger{})
	if e != nil {
		t.Fatal(e)
	}
	c, e := s.Create(context.Background(), Source{Task: "fixture-task", Run: "source-1", Workspace: "approved-tree", Author: author, SessionKey: SessionKey(author, "source-session")}, reviewers, rounds, p)
	if e != nil {
		t.Fatal(e)
	}
	return s, host, c, p, path
}
func grant(c Case, t Target) Grant {
	return Grant{Case: c.ID, Round: c.Current().Number, Digest: c.Current().Digest, Reviewer: t, Expires: time.Now().Add(30 * time.Second), Approved: true}
}
func TestExactRolesScopeApprovalAndQuotaDoNotStart(t *testing.T) {
	s, h, c, p, _ := testSetup(t, 2, r1, r2)
	ctx := context.Background()
	for _, targets := range [][]Target{{author}, {r1, r1}, {{Platform: "other", Account: "b", Model: author.Model}}, {{Platform: author.Platform, Account: "rotated", Model: "another-2"}}, {{Platform: "a", Account: "b", Model: "latest-3"}}} {
		if independent(c.Source, targets, 2) {
			t.Fatalf("accepted non-independent role %+v", targets)
		}
	}
	g := grant(c, r1)
	g.Approved = false
	if _, e := s.Confirm(ctx, g, p); !errors.Is(e, ErrApproval) {
		t.Fatal(e)
	}
	g = grant(c, r1)
	g.Expires = time.Now().Add(-time.Minute)
	if _, e := s.Confirm(ctx, g, p); !errors.Is(e, ErrApproval) {
		t.Fatal(e)
	}
	g = grant(c, r1)
	g.Digest = strings.Repeat("0", 64)
	if _, e := s.Confirm(ctx, g, p); !errors.Is(e, ErrApproval) {
		t.Fatal(e)
	}
	g = grant(c, author)
	if _, e := s.Confirm(ctx, g, p); !errors.Is(e, ErrConflict) {
		t.Fatal(e)
	}
	if h.query != 0 {
		t.Fatal("looked up unapproved target")
	}
	g = grant(c, r1)
	h.packetOnly = false
	if _, e := s.Confirm(ctx, g, p); !errors.Is(e, ErrUnavailable) {
		t.Fatal(e)
	}
	h.packetOnly = true
	h.charged = true
	if _, e := s.Confirm(ctx, g, p); !errors.Is(e, ErrUnavailable) {
		t.Fatal(e)
	}
	h.charged = false
	h.stale = true
	if _, e := s.Confirm(ctx, g, p); !errors.Is(e, ErrUnavailable) {
		t.Fatal(e)
	}
	if h.calls != 0 {
		t.Fatal("an ineligible review launched")
	}
	var b string
	if e := s.db.QueryRow("SELECT CAST(data AS TEXT) FROM crossreview_cases").Scan(&b); e != nil || strings.Contains(b, "Limit =") {
		t.Fatal("diff persisted", e)
	}
}
func TestTwoIndependentVotesFindingsDisagreementAndDuplicateClaim(t *testing.T) {
	s, h, c, p, path := testSetup(t, 2, r1, r2)
	ctx := context.Background()
	h.decisions[r2.Model] = Report{Verdict: Changes, Findings: []Finding{{p.Lines[1].ID, "major", "tests", "Add a regression on the last value."}}}
	s2, e := New(ctx, openDB(t, path), h, testLedger{})
	if e != nil {
		t.Fatal(e)
	}
	var wg sync.WaitGroup
	ch := make(chan error, 12)
	for i := range 12 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			runner := s
			if i%2 == 1 {
				runner = s2
			}
			_, e := runner.Confirm(ctx, grant(c, r1), p)
			ch <- e
		}()
	}
	wg.Wait()
	close(ch)
	wins := 0
	for e := range ch {
		if e == nil {
			wins++
		} else if !errors.Is(e, ErrConflict) {
			t.Fatal(e)
		}
	}
	if wins != 1 || h.calls != 1 {
		t.Fatal(wins, h.calls)
	}
	result, e := s.Confirm(ctx, grant(c, r2), p)
	if e != nil {
		t.Fatal(e)
	}
	view := result.Summary()
	if view.State != Escalated || view.Approved != 1 || view.RequestedChanges != 1 || len(view.Findings) != 1 || view.Findings[0].Reviewers[0] != r2 {
		t.Fatal(view)
	}
	if h.calls != 2 || len(h.seen) != 2 || !reflect.DeepEqual(h.seen[0].Packet, h.seen[1].Packet) {
		t.Fatal(h.seen)
	}
	if _, e = s.Create(ctx, c.Source, []Target{r1}, 3, p); !errors.Is(e, ErrConflict) {
		t.Fatal("recreated the same author's case", e)
	}
}
func TestNoBlindRetryOnRestartReconcileOnlyOriginalReceipt(t *testing.T) {
	s, h, c, p, path := testSetup(t, 1, r1)
	ctx := context.Background()
	h.mode = "lost"
	first, e := s.Confirm(ctx, grant(c, r1), p)
	if !errors.Is(e, ErrUncertain) || first.Summary().State != Held {
		t.Fatal(e, first)
	}
	if e = s.db.Close(); e != nil {
		t.Fatal(e)
	}
	s, e = New(ctx, openDB(t, path), h, testLedger{})
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.Confirm(ctx, grant(c, r1), p); !errors.Is(e, ErrConflict) {
		t.Fatal("relaunch", e)
	}
	var n int
	if e = s.db.QueryRow("SELECT count(*) FROM test_capacity").Scan(&n); e != nil || n != 1 {
		t.Fatal(n, e)
	}
	d, e := s.Reconcile(ctx, c.ID, r1)
	if e != nil || d.Summary().State != Ready || h.calls != 1 || h.lookups != 1 {
		t.Fatal(d, e)
	}
	if e = s.db.QueryRow("SELECT count(*) FROM test_capacity").Scan(&n); e != nil || n != 0 {
		t.Fatal(n, e)
	}
	d, e = s.Reconcile(ctx, c.ID, r1)
	if e != nil || h.lookups != 1 {
		t.Fatal(e, h.lookups)
	}
}
func TestPerRoundCeilingNoAutomaticCodeWrite(t *testing.T) {
	s, h, c, p, _ := testSetup(t, 2, r1, r2)
	ctx := context.Background()
	h.mode = "changes"
	for _, r := range []Target{r1, r2} {
		var e error
		c, e = s.Confirm(ctx, grant(c, r), p)
		if e != nil {
			t.Fatal(e)
		}
	}
	a := c.Summary()
	if a.State != Revise || len(a.Findings) != 1 || len(a.Findings[0].Reviewers) != 2 {
		t.Fatal(a)
	}
	// A separately committed revision, covering the same cumulative base/scope.
	git, repo, base, oldHead := gitFixture(t)
	if base != p.Base || oldHead != p.Head {
		t.Fatal("original fixture commits differ")
	}
	if err := os.WriteFile(filepath.Join(repo, "counter.go"), []byte("package counter\n// untouched comment never disclosed\nconst Limit = 5\n"), 0600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(git, "-C", repo, "-c", "user.name=Local", "-c", "user.email=fixture@invalid.example", "-c", "commit.gpgsign=false", "commit", "-qam", "manual revision")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	out, err := exec.Command(git, "-C", repo, "rev-parse", "HEAD").Output()
	if err != nil {
		t.Fatal(err)
	}
	newer, err := BuildPacket(ctx, git, repo, base, strings.TrimSpace(string(out)), p.Files)
	if err != nil {
		t.Fatal(err)
	}
	if _, e := s.Revision(ctx, c.ID, c.Revision, p); !errors.Is(e, ErrScope) {
		t.Fatal(e)
	}
	c, e := s.Revision(ctx, c.ID, c.Revision, newer)
	if e != nil || len(c.Rounds) != 2 || h.calls != 2 {
		t.Fatal(e, c)
	}
	for _, r := range []Target{r1, r2} {
		c, e = s.Confirm(ctx, grant(c, r), newer)
		if e != nil {
			t.Fatal(e)
		}
	}
	if c.Summary().State != Escalated || h.calls != 4 {
		t.Fatal(c, h.calls)
	}
	if _, e = s.Revision(ctx, c.ID, c.Revision, newer); !errors.Is(e, ErrConflict) {
		t.Fatal(e)
	}
}
func TestUnmatchedOrPartialReceiptHoldsButTerminalInvalidFindingEscalates(t *testing.T) {
	for _, mode := range []string{"wrong", "partial", "unobserved-model", "bad-evidence"} {
		t.Run(mode, func(t *testing.T) {
			s, h, c, p, _ := testSetup(t, 2, r1, r2)
			h.mode = mode
			d, e := s.Confirm(context.Background(), grant(c, r1), p)
			if mode == "bad-evidence" {
				if e != nil || d.Summary().State != Escalated || d.Summary().Unable != 1 || len(d.Current().Slots[0].Result.Findings) != 0 {
					t.Fatal(d, e)
				}
				if _, e = s.Confirm(context.Background(), grant(c, r2), p); !errors.Is(e, ErrConflict) {
					t.Fatal(e)
				}
			} else if !errors.Is(e, ErrUncertain) || d.Summary().State != Held {
				t.Fatal(d, e)
			}
		})
	}
}
func TestRejectCommittedCredentialsSymlinkUntrackedAndBinary(t *testing.T) {
	git, repo, b, _ := gitFixture(t)
	ctx := context.Background()
	save := func(file string, data []byte) {
		if e := os.WriteFile(filepath.Join(repo, file), data, 0600); e != nil {
			t.Fatal(e)
		}
	}
	save("plain.txt", []byte("password = 'example-long-fake-value-1234'\n"))
	save("raw.bin", []byte{0, 1, 2, 0})
	if e := os.Symlink("counter.go", filepath.Join(repo, "link.txt")); e != nil {
		t.Skip("local symlinks not available")
	}
	for _, args := range [][]string{{"add", "plain.txt", "raw.bin", "link.txt"}, {"-c", "user.name=Local", "-c", "user.email=fixture@invalid.example", "-c", "commit.gpgsign=false", "commit", "-qm", "scope fixtures"}} {
		if o, e := exec.Command(git, append([]string{"-C", repo}, args...)...).CombinedOutput(); e != nil {
			t.Fatal(e, string(o))
		}
	}
	o, e := exec.Command(git, "-C", repo, "rev-parse", "HEAD").Output()
	if e != nil {
		t.Fatal(e)
	}
	for _, name := range []string{"plain.txt", "raw.bin", "link.txt", "untracked.txt"} {
		if _, e = BuildPacket(ctx, git, repo, b, strings.TrimSpace(string(o)), []string{name}); e == nil {
			t.Fatal("accepted", name)
		}
	}
}

func TestReviewerCannotReuseAuthorsObservedSession(t *testing.T) {
	s, h, _, p, _ := testSetup(t, 2, r1)
	ctx := context.Background()
	to := Target{Platform: author.Platform, Account: author.Account, Model: "other-7"}
	// Different model on the same service/account is acceptable only if the
	// actual observed session is also fresh; request metadata alone is not proof.
	src := Source{Task: "another-source", Run: "same-session-task", Workspace: "local", Author: author, SessionKey: SessionKey(author, "existing-native-session")}
	c, e := s.Create(ctx, src, []Target{to}, 2, p)
	if e != nil {
		t.Fatal(e)
	}
	h.mode = "lost"
	c, e = s.Confirm(ctx, grant(c, to), p)
	if !errors.Is(e, ErrUncertain) {
		t.Fatal(e)
	}
	run := c.Current().Slots[0].Run
	r := h.receipts[run]
	r.Session = "existing-native-session"
	h.receipts[run] = r
	c, e = s.Reconcile(ctx, c.ID, to)
	if e != nil || c.Summary().State != Escalated || c.Summary().Unable != 1 || h.calls != 1 {
		t.Fatal(c, e)
	}
}

type slowLedger struct {
	testLedger
	until time.Time
}

func (l slowLedger) Reserve(ctx context.Context, tx *sql.Tx, c dispatchplan.Candidate, run string) error {
	if e := l.testLedger.Reserve(ctx, tx, c, run); e != nil {
		return e
	}
	time.Sleep(time.Until(l.until))
	return nil
}
func TestGrantExpiringDuringCommitDoesNotReachReviewer(t *testing.T) {
	s, h, c, p, _ := testSetup(t, 1, r1)
	g := grant(c, r1)
	g.Expires = time.Now().Add(250 * time.Millisecond)
	s.ledger = slowLedger{until: g.Expires.Add(10 * time.Millisecond)}
	c, e := s.Confirm(context.Background(), g, p)
	if !errors.Is(e, ErrApproval) || h.calls != 0 || c.Current().Slots[0].State != "not-sent" || c.Current().Slots[0].Proof != "" || c.Summary().State != Escalated {
		t.Fatal(e, c, h.calls)
	}
	var n int
	if e = s.db.QueryRow("SELECT count(*) FROM test_capacity").Scan(&n); e != nil || n != 0 {
		t.Fatal(n, e)
	}
}
