package store

import (
	"testing"
)

func TestClosedDB_QuerySyntheticCycleOverview(t *testing.T) {
	t.Parallel()
	s := closedStore(t)
	_, err := s.QuerySyntheticCycleOverview("sub", 10)
	if err == nil {
		t.Fatal("Expected error from QuerySyntheticCycleOverview on closed DB")
	}
}

func TestClosedDB_CountBadSyntheticCycles(t *testing.T) {
	t.Parallel()
	s := closedStoreForTest(t)
	_, err := s.countBadSyntheticCycles()
	if err == nil {
		t.Fatal("Expected error from countBadSyntheticCycles on closed DB")
	}
}
