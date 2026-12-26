package store

import (
	"testing"
	"time"

	"github.com/onllm-dev/onwatch/v2/internal/api"
)

func TestClosedDB_InsertSnapshot(t *testing.T) {
	t.Parallel()
	s := closedStore(t)
	now := time.Now().UTC()
	_, err := s.InsertSnapshot(&api.Snapshot{
		CapturedAt: now,
		Sub:        api.QuotaInfo{RenewsAt: now},
		Search:     api.QuotaInfo{RenewsAt: now},
		ToolCall:   api.QuotaInfo{RenewsAt: now},
	})
	if err == nil {
		t.Fatal("Expected error from InsertSnapshot on closed DB")
	}
}

func TestClosedDB_QueryLatest(t *testing.T) {
	t.Parallel()
	s := closedStore(t)
	_, err := s.QueryLatest()
	if err == nil {
		t.Fatal("Expected error from QueryLatest on closed DB")
	}
}

func TestClosedDB_QueryRange(t *testing.T) {
	t.Parallel()
	s := closedStore(t)
	now := time.Now().UTC()
	_, err := s.QueryRange(now.Add(-time.Hour), now)
	if err == nil {
		t.Fatal("Expected error from QueryRange on closed DB")
	}
}

func TestClosedDB_IncrementSnapshotCount(t *testing.T) {
	t.Parallel()
	s := closedStore(t)
	err := s.IncrementSnapshotCount("s1")
	if err == nil {
		t.Fatal("Expected error from IncrementSnapshotCount on closed DB")
	}
}

func TestClosedDB_CreateCycle(t *testing.T) {
	t.Parallel()
	s := closedStore(t)
	_, err := s.CreateCycle("sub", time.Now().UTC(), time.Now().UTC())
	if err == nil {
		t.Fatal("Expected error from CreateCycle on closed DB")
	}
}

func TestClosedDB_CloseCycle(t *testing.T) {
	t.Parallel()
	s := closedStore(t)
	err := s.CloseCycle("sub", time.Now().UTC(), 0.5, 0.1)
	if err == nil {
		t.Fatal("Expected error from CloseCycle on closed DB")
	}
}

func TestClosedDB_UpdateCycle(t *testing.T) {
	t.Parallel()
	s := closedStore(t)
	err := s.UpdateCycle("sub", 0.5, 0.1)
	if err == nil {
		t.Fatal("Expected error from UpdateCycle on closed DB")
	}
}

func TestClosedDB_QueryActiveCycle(t *testing.T) {
	t.Parallel()
	s := closedStore(t)
	_, err := s.QueryActiveCycle("sub")
	if err == nil {
		t.Fatal("Expected error from QueryActiveCycle on closed DB")
	}
}

func TestClosedDB_QueryCycleHistory(t *testing.T) {
	t.Parallel()
	s := closedStore(t)
	_, err := s.QueryCycleHistory("sub")
	if err == nil {
		t.Fatal("Expected error from QueryCycleHistory on closed DB")
	}
}

func TestClosedDB_QueryCyclesSince(t *testing.T) {
	t.Parallel()
	s := closedStore(t)
	_, err := s.QueryCyclesSince("sub", time.Now().UTC())
	if err == nil {
		t.Fatal("Expected error from QueryCyclesSince on closed DB")
	}
}

func TestClosedDB_GetSetting(t *testing.T) {
	t.Parallel()
	s := closedStore(t)
	_, err := s.GetSetting("key")
	if err == nil {
		t.Fatal("Expected error from GetSetting on closed DB")
	}
}

func TestClosedDB_SetSetting(t *testing.T) {
	t.Parallel()
	s := closedStore(t)
	err := s.SetSetting("key", "val")
	if err == nil {
		t.Fatal("Expected error from SetSetting on closed DB")
	}
}

func TestClosedDB_UpsertNotificationLog(t *testing.T) {
	t.Parallel()
	s := closedStore(t)
	err := s.UpsertNotificationLog("anthropic", "five_hour", "threshold", 0.8)
	if err == nil {
		t.Fatal("Expected error from UpsertNotificationLog on closed DB")
	}
}

func TestClosedDB_GetLastNotification(t *testing.T) {
	t.Parallel()
	s := closedStore(t)
	_, _, err := s.GetLastNotification("anthropic", "five_hour", "threshold")
	if err == nil {
		t.Fatal("Expected error from GetLastNotification on closed DB")
	}
}

func TestClosedDB_ClearNotificationLog(t *testing.T) {
	t.Parallel()
	s := closedStore(t)
	err := s.ClearNotificationLog("anthropic", "five_hour")
	if err == nil {
		t.Fatal("Expected error from ClearNotificationLog on closed DB")
	}
}

func TestClosedDB_SavePushSubscription(t *testing.T) {
	t.Parallel()
	s := closedStore(t)
	err := s.SavePushSubscription("https://push.example.com", "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA", "AAAAAAAAAAAAAAAAAAAAAAAAA=")
	if err == nil {
		t.Fatal("Expected error from SavePushSubscription on closed DB")
	}
}

func TestClosedDB_DeletePushSubscription(t *testing.T) {
	t.Parallel()
	s := closedStore(t)
	err := s.DeletePushSubscription("https://push.example.com")
	if err == nil {
		t.Fatal("Expected error from DeletePushSubscription on closed DB")
	}
}

func TestClosedDB_GetPushSubscriptions(t *testing.T) {
	t.Parallel()
	s := closedStore(t)
	_, err := s.GetPushSubscriptions()
	if err == nil {
		t.Fatal("Expected error from GetPushSubscriptions on closed DB")
	}
}

func TestClosedDB_CountBadCycles(t *testing.T) {
	t.Parallel()
	s := closedStoreForTest(t)
	_, err := s.countBadCycles()
	if err == nil {
		t.Fatal("Expected error from countBadCycles on closed DB")
	}
}

func TestClosedDB_RunCycleMigrationIfNeeded(t *testing.T) {
	t.Parallel()
	s := closedStoreForTest(t)
	logger := testLogger()
	_, err := s.RunCycleMigrationIfNeeded(logger)
	if err == nil {
		t.Fatal("Expected error from RunCycleMigrationIfNeeded on closed DB")
	}
}

func TestClosedDB_TableHasColumn(t *testing.T) {
	t.Parallel()
	s := closedStoreForTest(t)
	_, err := s.tableHasColumn("sessions", "provider")
	if err == nil {
		t.Fatal("Expected error from tableHasColumn on closed DB")
	}
}
