package store

import (
	"testing"
	"time"

	"github.com/onllm-dev/onwatch/v2/internal/api"
)

func TestClosedDB_InsertCopilotSnapshot(t *testing.T) {
	t.Parallel()
	s := closedStore(t)
	_, err := s.InsertCopilotSnapshot(&api.CopilotSnapshot{
		CapturedAt: time.Now().UTC(),
		RawJSON:    "{}",
	})
	if err == nil {
		t.Fatal("Expected error from InsertCopilotSnapshot on closed DB")
	}
}

func TestClosedDB_QueryLatestCopilot(t *testing.T) {
	t.Parallel()
	s := closedStore(t)
	_, err := s.QueryLatestCopilot()
	if err == nil {
		t.Fatal("Expected error from QueryLatestCopilot on closed DB")
	}
}

func TestClosedDB_QueryCopilotRange(t *testing.T) {
	t.Parallel()
	s := closedStore(t)
	now := time.Now().UTC()
	_, err := s.QueryCopilotRange(now.Add(-time.Hour), now)
	if err == nil {
		t.Fatal("Expected error from QueryCopilotRange on closed DB")
	}
}

func TestClosedDB_CreateCopilotCycle(t *testing.T) {
	t.Parallel()
	s := closedStore(t)
	_, err := s.CreateCopilotCycle("premium_interactions", time.Now().UTC(), nil)
	if err == nil {
		t.Fatal("Expected error from CreateCopilotCycle on closed DB")
	}
}

func TestClosedDB_CloseCopilotCycle(t *testing.T) {
	t.Parallel()
	s := closedStore(t)
	err := s.CloseCopilotCycle("premium_interactions", time.Now().UTC(), 500, 100)
	if err == nil {
		t.Fatal("Expected error from CloseCopilotCycle on closed DB")
	}
}

func TestClosedDB_UpdateCopilotCycle(t *testing.T) {
	t.Parallel()
	s := closedStore(t)
	err := s.UpdateCopilotCycle("premium_interactions", 500, 100)
	if err == nil {
		t.Fatal("Expected error from UpdateCopilotCycle on closed DB")
	}
}

func TestClosedDB_QueryActiveCopilotCycle(t *testing.T) {
	t.Parallel()
	s := closedStore(t)
	_, err := s.QueryActiveCopilotCycle("premium_interactions")
	if err == nil {
		t.Fatal("Expected error from QueryActiveCopilotCycle on closed DB")
	}
}

func TestClosedDB_QueryCopilotCycleHistory(t *testing.T) {
	t.Parallel()
	s := closedStore(t)
	_, err := s.QueryCopilotCycleHistory("premium_interactions")
	if err == nil {
		t.Fatal("Expected error from QueryCopilotCycleHistory on closed DB")
	}
}

func TestClosedDB_QueryCopilotCyclesSince(t *testing.T) {
	t.Parallel()
	s := closedStore(t)
	_, err := s.QueryCopilotCyclesSince("premium_interactions", time.Now().UTC())
	if err == nil {
		t.Fatal("Expected error from QueryCopilotCyclesSince on closed DB")
	}
}

func TestClosedDB_QueryCopilotUsageSeries(t *testing.T) {
	t.Parallel()
	s := closedStore(t)
	_, err := s.QueryCopilotUsageSeries("premium_interactions", time.Now().UTC())
	if err == nil {
		t.Fatal("Expected error from QueryCopilotUsageSeries on closed DB")
	}
}

func TestClosedDB_QueryCopilotCycleOverview(t *testing.T) {
	t.Parallel()
	s := closedStore(t)
	_, err := s.QueryCopilotCycleOverview("sub", 10)
	if err == nil {
		t.Fatal("Expected error from QueryCopilotCycleOverview on closed DB")
	}
}

func TestClosedDB_QueryAllCopilotQuotaNames(t *testing.T) {
	t.Parallel()
	s := closedStore(t)
	_, err := s.QueryAllCopilotQuotaNames()
	if err == nil {
		t.Fatal("Expected error from QueryAllCopilotQuotaNames on closed DB")
	}
}

func TestClosedDB_CountBadCopilotCycles(t *testing.T) {
	t.Parallel()
	s := closedStoreForTest(t)
	_, err := s.countBadCopilotCycles()
	if err == nil {
		t.Fatal("Expected error from countBadCopilotCycles on closed DB")
	}
}
