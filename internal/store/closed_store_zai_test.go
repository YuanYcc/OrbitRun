package store

import (
	"testing"
	"time"

	"github.com/onllm-dev/onwatch/v2/internal/api"
)

func TestClosedDB_InsertZaiSnapshot(t *testing.T) {
	t.Parallel()
	s := closedStore(t)
	_, err := s.InsertZaiSnapshot(&api.ZaiSnapshot{
		CapturedAt: time.Now().UTC(),
	})
	if err == nil {
		t.Fatal("Expected error from InsertZaiSnapshot on closed DB")
	}
}

func TestClosedDB_QueryLatestZai(t *testing.T) {
	t.Parallel()
	s := closedStore(t)
	_, err := s.QueryLatestZai()
	if err == nil {
		t.Fatal("Expected error from QueryLatestZai on closed DB")
	}
}

func TestClosedDB_QueryZaiRange(t *testing.T) {
	t.Parallel()
	s := closedStore(t)
	now := time.Now().UTC()
	_, err := s.QueryZaiRange(now.Add(-time.Hour), now)
	if err == nil {
		t.Fatal("Expected error from QueryZaiRange on closed DB")
	}
}

func TestClosedDB_CreateZaiCycle(t *testing.T) {
	t.Parallel()
	s := closedStore(t)
	_, err := s.CreateZaiCycle("tokens", time.Now().UTC(), nil)
	if err == nil {
		t.Fatal("Expected error from CreateZaiCycle on closed DB")
	}
}

func TestClosedDB_CloseZaiCycle(t *testing.T) {
	t.Parallel()
	s := closedStore(t)
	err := s.CloseZaiCycle("tokens", time.Now().UTC(), 500000, 200000)
	if err == nil {
		t.Fatal("Expected error from CloseZaiCycle on closed DB")
	}
}

func TestClosedDB_UpdateZaiCycle(t *testing.T) {
	t.Parallel()
	s := closedStore(t)
	err := s.UpdateZaiCycle("tokens", 500000, 200000)
	if err == nil {
		t.Fatal("Expected error from UpdateZaiCycle on closed DB")
	}
}

func TestClosedDB_QueryActiveZaiCycle(t *testing.T) {
	t.Parallel()
	s := closedStore(t)
	_, err := s.QueryActiveZaiCycle("tokens")
	if err == nil {
		t.Fatal("Expected error from QueryActiveZaiCycle on closed DB")
	}
}

func TestClosedDB_InsertZaiHourlyUsage(t *testing.T) {
	t.Parallel()
	s := closedStore(t)
	err := s.InsertZaiHourlyUsage("2026-03-04 12:00", 10, 500, 2, 3, 1)
	if err == nil {
		t.Fatal("Expected error from InsertZaiHourlyUsage on closed DB")
	}
}

func TestClosedDB_QueryZaiHourlyUsage(t *testing.T) {
	t.Parallel()
	s := closedStore(t)
	now := time.Now().UTC()
	_, err := s.QueryZaiHourlyUsage(now.Add(-time.Hour), now)
	if err == nil {
		t.Fatal("Expected error from QueryZaiHourlyUsage on closed DB")
	}
}

func TestClosedDB_QueryZaiCycleHistory(t *testing.T) {
	t.Parallel()
	s := closedStore(t)
	_, err := s.QueryZaiCycleHistory("tokens")
	if err == nil {
		t.Fatal("Expected error from QueryZaiCycleHistory on closed DB")
	}
}

func TestClosedDB_QueryZaiCycleOverview(t *testing.T) {
	t.Parallel()
	s := closedStore(t)
	_, err := s.QueryZaiCycleOverview("tokens", 10)
	if err == nil {
		t.Fatal("Expected error from QueryZaiCycleOverview on closed DB")
	}
}

func TestClosedDB_QueryZaiCyclesSince(t *testing.T) {
	t.Parallel()
	s := closedStore(t)
	_, err := s.QueryZaiCyclesSince("tokens", time.Now().UTC())
	if err == nil {
		t.Fatal("Expected error from QueryZaiCyclesSince on closed DB")
	}
}

func TestClosedDB_CountBadZaiCycles(t *testing.T) {
	t.Parallel()
	s := closedStoreForTest(t)
	_, err := s.countBadZaiCycles()
	if err == nil {
		t.Fatal("Expected error from countBadZaiCycles on closed DB")
	}
}
