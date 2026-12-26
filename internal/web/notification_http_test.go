package web

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/onllm-dev/onwatch/v2/internal/store"
)

func TestHandler_SMTPTest_Success(t *testing.T) {
	t.Parallel()
	cfg := createTestConfigWithSynthetic()
	h := NewHandler(nil, nil, nil, nil, cfg)
	h.SetNotifier(&mockNotifier{})

	req := httptest.NewRequest(http.MethodPost, "/api/settings/smtp/test", nil)
	rr := httptest.NewRecorder()
	h.SMTPTest(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}

	var response map[string]interface{}
	json.Unmarshal(rr.Body.Bytes(), &response)

	if response["success"] != true {
		t.Errorf("expected success true, got %v", response["success"])
	}
}

func TestHandler_SMTPTest_RateLimit(t *testing.T) {
	t.Parallel()
	cfg := createTestConfigWithSynthetic()
	h := NewHandler(nil, nil, nil, nil, cfg)
	h.SetNotifier(&mockNotifier{})

	// First request succeeds
	req1 := httptest.NewRequest(http.MethodPost, "/api/settings/smtp/test", nil)
	rr1 := httptest.NewRecorder()
	h.SMTPTest(rr1, req1)

	if rr1.Code != http.StatusOK {
		t.Fatalf("first request: expected status 200, got %d", rr1.Code)
	}

	// Second request within 30s should be rate-limited
	req2 := httptest.NewRequest(http.MethodPost, "/api/settings/smtp/test", nil)
	rr2 := httptest.NewRecorder()
	h.SMTPTest(rr2, req2)

	if rr2.Code != http.StatusTooManyRequests {
		t.Errorf("second request: expected status 429, got %d", rr2.Code)
	}
}

func TestHandler_SMTPTest_NoNotifierConfigured(t *testing.T) {
	t.Parallel()
	cfg := createTestConfigWithSynthetic()
	h := NewHandler(nil, nil, nil, nil, cfg)
	// No notifier set

	req := httptest.NewRequest(http.MethodPost, "/api/settings/smtp/test", nil)
	rr := httptest.NewRecorder()
	h.SMTPTest(rr, req)

	if rr.Code != http.StatusServiceUnavailable {
		t.Errorf("expected status 503, got %d", rr.Code)
	}
}

