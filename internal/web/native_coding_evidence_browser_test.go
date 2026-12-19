// SPDX-License-Identifier: AGPL-3.0-only
package web

import (
	"context"
	"log/slog"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/onllm-dev/onwatch/v2/internal/dispatchadapter"
	"github.com/onllm-dev/onwatch/v2/internal/dispatchapp"
	"github.com/onllm-dev/onwatch/v2/internal/dispatchstate"
)

// The app loads evidence from the actual isolated SQLite desktop profile, with
// the production handler and no injected execution authority. The rows are
// synthetic presentation fixtures, not receipts from a provider or a model.
func TestNativeCodingEvidenceBrowser(t *testing.T) {
	if os.Getenv("ORBITRUN_NATIVE_CODING_BROWSER") != "1" {
		t.Skip("ORBITRUN_NATIVE_CODING_BROWSER=1: existing Playwright + Chromium")
	}
	node, err := exec.LookPath("node")
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"ORBITRUN_CODEX_PROBE_EXE", "ORBITRUN_CODEX_PROBE_SHA256", "ORBITRUN_CODEX_PROBE_HOME"} {
		t.Setenv(key, "")
	}
	ctx, done := context.WithTimeout(context.Background(), time.Minute)
	defer done()
	st := openRelayDesktopStore(t)
	const user, pass = "coding-evidence-fixture", "coding-local-test-only"
	hash, err := HashPassword(pass)
	if err != nil {
		t.Fatal(err)
	}
	h := NewHandler(st, nil, slog.Default(), NewSessionStore(user, hash, st), createTestConfigWithCodex())
	db, err := h.openDispatchDB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	svc, err := dispatchapp.New(ctx, db, nil)
	if err != nil {
		t.Fatal(err)
	}
	ledger, err := dispatchstate.NewStore(ctx, db)
	if err != nil {
		t.Fatal(err)
	}
	type storedCoding struct{ id, scope, thread, turn, session, receipt string }
	fixtureDirectory := t.TempDir()
	terminalDigest := func(scope, thread, turn, outcome string) string {
		return dispatchadapter.TextDigest("orbitrun:codex-native-terminal-v1\x00" + scope + "\x00" + thread + "\x00" + turn + "\x00" + outcome)
	}
	seed := func(label, prefix, stage, terminal, source string, stop bool) storedCoding {
		t.Helper()
		c := dispatchapp.Choice{Platform: dispatchadapter.Codex, Account: "fixture-account", Model: "codex-fixture-1", Workspace: "isolated-synthetic-workspace"}
		task, err := svc.Create(ctx, c, "SYNTHETIC_ONLY_DO_NOT_DISPLAY_"+label, "")
		if err != nil {
			t.Fatal(err)
		}
		if stage == "" {
			return storedCoding{id: task.ID}
		}
		run := strings.Repeat(prefix, 32)
		thread, turn, session := "fixture-thread-"+prefix, "fixture-turn-"+prefix, "fixture-session-"+prefix
		scope := (dispatchapp.CodingScope{Task: task.ID, Run: run, Choice: c, Directory: fixtureDirectory, Effort: "high", InputDigest: task.Digest}).Digest()
		ev := dispatchstate.Evidence{RunID: run, Receipt: dispatchadapter.TextDigest("codex-turn-ack:" + scope + ":" + thread + ":" + turn)}
		receipt := ""
		rev := task.Revision
		advance := func(event dispatchstate.Event) {
			s, err := ledger.Apply(ctx, task.ID, rev, event, ev)
			if err != nil {
				t.Fatal(err)
			}
			rev = s.Revision
		}
		for _, event := range []dispatchstate.Event{dispatchstate.Plan, dispatchstate.Assign, dispatchstate.Reserve} {
			advance(event)
		}
		switch stage {
		case "no-turn-submitted":
			ev.Receipt = dispatchadapter.TextDigest("local-no-turn-sent:" + task.ID + ":" + run)
			advance(dispatchstate.CancelUnsubmitted)
			thread, turn, session = "", "", ""
		case "tracking", "terminal":
			advance(dispatchstate.ConfirmStarted)
			if stage == "terminal" {
				receipt = terminalDigest(scope, thread, turn, terminal)
				ev.Receipt = receipt
			}
			if terminal == "completed" {
				advance(dispatchstate.ConfirmExit)
			} else {
				advance(dispatchstate.ObserveUncertainRun)
			}
		case "turn-requested":
			advance(dispatchstate.ObserveUncertainRun)
			turn = ""
		}
		_, err = db.ExecContext(ctx, `INSERT INTO dispatch_coding_v1
		    (task,run,scope,effort,message,thread,turn,stage,stop,terminal,receipt,items,session,observed_ms,binding,terminal_source,reserved_ms)
		    VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`, task.ID, run, scope, "high", "marker-fixture-"+prefix, thread, turn, stage, stop, terminal, receipt, 0, session, 1796794831400, "binding-fixture", source, 1796794831200)
		if err != nil {
			t.Fatal(err)
		}
		return storedCoding{task.ID, scope, thread, turn, session, receipt}
	}
	draft := seed("draft", "a", "", "", "", false)
	tracking := seed("tracking", "b", "tracking", "", "", true)
	completed := seed("completed", "c", "terminal", "completed", "turn/completed", false)
	interrupted := seed("interrupted", "d", "terminal", "interrupted", "thread/read", true)
	incomplete := seed("incomplete", "e", "terminal", "completed", "", false)
	notSubmitted := seed("no-turn-submitted", "f", "no-turn-submitted", "", "", true)
	noAck := seed("no-ack", "1", "turn-requested", "", "", false)
	swapLeft := seed("swap-left", "2", "terminal", "completed", "turn/completed", false)
	swapRight := seed("swap-right", "3", "terminal", "completed", "turn/completed", false)
	wrongTurn := seed("wrong-turn", "4", "terminal", "completed", "turn/completed", false)
	transplant := seed("transplant", "5", "terminal", "completed", "turn/completed", false)
	for _, tc := range []struct{ id, digest string }{
		{swapLeft.id, swapRight.receipt}, {swapRight.id, swapLeft.receipt},
		{wrongTurn.id, terminalDigest(wrongTurn.scope, wrongTurn.thread, wrongTurn.turn+"-other", "completed")},
	} {
		if _, err := db.ExecContext(ctx, "UPDATE dispatch_coding_v1 SET receipt=? WHERE task=?", tc.digest, tc.id); err != nil {
			t.Fatal(err)
		}
	}
	// The transplanted projection is self-consistent; the original launch ACK stays untouched.
	if _, err := db.ExecContext(ctx, "UPDATE dispatch_coding_v1 SET scope=?,thread=?,turn=?,session=?,receipt=? WHERE task=?", completed.scope, completed.thread, completed.turn, completed.session, completed.receipt, transplant.id); err != nil {
		t.Fatal(err)
	}
	tasks := []string{draft.id, tracking.id, completed.id, interrupted.id, incomplete.id, notSubmitted.id, noAck.id, swapLeft.id, swapRight.id, wrongTurn.id, transplant.id}
	srv := NewServer(0, h, slog.Default(), user, hash, "127.0.0.1", "", "", nil)
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ticket := strings.Repeat("e", 64)
	go func() { _ = srv.StartDesktop(ln, ticket, user, pass) }()
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		_ = srv.httpServer.Shutdown(ctx)
	})
	script, err := filepath.Abs("../../tests/browser/native-coding-evidence.spec.cjs")
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(ctx, node, script)
	cmd.Env = append(os.Environ(), "ORBITRUN_TEST_URL=http://"+ln.Addr().String(), "ORBITRUN_DESKTOP_TICKET="+ticket, "ORBITRUN_CODING_FIXTURE_IDS="+strings.Join(tasks, ","), "ORBITRUN_CODING_FIXTURE_TERMINALS="+completed.receipt+","+interrupted.receipt)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	t.Logf("%s", out)
}
