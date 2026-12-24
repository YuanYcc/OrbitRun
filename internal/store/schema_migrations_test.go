package store

import (
	"database/sql"
	"testing"
	"time"

	"github.com/onllm-dev/onwatch/v2/internal/api"
)

func TestStore_RecalculateAnthropicCycle_WithBoundaries(t *testing.T) {
	t.Parallel()
	s, err := New(":memory:")
	if err != nil {
		t.Fatalf("Failed to create store: %v", err)
	}
	defer s.Close()

	logger := testLogger()

	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	badEnd := base.Add(12 * time.Hour)

	// Insert snapshots with a clear reset boundary at +6h (resets_at changes)
	r1 := base.Add(5 * time.Hour)
	r2 := base.Add(11 * time.Hour) // Different resets_at => boundary

	for i := 0; i < 4; i++ {
		var rat *time.Time
		if i < 2 {
			rat = &r1
		} else {
			rat = &r2
		}
		snapshot := &api.AnthropicSnapshot{
			CapturedAt: base.Add(time.Duration(i) * 2 * time.Hour),
			RawJSON:    "{}",
			Quotas: []api.AnthropicQuota{
				{Name: "five_hour", Utilization: float64(i%2+1) * 20, ResetsAt: rat},
			},
		}
		_, err := s.InsertAnthropicSnapshot(snapshot)
		if err != nil {
			t.Fatalf("InsertAnthropicSnapshot failed: %v", err)
		}
	}

	// Create bad cycle in the DB
	resetsAt := base.Add(5 * time.Hour)
	cycleID, err := s.CreateAnthropicCycle("five_hour", base, &resetsAt)
	if err != nil {
		t.Fatalf("CreateAnthropicCycle failed: %v", err)
	}
	err = s.CloseAnthropicCycle("five_hour", badEnd, 40, 20)
	if err != nil {
		t.Fatalf("CloseAnthropicCycle failed: %v", err)
	}

	cycle := &AnthropicResetCycle{
		ID:         cycleID,
		QuotaName:  "five_hour",
		CycleStart: base,
		CycleEnd:   &badEnd,
	}

	fixed, created, snapshotCount, err := s.recalculateAnthropicCycle(cycle, "five_hour", logger)
	if err != nil {
		t.Fatalf("recalculateAnthropicCycle failed: %v", err)
	}
	if !fixed {
		t.Error("Expected cycle to be fixed")
	}
	if created < 2 {
		t.Errorf("Expected at least 2 sub-cycles created, got %d", created)
	}
	if snapshotCount != 4 {
		t.Errorf("Expected 4 snapshots used, got %d", snapshotCount)
	}

	// Verify the original bad cycle was replaced
	history, err := s.QueryAnthropicCycleHistory("five_hour")
	if err != nil {
		t.Fatalf("QueryAnthropicCycleHistory failed: %v", err)
	}
	// Should have at least 2 sub-cycles replacing the 1 bad cycle
	if len(history) < 2 {
		t.Errorf("Expected at least 2 cycles in history after fix, got %d", len(history))
	}
}

