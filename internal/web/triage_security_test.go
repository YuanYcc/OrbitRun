package web

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestUpdateSettings_SMTPNilSessionsReturns503(t *testing.T) {
	s := openV1Store(t)
	h := &Handler{store: s}
	body := bytes.NewBufferString(`{"smtp":{"host":"smtp.example.com","port":587,"protocol":"starttls","password":"secret"}}`)
	req := httptest.NewRequest(http.MethodPut, "/api/settings", body)
	rr := httptest.NewRecorder()
	h.UpdateSettings(rr, req)
	if rr.Code != http.StatusServiceUnavailable {
		t.Fatalf("got %d %s, want 503", rr.Code, rr.Body.String())
	}
}

func TestChangePassword_DoesNotLeakSessionToken(t *testing.T) {
	s := openV1Store(t)
	oldHash, err := HashPassword("old-secret")
	if err != nil {
		t.Fatal(err)
	}
	sessions := NewSessionStore("admin", oldHash, s)
	h := &Handler{store: s, sessions: sessions}

	// Wrong current password should not mint a session token.
	badReq := httptest.NewRequest(http.MethodPut, "/api/auth/password", bytes.NewBufferString(`{"current_password":"wrong","new_password":"new-secret"}`))
	badRR := httptest.NewRecorder()
	h.ChangePassword(badRR, badReq)
	if badRR.Code != http.StatusUnauthorized {
		t.Fatalf("wrong password got %d, want 401", badRR.Code)
	}
	sessions.mu.RLock()
	tokCount := len(sessions.tokens)
	sessions.mu.RUnlock()
	if tokCount != 0 {
		t.Fatalf("expected 0 tokens after failed password change, got %d", tokCount)
	}

	// Existing session is invalidated on successful change, and no extra token is created.
	existingToken, ok := sessions.Authenticate("admin", "old-secret")
	if !ok {
		t.Fatal("failed to mint pre-change session")
	}
	okReq := httptest.NewRequest(http.MethodPut, "/api/auth/password", bytes.NewBufferString(`{"current_password":"old-secret","new_password":"new-secret"}`))
	okRR := httptest.NewRecorder()
	h.ChangePassword(okRR, okReq)
	if okRR.Code != http.StatusOK {
		t.Fatalf("change password got %d %s, want 200", okRR.Code, okRR.Body.String())
	}
	if sessions.ValidateToken(existingToken) {
		t.Fatal("expected pre-change session to be invalidated")
	}
	sessions.mu.RLock()
	tokCount = len(sessions.tokens)
	sessions.mu.RUnlock()
	if tokCount != 0 {
		t.Fatalf("expected 0 active tokens after password change, got %d", tokCount)
	}
}