func TestHandler_SMTPTest_MethodNotAllowed(t *testing.T) {
	t.Parallel()
	cfg := createTestConfigWithSynthetic()
	h := NewHandler(nil, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/settings/smtp/test", nil)
	rr := httptest.NewRecorder()
	h.SMTPTest(rr, req)

	if rr.Code != http.StatusMethodNotAllowed {
		t.Errorf("expected status 405, got %d", rr.Code)
	}
}

func TestHandler_PushVAPIDKey_Success(t *testing.T) {
	t.Parallel()
	h := NewHandler(nil, nil, nil, nil, createTestConfigWithSynthetic())
	h.SetNotifier(&mockNotifierWithVAPID{vapidKey: "test-vapid-key-abc123"})

	req := httptest.NewRequest(http.MethodGet, "/api/push/vapid", nil)
	rr := httptest.NewRecorder()
	h.PushVAPIDKey(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}

	var response map[string]string
	json.Unmarshal(rr.Body.Bytes(), &response)

	if response["public_key"] != "test-vapid-key-abc123" {
		t.Errorf("expected public_key test-vapid-key-abc123, got %v", response["public_key"])
	}
}

func TestHandler_PushVAPIDKey_MethodNotAllowed(t *testing.T) {
	t.Parallel()
	h := NewHandler(nil, nil, nil, nil, createTestConfigWithSynthetic())
	h.SetNotifier(&mockNotifierWithVAPID{vapidKey: "key"})

	req := httptest.NewRequest(http.MethodPost, "/api/push/vapid", nil)
	rr := httptest.NewRecorder()
	h.PushVAPIDKey(rr, req)

	if rr.Code != http.StatusMethodNotAllowed {
		t.Errorf("expected status 405, got %d", rr.Code)
	}
}

func TestHandler_PushVAPIDKey_NoNotifier(t *testing.T) {
	t.Parallel()
	h := NewHandler(nil, nil, nil, nil, createTestConfigWithSynthetic())

	req := httptest.NewRequest(http.MethodGet, "/api/push/vapid", nil)
	rr := httptest.NewRecorder()
	h.PushVAPIDKey(rr, req)

	if rr.Code != http.StatusServiceUnavailable {
		t.Errorf("expected status 503, got %d", rr.Code)
	}
}

func TestHandler_PushVAPIDKey_EmptyKey(t *testing.T) {
	t.Parallel()
	h := NewHandler(nil, nil, nil, nil, createTestConfigWithSynthetic())
	h.SetNotifier(&mockNotifierWithVAPID{vapidKey: ""})

	req := httptest.NewRequest(http.MethodGet, "/api/push/vapid", nil)
	rr := httptest.NewRecorder()
	h.PushVAPIDKey(rr, req)

	if rr.Code != http.StatusServiceUnavailable {
		t.Errorf("expected status 503, got %d", rr.Code)
	}
}

func TestHandler_PushSubscribe_Post_Success(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	h := NewHandler(s, nil, nil, nil, createTestConfigWithSynthetic())

	body := `{"endpoint":"https://push.example.com/sub1","keys":{"p256dh":"BNcRdreALRFXTkOOUHK1EtK2wtaz5Ry4YfYCA_0QTpQtUbVlUls0VJXg7A8u-Ts1XbjhazAkj7I99e8p8jftPGs","auth":"tBHItJI5svbpC7KF2fqSwQ"}}`
	req := httptest.NewRequest(http.MethodPost, "/api/push/subscribe", strings.NewReader(body))
	rr := httptest.NewRecorder()
	h.PushSubscribe(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}

	var response map[string]string
	json.Unmarshal(rr.Body.Bytes(), &response)

	if response["status"] != "subscribed" {
		t.Errorf("expected status subscribed, got %v", response["status"])
	}
}

func TestHandler_PushSubscribe_Post_MissingFields(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	h := NewHandler(s, nil, nil, nil, createTestConfigWithSynthetic())

	body := `{"endpoint":"https://push.example.com/sub1","keys":{"p256dh":"","auth":""}}`
	req := httptest.NewRequest(http.MethodPost, "/api/push/subscribe", strings.NewReader(body))
	rr := httptest.NewRecorder()
	h.PushSubscribe(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Errorf("expected status 400, got %d", rr.Code)
	}
}

func TestHandler_PushSubscribe_Post_InvalidJSON(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	h := NewHandler(s, nil, nil, nil, createTestConfigWithSynthetic())

	req := httptest.NewRequest(http.MethodPost, "/api/push/subscribe", strings.NewReader("not json"))
	rr := httptest.NewRecorder()
	h.PushSubscribe(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Errorf("expected status 400, got %d", rr.Code)
	}
}

func TestHandler_PushSubscribe_Delete_Success(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	// First subscribe
	s.SavePushSubscription("https://push.example.com/sub1", "p256dh", "auth")

	h := NewHandler(s, nil, nil, nil, createTestConfigWithSynthetic())

	body := `{"endpoint":"https://push.example.com/sub1"}`
	req := httptest.NewRequest(http.MethodDelete, "/api/push/subscribe", strings.NewReader(body))
	rr := httptest.NewRecorder()
	h.PushSubscribe(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}

	var response map[string]string
	json.Unmarshal(rr.Body.Bytes(), &response)

	if response["status"] != "unsubscribed" {
		t.Errorf("expected status unsubscribed, got %v", response["status"])
	}
}

func TestHandler_PushSubscribe_Delete_MissingEndpoint(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	h := NewHandler(s, nil, nil, nil, createTestConfigWithSynthetic())

	body := `{"endpoint":""}`
	req := httptest.NewRequest(http.MethodDelete, "/api/push/subscribe", strings.NewReader(body))
	rr := httptest.NewRecorder()
	h.PushSubscribe(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Errorf("expected status 400, got %d", rr.Code)
	}
}

func TestHandler_PushSubscribe_Delete_InvalidJSON(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	h := NewHandler(s, nil, nil, nil, createTestConfigWithSynthetic())

	req := httptest.NewRequest(http.MethodDelete, "/api/push/subscribe", strings.NewReader("bad"))
	rr := httptest.NewRecorder()
	h.PushSubscribe(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Errorf("expected status 400, got %d", rr.Code)
	}
}

func TestHandler_PushSubscribe_MethodNotAllowed(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	h := NewHandler(s, nil, nil, nil, createTestConfigWithSynthetic())

	req := httptest.NewRequest(http.MethodGet, "/api/push/subscribe", nil)
	rr := httptest.NewRecorder()
	h.PushSubscribe(rr, req)

	if rr.Code != http.StatusMethodNotAllowed {
		t.Errorf("expected status 405, got %d", rr.Code)
	}
}

func TestHandler_PushTest_Success(t *testing.T) {
	t.Parallel()
	h := NewHandler(nil, nil, nil, nil, createTestConfigWithSynthetic())
	h.SetNotifier(&mockNotifierWithVAPID{vapidKey: "key"})

	req := httptest.NewRequest(http.MethodPost, "/api/push/test", nil)
	rr := httptest.NewRecorder()
	h.PushTest(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}

	var response map[string]interface{}
	json.Unmarshal(rr.Body.Bytes(), &response)

	if response["success"] != true {
		t.Errorf("expected success true, got %v", response["success"])
	}
}

func TestHandler_PushTest_MethodNotAllowed(t *testing.T) {
	t.Parallel()
	h := NewHandler(nil, nil, nil, nil, createTestConfigWithSynthetic())

	req := httptest.NewRequest(http.MethodGet, "/api/push/test", nil)
	rr := httptest.NewRecorder()
	h.PushTest(rr, req)

	if rr.Code != http.StatusMethodNotAllowed {
		t.Errorf("expected status 405, got %d", rr.Code)
	}
}

func TestHandler_PushTest_NoNotifier(t *testing.T) {
	t.Parallel()
	h := NewHandler(nil, nil, nil, nil, createTestConfigWithSynthetic())
	// Reset the push test cooldown to avoid rate limiting
	h.pushTestLastSent = time.Time{}

	req := httptest.NewRequest(http.MethodPost, "/api/push/test", nil)
	rr := httptest.NewRecorder()
	h.PushTest(rr, req)

	if rr.Code != http.StatusServiceUnavailable {
		t.Errorf("expected status 503, got %d", rr.Code)
	}
}

func TestHandler_PushTest_RateLimit(t *testing.T) {
	t.Parallel()
	h := NewHandler(nil, nil, nil, nil, createTestConfigWithSynthetic())
	h.SetNotifier(&mockNotifierWithVAPID{vapidKey: "key"})

	// First request succeeds
	req1 := httptest.NewRequest(http.MethodPost, "/api/push/test", nil)
	rr1 := httptest.NewRecorder()
	h.PushTest(rr1, req1)

	if rr1.Code != http.StatusOK {
		t.Fatalf("first request: expected status 200, got %d", rr1.Code)
	}

	// Second request within 30s should be rate-limited
	req2 := httptest.NewRequest(http.MethodPost, "/api/push/test", nil)
	rr2 := httptest.NewRecorder()
	h.PushTest(rr2, req2)

	if rr2.Code != http.StatusTooManyRequests {
		t.Errorf("second request: expected status 429, got %d", rr2.Code)
	}
}

func TestHandler_PushTest_SendFailure(t *testing.T) {
	t.Parallel()
	h := NewHandler(nil, nil, nil, nil, createTestConfigWithSynthetic())
	h.SetNotifier(&mockNotifierWithVAPID{vapidKey: "key", sendPushErr: fmt.Errorf("push failed")})

	req := httptest.NewRequest(http.MethodPost, "/api/push/test", nil)
	rr := httptest.NewRecorder()
	h.PushTest(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200 (even on failure), got %d", rr.Code)
	}

	var response map[string]interface{}
	json.Unmarshal(rr.Body.Bytes(), &response)

	if response["success"] != false {
		t.Errorf("expected success false, got %v", response["success"])
	}
}

// TestHandler_PushSubscribe_MissingFields returns 400 when keys are missing.
func TestHandler_PushSubscribe_MissingFields(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithSynthetic()
	h := NewHandler(s, nil, nil, nil, cfg)

	// Missing p256dh and auth fields
	body := strings.NewReader(`{"endpoint":"https://example.com","keys":{"auth":"","p256dh":""}}`)
	req := httptest.NewRequest(http.MethodPost, "/api/push/subscribe", body)
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()
	h.PushSubscribe(rr, req)

	// Missing required fields returns 400
	if rr.Code != http.StatusBadRequest {
		t.Errorf("expected status 400, got %d; body: %s", rr.Code, rr.Body.String())
	}
}

// TestHandler_PushSubscribe_InvalidJSON returns 400 for bad JSON.
func TestHandler_PushSubscribe_InvalidJSON(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithSynthetic()
	h := NewHandler(s, nil, nil, nil, cfg)

	body := strings.NewReader(`not-json`)
	req := httptest.NewRequest(http.MethodPost, "/api/push/subscribe", body)
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()
	h.PushSubscribe(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Errorf("expected status 400, got %d; body: %s", rr.Code, rr.Body.String())
	}
}

// TestHandler_PushSubscribe_Delete returns 200 when deleting a subscription.
func TestHandler_PushSubscribe_Delete(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithSynthetic()
	h := NewHandler(s, nil, nil, nil, cfg)

	body := strings.NewReader(`{"endpoint":"https://example.com/push/endpoint"}`)
	req := httptest.NewRequest(http.MethodDelete, "/api/push/subscribe", body)
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()
	h.PushSubscribe(rr, req)

	// Delete of non-existent subscription still returns 200
	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d; body: %s", rr.Code, rr.Body.String())
	}
}