func TestStore_MigrateAnthropicSessions_IdleGap(t *testing.T) {
	t.Parallel()
	tmpFile := t.TempDir() + "/migrate_anthropic_idle.db"
	s, err := New(tmpFile)
	if err != nil {
		t.Fatalf("Failed to create store: %v", err)
	}
	defer s.Close()

	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	resetsAt := base.Add(5 * time.Hour)

	// First session: changing values
	for i := 0; i < 3; i++ {
		snapshot := &api.AnthropicSnapshot{
			CapturedAt: base.Add(time.Duration(i) * time.Minute),
			RawJSON:    "{}",
			Quotas: []api.AnthropicQuota{
				{Name: "five_hour", Utilization: float64(i) * 10, ResetsAt: &resetsAt},
			},
		}
		_, err := s.InsertAnthropicSnapshot(snapshot)
		if err != nil {
			t.Fatalf("InsertAnthropicSnapshot failed: %v", err)
		}
	}

	// Idle gap: same values for a long time
	for i := 0; i < 3; i++ {
		snapshot := &api.AnthropicSnapshot{
			CapturedAt: base.Add(2*time.Hour + time.Duration(i)*time.Minute),
			RawJSON:    "{}",
			Quotas: []api.AnthropicQuota{
				{Name: "five_hour", Utilization: 20, ResetsAt: &resetsAt},
			},
		}
		_, err := s.InsertAnthropicSnapshot(snapshot)
		if err != nil {
			t.Fatalf("InsertAnthropicSnapshot failed: %v", err)
		}
	}

	// Second session: values change again
	for i := 0; i < 3; i++ {
		snapshot := &api.AnthropicSnapshot{
			CapturedAt: base.Add(3*time.Hour + time.Duration(i)*time.Minute),
			RawJSON:    "{}",
			Quotas: []api.AnthropicQuota{
				{Name: "five_hour", Utilization: float64(30 + i*10), ResetsAt: &resetsAt},
			},
		}
		_, err := s.InsertAnthropicSnapshot(snapshot)
		if err != nil {
			t.Fatalf("InsertAnthropicSnapshot failed: %v", err)
		}
	}

	err = s.MigrateSessionsToUsageBased(5 * time.Minute)
	if err != nil {
		t.Fatalf("MigrateSessionsToUsageBased failed: %v", err)
	}

	sessions, err := s.QuerySessionHistory("anthropic")
	if err != nil {
		t.Fatalf("QuerySessionHistory failed: %v", err)
	}
	if len(sessions) < 2 {
		t.Errorf("Expected at least 2 anthropic sessions with idle gap, got %d", len(sessions))
	}
}

// Create a store with the OLD notification_log schema (without provider column),
// then verify the migration runs correctly.

func TestMigrateNotificationLogProviderScope(t *testing.T) {
	t.Parallel()
	dbPath := t.TempDir() + "/migrate_notif.db"

	// Create DB with old schema (notification_log WITHOUT provider column)
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatalf("Failed to open db: %v", err)
	}
	db.SetMaxOpenConns(2)
	db.SetMaxIdleConns(1)
	for _, pragma := range []string{
		"PRAGMA journal_mode=WAL;",
		"PRAGMA synchronous=NORMAL;",
		"PRAGMA foreign_keys=ON;",
		"PRAGMA busy_timeout=5000;",
	} {
		db.Exec(pragma)
	}

	// Create the old notification_log schema (without provider column)
	_, err = db.Exec(`
		CREATE TABLE notification_log (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			quota_key TEXT NOT NULL,
			notification_type TEXT NOT NULL,
			sent_at TEXT NOT NULL,
			utilization REAL,
			UNIQUE(quota_key, notification_type)
		)
	`)
	if err != nil {
		t.Fatalf("Failed to create old notification_log: %v", err)
	}

	// Insert old-format data
	_, err = db.Exec(
		`INSERT INTO notification_log (quota_key, notification_type, sent_at, utilization) VALUES ('five_hour', 'threshold', ?, 0.8)`,
		time.Now().UTC().Format(time.RFC3339Nano),
	)
	if err != nil {
		t.Fatalf("Failed to insert old notification: %v", err)
	}

	// Also create other required tables that New() expects (minimum schema)
	_, err = db.Exec(`
		CREATE TABLE IF NOT EXISTS schema_version (version INTEGER NOT NULL);
		CREATE TABLE IF NOT EXISTS settings (key TEXT PRIMARY KEY, value TEXT NOT NULL);
		CREATE TABLE IF NOT EXISTS auth_tokens (token TEXT PRIMARY KEY, expires_at TEXT NOT NULL);
		CREATE TABLE IF NOT EXISTS users (username TEXT PRIMARY KEY, password_hash TEXT NOT NULL, updated_at TEXT NOT NULL);
		CREATE TABLE IF NOT EXISTS push_subscriptions (id INTEGER PRIMARY KEY AUTOINCREMENT, endpoint TEXT NOT NULL UNIQUE, p256dh TEXT NOT NULL, auth TEXT NOT NULL, created_at TEXT NOT NULL);
	`)
	if err != nil {
		t.Fatalf("Failed to create supporting tables: %v", err)
	}

	db.Close()

	// Now open with New() which should run migration
	s, err := New(dbPath)
	if err != nil {
		t.Fatalf("New() failed: %v", err)
	}
	defer s.Close()

	// Verify migration happened: check notification_log now has provider column
	hasProvider, err := s.tableHasColumn("notification_log", "provider")
	if err != nil {
		t.Fatalf("tableHasColumn: %v", err)
	}
	if !hasProvider {
		t.Fatal("Expected notification_log to have provider column after migration")
	}

	// Verify migrated data
	sentAt, util, err := s.GetLastNotification("legacy", "five_hour", "threshold")
	if err != nil {
		t.Fatalf("GetLastNotification: %v", err)
	}
	if sentAt.IsZero() {
		t.Fatal("Expected migrated notification data")
	}
	if util != 0.8 {
		t.Fatalf("Expected utilization 0.8, got %f", util)
	}
}

