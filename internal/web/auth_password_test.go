package web

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/onllm-dev/onwatch/v2/internal/store"
)

func TestHandler_ChangePassword_Success(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	passHash := legacyHashPassword("oldpass")
	sessions := NewSessionStore("admin", passHash, s)
	s.UpsertUser("admin", passHash)

	cfg := createTestConfigWithSynthetic()
	h := NewHandler(s, nil, nil, sessions, cfg)

	body := strings.NewReader(`{"current_password":"oldpass","new_password":"newpass123"}`)
	req := httptest.NewRequest(http.MethodPut, "/api/password", body)
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()

	h.ChangePassword(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d; body: %s", rr.Code, rr.Body.String())
	}

	var response map[string]string
	json.Unmarshal(rr.Body.Bytes(), &response)
	if response["message"] != "password updated successfully" {
		t.Errorf("unexpected message: %s", response["message"])
	}
}

func TestHandler_ChangePassword_WrongCurrentPassword(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	passHash := legacyHashPassword("oldpass")
	sessions := NewSessionStore("admin", passHash, s)

	cfg := createTestConfigWithSynthetic()
	h := NewHandler(s, nil, nil, sessions, cfg)

	body := strings.NewReader(`{"current_password":"wrongpass","new_password":"newpass123"}`)
	req := httptest.NewRequest(http.MethodPut, "/api/password", body)
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()

	h.ChangePassword(rr, req)

	if rr.Code != http.StatusUnauthorized {
		t.Errorf("expected status 401, got %d", rr.Code)
	}
}

func TestHandler_ChangePassword_TooShortNewPassword(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	passHash := legacyHashPassword("oldpass")
	sessions := NewSessionStore("admin", passHash, s)

	cfg := createTestConfigWithSynthetic()
	h := NewHandler(s, nil, nil, sessions, cfg)

	body := strings.NewReader(`{"current_password":"oldpass","new_password":"abc"}`)
	req := httptest.NewRequest(http.MethodPut, "/api/password", body)
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()

	h.ChangePassword(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Errorf("expected status 400, got %d", rr.Code)
	}
	var response map[string]string
	json.Unmarshal(rr.Body.Bytes(), &response)
	if !strings.Contains(response["error"], "at least 6 characters") {
		t.Errorf("expected 'at least 6 characters' error, got %s", response["error"])
	}
}

func TestHandler_ChangePassword_MissingFields(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	passHash := legacyHashPassword("oldpass")
	sessions := NewSessionStore("admin", passHash, s)

	cfg := createTestConfigWithSynthetic()
	h := NewHandler(s, nil, nil, sessions, cfg)

	body := strings.NewReader(`{"current_password":"oldpass","new_password":""}`)
	req := httptest.NewRequest(http.MethodPut, "/api/password", body)
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()

	h.ChangePassword(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Errorf("expected status 400, got %d", rr.Code)
	}
}

func TestHandler_ChangePassword_InvalidatesAllSessions(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	passHash := legacyHashPassword("oldpass")
	sessions := NewSessionStore("admin", passHash, s)
	s.UpsertUser("admin", passHash)

	cfg := createTestConfigWithSynthetic()
	h := NewHandler(s, nil, nil, sessions, cfg)

	// Create a session token first
	token, ok := sessions.Authenticate("admin", "oldpass")
	if !ok {
		t.Fatal("auth should succeed")
	}
	if !sessions.ValidateToken(token) {
		t.Fatal("token should be valid before password change")
	}

	body := strings.NewReader(`{"current_password":"oldpass","new_password":"newpass123"}`)
	req := httptest.NewRequest(http.MethodPut, "/api/password", body)
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()

	h.ChangePassword(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d; body: %s", rr.Code, rr.Body.String())
	}

	// Old token should be invalidated
	if sessions.ValidateToken(token) {
		t.Error("expected all sessions to be invalidated after password change")
	}
}

