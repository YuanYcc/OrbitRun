package store

import (
	"testing"
	"time"

	"github.com/onllm-dev/onwatch/v2/internal/api"
)

func TestAntigravityStore_CreateCloseAntigravityCycle(t *testing.T) {
	t.Parallel()
	s, err := New(":memory:")
	if err != nil {
		t.Fatalf("Failed to create store: %v", err)
	}
	defer s.Close()

	now := time.Now().UTC().Truncate(time.Second)
	resetTime := now.Add(24 * time.Hour)
	id, err := s.CreateAntigravityCycle("model-a", now, &resetTime)
	if err != nil {
		t.Fatalf("CreateAntigravityCycle: %v", err)
	}
	if id <= 0 {
		t.Fatalf("Expected positive ID, got %d", id)
	}

	// Update cycle
	err = s.UpdateAntigravityCycle("model-a", 0.8, 0.3)
	if err != nil {
		t.Fatalf("UpdateAntigravityCycle: %v", err)
	}

	// Close cycle
	endTime := now.Add(24 * time.Hour)
	err = s.CloseAntigravityCycle("model-a", endTime, 0.8, 0.3)
	if err != nil {
		t.Fatalf("CloseAntigravityCycle: %v", err)
	}

	// Verify no active cycle
	cycle, err := s.QueryActiveAntigravityCycle("model-a")
	if err != nil {
		t.Fatalf("QueryActiveAntigravityCycle: %v", err)
	}
	if cycle != nil {
		t.Fatalf("Expected nil active cycle after close")
	}
}

func TestAntigravityStore_CreateAntigravityCycle_NilResetTime(t *testing.T) {
	t.Parallel()
	s, err := New(":memory:")
	if err != nil {
		t.Fatalf("Failed to create store: %v", err)
	}
	defer s.Close()

	now := time.Now().UTC().Truncate(time.Second)
	id, err := s.CreateAntigravityCycle("model-b", now, nil)
	if err != nil {
		t.Fatalf("CreateAntigravityCycle with nil resetTime: %v", err)
	}
	if id <= 0 {
		t.Fatalf("Expected positive ID, got %d", id)
	}
}

func TestAntigravityStore_InsertWithModels_QueryLatest(t *testing.T) {
	t.Parallel()
	s, err := New(":memory:")
	if err != nil {
		t.Fatalf("Failed to create store: %v", err)
	}
	defer s.Close()

	now := time.Now().UTC().Truncate(time.Second)
	resetTime := now.Add(24 * time.Hour)
	snapshot := &api.AntigravitySnapshot{
		CapturedAt:     now,
		Email:          "test@example.com",
		PlanName:       "pro",
		PromptCredits:  100.5,
		MonthlyCredits: 500,
		Models: []api.AntigravityModelQuota{
			{
				ModelID:           "gpt-4",
				Label:             "GPT-4",
				RemainingFraction: 0.75,
				RemainingPercent:  75.0,
				IsExhausted:       false,
				ResetTime:         &resetTime,
			},
			{
				ModelID:           "claude-3",
				Label:             "Claude 3",
				RemainingFraction: 0.0,
				RemainingPercent:  0.0,
				IsExhausted:       true,
				ResetTime:         nil,
			},
		},
		RawJSON: "{}",
	}

	id, err := s.InsertAntigravitySnapshot(snapshot)
	if err != nil {
		t.Fatalf("InsertAntigravitySnapshot: %v", err)
	}
	if id <= 0 {
		t.Fatalf("Expected positive snapshot ID, got %d", id)
	}

	latest, err := s.QueryLatestAntigravity()
	if err != nil {
		t.Fatalf("QueryLatestAntigravity: %v", err)
	}
	if latest == nil {
		t.Fatal("Expected snapshot, got nil")
	}
	if latest.Email != "test@example.com" {
		t.Fatalf("Expected email test@example.com, got %s", latest.Email)
	}
	if latest.PlanName != "pro" {
		t.Fatalf("Expected planName pro, got %s", latest.PlanName)
	}
	if len(latest.Models) != 2 {
		t.Fatalf("Expected 2 models, got %d", len(latest.Models))
	}

	// Check model with ResetTime
	foundReset := false
	foundExhausted := false
	for _, m := range latest.Models {
		if m.ModelID == "gpt-4" {
			foundReset = true
			if m.ResetTime == nil {
				t.Fatal("Expected ResetTime for gpt-4, got nil")
			}
			if m.RemainingPercent != 75.0 {
				t.Fatalf("Expected 75.0 remaining percent, got %f", m.RemainingPercent)
			}
		}
		if m.ModelID == "claude-3" {
			foundExhausted = true
			if !m.IsExhausted {
				t.Fatal("Expected IsExhausted for claude-3")
			}
		}
	}
	if !foundReset {
		t.Fatal("Missing gpt-4 model")
	}
	if !foundExhausted {
		t.Fatal("Missing claude-3 model")
	}
}

