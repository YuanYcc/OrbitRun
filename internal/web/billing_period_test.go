package web

import (
	"testing"
	"time"

	"github.com/onllm-dev/onwatch/v2/internal/store"
)

func TestGroupBillingPeriods_Empty(t *testing.T) {
	t.Parallel()
	result := groupBillingPeriods(nil)
	if result != nil {
		t.Errorf("expected nil for empty cycles, got %v", result)
	}
}

func TestGroupBillingPeriods_SingleCycle(t *testing.T) {
	t.Parallel()
	now := time.Now().UTC()
	cycles := []*store.ResetCycle{
		{CycleStart: now, PeakRequests: 100},
	}
	result := groupBillingPeriods(cycles)
	if len(result) != 1 {
		t.Fatalf("expected 1 period, got %d", len(result))
	}
	if result[0].maxPeak != 100 {
		t.Errorf("expected maxPeak 100, got %.0f", result[0].maxPeak)
	}
}

func TestGroupBillingPeriods_WithReset(t *testing.T) {
	t.Parallel()
	now := time.Now().UTC()
	// DESC order (newest first) - peak drops >50% indicating reset
	cycles := []*store.ResetCycle{
		{CycleStart: now, PeakRequests: 50},                      // new period
		{CycleStart: now.Add(-1 * time.Hour), PeakRequests: 200}, // old period peak
		{CycleStart: now.Add(-2 * time.Hour), PeakRequests: 180}, // old period
	}
	result := groupBillingPeriods(cycles)
	if len(result) != 2 {
		t.Fatalf("expected 2 periods (reset detected), got %d", len(result))
	}
}

func TestBillingPeriodAvg_Empty(t *testing.T) {
	t.Parallel()
	result := billingPeriodAvg(nil)
	if result != 0 {
		t.Errorf("expected 0 for empty cycles, got %.1f", result)
	}
}

func TestBillingPeriodAvg_WithData(t *testing.T) {
	t.Parallel()
	now := time.Now().UTC()
	cycles := []*store.ResetCycle{
		{CycleStart: now, PeakRequests: 100},
	}
	result := billingPeriodAvg(cycles)
	if result != 100 {
		t.Errorf("expected avg 100, got %.1f", result)
	}
}

func TestBillingPeriodPeak(t *testing.T) {
	t.Parallel()
	now := time.Now().UTC()
	// Two billing periods with different peaks
	cycles := []*store.ResetCycle{
		{CycleStart: now, PeakRequests: 30},                      // new period (after reset)
		{CycleStart: now.Add(-1 * time.Hour), PeakRequests: 200}, // old period
		{CycleStart: now.Add(-2 * time.Hour), PeakRequests: 150}, // old period
	}
	result := billingPeriodPeak(cycles)
	if result != 200 {
		t.Errorf("expected peak 200, got %.1f", result)
	}
}

func TestBillingPeriodCount(t *testing.T) {
	t.Parallel()
	now := time.Now().UTC()
	cycles := []*store.ResetCycle{
		{CycleStart: now, PeakRequests: 100},
	}
	result := billingPeriodCount(cycles)
	if result != 1 {
		t.Errorf("expected count 1, got %d", result)
	}
}