func TestHandler_ChangePassword_MethodNotAllowed(t *testing.T) {
	t.Parallel()
	cfg := createTestConfigWithSynthetic()
	h := NewHandler(nil, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/password", nil)
	rr := httptest.NewRecorder()
	h.ChangePassword(rr, req)

	if rr.Code != http.StatusMethodNotAllowed {
		t.Errorf("expected status 405, got %d", rr.Code)
	}
}

func TestHandler_ChangePassword_Success_Coverage(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	hash, _ := HashPassword("oldpassword")
	sessions := NewSessionStore("admin", hash, s)
	cfg := createTestConfigWithSynthetic()
	h := NewHandler(s, nil, nil, sessions, cfg)

	body := `{"current_password":"oldpassword","new_password":"newpassword123"}`
	req := httptest.NewRequest(http.MethodPut, "/api/password", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	h.ChangePassword(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected 200, got %d: %s", w.Code, w.Body.String())
	}
}

func TestHandler_ChangePassword_WrongCurrent(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	hash, _ := HashPassword("oldpassword")
	sessions := NewSessionStore("admin", hash, s)
	cfg := createTestConfigWithSynthetic()
	h := NewHandler(s, nil, nil, sessions, cfg)

	body := `{"current_password":"wrongpassword","new_password":"newpassword123"}`
	req := httptest.NewRequest(http.MethodPut, "/api/password", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	h.ChangePassword(w, req)

	if w.Code != http.StatusUnauthorized {
		t.Errorf("expected 401, got %d", w.Code)
	}
}

func TestHandler_ChangePassword_ShortPassword(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	hash, _ := HashPassword("oldpassword")
	sessions := NewSessionStore("admin", hash, s)
	cfg := createTestConfigWithSynthetic()
	h := NewHandler(s, nil, nil, sessions, cfg)

	body := `{"current_password":"oldpassword","new_password":"abc"}`
	req := httptest.NewRequest(http.MethodPut, "/api/password", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	h.ChangePassword(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("expected 400, got %d", w.Code)
	}
}

func TestHandler_ChangePassword_EmptyFields(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	hash, _ := HashPassword("oldpassword")
	sessions := NewSessionStore("admin", hash, s)
	cfg := createTestConfigWithSynthetic()
	h := NewHandler(s, nil, nil, sessions, cfg)

	body := `{"current_password":"","new_password":""}`
	req := httptest.NewRequest(http.MethodPut, "/api/password", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	h.ChangePassword(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("expected 400, got %d", w.Code)
	}
}

func TestHandler_ChangePassword_NoAuth(t *testing.T) {
	t.Parallel()
	cfg := createTestConfigWithSynthetic()
	h := NewHandler(nil, nil, nil, nil, cfg)

	body := `{"current_password":"old","new_password":"newpass"}`
	req := httptest.NewRequest(http.MethodPut, "/api/password", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	h.ChangePassword(w, req)

	if w.Code != http.StatusInternalServerError {
		t.Errorf("expected 500, got %d", w.Code)
	}
}

func TestHandler_ChangePassword_MethodNotAllowed_Coverage(t *testing.T) {
	t.Parallel()
	cfg := createTestConfigWithSynthetic()
	h := NewHandler(nil, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/password", nil)
	w := httptest.NewRecorder()

	h.ChangePassword(w, req)

	if w.Code != http.StatusMethodNotAllowed {
		t.Errorf("expected 405, got %d", w.Code)
	}
}

// TestHandler_ChangePassword_NilSessions returns 500 when sessions is nil.
func TestHandler_ChangePassword_NilSessions(t *testing.T) {
	t.Parallel()
	cfg := createTestConfigWithSynthetic()
	s, _ := store.New(":memory:")
	defer s.Close()

	h := NewHandler(s, nil, nil, nil, cfg)
	// sessions is nil (not set)

	body := strings.NewReader(`{"current_password":"oldpass","new_password":"newpass123"}`)
	req := httptest.NewRequest(http.MethodPut, "/api/password", body)
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()

	h.ChangePassword(rr, req)

	if rr.Code != http.StatusInternalServerError {
		t.Errorf("expected status 500, got %d", rr.Code)
	}
}

// TestHandler_ChangePassword_NilStore returns 500 when store is nil.
func TestHandler_ChangePassword_NilStore(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	passHash := legacyHashPassword("pass")
	sessions := NewSessionStore("admin", passHash, s)

	cfg := createTestConfigWithSynthetic()
	h := NewHandler(nil, nil, nil, sessions, cfg)

	body := strings.NewReader(`{"current_password":"pass","new_password":"newpass123"}`)
	req := httptest.NewRequest(http.MethodPut, "/api/password", body)
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()

	h.ChangePassword(rr, req)

	if rr.Code != http.StatusInternalServerError {
		t.Errorf("expected status 500, got %d", rr.Code)
	}
}

// TestHandler_ChangePassword_EmptyCurrentPassword returns 400.
func TestHandler_ChangePassword_EmptyPasswords(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	passHash := legacyHashPassword("oldpass")
	sessions := NewSessionStore("admin", passHash, s)

	cfg := createTestConfigWithSynthetic()
	h := NewHandler(s, nil, nil, sessions, cfg)

	body := strings.NewReader(`{"current_password":"","new_password":"newpass123"}`)
	req := httptest.NewRequest(http.MethodPut, "/api/password", body)
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()

	h.ChangePassword(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Errorf("expected status 400, got %d", rr.Code)
	}

	var response map[string]string
	json.Unmarshal(rr.Body.Bytes(), &response)
	if !strings.Contains(response["error"], "required") {
		t.Errorf("expected 'required' error, got %s", response["error"])
	}
}

// TestHandler_ChangePassword_InvalidJSON returns 400.
func TestHandler_ChangePassword_InvalidJSON(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	passHash := legacyHashPassword("oldpass")
	sessions := NewSessionStore("admin", passHash, s)

	cfg := createTestConfigWithSynthetic()
	h := NewHandler(s, nil, nil, sessions, cfg)

	body := strings.NewReader(`{invalid json`)
	req := httptest.NewRequest(http.MethodPut, "/api/password", body)
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()

	h.ChangePassword(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Errorf("expected status 400, got %d", rr.Code)
	}
}

// TestHandler_ChangePassword_ShortNewPassword covers the short-password 400 path.
func TestHandler_ChangePassword_ShortNewPassword(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	passHash := legacyHashPassword("currentpass")
	sessions := NewSessionStore("admin", passHash, s)

	cfg := createTestConfigWithSynthetic()
	h := NewHandler(s, nil, nil, sessions, cfg)

	body := strings.NewReader(`{"current_password":"currentpass","new_password":"abc"}`)
	req := httptest.NewRequest(http.MethodPut, "/api/auth/password", body)
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()
	h.ChangePassword(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Errorf("expected 400, got %d; body: %s", rr.Code, rr.Body.String())
	}
}

// TestHandler_ChangePassword_InvalidJSON2 covers the 400 JSON decode error path (second variant).
func TestHandler_ChangePassword_InvalidJSON2(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	passHash := legacyHashPassword("currentpass")
	sessions := NewSessionStore("admin", passHash, s)

	cfg := createTestConfigWithSynthetic()
	h := NewHandler(s, nil, nil, sessions, cfg)

	body := strings.NewReader(`not-json`)
	req := httptest.NewRequest(http.MethodPut, "/api/auth/password", body)
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()
	h.ChangePassword(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Errorf("expected 400, got %d; body: %s", rr.Code, rr.Body.String())
	}
}

// TestHandler_ChangePassword_EmptyFields2 covers the 400 empty fields path (second variant).
func TestHandler_ChangePassword_EmptyFields2(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	passHash := legacyHashPassword("currentpass")
	sessions := NewSessionStore("admin", passHash, s)

	cfg := createTestConfigWithSynthetic()
	h := NewHandler(s, nil, nil, sessions, cfg)

	body := strings.NewReader(`{"current_password":"","new_password":""}`)
	req := httptest.NewRequest(http.MethodPut, "/api/auth/password", body)
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()
	h.ChangePassword(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Errorf("expected 400, got %d; body: %s", rr.Code, rr.Body.String())
	}
}

// TestHandler_ChangePassword_SuccessPath2 exercises the password change success path.
func TestHandler_ChangePassword_SuccessPath2(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	passHash := legacyHashPassword("oldpass")
	if err := s.UpsertUser("admin", passHash); err != nil {
		t.Fatalf("failed to upsert user: %v", err)
	}
	sessions := NewSessionStore("admin", passHash, s)

	cfg := createTestConfigWithSynthetic()
	h := NewHandler(s, nil, nil, sessions, cfg)

	body := strings.NewReader(`{"current_password":"oldpass","new_password":"newpassword"}`)
	req := httptest.NewRequest(http.MethodPut, "/api/auth/password", body)
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()
	h.ChangePassword(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected 200, got %d; body: %s", rr.Code, rr.Body.String())
	}
}

// TestHandler_ChangePassword_FullSuccessWithReEncryption exercises the complete
// password change flow including re-encryption.
func TestHandler_ChangePassword_FullSuccessWithReEncryption(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	passHash := legacyHashPassword("oldpass")
	sessions := NewSessionStore("admin", passHash, s)

	cfg := createTestConfigWithSynthetic()
	h := NewHandler(s, nil, nil, sessions, cfg)

	// Store some SMTP settings with encrypted password
	s.SetSetting("smtp", `{"host":"smtp.example.com","password":"plain-pass"}`)

	body := strings.NewReader(`{"current_password":"oldpass","new_password":"newpass123"}`)
	req := httptest.NewRequest(http.MethodPut, "/api/password", body)
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()

	h.ChangePassword(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d; body: %s", rr.Code, rr.Body.String())
	}

	var response map[string]string
	json.Unmarshal(rr.Body.Bytes(), &response)

	if response["message"] != "password updated successfully" {
		t.Errorf("expected success message, got %q", response["message"])
	}
}

// TestHandler_ChangePassword_MethodNotAllowedExtra verifies GET returns 405.
func TestHandler_ChangePassword_MethodNotAllowedExtra(t *testing.T) {
	t.Parallel()
	cfg := createTestConfigWithSynthetic()
	h := NewHandler(nil, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/password", nil)
	rr := httptest.NewRecorder()
	h.ChangePassword(rr, req)

	if rr.Code != http.StatusMethodNotAllowed {
		t.Errorf("expected status 405, got %d", rr.Code)
	}
}

// TestGenerateEncryptionSalt_Uniqueness verifies two calls produce different salts.
func TestGenerateEncryptionSalt_Uniqueness(t *testing.T) {
	t.Parallel()
	salt1, err1 := GenerateEncryptionSalt()
	salt2, err2 := GenerateEncryptionSalt()
	if err1 != nil || err2 != nil {
		t.Fatalf("GenerateEncryptionSalt errors: %v, %v", err1, err2)
	}
	if string(salt1) == string(salt2) {
		t.Error("expected two different salts")
	}
}

// TestDeriveEncryptionKey_DifferentPasswords verifies different passwords produce
// different keys.
func TestDeriveEncryptionKey_DifferentPasswords(t *testing.T) {
	t.Parallel()
	setTestEncryptionSalt(t, []byte("testsalt12345678"))

	key1 := DeriveEncryptionKey("password1", nil)
	key2 := DeriveEncryptionKey("password2", nil)

	if key1 == key2 {
		t.Error("expected different keys for different passwords")
	}
}

// TestHandler_ChangePassword_BodyTooLarge exercises the body size limit path.
func TestHandler_ChangePassword_BodyTooLarge(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	passHash := legacyHashPassword("admin")
	sessions := NewSessionStore("admin", passHash, s)

	cfg := createTestConfigWithSynthetic()
	h := NewHandler(s, nil, nil, sessions, cfg)

	// Create a very large body (> 64KB)
	largeBody := strings.NewReader(strings.Repeat("x", 70*1024))
	req := httptest.NewRequest(http.MethodPut, "/api/password", largeBody)
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()

	h.ChangePassword(rr, req)

	// Should return 413 or 400 due to body size limit
	if rr.Code != http.StatusRequestEntityTooLarge && rr.Code != http.StatusBadRequest {
		t.Errorf("expected status 413 or 400, got %d", rr.Code)
	}
}

func TestHandler_ChangePassword_HashErrorPath(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()
	hash, _ := HashPassword("oldpass")
	s.UpsertUser("admin", hash)
	sess := NewSessionStore("admin", hash, s)
	cfg := createTestConfigWithSynthetic()
	h := NewHandler(s, nil, nil, nil, cfg)
	h.sessions = sess

	// Valid password change but with store error on UpsertUser
	s.Close()
	body := `{"current_password":"oldpass","new_password":"newpassword"}`
	req := httptest.NewRequest(http.MethodPut, "/api/change-password", strings.NewReader(body))
	rr := httptest.NewRecorder()
	h.ChangePassword(rr, req)
	if rr.Code != http.StatusInternalServerError {
		t.Errorf("expected 500, got %d", rr.Code)
	}
}