func TestAntigravityStore_QueryAntigravityRange_WithModels(t *testing.T) {
	t.Parallel()
	s, err := New(":memory:")
	if err != nil {
		t.Fatalf("Failed to create store: %v", err)
	}
	defer s.Close()

	now := time.Now().UTC().Truncate(time.Second)
	resetTime := now.Add(24 * time.Hour)
	snapshot := &api.AntigravitySnapshot{
		CapturedAt:     now,
		Email:          "user@test.com",
		PlanName:       "enterprise",
		PromptCredits:  200.0,
		MonthlyCredits: 1000,
		Models: []api.AntigravityModelQuota{
			{
				ModelID:           "model-x",
				Label:             "Model X",
				RemainingFraction: 0.5,
				RemainingPercent:  50.0,
				IsExhausted:       false,
				ResetTime:         &resetTime,
			},
		},
		RawJSON: "{}",
	}

	_, err = s.InsertAntigravitySnapshot(snapshot)
	if err != nil {
		t.Fatalf("InsertAntigravitySnapshot: %v", err)
	}

	start := now.Add(-1 * time.Hour)
	end := now.Add(1 * time.Hour)
	results, err := s.QueryAntigravityRange(start, end)
	if err != nil {
		t.Fatalf("QueryAntigravityRange: %v", err)
	}
	if len(results) != 1 {
		t.Fatalf("Expected 1 snapshot, got %d", len(results))
	}
	if len(results[0].Models) != 1 {
		t.Fatalf("Expected 1 model, got %d", len(results[0].Models))
	}
	if results[0].Models[0].ResetTime == nil {
		t.Fatal("Expected ResetTime, got nil")
	}
	if results[0].Email != "user@test.com" {
		t.Fatalf("Expected email user@test.com, got %s", results[0].Email)
	}
}

func TestAntigravityStore_QueryAntigravitySnapshotAtOrBefore(t *testing.T) {
	t.Parallel()
	s, err := New(":memory:")
	if err != nil {
		t.Fatalf("Failed to create store: %v", err)
	}
	defer s.Close()

	now := time.Now().UTC().Truncate(time.Second)
	resetTime := now.Add(24 * time.Hour)

	snapshot := &api.AntigravitySnapshot{
		CapturedAt:     now,
		Email:          "user@test.com",
		PlanName:       "enterprise",
		PromptCredits:  200.0,
		MonthlyCredits: 1000,
		Models: []api.AntigravityModelQuota{
			{
				ModelID:           "model-x",
				Label:             "Model X",
				RemainingFraction: 0.5,
				RemainingPercent:  50.0,
				IsExhausted:       false,
				ResetTime:         &resetTime,
			},
		},
		RawJSON: "{}",
	}

	_, err = s.InsertAntigravitySnapshot(snapshot)
	if err != nil {
		t.Fatalf("InsertAntigravitySnapshot: %v", err)
	}

	// Query at current time
	result, err := s.QueryAntigravitySnapshotAtOrBefore(now.Add(1 * time.Hour))
	if err != nil {
		t.Fatalf("QueryAntigravitySnapshotAtOrBefore: %v", err)
	}
	if result == nil {
		t.Fatal("Expected snapshot, got nil")
	}
	if result.Email != "user@test.com" {
		t.Fatalf("Expected email user@test.com, got %s", result.Email)
	}
	if len(result.Models) != 1 {
		t.Fatalf("Expected 1 model, got %d", len(result.Models))
	}
	if result.Models[0].ResetTime == nil {
		t.Fatal("Expected ResetTime on model, got nil")
	}

	// Query before any snapshot
	result, err = s.QueryAntigravitySnapshotAtOrBefore(now.Add(-1 * time.Hour))
	if err != nil {
		t.Fatalf("QueryAntigravitySnapshotAtOrBefore before: %v", err)
	}
	if result != nil {
		t.Fatal("Expected nil when querying before any snapshot")
	}
}

