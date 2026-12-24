package store

import (
	"testing"
	"time"

	"github.com/onllm-dev/onwatch/v2/internal/api"
)

func TestZaiStore_QueryZaiRange_WithLimit_Models(t *testing.T) {
	t.Parallel()
	s, err := New(":memory:")
	if err != nil {
		t.Fatalf("Failed to create store: %v", err)
	}
	defer s.Close()

	now := time.Now().UTC().Truncate(time.Second)
	resetTime := now.Add(24 * time.Hour)

	for i := 0; i < 4; i++ {
		snapshot := &api.ZaiSnapshot{
			CapturedAt:          now.Add(time.Duration(i) * time.Hour),
			TimeLimit:           60,
			TimeUnit:            1,
			TimeNumber:          60,
			TimeUsage:           float64(i * 10),
			TimeCurrentValue:    float64(60 - i*10),
			TimeRemaining:       float64(50 - i*10),
			TimePercentage:      100 - i*10,
			TimeUsageDetails:    "{}",
			TokensLimit:         1000000,
			TokensUnit:          1,
			TokensNumber:        1000000,
			TokensUsage:         float64(i * 100000),
			TokensCurrentValue:  float64(1000000 - i*100000),
			TokensRemaining:     float64(900000 - i*100000),
			TokensPercentage:    100 - i*10,
			TokensNextResetTime: &resetTime,
		}
		_, err := s.InsertZaiSnapshot(snapshot)
		if err != nil {
			t.Fatalf("InsertZaiSnapshot[%d]: %v", i, err)
		}
	}

	start := now.Add(-1 * time.Hour)
	end := now.Add(10 * time.Hour)
	results, err := s.QueryZaiRange(start, end, 2)
	if err != nil {
		t.Fatalf("QueryZaiRange with limit: %v", err)
	}
	if len(results) != 2 {
		t.Fatalf("Expected 2 snapshots, got %d", len(results))
	}
	if results[0].TokensNextResetTime == nil {
		t.Fatal("Expected TokensNextResetTime, got nil")
	}
}

func TestZaiStore_CreateCloseZaiCycle_NilNextReset(t *testing.T) {
	t.Parallel()
	s, err := New(":memory:")
	if err != nil {
		t.Fatalf("Failed to create store: %v", err)
	}
	defer s.Close()

	now := time.Now().UTC().Truncate(time.Second)
	id, err := s.CreateZaiCycle("tokens", now, nil)
	if err != nil {
		t.Fatalf("CreateZaiCycle with nil nextReset: %v", err)
	}
	if id <= 0 {
		t.Fatalf("Expected positive ID, got %d", id)
	}

	err = s.UpdateZaiCycle("tokens", 500000, 200000)
	if err != nil {
		t.Fatalf("UpdateZaiCycle: %v", err)
	}

	err = s.CloseZaiCycle("tokens", now.Add(24*time.Hour), 500000, 200000)
	if err != nil {
		t.Fatalf("CloseZaiCycle: %v", err)
	}
}

func TestZaiStore_InsertZaiHourlyUsage(t *testing.T) {
	t.Parallel()
	s, err := New(":memory:")
	if err != nil {
		t.Fatalf("Failed to create store: %v", err)
	}
	defer s.Close()

	now := time.Now().UTC().Truncate(time.Hour)
	hourStr := now.Format("2006-01-02 15:00")
	err = s.InsertZaiHourlyUsage(hourStr, 10, 500, 2, 3, 1)
	if err != nil {
		t.Fatalf("InsertZaiHourlyUsage: %v", err)
	}

	// Query the hourly usage
	results, err := s.QueryZaiHourlyUsage(now.Add(-1*time.Hour), now.Add(1*time.Hour))
	if err != nil {
		t.Fatalf("QueryZaiHourlyUsage: %v", err)
	}
	if len(results) != 1 {
		t.Fatalf("Expected 1 hourly usage, got %d", len(results))
	}
}

func TestZaiStore_QueryLatestZai_FullData(t *testing.T) {
	t.Parallel()
	s, err := New(":memory:")
	if err != nil {
		t.Fatalf("Failed to create store: %v", err)
	}
	defer s.Close()

	now := time.Now().UTC().Truncate(time.Second)
	resetTime := now.Add(24 * time.Hour)

	snap := &api.ZaiSnapshot{
		CapturedAt:          now,
		TimeLimit:           60,
		TimeUnit:            1,
		TimeNumber:          60,
		TimeUsage:           10,
		TimeCurrentValue:    50,
		TimeRemaining:       50,
		TimePercentage:      83,
		TimeUsageDetails:    `{"model1": 5}`,
		TokensLimit:         1000000,
		TokensUnit:          1,
		TokensNumber:        1000000,
		TokensUsage:         100000,
		TokensCurrentValue:  900000,
		TokensRemaining:     900000,
		TokensPercentage:    90,
		TokensNextResetTime: &resetTime,
	}

	_, err = s.InsertZaiSnapshot(snap)
	if err != nil {
		t.Fatalf("InsertZaiSnapshot: %v", err)
	}

	latest, err := s.QueryLatestZai()
	if err != nil {
		t.Fatalf("QueryLatestZai: %v", err)
	}
	if latest == nil {
		t.Fatal("Expected snapshot, got nil")
	}
	if latest.TokensNextResetTime == nil {
		t.Fatal("Expected TokensNextResetTime, got nil")
	}
	if latest.TimeUsageDetails != `{"model1": 5}` {
		t.Fatalf("Expected TimeUsageDetails, got %s", latest.TimeUsageDetails)
	}
}

func TestZaiStore_QueryZaiCycleHistory_WithLimit(t *testing.T) {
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
		_, err := s.CreateZaiCycle("tokens", start, &reset)
		if err != nil {
			t.Fatalf("CreateZaiCycle[%d]: %v", i, err)
		}
		err = s.CloseZaiCycle("tokens", start.Add(24*time.Hour), int64(i*100000), int64(i*50000))
		if err != nil {
			t.Fatalf("CloseZaiCycle[%d]: %v", i, err)
		}
	}

	history, err := s.QueryZaiCycleHistory("tokens", 3)
	if err != nil {
		t.Fatalf("QueryZaiCycleHistory with limit: %v", err)
	}
	if len(history) != 3 {
		t.Fatalf("Expected 3 cycles with limit, got %d", len(history))
	}
}

func TestZaiStore_QueryZaiCyclesSince_FullHistory(t *testing.T) {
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
		_, err := s.CreateZaiCycle("tokens", start, &reset)
		if err != nil {
			t.Fatalf("CreateZaiCycle[%d]: %v", i, err)
		}
		err = s.CloseZaiCycle("tokens", start.Add(24*time.Hour), int64(i*100000), int64(i*50000))
		if err != nil {
			t.Fatalf("CloseZaiCycle[%d]: %v", i, err)
		}
	}

	cycles, err := s.QueryZaiCyclesSince("tokens", now.Add(-1*time.Hour))
	if err != nil {
		t.Fatalf("QueryZaiCyclesSince: %v", err)
	}
	if len(cycles) != 3 {
		t.Fatalf("Expected 3 cycles, got %d", len(cycles))
	}
}
