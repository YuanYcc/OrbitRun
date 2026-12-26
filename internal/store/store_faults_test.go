package store

import (
	"testing"
	"time"
)

// droppedTableStore creates a store then drops a specific table to trigger
// secondary error paths (errors that occur after the first SQL succeeds).
func droppedTableStore(t *testing.T, tableToDrop string) *Store {
	t.Helper()
	s, err := New(":memory:")
	if err != nil {
		t.Fatalf("Failed to create store: %v", err)
	}
	_, err = s.db.Exec("DROP TABLE IF EXISTS " + tableToDrop)
	if err != nil {
		t.Fatalf("Failed to drop table %s: %v", tableToDrop, err)
	}
	return s
}

// These trigger errors in the "load quota values" loops that happen
// after the main snapshot query succeeds.

func TestDroppedTable_QueryLatestAnthropic_QuotaValuesError(t *testing.T) {
	t.Parallel()
	s := droppedTableStore(t, "anthropic_quota_values")
	defer s.Close()

	// Insert a snapshot directly (bypassing quota values insert)
	_, err := s.db.Exec(
		`INSERT INTO anthropic_snapshots (captured_at, raw_json, quota_count, account_id) VALUES (?, '{}', 0, ?)`,
		time.Now().UTC().Format(time.RFC3339Nano), s.AnthropicDefaultAccountID(),
	)
	if err != nil {
		t.Fatalf("Direct insert: %v", err)
	}

	_, err = s.QueryLatestAnthropic()
	if err == nil {
		t.Fatal("Expected error when anthropic_quota_values table is missing")
	}
}

func TestDroppedTable_QueryAnthropicRange_QuotaValuesError(t *testing.T) {
	t.Parallel()
	s := droppedTableStore(t, "anthropic_quota_values")
	defer s.Close()

	now := time.Now().UTC()
	_, err := s.db.Exec(
		`INSERT INTO anthropic_snapshots (captured_at, raw_json, quota_count, account_id) VALUES (?, '{}', 0, ?)`,
		now.Format(time.RFC3339Nano), s.AnthropicDefaultAccountID(),
	)
	if err != nil {
		t.Fatalf("Direct insert: %v", err)
	}

	_, err = s.QueryAnthropicRange(now.Add(-time.Hour), now.Add(time.Hour))
	if err == nil {
		t.Fatal("Expected error when anthropic_quota_values table is missing")
	}
}

func TestDroppedTable_QueryLatestCopilot_QuotaValuesError(t *testing.T) {
	t.Parallel()
	s := droppedTableStore(t, "copilot_quota_values")
	defer s.Close()

	_, err := s.db.Exec(
		`INSERT INTO copilot_snapshots (captured_at, quota_count) VALUES (?, 0)`,
		time.Now().UTC().Format(time.RFC3339Nano),
	)
	if err != nil {
		t.Fatalf("Direct insert: %v", err)
	}

	_, err = s.QueryLatestCopilot()
	if err == nil {
		t.Fatal("Expected error when copilot_quota_values table is missing")
	}
}

func TestDroppedTable_QueryCopilotRange_QuotaValuesError(t *testing.T) {
	t.Parallel()
	s := droppedTableStore(t, "copilot_quota_values")
	defer s.Close()

	now := time.Now().UTC()
	_, err := s.db.Exec(
		`INSERT INTO copilot_snapshots (captured_at, quota_count) VALUES (?, 0)`,
		now.Format(time.RFC3339Nano),
	)
	if err != nil {
		t.Fatalf("Direct insert: %v", err)
	}

	_, err = s.QueryCopilotRange(now.Add(-time.Hour), now.Add(time.Hour))
	if err == nil {
		t.Fatal("Expected error when copilot_quota_values table is missing")
	}
}

