package store

import (
	"testing"
	"time"
)

func TestStore_QueryCycleHistory_WithLimit(t *testing.T) {
	t.Parallel()
	s, err := New(":memory:")
	if err != nil {
		t.Fatalf("Failed to create store: %v", err)
	}
	defer s.Close()

	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

	for i := 0; i < 5; i++ {
		start := base.Add(time.Duration(i) * 24 * time.Hour)
		_, err := s.CreateCycle("subscription", start, start.Add(12*time.Hour))
		if err != nil {
			t.Fatalf("CreateCycle %d: %v", i, err)
		}
		err = s.CloseCycle("subscription", start.Add(6*time.Hour), float64(i*100), float64(i*50))
		if err != nil {
			t.Fatalf("CloseCycle %d: %v", i, err)
		}
	}

	// Without limit
	all, err := s.QueryCycleHistory("subscription")
	if err != nil {
		t.Fatalf("QueryCycleHistory failed: %v", err)
	}
	if len(all) != 5 {
		t.Errorf("Expected 5 cycles, got %d", len(all))
	}

	// With limit
	limited, err := s.QueryCycleHistory("subscription", 3)
	if err != nil {
		t.Fatalf("QueryCycleHistory with limit failed: %v", err)
	}
	if len(limited) != 3 {
		t.Errorf("Expected 3 cycles with limit, got %d", len(limited))
	}
}
