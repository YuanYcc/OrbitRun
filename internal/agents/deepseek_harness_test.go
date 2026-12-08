// SPDX-License-Identifier: AGPL-3.0-only

package agents

import "testing"

func TestDeepSeekHarnessStaysHidden(t *testing.T) {
	got := DeepSeekHarness()
	if got.Status != StatusPlanned || got.UserVisible {
		t.Fatalf("%+v", got)
	}
	if len(Visible()) != 0 {
		t.Fatalf("planned adapters leaked: %+v", Visible())
	}
}
