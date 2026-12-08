package sounding

import (
	"math"
	"testing"
	"time"
)

func series(start time.Time, step time.Duration, used []float64, limit float64) []Sample {
	out := make([]Sample, len(used))
	for i, u := range used {
		out[i] = Sample{At: start.Add(time.Duration(i) * step), Used: u, Limit: limit}
	}
	return out
}

func TestFitInsufficientSamples(t *testing.T) {
	now := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	got := Fit(series(now.Add(-time.Hour), time.Minute, []float64{0.1, 0.2}, 1), 0.05, now, now.Add(time.Hour))
	if got.Verdict != VerdictInsufficient {
		t.Fatalf("verdict %s, want insufficient_data (%s)", got.Verdict, got.Reason)
	}
}

func TestFitLinearTaskFits(t *testing.T) {
	now := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	start := now.Add(-3 * time.Hour)
	// 0.04 per hour. In 2 hours usage is about 0.20. A 0.05 task still fits a limit of 1.
	used := []float64{0.08, 0.12, 0.16, 0.20}
	got := Fit(series(start, time.Hour, used, 1), 0.05, now, now.Add(2*time.Hour))
	if got.Verdict != VerdictFits {
		t.Fatalf("verdict %s (%s) predicted %.3f", got.Verdict, got.Reason, got.PredictedUsedAtReset)
	}
	if got.Method != MethodOLS {
		t.Fatalf("method %s", got.Method)
	}
	if math.Abs(got.SlopePerHour-0.04) > 0.001 {
		t.Fatalf("slope %.4f, want 0.04", got.SlopePerHour)
	}
}

func TestFitExceeds(t *testing.T) {
	now := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	start := now.Add(-3 * time.Hour)
	used := []float64{0.40, 0.55, 0.70, 0.85}
	got := Fit(series(start, time.Hour, used, 1), 0.20, now, now.Add(2*time.Hour))
	if got.Verdict != VerdictExceeds {
		t.Fatalf("verdict %s (%s) predicted %.3f headroom %.3f", got.Verdict, got.Reason, got.PredictedUsedAtReset, got.HeadroomAtReset)
	}
}

func TestFitUnknownLimit(t *testing.T) {
	now := time.Now().UTC()
	samples := series(now.Add(-3*time.Hour), time.Hour, []float64{1, 2, 3, 4}, 0)
	got := Fit(samples, 1, now, now.Add(time.Hour))
	if got.Verdict != VerdictUnknownLimit {
		t.Fatalf("verdict %s, want unknown_limit", got.Verdict)
	}
}

func TestFitUnknownResetDoesNotClaimAFit(t *testing.T) {
	now := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	got := Fit(series(now.Add(-3*time.Hour), time.Hour, []float64{0.1, 0.2, 0.3, 0.4}, 1), 0.01, now, time.Time{})
	if got.Verdict != VerdictUnknownReset {
		t.Fatalf("verdict %s, want unknown_reset", got.Verdict)
	}
	if got.RemainingNow <= 0 {
		t.Fatal("remaining now should still be reported from the last sample")
	}
}

func TestFitPercentScale(t *testing.T) {
	now := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	got := Fit(series(now.Add(-3*time.Hour), time.Hour, []float64{10, 20, 30, 40}, 100), 5, now, now.Add(time.Hour))
	if got.Scale != "percent_0_100" {
		t.Fatalf("scale %s", got.Scale)
	}
	if got.Verdict != VerdictFits && got.Verdict != VerdictTight {
		t.Fatalf("verdict %s (%s)", got.Verdict, got.Reason)
	}
}

func TestFitIgnoresSamplesBeforeAResetDrop(t *testing.T) {
	now := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	start := now.Add(-7 * time.Hour)
	// Old window climbs, then a reset drops usage, then a slow climb.
	used := []float64{0.70, 0.80, 0.90, 0.10, 0.12, 0.14, 0.16}
	got := Fit(series(start, time.Hour, used, 1), 0.05, now, now.Add(2*time.Hour))
	if got.UsedSamples != 4 {
		t.Fatalf("used %d samples, want the 4 after the drop", got.UsedSamples)
	}
	if got.Verdict == VerdictExceeds {
		t.Fatalf("the pre-reset climb must not force exceeds: %s", got.Reason)
	}
}

func TestFitNegativeSlopeIsNotAFit(t *testing.T) {
	now := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	got := Fit(series(now.Add(-3*time.Hour), time.Hour, []float64{0.5, 0.4, 0.3, 0.2}, 1), 0.01, now, now.Add(time.Hour))
	if got.Verdict != VerdictInsufficient {
		t.Fatalf("verdict %s, want insufficient_data for a falling series", got.Verdict)
	}
}

func TestFitRejectsNegativeTaskCost(t *testing.T) {
	now := time.Now().UTC()
	got := Fit(nil, -1, now, now.Add(time.Hour))
	if got.Verdict != VerdictInsufficient {
		t.Fatalf("verdict %s", got.Verdict)
	}
}
