// SPDX-License-Identifier: AGPL-3.0-only
package dispatchapp_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	app "github.com/onllm-dev/onwatch/v2/internal/dispatchapp"
	"github.com/onllm-dev/onwatch/v2/internal/dispatchflow"
)

// A wrong or missing caller-saved run ID after restart must not even open a
// new provider peer. Use just one offline synthetic attempt for this boundary.
func TestReadOwnedCodingRequiresOriginalRunAtEntry(t *testing.T) {
	f := newCodingFixture(t, "lost-turn-ack")
	ctx := context.Background()
	original, e := f.run(ctx)
	if !errors.Is(e, dispatchflow.ErrUncertain) || original.RunID == "" {
		t.Fatal("fixture did not lose ACK", e)
	}
	before := f.calls(t, "initialize")
	badRun := "0" + original.RunID[1:]
	if badRun == original.RunID {
		badRun = "1" + original.RunID[1:]
	}
	for _, bad := range []string{"", "bad", strings.Repeat("A", 32), badRun} {
		v, err := f.reopen(t).ReconcileOwnedCodexRun(ctx, original.ID, bad)
		if err == nil || v.ID != "" || (!errors.Is(err, app.ErrOriginalRunMismatch) && !errors.Is(err, app.ErrInput)) {
			t.Fatal("should fail closed without returning another record", v.ID, err)
		}
	}
	if f.calls(t, "initialize") != before || f.calls(t, "thread/read") != 0 {
		t.Fatal("mismatched claim opened a peer")
	}
	observed, err := f.reopen(t).ReconcileOwnedCodexRun(ctx, original.ID, original.RunID)
	if err != nil || observed.ID != original.ID || observed.RunID != original.RunID || observed.Coding == nil || !observed.Coding.TerminalIdentityVerified || observed.Coding.TerminalSource != "thread/read" || f.calls(t, "thread/read") != 1 || f.calls(t, "turn/start") != 1 {
		t.Fatal("original read failed", err)
	}
}