// TestHandler_PushSubscribe_Delete_MissingEndpointExtra returns 400.
func TestHandler_PushSubscribe_Delete_MissingEndpointExtra(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithSynthetic()
	h := NewHandler(s, nil, nil, nil, cfg)

	body := strings.NewReader(`{"endpoint":""}`)
	req := httptest.NewRequest(http.MethodDelete, "/api/push/subscribe", body)
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()
	h.PushSubscribe(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Errorf("expected status 400, got %d; body: %s", rr.Code, rr.Body.String())
	}
}

// TestHandler_SMTPTest_NilNotifier returns 503.
func TestHandler_SMTPTest_NilNotifier(t *testing.T) {
	t.Parallel()
	cfg := createTestConfigWithSynthetic()
	h := NewHandler(nil, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodPost, "/api/settings/smtp/test", nil)
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()
	h.SMTPTest(rr, req)

	// No notifier → 503
	if rr.Code != http.StatusServiceUnavailable {
		t.Errorf("expected 503, got %d; body: %s", rr.Code, rr.Body.String())
	}
}

// TestHandler_SMTPTest_MethodNotAllowedExtra returns 405 for GET (second variant).
func TestHandler_SMTPTest_MethodNotAllowedExtra(t *testing.T) {
	t.Parallel()
	cfg := createTestConfigWithSynthetic()
	h := NewHandler(nil, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/settings/smtp/test", nil)
	rr := httptest.NewRecorder()
	h.SMTPTest(rr, req)

	if rr.Code != http.StatusMethodNotAllowed {
		t.Errorf("expected 405, got %d", rr.Code)
	}
}

// TestHandler_PushSubscribe_GET returns 405.
func TestHandler_PushSubscribe_GET(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithSynthetic()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/push/subscribe", nil)
	rr := httptest.NewRecorder()
	h.PushSubscribe(rr, req)

	if rr.Code != http.StatusMethodNotAllowed {
		t.Errorf("expected 405, got %d", rr.Code)
	}
}

// TestHandler_PushSubscribe_Delete_InvalidJSON2 returns 400 for bad JSON (second variant).
func TestHandler_PushSubscribe_Delete_InvalidJSON2(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithSynthetic()
	h := NewHandler(s, nil, nil, nil, cfg)

	body := strings.NewReader(`not-valid-json`)
	req := httptest.NewRequest(http.MethodDelete, "/api/push/subscribe", body)
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()
	h.PushSubscribe(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Errorf("expected 400, got %d", rr.Code)
	}
}

// TestHandler_SMTPTest_SendFailure exercises the error path with sanitized error.
func TestHandler_SMTPTest_SendFailureExtra(t *testing.T) {
	t.Parallel()
	cfg := createTestConfigWithSynthetic()
	h := NewHandler(nil, nil, nil, nil, cfg)
	h.SetNotifier(&mockNotifier{sendTestErr: fmt.Errorf("535 authentication failed")})

	req := httptest.NewRequest(http.MethodPost, "/api/settings/smtp/test", nil)
	rr := httptest.NewRecorder()
	h.SMTPTest(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}

	var response map[string]interface{}
	json.Unmarshal(rr.Body.Bytes(), &response)

	if response["success"] != false {
		t.Errorf("expected success false, got %v", response["success"])
	}
	msg, _ := response["message"].(string)
	if !strings.Contains(msg, "Authentication failed") {
		t.Errorf("expected sanitized auth error, got %q", msg)
	}
}

// TestHandler_SMTPTest_ConnectionError exercises the connection error path.
func TestHandler_SMTPTest_ConnectionError(t *testing.T) {
	t.Parallel()
	cfg := createTestConfigWithSynthetic()
	h := NewHandler(nil, nil, nil, nil, cfg)
	h.SetNotifier(&mockNotifier{sendTestErr: fmt.Errorf("connection refused")})
	// Reset rate limit to avoid 429
	h.smtpTestLastSent = time.Time{}

	req := httptest.NewRequest(http.MethodPost, "/api/settings/smtp/test", nil)
	rr := httptest.NewRecorder()
	h.SMTPTest(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}

	var response map[string]interface{}
	json.Unmarshal(rr.Body.Bytes(), &response)

	msg, _ := response["message"].(string)
	if !strings.Contains(msg, "Connection failed") {
		t.Errorf("expected connection error message, got %q", msg)
	}
}

// TestHandler_SMTPTest_TLSError exercises the TLS error path.
func TestHandler_SMTPTest_TLSError(t *testing.T) {
	t.Parallel()
	cfg := createTestConfigWithSynthetic()
	h := NewHandler(nil, nil, nil, nil, cfg)
	h.SetNotifier(&mockNotifier{sendTestErr: fmt.Errorf("x509 certificate error")})
	h.smtpTestLastSent = time.Time{}

	req := httptest.NewRequest(http.MethodPost, "/api/settings/smtp/test", nil)
	rr := httptest.NewRecorder()
	h.SMTPTest(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}

	var response map[string]interface{}
	json.Unmarshal(rr.Body.Bytes(), &response)

	msg, _ := response["message"].(string)
	if !strings.Contains(msg, "TLS error") {
		t.Errorf("expected TLS error message, got %q", msg)
	}
}

// TestHandler_PushSubscribe_Post_SuccessAndDelete exercises the full subscribe
// then unsubscribe flow.
func TestHandler_PushSubscribe_Post_SuccessAndDelete(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	h := NewHandler(s, nil, nil, nil, createTestConfigWithSynthetic())

	// Subscribe
	body := `{"endpoint":"https://push.example.com/sub-cov","keys":{"p256dh":"BNcRdreALRFXTkOOUHK1EtK2wtaz5Ry4YfYCA_0QTpQtUbVlUls0VJXg7A8u-Ts1XbjhazAkj7I99e8p8jftPGs","auth":"tBHItJI5svbpC7KF2fqSwQ"}}`
	req := httptest.NewRequest(http.MethodPost, "/api/push/subscribe", strings.NewReader(body))
	rr := httptest.NewRecorder()
	h.PushSubscribe(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("subscribe: expected status 200, got %d", rr.Code)
	}

	// Unsubscribe
	body2 := `{"endpoint":"https://push.example.com/sub-cov"}`
	req2 := httptest.NewRequest(http.MethodDelete, "/api/push/subscribe", strings.NewReader(body2))
	rr2 := httptest.NewRecorder()
	h.PushSubscribe(rr2, req2)

	if rr2.Code != http.StatusOK {
		t.Errorf("unsubscribe: expected status 200, got %d", rr2.Code)
	}
}

// TestHandler_PushSubscribe_Put_NotAllowed exercises unsupported method.
func TestHandler_PushSubscribe_Put_NotAllowed(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	h := NewHandler(s, nil, nil, nil, createTestConfigWithSynthetic())

	req := httptest.NewRequest(http.MethodPut, "/api/push/subscribe", strings.NewReader(`{}`))
	rr := httptest.NewRecorder()
	h.PushSubscribe(rr, req)

	if rr.Code != http.StatusMethodNotAllowed {
		t.Errorf("expected status 405, got %d", rr.Code)
	}
}

// TestHandler_PushSubscribe_Post_BodyTooLarge exercises the max bytes reader.
func TestHandler_PushSubscribe_Post_BodyTooLarge(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	h := NewHandler(s, nil, nil, nil, createTestConfigWithSynthetic())

	largeBody := strings.NewReader(strings.Repeat("x", 70*1024))
	req := httptest.NewRequest(http.MethodPost, "/api/push/subscribe", largeBody)
	rr := httptest.NewRecorder()
	h.PushSubscribe(rr, req)

	// Should return 413 or 400
	if rr.Code != http.StatusRequestEntityTooLarge && rr.Code != http.StatusBadRequest {
		t.Errorf("expected 413 or 400, got %d", rr.Code)
	}
}

// TestHandler_PushSubscribe_Delete_BodyTooLarge exercises the max bytes reader for DELETE.
func TestHandler_PushSubscribe_Delete_BodyTooLarge(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	h := NewHandler(s, nil, nil, nil, createTestConfigWithSynthetic())

	largeBody := strings.NewReader(strings.Repeat("x", 70*1024))
	req := httptest.NewRequest(http.MethodDelete, "/api/push/subscribe", largeBody)
	rr := httptest.NewRecorder()
	h.PushSubscribe(rr, req)

	// Should return 413 or 400
	if rr.Code != http.StatusRequestEntityTooLarge && rr.Code != http.StatusBadRequest {
		t.Errorf("expected 413 or 400, got %d", rr.Code)
	}
}

func TestHandler_PushSubscribe_Post_StoreError(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	s.Close()
	cfg := createTestConfigWithSynthetic()
	h := NewHandler(s, nil, nil, nil, cfg)
	body := `{"endpoint":"https://push.example.com","keys":{"p256dh":"key1","auth":"key2"}}`
	req := httptest.NewRequest(http.MethodPost, "/api/push/subscribe", strings.NewReader(body))
	rr := httptest.NewRecorder()
	h.PushSubscribe(rr, req)
	if rr.Code != http.StatusInternalServerError {
		t.Errorf("expected 500, got %d", rr.Code)
	}
}

func TestHandler_PushSubscribe_Delete_StoreError(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	s.Close()
	cfg := createTestConfigWithSynthetic()
	h := NewHandler(s, nil, nil, nil, cfg)
	body := `{"endpoint":"https://push.example.com"}`
	req := httptest.NewRequest(http.MethodDelete, "/api/push/subscribe", strings.NewReader(body))
	rr := httptest.NewRecorder()
	h.PushSubscribe(rr, req)
	if rr.Code != http.StatusInternalServerError {
		t.Errorf("expected 500, got %d", rr.Code)
	}
}
