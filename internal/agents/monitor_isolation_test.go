// SPDX-License-Identifier: AGPL-3.0-only
package agents

import (
	"errors"
	"testing"
	"time"
)

type isolatedWindow struct{ now time.Time }

func (i isolatedWindow) Window(provider string) (Window, error) {
	switch provider {
	case "anthropic":
		return Window{Points: []Point{{Utilization: 1}}}, errors.New("private local path: fixture")
	case "codex":
		return Window{Name: "five_hour", Points: []Point{{At: i.now, Utilization: 30, ResetsAt: i.now.Add(time.Hour), ResetKnown: true}}}, nil
	}
	return Window{}, nil
}
func TestFailedProviderDoesNotRemoveHealthyOrOfflineRows(t *testing.T) {
	now := time.Now().UTC()
	rows, err := Monitor(t.TempDir(), func(string) string { return "" }, nil, isolatedWindow{now}, nil, now)
	if err != nil || len(rows) != len(Supported()) {
		t.Fatalf("lost monitor rows (%d): %v", len(rows), err)
	}
	seen := map[string]Row{}
	for _, r := range rows {
		seen[r.ID] = r
	}
	fail := seen["claude-code"]
	if fail.Status != "unavailable" || fail.RemainingPercent != nil || fail.LastUpdated != "" || fail.Samples != 0 || fail.Reason != "quota source unavailable" {
		t.Fatalf("misreported failed source: %+v", fail)
	}
	ok := seen["codex"]
	if ok.Status != "live" || ok.RemainingPercent == nil || *ok.RemainingPercent != 70 {
		t.Fatalf("healthy row missing %+v", ok)
	}
	if seen["deepseek-harness"].Status != StatusNotDetected {
		t.Fatal("lost local row")
	}
}
