package web

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/onllm-dev/onwatch/v2/internal/config"
	"github.com/onllm-dev/onwatch/v2/internal/notify"
)

func TestQueueBoardStoresProjectBudgetAndThreshold(t *testing.T) {
	s := openV1Store(t)
	h := &Handler{store: s, config: &config.Config{Experimental: true}}
	body := bytes.NewBufferString(`{"project":"api","priority":10,"reserved":0.2,"min_remaining":0.95,"task_cost":0.05,"mode":"manual","budget":0.4,"resets_at":"2026-12-08T12:00:00Z"}`)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/queue", body)
	rr := httptest.NewRecorder()
	h.QueueBoard(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("status %d %s", rr.Code, rr.Body.String())
	}
	if !strings.Contains(rr.Body.String(), `"project":"api"`) && !strings.Contains(rr.Body.String(), `"project": "api"`) {
		t.Fatalf("%s", rr.Body.String())
	}
	if !strings.Contains(rr.Body.String(), "0.95") || !strings.Contains(rr.Body.String(), "0.4") {
		t.Fatalf("budget or threshold missing: %s", rr.Body.String())
	}
	got, err := os.ReadFile(queuePath(s.Path()))
	if err != nil || !strings.Contains(string(got), "api") {
		t.Fatalf("file %v %s", err, got)
	}
}

func TestSetupWritesRuntimeKeysAndRefusesSecrets(t *testing.T) {
	s := openV1Store(t)
	hash, err := HashPassword("changeme")
	if err != nil {
		t.Fatal(err)
	}
	h := &Handler{
		store:    s,
		sessions: NewSessionStore("admin", hash, s),
		config:   &config.Config{Experimental: true, AdminPass: config.DefaultAdminPass, Host: "0.0.0.0", Port: 9211, PollInterval: 2 * time.Minute},
	}
	req := httptest.NewRequest(http.MethodPost, "/api/v1/setup", bytes.NewBufferString(`{"current_password":"changeme","new_password":"harbor-pass","host":"127.0.0.1","port":9211,"poll_interval":60}`))
	rr := httptest.NewRecorder()
	h.SetupApply(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("status %d %s", rr.Code, rr.Body.String())
	}
	envPath := envPathForDB(s.Path())
	data, err := os.ReadFile(envPath)
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	if !strings.Contains(text, "ONWATCH_HOST=127.0.0.1") || !strings.Contains(text, "ONWATCH_POLL_INTERVAL=60") || !strings.Contains(text, "ONWATCH_PORT=9211") {
		t.Fatalf("%s", text)
	}
	if strings.Contains(text, "harbor-pass") || strings.Contains(text, "changeme") {
		t.Fatal("password was written to .env")
	}
	if err := updateEnvKeys(filepath.Join(t.TempDir(), ".env"), map[string]string{"ONWATCH_ADMIN_PASS": "nope"}); err == nil {
		t.Fatal("secret key was accepted")
	}
	status := httptest.NewRecorder()
	h.SetupStatus(status, httptest.NewRequest(http.MethodGet, "/api/v1/setup", nil))
	if strings.Contains(status.Body.String(), `"needs_setup":true`) || strings.Contains(status.Body.String(), `"needs_setup": true`) {
		t.Fatalf("setup still open: %s", status.Body.String())
	}
}

func TestSetupApplyReEncryptsAndInvalidatesSessions(t *testing.T) {
	setTestEncryptionSalt(t, []byte("0123456789abcdef"))
	s := openV1Store(t)
	oldHash, err := HashPassword("changeme")
	if err != nil {
		t.Fatal(err)
	}
	encPass, err := notify.Encrypt("smtp-secret", DeriveEncryptionKey(oldHash, nil))
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SetSetting("smtp", `{"host":"smtp.example.com","password":"`+encPass+`"}`); err != nil {
		t.Fatal(err)
	}
	sessions := NewSessionStore("admin", oldHash, s)
	oldToken, ok := sessions.Authenticate("admin", "changeme")
	if !ok {
		t.Fatal("failed to mint session before setup")
	}
	h := &Handler{
		store:    s,
		sessions: sessions,
		config:   &config.Config{Experimental: true, AdminPass: config.DefaultAdminPass, Host: "127.0.0.1", Port: 9211, PollInterval: 2 * time.Minute},
	}
	req := httptest.NewRequest(http.MethodPost, "/api/v1/setup", bytes.NewBufferString(`{"current_password":"changeme","new_password":"harbor-pass"}`))
	rr := httptest.NewRecorder()
	h.SetupApply(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("status %d %s", rr.Code, rr.Body.String())
	}
	if sessions.ValidateToken(oldToken) {
		t.Fatal("expected pre-setup session token to be invalidated")
	}
	raw, err := s.GetSetting("smtp")
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	if err := json.Unmarshal([]byte(raw), &got); err != nil {
		t.Fatal(err)
	}
	cipherText, _ := got["password"].(string)
	plain, err := notify.Decrypt(cipherText, DeriveEncryptionKey(sessions.PasswordHash(), nil))
	if err != nil {
		t.Fatalf("failed to decrypt re-encrypted SMTP password under new hash: %v", err)
	}
	if plain != "smtp-secret" {
		t.Fatalf("got %q, want smtp-secret", plain)
	}
}
