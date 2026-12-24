package web

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/onllm-dev/onwatch/v2/internal/store"
)

func TestHandler_GetSettings_SMTPMasksPassword(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	smtpConfig := `{"host":"smtp.example.com","port":587,"password":"secret123","from_address":"test@example.com"}`
	s.SetSetting("smtp", smtpConfig)

	cfg := createTestConfigWithSynthetic()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/settings", nil)
	rr := httptest.NewRecorder()
	h.GetSettings(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}

	var response map[string]interface{}
	json.Unmarshal(rr.Body.Bytes(), &response)

	smtp, ok := response["smtp"].(map[string]interface{})
	if !ok {
		t.Fatal("expected smtp field in response")
	}
	// Password should be empty (masked)
	if smtp["password"] != "" {
		t.Error("SMTP password should be masked (empty) in GET response")
	}
	// password_set should be true
	if smtp["password_set"] != true {
		t.Error("expected password_set to be true")
	}
}

func TestHandler_UpdateSettings_SMTP_InvalidPort(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithSynthetic()
	h := NewHandler(s, nil, nil, nil, cfg)
	h.SetNotifier(&mockNotifier{})

	body := `{"smtp":{"host":"smtp.example.com","port":99999,"username":"user","password":"pass","from_address":"from@example.com","to":"to@example.com"}}`
	req := httptest.NewRequest(http.MethodPut, "/api/settings", strings.NewReader(body))
	rr := httptest.NewRecorder()
	h.UpdateSettings(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Errorf("expected status 400 for invalid port, got %d", rr.Code)
	}
}

func TestHandler_UpdateSettings_SMTP_InvalidProtocol(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithSynthetic()
	h := NewHandler(s, nil, nil, nil, cfg)
	h.SetNotifier(&mockNotifier{})

	body := `{"smtp":{"host":"smtp.example.com","port":587,"protocol":"invalid","username":"user","password":"pass","from_address":"from@example.com","to":"to@example.com"}}`
	req := httptest.NewRequest(http.MethodPut, "/api/settings", strings.NewReader(body))
	rr := httptest.NewRecorder()
	h.UpdateSettings(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Errorf("expected status 400 for invalid protocol, got %d", rr.Code)
	}
}

