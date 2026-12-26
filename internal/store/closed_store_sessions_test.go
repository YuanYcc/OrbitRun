package store

import (
	"testing"
	"time"
)

func TestClosedDB_CreateSession(t *testing.T) {
	t.Parallel()
	s := closedStore(t)
	err := s.CreateSession("s1", time.Now().UTC(), 60, "synthetic")
	if err == nil {
		t.Fatal("Expected error from CreateSession on closed DB")
	}
}

func TestClosedDB_CloseOrphanedSessions(t *testing.T) {
	t.Parallel()
	s := closedStore(t)
	_, err := s.CloseOrphanedSessions()
	if err == nil {
		t.Fatal("Expected error from CloseOrphanedSessions on closed DB")
	}
}

func TestClosedDB_CloseSession(t *testing.T) {
	t.Parallel()
	s := closedStore(t)
	err := s.CloseSession("s1", time.Now().UTC())
	if err == nil {
		t.Fatal("Expected error from CloseSession on closed DB")
	}
}

func TestClosedDB_UpdateSessionMaxRequests(t *testing.T) {
	t.Parallel()
	s := closedStore(t)
	err := s.UpdateSessionMaxRequests("s1", 1.0, 1.0, 1.0)
	if err == nil {
		t.Fatal("Expected error from UpdateSessionMaxRequests on closed DB")
	}
}

func TestClosedDB_QueryActiveSession(t *testing.T) {
	t.Parallel()
	s := closedStore(t)
	_, err := s.QueryActiveSession()
	if err == nil {
		t.Fatal("Expected error from QueryActiveSession on closed DB")
	}
}

func TestClosedDB_QuerySessionHistory(t *testing.T) {
	t.Parallel()
	s := closedStore(t)
	_, err := s.QuerySessionHistory("synthetic")
	if err == nil {
		t.Fatal("Expected error from QuerySessionHistory on closed DB")
	}
}

func TestClosedDB_SaveAuthToken(t *testing.T) {
	t.Parallel()
	s := closedStore(t)
	err := s.SaveAuthToken("token", time.Now().UTC())
	if err == nil {
		t.Fatal("Expected error from SaveAuthToken on closed DB")
	}
}

func TestClosedDB_GetAuthTokenExpiry(t *testing.T) {
	t.Parallel()
	s := closedStore(t)
	_, _, err := s.GetAuthTokenExpiry("token")
	if err == nil {
		t.Fatal("Expected error from GetAuthTokenExpiry on closed DB")
	}
}

func TestClosedDB_DeleteAuthToken(t *testing.T) {
	t.Parallel()
	s := closedStore(t)
	err := s.DeleteAuthToken("token")
	if err == nil {
		t.Fatal("Expected error from DeleteAuthToken on closed DB")
	}
}

func TestClosedDB_CleanExpiredAuthTokens(t *testing.T) {
	t.Parallel()
	s := closedStore(t)
	err := s.CleanExpiredAuthTokens()
	if err == nil {
		t.Fatal("Expected error from CleanExpiredAuthTokens on closed DB")
	}
}

func TestClosedDB_GetUser(t *testing.T) {
	t.Parallel()
	s := closedStore(t)
	_, err := s.GetUser("admin")
	if err == nil {
		t.Fatal("Expected error from GetUser on closed DB")
	}
}

func TestClosedDB_UpsertUser(t *testing.T) {
	t.Parallel()
	s := closedStore(t)
	err := s.UpsertUser("admin", "hash")
	if err == nil {
		t.Fatal("Expected error from UpsertUser on closed DB")
	}
}

func TestClosedDB_DeleteAllAuthTokens(t *testing.T) {
	t.Parallel()
	s := closedStore(t)
	err := s.DeleteAllAuthTokens()
	if err == nil {
		t.Fatal("Expected error from DeleteAllAuthTokens on closed DB")
	}
}

func TestClosedDB_MigrateSessionsToUsageBased(t *testing.T) {
	t.Parallel()
	s := closedStore(t)
	err := s.MigrateSessionsToUsageBased(30 * time.Minute)
	if err == nil {
		t.Fatal("Expected error from MigrateSessionsToUsageBased on closed DB")
	}
}
