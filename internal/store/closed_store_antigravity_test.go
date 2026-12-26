package store

import (
	"testing"
	"time"

	"github.com/onllm-dev/onwatch/v2/internal/api"
)

func TestClosedDB_InsertAntigravitySnapshot(t *testing.T) {
	t.Parallel()
	s := closedStore(t)
	_, err := s.InsertAntigravitySnapshot(&api.AntigravitySnapshot{
		CapturedAt: time.Now().UTC(),
		RawJSON:    "{}",
	})
	if err == nil {
		t.Fatal("Expected error from InsertAntigravitySnapshot on closed DB")
	}
}

func TestClosedDB_QueryLatestAntigravity(t *testing.T) {
	t.Parallel()
	s := closedStore(t)
	_, err := s.QueryLatestAntigravity()
	if err == nil {
		t.Fatal("Expected error from QueryLatestAntigravity on closed DB")
	}
}

func TestClosedDB_QueryAntigravityRange(t *testing.T) {
	t.Parallel()
	s := closedStore(t)
	now := time.Now().UTC()
	_, err := s.QueryAntigravityRange(now.Add(-time.Hour), now)
	if err == nil {
		t.Fatal("Expected error from QueryAntigravityRange on closed DB")
	}
}

func TestClosedDB_CreateAntigravityCycle(t *testing.T) {
	t.Parallel()
	s := closedStore(t)
	_, err := s.CreateAntigravityCycle("model-a", time.Now().UTC(), nil)
	if err == nil {
		t.Fatal("Expected error from CreateAntigravityCycle on closed DB")
	}
}

func TestClosedDB_CloseAntigravityCycle(t *testing.T) {
	t.Parallel()
	s := closedStore(t)
	err := s.CloseAntigravityCycle("model-a", time.Now().UTC(), 0.5, 0.1)
	if err == nil {
		t.Fatal("Expected error from CloseAntigravityCycle on closed DB")
	}
}

func TestClosedDB_UpdateAntigravityCycle(t *testing.T) {
	t.Parallel()
	s := closedStore(t)
	err := s.UpdateAntigravityCycle("model-a", 0.5, 0.1)
	if err == nil {
		t.Fatal("Expected error from UpdateAntigravityCycle on closed DB")
	}
}

func TestClosedDB_QueryActiveAntigravityCycle(t *testing.T) {
	t.Parallel()
	s := closedStore(t)
	_, err := s.QueryActiveAntigravityCycle("model-a")
	if err == nil {
		t.Fatal("Expected error from QueryActiveAntigravityCycle on closed DB")
	}
}

func TestClosedDB_QueryAntigravityCycleHistory(t *testing.T) {
	t.Parallel()
	s := closedStore(t)
	_, err := s.QueryAntigravityCycleHistory("model-a")
	if err == nil {
		t.Fatal("Expected error from QueryAntigravityCycleHistory on closed DB")
	}
}

func TestClosedDB_QueryAntigravityUsageSeries(t *testing.T) {
	t.Parallel()
	s := closedStore(t)
	_, err := s.QueryAntigravityUsageSeries("model-a", time.Now().UTC())
	if err == nil {
		t.Fatal("Expected error from QueryAntigravityUsageSeries on closed DB")
	}
}

func TestClosedDB_QueryAntigravityCycleOverview(t *testing.T) {
	t.Parallel()
	s := closedStore(t)
	_, err := s.QueryAntigravityCycleOverview("model-a", 10)
	if err == nil {
		t.Fatal("Expected error from QueryAntigravityCycleOverview on closed DB")
	}
}

func TestClosedDB_QueryAllAntigravityModelIDs(t *testing.T) {
	t.Parallel()
	s := closedStore(t)
	_, err := s.QueryAllAntigravityModelIDs()
	if err == nil {
		t.Fatal("Expected error from QueryAllAntigravityModelIDs on closed DB")
	}
}

func TestClosedDB_QueryAntigravityModelIDsForGroup(t *testing.T) {
	t.Parallel()
	s := closedStore(t)
	_, err := s.QueryAntigravityModelIDsForGroup("group-a")
	if err == nil {
		t.Fatal("Expected error from QueryAntigravityModelIDsForGroup on closed DB")
	}
}

func TestClosedDB_QueryAntigravitySnapshotAtOrBefore(t *testing.T) {
	t.Parallel()
	s := closedStore(t)
	_, err := s.QueryAntigravitySnapshotAtOrBefore(time.Now().UTC())
	if err == nil {
		t.Fatal("Expected error from QueryAntigravitySnapshotAtOrBefore on closed DB")
	}
}

func TestClosedDB_QueryAntigravityHistory(t *testing.T) {
	t.Parallel()
	s := closedStore(t)
	now := time.Now().UTC()
	_, err := s.QueryAntigravityHistory(now.Add(-time.Hour), now)
	if err == nil {
		t.Fatal("Expected error from QueryAntigravityHistory on closed DB")
	}
}
