package store

import (
	"testing"
	"time"
)

func TestStore_QuerySessionHistory_AllProviders(t *testing.T) {
	t.Parallel()
	s, err := New(":memory:")
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer s.Close()

	now := time.Now().UTC()
	err = s.CreateSession("s1", now, 60, "synthetic")
	if err != nil {
		t.Fatalf("CreateSession failed: %v", err)
	}
	err = s.CreateSession("s2", now.Add(time.Minute), 60, "zai")
	if err != nil {
		t.Fatalf("CreateSession failed: %v", err)
	}

	// No provider filter
	sessions, err := s.QuerySessionHistory()
	if err != nil {
		t.Fatalf("QuerySessionHistory failed: %v", err)
	}
	if len(sessions) != 2 {
		t.Errorf("Expected 2 sessions (all providers), got %d", len(sessions))
	}
}

func TestStore_CreateSession_EmptyProvider(t *testing.T) {
	t.Parallel()
	s, err := New(":memory:")
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer s.Close()

	err = s.CreateSession("s1", time.Now().UTC(), 60, "")
	if err != nil {
		t.Fatalf("CreateSession with empty provider failed: %v", err)
	}

	// Should default to "synthetic"
	sessions, err := s.QuerySessionHistory("synthetic")
	if err != nil {
		t.Fatalf("QuerySessionHistory failed: %v", err)
	}
	if len(sessions) != 1 {
		t.Errorf("Expected 1 session with default provider, got %d", len(sessions))
	}
}

func TestStore_SessionCRUD(t *testing.T) {
	t.Parallel()
	s, err := New(":memory:")
	if err != nil {
		t.Fatalf("Failed to create store: %v", err)
	}
	defer s.Close()

	now := time.Now().UTC().Truncate(time.Second)

	// Create session with start values
	err = s.CreateSession("sess-1", now, 60, "synthetic", 10.0, 5.0, 2.0)
	if err != nil {
		t.Fatalf("CreateSession: %v", err)
	}

	// Query active session
	session, err := s.QueryActiveSession()
	if err != nil {
		t.Fatalf("QueryActiveSession: %v", err)
	}
	if session == nil {
		t.Fatal("Expected active session, got nil")
	}
	if session.ID != "sess-1" {
		t.Fatalf("Expected session ID sess-1, got %s", session.ID)
	}

	// Update max requests
	err = s.UpdateSessionMaxRequests("sess-1", 20.0, 10.0, 5.0)
	if err != nil {
		t.Fatalf("UpdateSessionMaxRequests: %v", err)
	}

	// Increment snapshot count
	err = s.IncrementSnapshotCount("sess-1")
	if err != nil {
		t.Fatalf("IncrementSnapshotCount: %v", err)
	}

	// Close session
	endTime := now.Add(1 * time.Hour)
	err = s.CloseSession("sess-1", endTime)
	if err != nil {
		t.Fatalf("CloseSession: %v", err)
	}

	// Verify no active session
	session, err = s.QueryActiveSession()
	if err != nil {
		t.Fatalf("QueryActiveSession after close: %v", err)
	}
	if session != nil {
		t.Fatalf("Expected nil active session after close")
	}
}

func TestStore_CloseOrphanedSessions_Multiple(t *testing.T) {
	t.Parallel()
	s, err := New(":memory:")
	if err != nil {
		t.Fatalf("Failed to create store: %v", err)
	}
	defer s.Close()

	now := time.Now().UTC().Truncate(time.Second)

	// Create two sessions, leave them open
	err = s.CreateSession("orphan-1", now, 60, "synthetic")
	if err != nil {
		t.Fatalf("CreateSession: %v", err)
	}
	err = s.CreateSession("orphan-2", now.Add(time.Minute), 60, "anthropic")
	if err != nil {
		t.Fatalf("CreateSession: %v", err)
	}

	count, err := s.CloseOrphanedSessions()
	if err != nil {
		t.Fatalf("CloseOrphanedSessions: %v", err)
	}
	if count != 2 {
		t.Fatalf("Expected 2 orphaned sessions closed, got %d", count)
	}

	// No active sessions now
	session, err := s.QueryActiveSession()
	if err != nil {
		t.Fatalf("QueryActiveSession: %v", err)
	}
	if session != nil {
		t.Fatal("Expected no active session after closing orphans")
	}
}

