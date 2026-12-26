package store

import (
	"testing"
	"time"

	"github.com/onllm-dev/onwatch/v2/internal/api"
)

func TestClosedDB_InsertAnthropicSnapshot(t *testing.T) {
	t.Parallel()
	s := closedStore(t)
	_, err := s.InsertAnthropicSnapshot(&api.AnthropicSnapshot{
		CapturedAt: time.Now().UTC(),
		RawJSON:    "{}",
	})
	if err == nil {
		t.Fatal("Expected error from InsertAnthropicSnapshot on closed DB")
	}
}

func TestClosedDB_QueryLatestAnthropic(t *testing.T) {
	t.Parallel()
	s := closedStore(t)
	_, err := s.QueryLatestAnthropic()
	if err == nil {
		t.Fatal("Expected error from QueryLatestAnthropic on closed DB")
	}
}

func TestClosedDB_QueryAnthropicRange(t *testing.T) {
	t.Parallel()
	s := closedStore(t)
	now := time.Now().UTC()
	_, err := s.QueryAnthropicRange(now.Add(-time.Hour), now)
	if err == nil {
		t.Fatal("Expected error from QueryAnthropicRange on closed DB")
	}
}

func TestClosedDB_CreateAnthropicCycle(t *testing.T) {
	t.Parallel()
	s := closedStore(t)
	_, err := s.CreateAnthropicCycle("five_hour", time.Now().UTC(), nil)
	if err == nil {
		t.Fatal("Expected error from CreateAnthropicCycle on closed DB")
	}
}

func TestClosedDB_CloseAnthropicCycle(t *testing.T) {
	t.Parallel()
	s := closedStore(t)
	err := s.CloseAnthropicCycle("five_hour", time.Now().UTC(), 0.5, 0.1)
	if err == nil {
		t.Fatal("Expected error from CloseAnthropicCycle on closed DB")
	}
}

func TestClosedDB_UpdateAnthropicCycle(t *testing.T) {
	t.Parallel()
	s := closedStore(t)
	err := s.UpdateAnthropicCycle("five_hour", 0.5, 0.1)
	if err == nil {
		t.Fatal("Expected error from UpdateAnthropicCycle on closed DB")
	}
}

func TestClosedDB_QueryActiveAnthropicCycle(t *testing.T) {
	t.Parallel()
	s := closedStore(t)
	_, err := s.QueryActiveAnthropicCycle("five_hour")
	if err == nil {
		t.Fatal("Expected error from QueryActiveAnthropicCycle on closed DB")
	}
}

func TestClosedDB_QueryAnthropicCycleHistory(t *testing.T) {
	t.Parallel()
	s := closedStore(t)
	_, err := s.QueryAnthropicCycleHistory("five_hour")
	if err == nil {
		t.Fatal("Expected error from QueryAnthropicCycleHistory on closed DB")
	}
}

func TestClosedDB_QueryAnthropicCyclesSince(t *testing.T) {
	t.Parallel()
	s := closedStore(t)
	_, err := s.QueryAnthropicCyclesSince("five_hour", time.Now().UTC())
	if err == nil {
		t.Fatal("Expected error from QueryAnthropicCyclesSince on closed DB")
	}
}

func TestClosedDB_QueryAnthropicUtilizationSeries(t *testing.T) {
	t.Parallel()
	s := closedStore(t)
	_, err := s.QueryAnthropicUtilizationSeries("five_hour", time.Now().UTC())
	if err == nil {
		t.Fatal("Expected error from QueryAnthropicUtilizationSeries on closed DB")
	}
}

func TestClosedDB_QueryAnthropicCycleOverview(t *testing.T) {
	t.Parallel()
	s := closedStore(t)
	_, err := s.QueryAnthropicCycleOverview("sub", 10)
	if err == nil {
		t.Fatal("Expected error from QueryAnthropicCycleOverview on closed DB")
	}
}

func TestClosedDB_QueryAllAnthropicQuotaNames(t *testing.T) {
	t.Parallel()
	s := closedStore(t)
	_, err := s.QueryAllAnthropicQuotaNames()
	if err == nil {
		t.Fatal("Expected error from QueryAllAnthropicQuotaNames on closed DB")
	}
}

func TestClosedDB_CountBadAnthropicCycles(t *testing.T) {
	t.Parallel()
	s := closedStoreForTest(t)
	_, err := s.countBadAnthropicCycles()
	if err == nil {
		t.Fatal("Expected error from countBadAnthropicCycles on closed DB")
	}
}
