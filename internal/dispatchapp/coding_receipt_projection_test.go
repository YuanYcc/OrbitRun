// SPDX-License-Identifier: AGPL-3.0-only
package dispatchapp_test

import (
	"context"
	"strings"
	"testing"
	"time"

	a "github.com/onllm-dev/onwatch/v2/internal/dispatchadapter"
	app "github.com/onllm-dev/onwatch/v2/internal/dispatchapp"
)

// Original receipts are produced by two independent offline native-protocol
// fixture runs. Read/reopen itself must neither re-run nor ask a provider.
func TestCodingTerminalProjectionExactIdentity(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 35*time.Second)
	defer cancel()
	left, right := newCodingFixture(t, "completed"), newCodingFixture(t, "completed")
	valid := func(f codeFixture) app.Task {
		r, err := f.run(ctx)
		if err != nil || r.Coding == nil || !r.Coding.TerminalIdentityVerified || r.Coding.Terminal != "completed" {
			t.Fatalf("expected original terminal receipt: %+v, %v", r.Coding, err)
		}
		return r
	}
	l, r := valid(left), valid(right)
	if l.Coding.Receipt == r.Coding.Receipt {
		t.Fatal("expected independent receipts for differing task/run/scopes")
	}
	checkUnknown := func(f codeFixture, id string) {
		t.Helper()
		v, err := f.reopen(t).Read(ctx, id)
		if err != nil || v.Coding == nil || v.Coding.TerminalIdentityVerified || v.Coding.Stage != "unknown" || v.Coding.Terminal != "" || v.Coding.TerminalSource != "" || v.Coding.Receipt != "" {
			t.Fatalf("unexpected projected evidence: %+v, %v", v.Coding, err)
		}
		if f.calls(t, "turn/start") != 1 || f.calls(t, "thread/read") != 0 {
			t.Fatal("projection touched provider")
		}
	}
	swap := func(f codeFixture, id, receipt string) {
		t.Helper()
		if _, err := f.db.Exec("UPDATE dispatch_coding_v1 SET receipt=? WHERE task=?", receipt, id); err != nil {
			t.Fatal(err)
		}
		checkUnknown(f, id)
	}
	swap(left, l.ID, r.Coding.Receipt)
	swap(right, r.ID, l.Coding.Receipt)
	var scope string
	if err := left.db.QueryRow("SELECT scope FROM dispatch_coding_v1 WHERE task=?", l.ID).Scan(&scope); err != nil {
		t.Fatal(err)
	}
	// A correctly formatted digest for the same task/scope but a DIFFERENT turn.
	swap(left, l.ID, a.TextDigest("orbitrun:codex-native-terminal-v1\x00"+scope+"\x00"+fThread+"\x00wrong-turn\x00completed"))
	// Even a self-consistent transplanted row is refused if the independently
	// persisted launch acknowledgement pins a different scope or turn.
	var otherScope string
	if err := right.db.QueryRow("SELECT scope FROM dispatch_coding_v1 WHERE task=?", r.ID).Scan(&otherScope); err != nil {
		t.Fatal(err)
	}
	if _, err := left.db.Exec("UPDATE dispatch_coding_v1 SET scope=?,receipt=? WHERE task=?", otherScope, r.Coding.Receipt, l.ID); err != nil {
		t.Fatal(err)
	}
	checkUnknown(left, l.ID)
	if _, err := left.db.Exec("UPDATE dispatch_coding_v1 SET scope=?,receipt=? WHERE task=?", scope, l.Coding.Receipt, l.ID); err != nil {
		t.Fatal(err)
	}
	// Old or malformed records remain local history, not retroactive acceptance.
	cases := []struct{ field, value string }{{"terminal_source", ""}, {"terminal_source", "child_exit"}, {"terminal", "success"}, {"thread", "unknown"}, {"turn", ""}, {"scope", strings.Repeat("0", 64)}, {"stage", "tracking"}}
	for _, tc := range cases {
		t.Run(tc.field+"_"+tc.value, func(t *testing.T) {
			var old string
			if e := left.db.QueryRow("SELECT "+tc.field+" FROM dispatch_coding_v1 WHERE task=?", l.ID).Scan(&old); e != nil {
				t.Fatal(e)
			}
			if _, e := left.db.Exec("UPDATE dispatch_coding_v1 SET "+tc.field+"=? WHERE task=?", tc.value, l.ID); e != nil {
				t.Fatal(e)
			}
			checkUnknown(left, l.ID)
			if _, e := left.db.Exec("UPDATE dispatch_coding_v1 SET "+tc.field+"=? WHERE task=?", old, l.ID); e != nil {
				t.Fatal(e)
			}
		})
	}
}