func TestStore_DeleteAllAuthTokens_Empty(t *testing.T) {
	t.Parallel()
	s, err := New(":memory:")
	if err != nil {
		t.Fatalf("Failed to create store: %v", err)
	}
	defer s.Close()

	err = s.DeleteAllAuthTokens()
	if err != nil {
		t.Fatalf("DeleteAllAuthTokens on empty: %v", err)
	}
}

func TestStore_CleanExpiredAuthTokens_WithData(t *testing.T) {
	t.Parallel()
	s, err := New(":memory:")
	if err != nil {
		t.Fatalf("Failed to create store: %v", err)
	}
	defer s.Close()

	// Insert an expired token
	now := time.Now().UTC()
	s.SaveAuthToken("expired-token", now.Add(-1*time.Hour))
	s.SaveAuthToken("valid-token", now.Add(1*time.Hour))

	err = s.CleanExpiredAuthTokens()
	if err != nil {
		t.Fatalf("CleanExpiredAuthTokens: %v", err)
	}

	// Valid token should still exist
	_, found, err := s.GetAuthTokenExpiry("valid-token")
	if err != nil {
		t.Fatalf("GetAuthTokenExpiry: %v", err)
	}
	if !found {
		t.Fatal("Expected valid token to still exist")
	}

	// Expired token should be gone
	_, found, err = s.GetAuthTokenExpiry("expired-token")
	if err != nil {
		t.Fatalf("GetAuthTokenExpiry: %v", err)
	}
	if found {
		t.Fatal("Expected expired token to be cleaned")
	}
}

func TestStore_GetSetSetting(t *testing.T) {
	t.Parallel()
	s, err := New(":memory:")
	if err != nil {
		t.Fatalf("Failed to create store: %v", err)
	}
	defer s.Close()

	// Get nonexistent setting
	val, err := s.GetSetting("nonexistent")
	if err != nil {
		t.Fatalf("GetSetting: %v", err)
	}
	if val != "" {
		t.Fatalf("Expected empty string for nonexistent setting, got %s", val)
	}

	// Set and get
	err = s.SetSetting("test_key", "test_value")
	if err != nil {
		t.Fatalf("SetSetting: %v", err)
	}
	val, err = s.GetSetting("test_key")
	if err != nil {
		t.Fatalf("GetSetting after set: %v", err)
	}
	if val != "test_value" {
		t.Fatalf("Expected test_value, got %s", val)
	}

	// Overwrite
	err = s.SetSetting("test_key", "new_value")
	if err != nil {
		t.Fatalf("SetSetting overwrite: %v", err)
	}
	val, err = s.GetSetting("test_key")
	if err != nil {
		t.Fatalf("GetSetting after overwrite: %v", err)
	}
	if val != "new_value" {
		t.Fatalf("Expected new_value, got %s", val)
	}
}

func TestStore_UpsertGetUser(t *testing.T) {
	t.Parallel()
	s, err := New(":memory:")
	if err != nil {
		t.Fatalf("Failed to create store: %v", err)
	}
	defer s.Close()

	// Get nonexistent user
	hash, err := s.GetUser("admin")
	if err != nil {
		t.Fatalf("GetUser: %v", err)
	}
	if hash != "" {
		t.Fatalf("Expected empty hash for nonexistent user, got %s", hash)
	}

	// Upsert user
	err = s.UpsertUser("admin", "hashed_password_123")
	if err != nil {
		t.Fatalf("UpsertUser: %v", err)
	}

	hash, err = s.GetUser("admin")
	if err != nil {
		t.Fatalf("GetUser after upsert: %v", err)
	}
	if hash != "hashed_password_123" {
		t.Fatalf("Expected hashed_password_123, got %s", hash)
	}

	// Update password
	err = s.UpsertUser("admin", "new_hash_456")
	if err != nil {
		t.Fatalf("UpsertUser update: %v", err)
	}

	hash, err = s.GetUser("admin")
	if err != nil {
		t.Fatalf("GetUser after update: %v", err)
	}
	if hash != "new_hash_456" {
		t.Fatalf("Expected new_hash_456, got %s", hash)
	}
}