func TestDroppedTable_QueryLatestCodex_QuotaValuesError(t *testing.T) {
	t.Parallel()
	s := droppedTableStore(t, "codex_quota_values")
	defer s.Close()

	_, err := s.db.Exec(
		`INSERT INTO codex_snapshots (captured_at, quota_count) VALUES (?, 0)`,
		time.Now().UTC().Format(time.RFC3339Nano),
	)
	if err != nil {
		t.Fatalf("Direct insert: %v", err)
	}

	_, err = s.QueryLatestCodex(DefaultCodexAccountID)
	if err == nil {
		t.Fatal("Expected error when codex_quota_values table is missing")
	}
}

func TestDroppedTable_QueryCodexRange_QuotaValuesError(t *testing.T) {
	t.Parallel()
	s := droppedTableStore(t, "codex_quota_values")
	defer s.Close()

	now := time.Now().UTC()
	_, err := s.db.Exec(
		`INSERT INTO codex_snapshots (captured_at, quota_count) VALUES (?, 0)`,
		now.Format(time.RFC3339Nano),
	)
	if err != nil {
		t.Fatalf("Direct insert: %v", err)
	}

	_, err = s.QueryCodexRange(DefaultCodexAccountID, now.Add(-time.Hour), now.Add(time.Hour))
	if err == nil {
		t.Fatal("Expected error when codex_quota_values table is missing")
	}
}

func TestDroppedTable_QueryLatestAntigravity_ModelValuesError(t *testing.T) {
	t.Parallel()
	s := droppedTableStore(t, "antigravity_model_values")
	defer s.Close()

	_, err := s.db.Exec(
		`INSERT INTO antigravity_snapshots (captured_at, model_count) VALUES (?, 0)`,
		time.Now().UTC().Format(time.RFC3339Nano),
	)
	if err != nil {
		t.Fatalf("Direct insert: %v", err)
	}

	_, err = s.QueryLatestAntigravity()
	if err == nil {
		t.Fatal("Expected error when antigravity_model_values table is missing")
	}
}

func TestDroppedTable_QueryAntigravityRange_ModelValuesError(t *testing.T) {
	t.Parallel()
	s := droppedTableStore(t, "antigravity_model_values")
	defer s.Close()

	now := time.Now().UTC()
	_, err := s.db.Exec(
		`INSERT INTO antigravity_snapshots (captured_at, model_count) VALUES (?, 0)`,
		now.Format(time.RFC3339Nano),
	)
	if err != nil {
		t.Fatalf("Direct insert: %v", err)
	}

	_, err = s.QueryAntigravityRange(now.Add(-time.Hour), now.Add(time.Hour))
	if err == nil {
		t.Fatal("Expected error when antigravity_model_values table is missing")
	}
}

func TestDroppedTable_QueryAntigravitySnapshotAtOrBefore_ModelValuesError(t *testing.T) {
	t.Parallel()
	s := droppedTableStore(t, "antigravity_model_values")
	defer s.Close()

	now := time.Now().UTC()
	_, err := s.db.Exec(
		`INSERT INTO antigravity_snapshots (captured_at, model_count) VALUES (?, 0)`,
		now.Format(time.RFC3339Nano),
	)
	if err != nil {
		t.Fatalf("Direct insert: %v", err)
	}

	_, err = s.QueryAntigravitySnapshotAtOrBefore(now.Add(time.Hour))
	if err == nil {
		t.Fatal("Expected error when antigravity_model_values table is missing")
	}
}

// closedStore returns a Store whose underlying DB connection is closed,
// so every SQL call returns an error. This lets us exercise error-handling
// branches that are unreachable with a healthy database.
func closedStore(t *testing.T) *Store {
	t.Helper()
	s, err := New(":memory:")
	if err != nil {
		t.Fatalf("Failed to create store: %v", err)
	}
	s.db.Close()
	return s
}

func closedStoreForTest(t *testing.T) *Store {
	t.Helper()
	s, err := New(":memory:")
	if err != nil {
		t.Fatalf("Failed to create store: %v", err)
	}
	s.db.Close()
	return s
}