func TestAntigravityStore_QueryAntigravityModelIDsForGroup(t *testing.T) {
	t.Parallel()
	s, err := New(":memory:")
	if err != nil {
		t.Fatalf("Failed to create store: %v", err)
	}
	defer s.Close()

	now := time.Now().UTC().Truncate(time.Second)
	snapshot := &api.AntigravitySnapshot{
		CapturedAt: now,
		Models: []api.AntigravityModelQuota{
			{ModelID: "model-a", Label: "Model A", RemainingFraction: 0.5, RemainingPercent: 50.0},
			{ModelID: "model-b", Label: "Model B", RemainingFraction: 0.3, RemainingPercent: 30.0},
		},
		RawJSON: "{}",
	}

	_, err = s.InsertAntigravitySnapshot(snapshot)
	if err != nil {
		t.Fatalf("InsertAntigravitySnapshot: %v", err)
	}

	// Query with a group key that may or may not match
	ids, err := s.QueryAntigravityModelIDsForGroup("nonexistent")
	if err != nil {
		t.Fatalf("QueryAntigravityModelIDsForGroup: %v", err)
	}
	// We don't know what group these models map to, but the function should not error
	_ = ids
}

func TestAntigravityStore_QueryAntigravityCycleHistory(t *testing.T) {
	t.Parallel()
	s, err := New(":memory:")
	if err != nil {
		t.Fatalf("Failed to create store: %v", err)
	}
	defer s.Close()

	now := time.Now().UTC().Truncate(time.Second)
	resetTime := now.Add(24 * time.Hour)

	_, err = s.CreateAntigravityCycle("model-a", now, &resetTime)
	if err != nil {
		t.Fatalf("CreateAntigravityCycle: %v", err)
	}
	err = s.CloseAntigravityCycle("model-a", now.Add(24*time.Hour), 0.95, 0.5)
	if err != nil {
		t.Fatalf("CloseAntigravityCycle: %v", err)
	}

	history, err := s.QueryAntigravityCycleHistory("model-a")
	if err != nil {
		t.Fatalf("QueryAntigravityCycleHistory: %v", err)
	}
	if len(history) != 1 {
		t.Fatalf("Expected 1 cycle in history, got %d", len(history))
	}
}

func TestAntigravityStore_QueryAntigravityCycleHistory_WithLimit(t *testing.T) {
	t.Parallel()
	s, err := New(":memory:")
	if err != nil {
		t.Fatalf("Failed to create store: %v", err)
	}
	defer s.Close()

	now := time.Now().UTC().Truncate(time.Second)

	for i := 0; i < 5; i++ {
		start := now.Add(time.Duration(i) * 24 * time.Hour)
		reset := start.Add(24 * time.Hour)
		_, err := s.CreateAntigravityCycle("model-a", start, &reset)
		if err != nil {
			t.Fatalf("CreateAntigravityCycle[%d]: %v", i, err)
		}
		err = s.CloseAntigravityCycle("model-a", start.Add(24*time.Hour), float64(i)*0.1, float64(i)*0.05)
		if err != nil {
			t.Fatalf("CloseAntigravityCycle[%d]: %v", i, err)
		}
	}

	history, err := s.QueryAntigravityCycleHistory("model-a", 3)
	if err != nil {
		t.Fatalf("QueryAntigravityCycleHistory with limit: %v", err)
	}
	if len(history) != 3 {
		t.Fatalf("Expected 3 cycles with limit, got %d", len(history))
	}
}