func TestStore_MigrateNotificationLogProviderScope_OldSchema(t *testing.T) {
	t.Parallel()
	s, err := New(":memory:")
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer s.Close()

	// Drop the modern notification_log (which has provider column) and recreate
	// the OLD schema without the provider column to exercise the migration path.
	if _, err := s.db.Exec(`DROP TABLE notification_log`); err != nil {
		t.Fatalf("drop notification_log: %v", err)
	}
	if _, err := s.db.Exec(`
		CREATE TABLE notification_log (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			quota_key TEXT NOT NULL,
			notification_type TEXT NOT NULL,
			sent_at TEXT NOT NULL,
			utilization REAL,
			UNIQUE(quota_key, notification_type)
		)
	`); err != nil {
		t.Fatalf("create old notification_log: %v", err)
	}

	// Insert a row into the old table to verify data migration
	if _, err := s.db.Exec(`
		INSERT INTO notification_log (quota_key, notification_type, sent_at, utilization)
		VALUES ('five_hour', 'warning', '2026-01-01T00:00:00Z', 80.0)
	`); err != nil {
		t.Fatalf("insert old row: %v", err)
	}

	// Run migration
	if err := s.migrateNotificationLogProviderScope(); err != nil {
		t.Fatalf("migrateNotificationLogProviderScope: %v", err)
	}

	// Verify the new table has provider column with 'legacy' value
	var provider, quotaKey string
	err = s.db.QueryRow(
		`SELECT provider, quota_key FROM notification_log WHERE quota_key = 'five_hour'`,
	).Scan(&provider, &quotaKey)
	if err != nil {
		t.Fatalf("query migrated row: %v", err)
	}
	if provider != "legacy" {
		t.Errorf("Expected provider 'legacy', got %q", provider)
	}

	// Calling again should be a no-op (provider column now exists)
	if err := s.migrateNotificationLogProviderScope(); err != nil {
		t.Fatalf("second migrateNotificationLogProviderScope: %v", err)
	}
}

func TestStore_MigrateSessionsToUsageBased_AnthropicIdleTimeout(t *testing.T) {
	t.Parallel()
	tmpFile := t.TempDir() + "/migrate_anthropic_idle.db"
	s, err := New(tmpFile)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer s.Close()

	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	resetsAt := base.Add(5 * time.Hour)

	// Insert Anthropic snapshots: active period, then idle gap, then new activity
	// First batch: changing values (creates a session)
	for i := 0; i < 3; i++ {
		snapshot := &api.AnthropicSnapshot{
			CapturedAt: base.Add(time.Duration(i) * time.Minute),
			RawJSON:    "{}",
			Quotas: []api.AnthropicQuota{
				{Name: "five_hour", Utilization: float64(i) * 10, ResetsAt: &resetsAt},
			},
		}
		_, err := s.InsertAnthropicSnapshot(snapshot)
		if err != nil {
			t.Fatalf("InsertAnthropicSnapshot batch1: %v", err)
		}
	}

	// Gap with no value change (2 hours of same value = idle timeout)
	for i := 0; i < 3; i++ {
		snapshot := &api.AnthropicSnapshot{
			CapturedAt: base.Add(2*time.Hour + time.Duration(i)*time.Minute),
			RawJSON:    "{}",
			Quotas: []api.AnthropicQuota{
				{Name: "five_hour", Utilization: 20, ResetsAt: &resetsAt},
			},
		}
		_, err := s.InsertAnthropicSnapshot(snapshot)
		if err != nil {
			t.Fatalf("InsertAnthropicSnapshot gap: %v", err)
		}
	}

	// New activity after gap
	for i := 0; i < 3; i++ {
		snapshot := &api.AnthropicSnapshot{
			CapturedAt: base.Add(3*time.Hour + time.Duration(i)*time.Minute),
			RawJSON:    "{}",
			Quotas: []api.AnthropicQuota{
				{Name: "five_hour", Utilization: float64(30 + i*10), ResetsAt: &resetsAt},
			},
		}
		_, err := s.InsertAnthropicSnapshot(snapshot)
		if err != nil {
			t.Fatalf("InsertAnthropicSnapshot batch2: %v", err)
		}
	}

	// Short idle timeout to trigger session split
	err = s.MigrateSessionsToUsageBased(5 * time.Minute)
	if err != nil {
		t.Fatalf("MigrateSessionsToUsageBased: %v", err)
	}

	sessions, err := s.QuerySessionHistory("anthropic")
	if err != nil {
		t.Fatalf("QuerySessionHistory: %v", err)
	}
	if len(sessions) < 2 {
		t.Errorf("Expected at least 2 sessions (split by idle), got %d", len(sessions))
	}
}

