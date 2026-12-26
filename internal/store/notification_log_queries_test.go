package store

import (
	"testing"
)

func TestStore_UpsertNotificationLog_EmptyProvider(t *testing.T) {
	t.Parallel()
	s, err := New(":memory:")
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer s.Close()

	err = s.UpsertNotificationLog("", "five_hour", "warning", 80.0)
	if err != nil {
		t.Fatalf("UpsertNotificationLog failed: %v", err)
	}

	// Should default to "legacy"
	sentAt, util, err := s.GetLastNotification("", "five_hour", "warning")
	if err != nil {
		t.Fatalf("GetLastNotification failed: %v", err)
	}
	if sentAt.IsZero() {
		t.Error("Expected non-zero sentAt")
	}
	if util != 80.0 {
		t.Errorf("util = %v, want 80.0", util)
	}
}

func TestStore_ClearNotificationLog_EmptyProvider(t *testing.T) {
	t.Parallel()
	s, err := New(":memory:")
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer s.Close()

	err = s.UpsertNotificationLog("", "five_hour", "warning", 80.0)
	if err != nil {
		t.Fatalf("UpsertNotificationLog failed: %v", err)
	}

	err = s.ClearNotificationLog("", "five_hour")
	if err != nil {
		t.Fatalf("ClearNotificationLog failed: %v", err)
	}

	sentAt, _, err := s.GetLastNotification("", "five_hour", "warning")
	if err != nil {
		t.Fatalf("GetLastNotification failed: %v", err)
	}
	if !sentAt.IsZero() {
		t.Errorf("Expected zero sentAt after clear, got %v", sentAt)
	}
}

func TestStore_GetLastNotification(t *testing.T) {
	t.Parallel()
	s, err := New(":memory:")
	if err != nil {
		t.Fatalf("Failed to create store: %v", err)
	}
	defer s.Close()

	// No notification - GetLastNotification returns (time.Time, float64, error)
	// When no entry exists, the time will be zero
	sentAt, _, err := s.GetLastNotification("anthropic", "five_hour", "threshold")
	if err != nil {
		t.Fatalf("GetLastNotification: %v", err)
	}
	if !sentAt.IsZero() {
		t.Fatal("Expected zero time for no notification")
	}

	// Upsert and check
	err = s.UpsertNotificationLog("anthropic", "five_hour", "threshold", 0.8)
	if err != nil {
		t.Fatalf("UpsertNotificationLog: %v", err)
	}

	sentAt, util, err := s.GetLastNotification("anthropic", "five_hour", "threshold")
	if err != nil {
		t.Fatalf("GetLastNotification after upsert: %v", err)
	}
	if sentAt.IsZero() {
		t.Fatal("Expected non-zero sent time")
	}
	if util != 0.8 {
		t.Fatalf("Expected utilization 0.8, got %f", util)
	}
}