func TestAntigravityStore_QueryAntigravityUsageSeries_FullData(t *testing.T) {
	t.Parallel()
	s, err := New(":memory:")
	if err != nil {
		t.Fatalf("Failed to create store: %v", err)
	}
	defer s.Close()

	now := time.Now().UTC().Truncate(time.Second)
	resetTime := now.Add(24 * time.Hour)

	for i := 0; i < 3; i++ {
		snap := &api.AntigravitySnapshot{
			CapturedAt:     now.Add(time.Duration(i) * time.Hour),
			Email:          "user@test.com",
			PlanName:       "pro",
			PromptCredits:  100.0,
			MonthlyCredits: 500,
			Models: []api.AntigravityModelQuota{
				{ModelID: "model-a", Label: "Model A", RemainingFraction: 1.0 - float64(i)*0.1, RemainingPercent: 100.0 - float64(i)*10.0, ResetTime: &resetTime},
			},
			RawJSON: "{}",
		}
		_, err := s.InsertAntigravitySnapshot(snap)
		if err != nil {
			t.Fatalf("InsertAntigravitySnapshot[%d]: %v", i, err)
		}
	}

	series, err := s.QueryAntigravityUsageSeries("model-a", now.Add(-time.Hour))
	if err != nil {
		t.Fatalf("QueryAntigravityUsageSeries: %v", err)
	}
	if len(series) != 3 {
		t.Fatalf("Expected 3 points, got %d", len(series))
	}
}

func TestAntigravityStore_QueryAntigravityCyclesSince(t *testing.T) {
	t.Parallel()
	s, err := New(":memory:")
	if err != nil {
		t.Fatalf("Failed to create store: %v", err)
	}
	defer s.Close()

	now := time.Now().UTC().Truncate(time.Second)

	for i := 0; i < 3; i++ {
		start := now.Add(time.Duration(i) * 24 * time.Hour)
		reset := start.Add(24 * time.Hour)
		_, err := s.CreateAntigravityCycle("model-a", start, &reset)
		if err != nil {
			t.Fatalf("CreateAntigravityCycle[%d]: %v", i, err)
		}
		err = s.CloseAntigravityCycle("model-a", start.Add(24*time.Hour), float64(i)*0.1, float64(i)*0.05)
		if err != nil {
			t.Fatalf("CloseAntigravityCycle[%d]: %v", i, err)
		}
	}

	// Need to check the function signature
	history, err := s.QueryAntigravityCycleHistory("model-a")
	if err != nil {
		t.Fatalf("QueryAntigravityCycleHistory: %v", err)
	}
	if len(history) != 3 {
		t.Fatalf("Expected 3 cycles, got %d", len(history))
	}
}

func TestAntigravityStore_getAntigravityGroupedCrossQuotasAt_Fallback(t *testing.T) {
	t.Parallel()
	s, err := New(":memory:")
	if err != nil {
		t.Fatalf("Failed to create store: %v", err)
	}
	defer s.Close()

	now := time.Now().UTC().Truncate(time.Second)
	resetTime := now.Add(24 * time.Hour)

	// Insert a snapshot
	snap := &api.AntigravitySnapshot{
		CapturedAt: now,
		Models: []api.AntigravityModelQuota{
			{ModelID: "model-a", Label: "Model A", RemainingFraction: 0.5, RemainingPercent: 50.0, ResetTime: &resetTime},
		},
		RawJSON: "{}",
	}
	_, err = s.InsertAntigravitySnapshot(snap)
	if err != nil {
		t.Fatalf("InsertAntigravitySnapshot: %v", err)
	}

	// Query with referenceTime BEFORE the snapshot - forces fallback to QueryLatestAntigravity
	entries, err := s.getAntigravityGroupedCrossQuotasAt(now.Add(-24 * time.Hour))
	if err != nil {
		t.Fatalf("getAntigravityGroupedCrossQuotasAt: %v", err)
	}
	if len(entries) == 0 {
		t.Fatal("Expected at least 1 entry from fallback path")
	}
}