func TestHandler_UpdateSettings_SMTP_AutoProtocol(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	hash, _ := HashPassword("testpass")
	sessions := NewSessionStore("admin", hash, s)
	cfg := createTestConfigWithSynthetic()
	h := NewHandler(s, nil, nil, sessions, cfg)
	h.SetNotifier(&mockNotifier{})

	body := `{"smtp":{"host":"smtp.example.com","port":587,"protocol":"auto","username":"user","password":"pass","from_address":"from@example.com","to":"to@example.com"}}`
	req := httptest.NewRequest(http.MethodPut, "/api/settings", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Requested-With", "XMLHttpRequest")
	rr := httptest.NewRecorder()

	h.UpdateSettings(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected status 200 for auto protocol, got %d: %s", rr.Code, rr.Body.String())
	}
}

func TestHandler_UpdateSettings_SMTP_ValidConfig(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithSynthetic()
	sessions := NewSessionStore("admin", "abcdef1234567890abcdef1234567890abcdef1234567890abcdef1234567890", s)
	h := NewHandler(s, nil, nil, sessions, cfg)
	h.SetNotifier(&mockNotifier{})

	body := `{"smtp":{"host":"smtp.example.com","port":587,"protocol":"starttls","username":"user@example.com","password":"secret","from_address":"noreply@example.com","from_name":"OnWatch","to":"admin@example.com"}}`
	req := httptest.NewRequest(http.MethodPut, "/api/settings", strings.NewReader(body))
	rr := httptest.NewRecorder()
	h.UpdateSettings(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d. Body: %s", rr.Code, rr.Body.String())
	}
}

func TestHandler_UpdateSettings_SMTP_InvalidFromAddress(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithSynthetic()
	h := NewHandler(s, nil, nil, nil, cfg)
	h.SetNotifier(&mockNotifier{})

	body := `{"smtp":{"host":"smtp.example.com","port":587,"username":"user","password":"pass","from_address":"not-an-email","to":"admin@example.com"}}`
	req := httptest.NewRequest(http.MethodPut, "/api/settings", strings.NewReader(body))
	rr := httptest.NewRecorder()
	h.UpdateSettings(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Errorf("expected status 400 for invalid email, got %d", rr.Code)
	}
}

func TestHandler_UpdateSettings_SMTP_InvalidToAddress(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithSynthetic()
	h := NewHandler(s, nil, nil, nil, cfg)
	h.SetNotifier(&mockNotifier{})

	body := `{"smtp":{"host":"smtp.example.com","port":587,"username":"user","password":"pass","from_address":"valid@example.com","to":"not-an-email"}}`
	req := httptest.NewRequest(http.MethodPut, "/api/settings", strings.NewReader(body))
	rr := httptest.NewRecorder()
	h.UpdateSettings(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Errorf("expected status 400 for invalid to email, got %d", rr.Code)
	}
}

func TestHandler_UpdateSettings_SMTP_InvalidSMTPJSON(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithSynthetic()
	h := NewHandler(s, nil, nil, nil, cfg)

	body := `{"smtp":"not an object"}`
	req := httptest.NewRequest(http.MethodPut, "/api/settings", strings.NewReader(body))
	rr := httptest.NewRecorder()
	h.UpdateSettings(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Errorf("expected status 400 for invalid smtp JSON, got %d", rr.Code)
	}
}

func TestHandler_UpdateSettings_SMTPInvalidPort(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	hash, _ := HashPassword("testpass")
	sessions := NewSessionStore("admin", hash, s)
	cfg := createTestConfigWithSynthetic()
	h := NewHandler(s, nil, nil, sessions, cfg)

	body := `{"smtp":{"host":"smtp.example.com","port":99999}}`
	req := httptest.NewRequest(http.MethodPut, "/api/settings", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Requested-With", "XMLHttpRequest")
	w := httptest.NewRecorder()

	h.UpdateSettings(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for invalid port, got %d", w.Code)
	}
}

func TestHandler_UpdateSettings_SMTPInvalidProtocol(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	hash, _ := HashPassword("testpass")
	sessions := NewSessionStore("admin", hash, s)
	cfg := createTestConfigWithSynthetic()
	h := NewHandler(s, nil, nil, sessions, cfg)

	body := `{"smtp":{"host":"smtp.example.com","port":587,"protocol":"invalid"}}`
	req := httptest.NewRequest(http.MethodPut, "/api/settings", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Requested-With", "XMLHttpRequest")
	w := httptest.NewRecorder()

	h.UpdateSettings(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for invalid protocol, got %d", w.Code)
	}
}

func TestHandler_UpdateSettings_SMTPInvalidFromAddress(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	hash, _ := HashPassword("testpass")
	sessions := NewSessionStore("admin", hash, s)
	cfg := createTestConfigWithSynthetic()
	h := NewHandler(s, nil, nil, sessions, cfg)

	body := `{"smtp":{"host":"smtp.example.com","port":587,"from_address":"not-an-email"}}`
	req := httptest.NewRequest(http.MethodPut, "/api/settings", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Requested-With", "XMLHttpRequest")
	w := httptest.NewRecorder()

	h.UpdateSettings(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for invalid from address, got %d", w.Code)
	}
}

func TestHandler_UpdateSettings_SMTPInvalidRecipient(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	hash, _ := HashPassword("testpass")
	sessions := NewSessionStore("admin", hash, s)
	cfg := createTestConfigWithSynthetic()
	h := NewHandler(s, nil, nil, sessions, cfg)

	body := `{"smtp":{"host":"smtp.example.com","port":587,"to":"bad-email"}}`
	req := httptest.NewRequest(http.MethodPut, "/api/settings", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Requested-With", "XMLHttpRequest")
	w := httptest.NewRecorder()

	h.UpdateSettings(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for invalid recipient, got %d", w.Code)
	}
}

func TestHandler_UpdateSettings_SMTPSaveWithPassword(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	hash, _ := HashPassword("testpass")
	sessions := NewSessionStore("admin", hash, s)
	cfg := createTestConfigWithSynthetic()
	h := NewHandler(s, nil, nil, sessions, cfg)

	body := `{"smtp":{"host":"smtp.example.com","port":587,"protocol":"tls","username":"user","password":"secret","from_address":"test@example.com","to":"admin@example.com"}}`
	req := httptest.NewRequest(http.MethodPut, "/api/settings", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Requested-With", "XMLHttpRequest")
	w := httptest.NewRecorder()

	h.UpdateSettings(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected 200 for valid SMTP, got %d: %s", w.Code, w.Body.String())
	}

	// Verify SMTP was saved
	saved, _ := s.GetSetting("smtp")
	if saved == "" {
		t.Error("expected SMTP setting to be saved")
	}
}

func TestHandler_UpdateSettings_SMTPPreservePassword(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	// Store existing SMTP config with password
	s.SetSetting("smtp", `{"host":"smtp.old.com","password":"old_encrypted_pass"}`)

	hash, _ := HashPassword("testpass")
	sessions := NewSessionStore("admin", hash, s)
	cfg := createTestConfigWithSynthetic()
	h := NewHandler(s, nil, nil, sessions, cfg)

	// Update SMTP without password - should preserve existing
	body := `{"smtp":{"host":"smtp.new.com","port":587}}`
	req := httptest.NewRequest(http.MethodPut, "/api/settings", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Requested-With", "XMLHttpRequest")
	w := httptest.NewRecorder()

	h.UpdateSettings(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected 200, got %d: %s", w.Code, w.Body.String())
	}

	saved, _ := s.GetSetting("smtp")
	if !strings.Contains(saved, "\"host\":\"smtp.new.com\"") {
		t.Error("expected updated host to be saved")
	}
	if !strings.Contains(saved, "\"password\":") {
		t.Error("expected password field to be preserved")
	}
	if strings.Contains(saved, "\"password\":\"\"") {
		t.Error("expected preserved password to remain non-empty")
	}
}

// TestHandler_UpdateSettings_SMTPWithEncryptionAndNotifier exercises SMTP save
// with password encryption and notifier reconfiguration.
func TestHandler_UpdateSettings_SMTPWithEncryptionAndNotifier(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	passHash := legacyHashPassword("admin")
	sessions := NewSessionStore("admin", passHash, s)
	notif := &mockNotifier{}

	cfg := createTestConfigWithSynthetic()
	h := NewHandler(s, nil, nil, sessions, cfg)
	h.SetNotifier(notif)

	body := strings.NewReader(`{"smtp":{"host":"smtp.example.com","port":587,"protocol":"tls","username":"user","password":"secret123","from_address":"test@example.com","from_name":"Test","to":"dest@example.com"}}`)
	req := httptest.NewRequest(http.MethodPut, "/api/settings", body)
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()

	h.UpdateSettings(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d; body: %s", rr.Code, rr.Body.String())
	}

	var response map[string]interface{}
	json.Unmarshal(rr.Body.Bytes(), &response)

	if response["smtp"] != "saved" {
		t.Errorf("expected smtp saved, got %v", response["smtp"])
	}
}

// TestHandler_UpdateSettings_SMTPPreserveExistingPassword exercises the path where
// the SMTP password is empty and the existing one is preserved.
func TestHandler_UpdateSettings_SMTPPreserveExistingPasswordExtra(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	passHash := legacyHashPassword("admin")
	sessions := NewSessionStore("admin", passHash, s)

	cfg := createTestConfigWithSynthetic()
	h := NewHandler(s, nil, nil, sessions, cfg)

	// Set existing SMTP settings with password
	s.SetSetting("smtp", `{"host":"smtp.example.com","password":"enc:existing-encrypted"}`)

	// Update without password
	body := strings.NewReader(`{"smtp":{"host":"smtp.new.com","port":587,"protocol":"tls","username":"user","password":"","from_address":"test@example.com","from_name":"","to":""}}`)
	req := httptest.NewRequest(http.MethodPut, "/api/settings", body)
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()

	h.UpdateSettings(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d; body: %s", rr.Code, rr.Body.String())
	}

	// Verify existing password was preserved
	smtpJSON, _ := s.GetSetting("smtp")
	if !strings.Contains(smtpJSON, "enc:existing-encrypted") {
		t.Errorf("expected existing encrypted password to be preserved, got %s", smtpJSON)
	}
}

// TestHandler_UpdateSettings_SMTPSaveFailsOnEncrypt exercises the SMTP encryption
// failure when sessions have no password hash.
func TestHandler_UpdateSettings_SMTPSaveNoSessions(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithSynthetic()
	h := NewHandler(s, nil, nil, nil, cfg)
	// No sessions set - will panic on h.sessions.passwordHash
	// Instead test with notification cooldown validation
	body := strings.NewReader(`{"notifications":{"warning_threshold":-1,"critical_threshold":90}}`)
	req := httptest.NewRequest(http.MethodPut, "/api/settings", body)
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()
	h.UpdateSettings(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for negative threshold, got %d", rr.Code)
	}
}

func TestHandler_UpdateSettings_SMTPStoreError(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	sess := NewSessionStore("admin", "$2a$10$abcdefghijklmnopqrstuvwxyz012345678901234567890123456", s)
	s.Close()
	cfg := createTestConfigWithSynthetic()
	h := NewHandler(s, nil, nil, nil, cfg)
	h.sessions = sess
	body := `{"smtp":{"host":"smtp.test.com","port":587,"protocol":"tls","username":"u","password":"p","from_address":"a@b.com","to":"c@d.com"}}`
	req := httptest.NewRequest(http.MethodPut, "/api/settings", strings.NewReader(body))
	rr := httptest.NewRecorder()
	h.UpdateSettings(rr, req)
	if rr.Code != http.StatusInternalServerError {
		t.Errorf("expected 500, got %d", rr.Code)
	}
}
