package web

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/onllm-dev/onwatch/v2/internal/store"
)

func TestHandler_GetSettings_NotificationSettings(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	notifConfig := `{"warning_threshold":70,"critical_threshold":90,"notify_warning":true,"notify_critical":true}`
	s.SetSetting("notifications", notifConfig)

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

	notif, ok := response["notifications"].(map[string]interface{})
	if !ok {
		t.Fatal("expected notifications field in response")
	}
	if notif["warning_threshold"].(float64) != 70 {
		t.Errorf("expected warning_threshold 70, got %v", notif["warning_threshold"])
	}
}

func TestHandler_UpdateSettings_Notifications(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithSynthetic()
	h := NewHandler(s, nil, nil, nil, cfg)

	body := strings.NewReader(`{"notifications":{"warning_threshold":60,"critical_threshold":85,"notify_warning":true,"notify_critical":true,"notify_reset":false,"cooldown_minutes":15}}`)
	req := httptest.NewRequest(http.MethodPut, "/api/settings", body)
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()

	h.UpdateSettings(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d; body: %s", rr.Code, rr.Body.String())
	}

	val, _ := s.GetSetting("notifications")
	if !strings.Contains(val, "60") {
		t.Errorf("expected notification settings to be saved, got %s", val)
	}
}

func TestHandler_UpdateSettings_Notifications_InvalidThresholds(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithSynthetic()
	h := NewHandler(s, nil, nil, nil, cfg)

	// Warning >= Critical should fail
	body := strings.NewReader(`{"notifications":{"warning_threshold":90,"critical_threshold":85,"notify_warning":true,"notify_critical":true,"cooldown_minutes":15}}`)
	req := httptest.NewRequest(http.MethodPut, "/api/settings", body)
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()

	h.UpdateSettings(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Errorf("expected status 400 for warning >= critical, got %d", rr.Code)
	}
}

func TestHandler_UpdateSettings_Notifications_PushChannel(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithSynthetic()
	h := NewHandler(s, nil, nil, nil, cfg)
	h.SetNotifier(&mockNotifier{})

	// channels is an object keyed by channel name - the array form was never
	// readable by the notification engine, which expects the same object shape.
	body := `{"notifications":{"enabled":true,"warning_threshold":70,"critical_threshold":90,"channels":{"email":true,"push":true}}}`
	req := httptest.NewRequest(http.MethodPut, "/api/settings", strings.NewReader(body))
	rr := httptest.NewRecorder()
	h.UpdateSettings(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d. Body: %s", rr.Code, rr.Body.String())
	}
}

