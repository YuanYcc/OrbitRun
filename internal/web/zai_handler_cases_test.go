package web

import (
	"math"
	"testing"

	"github.com/onllm-dev/onwatch/v2/internal/api"
	"github.com/onllm-dev/onwatch/v2/internal/store"
	"github.com/onllm-dev/onwatch/v2/internal/tracker"
)

func TestZaiToolCallsPercent_NoDetails(t *testing.T) {
	t.Parallel()
	snapshot := &api.ZaiSnapshot{TimeUsage: 100, TimeUsageDetails: ""}
	result := zaiToolCallsPercent(snapshot)
	if result != 0 {
		t.Errorf("expected 0 for empty details, got %.1f", result)
	}
}

func TestZaiToolCallsPercent_ZeroBudget(t *testing.T) {
	t.Parallel()
	snapshot := &api.ZaiSnapshot{TimeUsage: 0, TimeUsageDetails: `[{"name":"tool1","usage":50}]`}
	result := zaiToolCallsPercent(snapshot)
	if result != 0 {
		t.Errorf("expected 0 for zero budget, got %.1f", result)
	}
}

func TestZaiToolCallsPercent_WithDetails(t *testing.T) {
	t.Parallel()
	snapshot := &api.ZaiSnapshot{
		TimeUsage:        200,
		TimeUsageDetails: `[{"name":"tool1","usage":50},{"name":"tool2","usage":100}]`,
	}
	result := zaiToolCallsPercent(snapshot)
	expected := (150.0 / 200.0) * 100
	if math.Abs(result-expected) > 0.01 {
		t.Errorf("expected %.1f, got %.1f", expected, result)
	}
}

func TestZaiToolCallsPercent_InvalidJSON(t *testing.T) {
	t.Parallel()
	snapshot := &api.ZaiSnapshot{TimeUsage: 100, TimeUsageDetails: "not json"}
	result := zaiToolCallsPercent(snapshot)
	if result != 0 {
		t.Errorf("expected 0 for invalid JSON, got %.1f", result)
	}
}

func TestBuildZaiToolCallsResponse_CriticalStatus(t *testing.T) {
	t.Parallel()
	snapshot := &api.ZaiSnapshot{
		TimeUsage:        100,
		TimeCurrentValue: 90,
		TimePercentage:   90,
		TimeUsageDetails: `[{"type":"code_completion","usage":96}]`,
	}

	result := buildZaiToolCallsResponse(snapshot)

	if result["status"] != "critical" {
		t.Errorf("expected critical status for 96%% usage, got %s", result["status"])
	}
}

func TestBuildZaiToolCallsResponse_WarningStatus(t *testing.T) {
	t.Parallel()
	snapshot := &api.ZaiSnapshot{
		TimeUsage:        100,
		TimeCurrentValue: 50,
		TimePercentage:   50,
		TimeUsageDetails: `[{"type":"code_completion","usage":60}]`,
	}

	result := buildZaiToolCallsResponse(snapshot)

	if result["status"] != "warning" {
		t.Errorf("expected warning status for 60%% usage, got %s", result["status"])
	}
}

func TestBuildZaiToolCallsResponse_DangerStatus(t *testing.T) {
	t.Parallel()
	snapshot := &api.ZaiSnapshot{
		TimeUsage:        100,
		TimeCurrentValue: 80,
		TimePercentage:   80,
		TimeUsageDetails: `[{"type":"code_completion","usage":85}]`,
	}

	result := buildZaiToolCallsResponse(snapshot)

	if result["status"] != "danger" {
		t.Errorf("expected danger status for 85%% usage, got %s", result["status"])
	}
}

func TestBuildZaiToolCallsResponse_EmptyDetails(t *testing.T) {
	t.Parallel()
	snapshot := &api.ZaiSnapshot{
		TimeUsage:        100,
		TimeCurrentValue: 50,
		TimePercentage:   50,
	}

	result := buildZaiToolCallsResponse(snapshot)

	if result["usage"].(float64) != 0 {
		t.Errorf("expected 0 usage for empty details, got %v", result["usage"])
	}
}

// TestNewHandler_WithMultipleZaiTrackers exercises NewHandler with multiple zai tracker args.
func TestNewHandler_WithMultipleZaiTrackers(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithAllProviders()

	// NewHandler accepts multiple zaiTrackers but only uses first
	zaiTr1 := tracker.NewZaiTracker(s, nil)
	zaiTr2 := tracker.NewZaiTracker(s, nil)
	h := NewHandler(s, nil, nil, nil, cfg, zaiTr1, zaiTr2)

	if h == nil {
		t.Fatal("expected non-nil handler")
	}
}