func TestStore_MigrateSessionsToUsageBased_AnthropicDifferentQuotaCount(t *testing.T) {
	t.Parallel()
	tmpFile := t.TempDir() + "/migrate_anthropic_quotas.db"
	s, err := New(tmpFile)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer s.Close()

	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	resetsAt := base.Add(5 * time.Hour)

	// First snapshot: 1 quota
	snap1 := &api.AnthropicSnapshot{
		CapturedAt: base,
		RawJSON:    "{}",
		Quotas: []api.AnthropicQuota{
			{Name: "five_hour", Utilization: 10, ResetsAt: &resetsAt},
		},
	}
	_, err = s.InsertAnthropicSnapshot(snap1)
	if err != nil {
		t.Fatalf("InsertAnthropicSnapshot: %v", err)
	}

	// Second snapshot: 2 quotas (different count triggers `changed = true`)
	snap2 := &api.AnthropicSnapshot{
		CapturedAt: base.Add(1 * time.Minute),
		RawJSON:    "{}",
		Quotas: []api.AnthropicQuota{
			{Name: "five_hour", Utilization: 10, ResetsAt: &resetsAt},
			{Name: "seven_day", Utilization: 5, ResetsAt: &resetsAt},
		},
	}
	_, err = s.InsertAnthropicSnapshot(snap2)
	if err != nil {
		t.Fatalf("InsertAnthropicSnapshot: %v", err)
	}

	// Third snapshot: same 2 quotas, same values (no change, covers snapshotCount++ else branch)
	snap3 := &api.AnthropicSnapshot{
		CapturedAt: base.Add(2 * time.Minute),
		RawJSON:    "{}",
		Quotas: []api.AnthropicQuota{
			{Name: "five_hour", Utilization: 10, ResetsAt: &resetsAt},
			{Name: "seven_day", Utilization: 5, ResetsAt: &resetsAt},
		},
	}
	_, err = s.InsertAnthropicSnapshot(snap3)
	if err != nil {
		t.Fatalf("InsertAnthropicSnapshot: %v", err)
	}

	err = s.MigrateSessionsToUsageBased(30 * time.Minute)
	if err != nil {
		t.Fatalf("MigrateSessionsToUsageBased: %v", err)
	}

	sessions, err := s.QuerySessionHistory("anthropic")
	if err != nil {
		t.Fatalf("QuerySessionHistory: %v", err)
	}
	if len(sessions) == 0 {
		t.Error("Expected at least 1 session from different quota count change")
	}
}

