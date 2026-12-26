package store

import (
	"testing"
	"time"

	"github.com/onllm-dev/onwatch/v2/internal/api"
)

func TestClosedDB_InsertCodexSnapshot(t *testing.T) {
	t.Parallel()
	s := closedStore(t)
	_, err := s.InsertCodexSnapshot(&api.CodexSnapshot{
		CapturedAt: time.Now().UTC(),
		RawJSON:    "{}",
	})
	if err == nil {
		t.Fatal("Expected error from InsertCodexSnapshot on closed DB")
	}
}

func TestClosedDB_QueryLatestCodex(t *testing.T) {
	t.Parallel()
	s := closedStore(t)
	_, err := s.QueryLatestCodex(DefaultCodexAccountID)
	if err == nil {
		t.Fatal("Expected error from QueryLatestCodex on closed DB")
	}
}

func TestClosedDB_QueryCodexRange(t *testing.T) {
	t.Parallel()
	s := closedStore(t)
	now := time.Now().UTC()
	_, err := s.QueryCodexRange(DefaultCodexAccountID, now.Add(-time.Hour), now)
	if err == nil {
		t.Fatal("Expected error from QueryCodexRange on closed DB")
	}
}

func TestClosedDB_CreateCodexCycle(t *testing.T) {
	t.Parallel()
	s := closedStore(t)
	_, err := s.CreateCodexCycle(DefaultCodexAccountID, "five_hour", time.Now().UTC(), nil)
	if err == nil {
		t.Fatal("Expected error from CreateCodexCycle on closed DB")
	}
}

func TestClosedDB_CloseCodexCycle(t *testing.T) {
	t.Parallel()
	s := closedStore(t)
	err := s.CloseCodexCycle(DefaultCodexAccountID, "five_hour", time.Now().UTC(), 0.5, 0.1)
	if err == nil {
		t.Fatal("Expected error from CloseCodexCycle on closed DB")
	}
}

func TestClosedDB_UpdateCodexCycle(t *testing.T) {
	t.Parallel()
	s := closedStore(t)
	err := s.UpdateCodexCycle(DefaultCodexAccountID, "five_hour", 0.5, 0.1)
	if err == nil {
		t.Fatal("Expected error from UpdateCodexCycle on closed DB")
	}
}

func TestClosedDB_QueryActiveCodexCycle(t *testing.T) {
	t.Parallel()
	s := closedStore(t)
	_, err := s.QueryActiveCodexCycle(DefaultCodexAccountID, "five_hour")
	if err == nil {
		t.Fatal("Expected error from QueryActiveCodexCycle on closed DB")
	}
}

func TestClosedDB_QueryCodexCycleHistory(t *testing.T) {
	t.Parallel()
	s := closedStore(t)
	_, err := s.QueryCodexCycleHistory(DefaultCodexAccountID, "five_hour")
	if err == nil {
		t.Fatal("Expected error from QueryCodexCycleHistory on closed DB")
	}
}

func TestClosedDB_QueryCodexCyclesSince(t *testing.T) {
	t.Parallel()
	s := closedStore(t)
	_, err := s.QueryCodexCyclesSince(DefaultCodexAccountID, "five_hour", time.Now().UTC())
	if err == nil {
		t.Fatal("Expected error from QueryCodexCyclesSince on closed DB")
	}
}

func TestClosedDB_QueryCodexUtilizationSeries(t *testing.T) {
	t.Parallel()
	s := closedStore(t)
	_, err := s.QueryCodexUtilizationSeries(DefaultCodexAccountID, "five_hour", time.Now().UTC())
	if err == nil {
		t.Fatal("Expected error from QueryCodexUtilizationSeries on closed DB")
	}
}

func TestClosedDB_QueryCodexCycleOverview(t *testing.T) {
	t.Parallel()
	s := closedStore(t)
	_, err := s.QueryCodexCycleOverview(DefaultCodexAccountID, "sub", 10)
	if err == nil {
		t.Fatal("Expected error from QueryCodexCycleOverview on closed DB")
	}
}

func TestClosedDB_QueryAllCodexQuotaNames(t *testing.T) {
	t.Parallel()
	s := closedStore(t)
	_, err := s.QueryAllCodexQuotaNames()
	if err == nil {
		t.Fatal("Expected error from QueryAllCodexQuotaNames on closed DB")
	}
}

func TestClosedDB_UpdateCodexCycleResetsAt(t *testing.T) {
	t.Parallel()
	s := closedStore(t)
	now := time.Now().UTC()
	err := s.UpdateCodexCycleResetsAt(DefaultCodexAccountID, "five_hour", &now)
	if err == nil {
		t.Fatal("Expected error from UpdateCodexCycleResetsAt on closed DB")
	}
}
