package web

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/onllm-dev/onwatch/v2/internal/store"
)

func TestHandler_GetSessionStore(t *testing.T) {
	t.Parallel()
	h := NewHandler(nil, nil, nil, nil, createTestConfigWithSynthetic())
	ss := h.GetSessionStore()
	if ss != nil {
		t.Error("expected nil session store when not configured")
	}
}

func TestSessionStore_ValidateToken_Expired(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	sessions := NewSessionStore("admin", "dummy_hash", s)

	// Add a token that's already expired
	sessions.mu.Lock()
	sessions.tokens["expired_token"] = time.Now().Add(-1 * time.Hour)
	sessions.mu.Unlock()

	if sessions.ValidateToken("expired_token") {
		t.Error("expected expired token to be invalid")
	}

	// Token should have been cleaned up
	sessions.mu.RLock()
	_, exists := sessions.tokens["expired_token"]
	sessions.mu.RUnlock()
	if exists {
		t.Error("expected expired token to be removed from cache")
	}
}

func TestSessionStore_ValidateToken_FromDB(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	sessions := NewSessionStore("admin", "dummy_hash", s)

	// Insert token directly into DB (simulating a previous daemon run)
	expiry := time.Now().Add(1 * time.Hour)
	s.SaveAuthToken("db_token", expiry)

	// Token not in memory, but should be found in DB
	if !sessions.ValidateToken("db_token") {
		t.Error("expected token from DB to be valid")
	}

	// Should now be cached in memory
	sessions.mu.RLock()
	_, exists := sessions.tokens["db_token"]
	sessions.mu.RUnlock()
	if !exists {
		t.Error("expected token to be cached in memory after DB lookup")
	}
}

func TestSessionStore_ValidateToken_ExpiredInDB(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	sessions := NewSessionStore("admin", "dummy_hash", s)

	// Insert expired token in DB
	expiry := time.Now().Add(-1 * time.Hour)
	s.SaveAuthToken("old_db_token", expiry)

	if sessions.ValidateToken("old_db_token") {
		t.Error("expected expired DB token to be invalid")
	}
}

func TestSessionStore_EvictExpiredTokens(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	sessions := NewSessionStore("admin", "dummy_hash", s)

	// Add mix of valid and expired tokens
	sessions.mu.Lock()
	sessions.tokens["valid_token"] = time.Now().Add(1 * time.Hour)
	sessions.tokens["expired_1"] = time.Now().Add(-1 * time.Hour)
	sessions.tokens["expired_2"] = time.Now().Add(-2 * time.Hour)
	sessions.mu.Unlock()

	sessions.EvictExpiredTokens()

	sessions.mu.RLock()
	defer sessions.mu.RUnlock()

	if _, exists := sessions.tokens["valid_token"]; !exists {
		t.Error("expected valid token to remain after eviction")
	}
	if _, exists := sessions.tokens["expired_1"]; exists {
		t.Error("expected expired_1 to be evicted")
	}
	if _, exists := sessions.tokens["expired_2"]; exists {
		t.Error("expected expired_2 to be evicted")
	}
}

func TestSessionAuthMiddleware_BasicAuth(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	hash, _ := HashPassword("adminpass")
	sessions := NewSessionStore("admin", hash, s)

	handler := SessionAuthMiddleware(sessions)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("ok"))
	}))

	req := httptest.NewRequest(http.MethodGet, "/api/current?provider=synthetic", nil)
	req.SetBasicAuth("admin", "adminpass")
	w := httptest.NewRecorder()

	handler.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected 200 for valid basic auth, got %d", w.Code)
	}
}

func TestSessionAuthMiddleware_BasicAuth_WrongPassword(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	hash, _ := HashPassword("adminpass")
	sessions := NewSessionStore("admin", hash, s)

	handler := SessionAuthMiddleware(sessions)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest(http.MethodGet, "/api/current?provider=synthetic", nil)
	req.SetBasicAuth("admin", "wrongpass")
	w := httptest.NewRecorder()

	handler.ServeHTTP(w, req)

	if w.Code != http.StatusUnauthorized {
		t.Errorf("expected 401 for wrong password, got %d", w.Code)
	}
}

func TestSessionAuthMiddleware_BasicAuth_WrongUsername(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	hash, _ := HashPassword("adminpass")
	sessions := NewSessionStore("admin", hash, s)

	handler := SessionAuthMiddleware(sessions)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest(http.MethodGet, "/api/current?provider=synthetic", nil)
	req.SetBasicAuth("wronguser", "adminpass")
	w := httptest.NewRecorder()

	handler.ServeHTTP(w, req)

	if w.Code != http.StatusUnauthorized {
		t.Errorf("expected 401 for wrong username, got %d", w.Code)
	}
}

func TestSessionAuthMiddleware_StaticBypass(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	hash, _ := HashPassword("adminpass")
	sessions := NewSessionStore("admin", hash, s)

	handler := SessionAuthMiddleware(sessions)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("static content"))
	}))

	req := httptest.NewRequest(http.MethodGet, "/static/app.js", nil)
	w := httptest.NewRecorder()

	handler.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected 200 for static asset, got %d", w.Code)
	}
}

func TestSessionAuthMiddleware_SessionCookie(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	hash, _ := HashPassword("adminpass")
	sessions := NewSessionStore("admin", hash, s)

	// Create a valid session token
	token, _ := sessions.Authenticate("admin", "adminpass")
	if token == "" {
		t.Fatal("expected valid token from authentication")
	}

	handler := SessionAuthMiddleware(sessions)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("authenticated"))
	}))

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.AddCookie(&http.Cookie{Name: "onwatch_session", Value: token})
	w := httptest.NewRecorder()

	handler.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected 200 for valid session cookie, got %d", w.Code)
	}
}

// TestServer_GetSessionStore verifies GetSessionStore on server returns correctly.
func TestServer_GetSessionStore(t *testing.T) {
	t.Parallel()
	cfg := createTestConfigWithSynthetic()
	s, _ := store.New(":memory:")
	defer s.Close()

	h := NewHandler(s, nil, nil, nil, cfg)
	passHash := legacyHashPassword("test")
	srv := NewServer(0, h, nil, "admin", passHash, "", "", "", nil)

	// GetSessionStore should return the session store
	ss := srv.GetSessionStore()
	if ss == nil {
		t.Error("expected non-nil session store")
	}
}

// TestServer_GetSessionStore_NilHandler verifies nil handler case.
func TestServer_GetSessionStore_NilHandler(t *testing.T) {
	t.Parallel()
	// Create server without properly calling NewServer (simulate nil handler scenario)
	srv := &Server{}
	ss := srv.GetSessionStore()
	if ss != nil {
		t.Error("expected nil session store for nil handler")
	}
}
