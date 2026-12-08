package main

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/onllm-dev/onwatch/v2/internal/api"
	"github.com/onllm-dev/onwatch/v2/internal/store"
)

func TestSoundingNowPrintsCountdownAndUnknownTask(t *testing.T) {
	t.Setenv("SOUNDINGLINE_VAULT_BACKEND", "file")
	dbPath := filepath.Join(t.TempDir(), "onwatch.db")
	db, err := store.New(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	reset := time.Now().UTC().Add(90 * time.Minute).Truncate(time.Second)
	start := reset.Add(-3 * time.Hour)
	for i, used := range []float64{10, 25, 40, 55} {
		at := start.Add(time.Duration(i) * time.Hour)
		resetAt := reset
		if _, err := db.InsertCodexSnapshot(&api.CodexSnapshot{
			CapturedAt: at,
			AccountID:  1,
			Quotas:     []api.CodexQuota{{Name: "five_hour", Utilization: used, ResetsAt: &resetAt}},
		}); err != nil {
			t.Fatal(err)
		}
	}
	db.Close()

	out := captureStdout(t, func() {
		if err := runSoundingNow([]string{"--db", dbPath, "--provider", "codex", "--quota", "five_hour"}); err != nil {
			t.Fatal(err)
		}
	})
	if !strings.Contains(out, "reset: ") || strings.Contains(out, "reset: unknown") {
		t.Fatalf("countdown missing: %s", out)
	}
	if !strings.Contains(out, "will it last: unknown") {
		t.Fatalf("expected an honest unknown without a task cost: %s", out)
	}
	if !strings.Contains(out, "last updated: ") {
		t.Fatalf("last updated missing: %s", out)
	}

	fitted := captureStdout(t, func() {
		if err := runSoundingNow([]string{"--db", dbPath, "--provider", "codex", "--quota", "five_hour", "--task-cost", "5"}); err != nil {
			t.Fatal(err)
		}
	})
	if !strings.Contains(fitted, "will it last: ") || strings.Contains(fitted, "will it last: unknown") {
		t.Fatalf("task cost should produce a verdict: %s", fitted)
	}
}

func TestPriceCLILabelsEstimateAndUnknown(t *testing.T) {
	est := captureStdout(t, func() {
		if err := runPrice([]string{"--model", "claude-sonnet-4", "--input", "1000000", "--cache-read", "1000000"}); err != nil {
			t.Fatal(err)
		}
	})
	if !strings.Contains(est, "list_price_estimate") || !strings.Contains(est, "not an invoice") {
		t.Fatalf("%s", est)
	}
	// Cache read at $0.30 plus uncached input at $3 is $3.30, not $6.
	if !strings.Contains(est, "3.3") {
		t.Fatalf("cache read priced as input: %s", est)
	}
	unknown := captureStdout(t, func() {
		if err := runPrice([]string{"--model", "not-a-model", "--input", "10"}); err != nil {
			t.Fatal(err)
		}
	})
	if !strings.Contains(unknown, `"kind": "unknown"`) && !strings.Contains(unknown, `"kind":"unknown"`) {
		t.Fatalf("%s", unknown)
	}
}