func TestStore_MigrateSchema_AlterTableSuccess(t *testing.T) {
	t.Parallel()
	s, err := New(":memory:")
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer s.Close()

	// Drop sessions table and recreate without provider and start_* columns
	// to exercise the ALTER TABLE success paths in migrateSchema
	if _, err := s.db.Exec(`DROP TABLE sessions`); err != nil {
		t.Fatalf("drop sessions: %v", err)
	}
	if _, err := s.db.Exec(`
		CREATE TABLE sessions (
			id TEXT PRIMARY KEY,
			started_at TEXT NOT NULL,
			ended_at TEXT,
			poll_interval INTEGER NOT NULL,
			max_sub_requests REAL NOT NULL DEFAULT 0,
			max_search_requests REAL NOT NULL DEFAULT 0,
			max_tool_requests REAL NOT NULL DEFAULT 0,
			snapshot_count INTEGER NOT NULL DEFAULT 0
		)
	`); err != nil {
		t.Fatalf("create minimal sessions: %v", err)
	}

	// Drop and recreate quota_snapshots without provider column
	if _, err := s.db.Exec(`DROP TABLE quota_snapshots`); err != nil {
		t.Fatalf("drop quota_snapshots: %v", err)
	}
	if _, err := s.db.Exec(`
		CREATE TABLE quota_snapshots (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			captured_at TEXT NOT NULL,
			sub_limit REAL NOT NULL,
			sub_requests REAL NOT NULL,
			sub_renews_at TEXT NOT NULL,
			search_limit REAL NOT NULL,
			search_requests REAL NOT NULL,
			search_renews_at TEXT NOT NULL,
			tool_limit REAL NOT NULL,
			tool_requests REAL NOT NULL,
			tool_renews_at TEXT NOT NULL
		)
	`); err != nil {
		t.Fatalf("create minimal quota_snapshots: %v", err)
	}

	// Drop and recreate reset_cycles without provider column
	if _, err := s.db.Exec(`DROP TABLE reset_cycles`); err != nil {
		t.Fatalf("drop reset_cycles: %v", err)
	}
	if _, err := s.db.Exec(`
		CREATE TABLE reset_cycles (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			quota_type TEXT NOT NULL,
			cycle_start TEXT NOT NULL,
			cycle_end TEXT,
			renews_at TEXT NOT NULL,
			peak_requests REAL NOT NULL DEFAULT 0,
			total_delta REAL NOT NULL DEFAULT 0
		)
	`); err != nil {
		t.Fatalf("create minimal reset_cycles: %v", err)
	}

	// Drop zai_snapshots and recreate without time_usage_details
	if _, err := s.db.Exec(`DROP TABLE zai_snapshots`); err != nil {
		t.Fatalf("drop zai_snapshots: %v", err)
	}
	if _, err := s.db.Exec(`
		CREATE TABLE zai_snapshots (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			provider TEXT NOT NULL DEFAULT 'zai',
			captured_at TEXT NOT NULL,
			time_limit INTEGER NOT NULL,
			time_unit INTEGER NOT NULL,
			time_number INTEGER NOT NULL,
			time_usage REAL NOT NULL,
			time_current_value REAL NOT NULL,
			time_remaining REAL NOT NULL,
			time_percentage INTEGER NOT NULL,
			tokens_limit INTEGER NOT NULL,
			tokens_unit INTEGER NOT NULL,
			tokens_number INTEGER NOT NULL,
			tokens_usage REAL NOT NULL,
			tokens_current_value REAL NOT NULL,
			tokens_remaining REAL NOT NULL,
			tokens_percentage INTEGER NOT NULL,
			tokens_next_reset TEXT
		)
	`); err != nil {
		t.Fatalf("create minimal zai_snapshots: %v", err)
	}

	// Now call migrateSchema - the ALTER TABLE statements should succeed
	if err := s.migrateSchema(); err != nil {
		t.Fatalf("migrateSchema: %v", err)
	}

	// Verify columns were actually added
	hasProv, err := s.tableHasColumn("sessions", "provider")
	if err != nil {
		t.Fatalf("tableHasColumn: %v", err)
	}
	if !hasProv {
		t.Error("Expected sessions table to have 'provider' column after migration")
	}

	hasStart, err := s.tableHasColumn("sessions", "start_sub_requests")
	if err != nil {
		t.Fatalf("tableHasColumn: %v", err)
	}
	if !hasStart {
		t.Error("Expected sessions table to have 'start_sub_requests' column after migration")
	}

	hasDetails, err := s.tableHasColumn("zai_snapshots", "time_usage_details")
	if err != nil {
		t.Fatalf("tableHasColumn: %v", err)
	}
	if !hasDetails {
		t.Error("Expected zai_snapshots table to have 'time_usage_details' column after migration")
	}
}