func TestHandler_UpdateSettings_NotificationOverrides(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithSynthetic()
	h := NewHandler(s, nil, nil, nil, cfg)

	body := `{"notifications":{"warning_threshold":70,"critical_threshold":90,"notify_warning":true,"notify_critical":true,"cooldown_minutes":5,"overrides":[{"quota_key":"subscription","provider":"synthetic","warning":60,"critical":80}]}}`
	req := httptest.NewRequest(http.MethodPut, "/api/settings", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Requested-With", "XMLHttpRequest")
	w := httptest.NewRecorder()

	h.UpdateSettings(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected 200, got %d: %s", w.Code, w.Body.String())
	}
}

func TestHandler_UpdateSettings_NotificationAbsoluteOverrides(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithSynthetic()
	h := NewHandler(s, nil, nil, nil, cfg)

	body := `{"notifications":{"warning_threshold":70,"critical_threshold":90,"overrides":[{"quota_key":"subscription","provider":"synthetic","warning":500,"critical":900,"is_absolute":true}]}}`
	req := httptest.NewRequest(http.MethodPut, "/api/settings", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Requested-With", "XMLHttpRequest")
	w := httptest.NewRecorder()

	h.UpdateSettings(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected 200, got %d: %s", w.Code, w.Body.String())
	}
}

func TestHandler_UpdateSettings_NotificationInvalidAbsoluteOverrides(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithSynthetic()
	h := NewHandler(s, nil, nil, nil, cfg)

	body := `{"notifications":{"warning_threshold":70,"critical_threshold":90,"overrides":[{"quota_key":"sub","provider":"synthetic","warning":-1,"critical":900,"is_absolute":true}]}}`
	req := httptest.NewRequest(http.MethodPut, "/api/settings", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Requested-With", "XMLHttpRequest")
	w := httptest.NewRecorder()

	h.UpdateSettings(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for negative absolute threshold, got %d", w.Code)
	}
}

func TestHandler_UpdateSettings_NotificationInvalidPercentOverrides(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithSynthetic()
	h := NewHandler(s, nil, nil, nil, cfg)

	body := `{"notifications":{"warning_threshold":70,"critical_threshold":90,"overrides":[{"quota_key":"sub","provider":"synthetic","warning":150,"critical":90}]}}`
	req := httptest.NewRequest(http.MethodPut, "/api/settings", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Requested-With", "XMLHttpRequest")
	w := httptest.NewRecorder()

	h.UpdateSettings(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for >100%% percent threshold, got %d", w.Code)
	}
}

// TestHandler_UpdateSettings_NotificationsWithReload exercises notification settings
// with notifier reload.
func TestHandler_UpdateSettings_NotificationsWithReload(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	notif := &mockNotifier{}
	cfg := createTestConfigWithSynthetic()
	h := NewHandler(s, nil, nil, nil, cfg)
	h.SetNotifier(notif)

	body := strings.NewReader(`{"notifications":{"warning_threshold":70,"critical_threshold":90,"notify_warning":true,"notify_critical":true,"notify_reset":false,"cooldown_minutes":5}}`)
	req := httptest.NewRequest(http.MethodPut, "/api/settings", body)
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()

	h.UpdateSettings(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d; body: %s", rr.Code, rr.Body.String())
	}

	if !notif.reloadCalled {
		t.Error("expected notifier.Reload() to be called")
	}
}

// TestHandler_UpdateSettings_InvalidNotificationsJSON exercises invalid notification JSON.
func TestHandler_UpdateSettings_InvalidNotificationsJSON(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithSynthetic()
	h := NewHandler(s, nil, nil, nil, cfg)

	body := strings.NewReader(`{"notifications":"not-valid"}`)
	req := httptest.NewRequest(http.MethodPut, "/api/settings", body)
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()

	h.UpdateSettings(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Errorf("expected status 400, got %d", rr.Code)
	}
}

// TestHandler_UpdateSettings_NotificationWarningGeCritical exercises threshold validation.
func TestHandler_UpdateSettings_NotificationWarningGeCritical(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithSynthetic()
	h := NewHandler(s, nil, nil, nil, cfg)

	body := strings.NewReader(`{"notifications":{"warning_threshold":90,"critical_threshold":80,"notify_warning":true,"notify_critical":true,"cooldown_minutes":5}}`)
	req := httptest.NewRequest(http.MethodPut, "/api/settings", body)
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()

	h.UpdateSettings(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Errorf("expected status 400, got %d", rr.Code)
	}
}

// TestHandler_UpdateSettings_NotificationCriticalOutOfRange exercises out of range
// critical threshold.
func TestHandler_UpdateSettings_NotificationCriticalOutOfRange(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithSynthetic()
	h := NewHandler(s, nil, nil, nil, cfg)

	body := strings.NewReader(`{"notifications":{"warning_threshold":50,"critical_threshold":101}}`)
	req := httptest.NewRequest(http.MethodPut, "/api/settings", body)
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()
	h.UpdateSettings(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Errorf("expected 400, got %d", rr.Code)
	}
}

// TestHandler_UpdateSettings_NotificationsSave exercises the notifications SetSetting success path.
func TestHandler_UpdateSettings_NotificationsSave(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	h := NewHandler(s, nil, nil, nil, createTestConfigWithSynthetic())

	body := `{"notifications":{"warning_threshold":70,"critical_threshold":90,"notify_warning":true,"notify_critical":true,"notify_reset":false,"cooldown_minutes":15}}`
	req := httptest.NewRequest(http.MethodPut, "/api/settings", strings.NewReader(body))
	rr := httptest.NewRecorder()
	h.UpdateSettings(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rr.Code, rr.Body.String())
	}
	var resp map[string]interface{}
	json.Unmarshal(rr.Body.Bytes(), &resp)
	if resp["notifications"] != "saved" {
		t.Errorf("expected notifications saved, got %v", resp["notifications"])
	}
}

// TestHandler_UpdateSettings_NotificationsWithOverrides exercises notification overrides path.
func TestHandler_UpdateSettings_NotificationsWithOverrides(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	h := NewHandler(s, nil, nil, nil, createTestConfigWithSynthetic())

	body := `{"notifications":{"warning_threshold":70,"critical_threshold":90,"notify_warning":true,"notify_critical":true,"notify_reset":false,"cooldown_minutes":15,"overrides":[{"quota_key":"subscription","provider":"synthetic","warning":60,"critical":85,"is_absolute":false}]}}`
	req := httptest.NewRequest(http.MethodPut, "/api/settings", strings.NewReader(body))
	rr := httptest.NewRecorder()
	h.UpdateSettings(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rr.Code, rr.Body.String())
	}
}

func TestHandler_UpdateSettings_NotificationsStoreError(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	s.Close()
	cfg := createTestConfigWithSynthetic()
	h := NewHandler(s, nil, nil, nil, cfg)
	body := `{"notifications":{"warning_threshold":70,"critical_threshold":90,"cooldown_minutes":5}}`
	req := httptest.NewRequest(http.MethodPut, "/api/settings", strings.NewReader(body))
	rr := httptest.NewRecorder()
	h.UpdateSettings(rr, req)
	if rr.Code != http.StatusInternalServerError {
		t.Errorf("expected 500, got %d", rr.Code)
	}
}
