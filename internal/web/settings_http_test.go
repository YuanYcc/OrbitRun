package web

import (
	"encoding/json"
	"html/template"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"github.com/onllm-dev/onwatch/v2/internal/store"
)

func TestHandlerSettingsPageTemplateError(t *testing.T) {
	h := NewHandler(nil, nil, nil, nil, createTestConfigWithSynthetic())
	// Missing layout.html template forces execution failure branch.
	h.settingsTmpl = template.New("broken")

	req := httptest.NewRequest(http.MethodGet, "/settings", nil)
	rr := httptest.NewRecorder()
	h.SettingsPage(rr, req)

	if rr.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", rr.Code)
	}
}

func TestHandler_SettingsPage_RendersHTML(t *testing.T) {
	t.Parallel()
	cfg := createTestConfigWithSynthetic()
	h := NewHandler(nil, nil, nil, nil, cfg)
	h.SetVersion("2.5.0")

	req := httptest.NewRequest(http.MethodGet, "/settings", nil)
	rr := httptest.NewRecorder()
	h.SettingsPage(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}
	ct := rr.Header().Get("Content-Type")
	if !strings.Contains(ct, "text/html") {
		t.Errorf("expected text/html, got %s", ct)
	}
	body := rr.Body.String()
	if !regexp.MustCompile("<option value=\"auto\" selected(?: [^>]*)?>Auto \\(Recommended\\)</option>").MatchString(body) {
		t.Error("expected settings page to default SMTP protocol to auto mode")
	}
	if !strings.Contains(body, "Use None only for plaintext SMTP.") {
		t.Error("expected SMTP protocol hint in settings page")
	}
}

func TestHandler_AutoRefreshTokensSetting(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithSynthetic()
	h := NewHandler(s, nil, nil, nil, cfg)

	// Default: enabled
	req := httptest.NewRequest(http.MethodGet, "/api/settings", nil)
	rr := httptest.NewRecorder()
	h.GetSettings(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("GET status %d", rr.Code)
	}
	var got map[string]interface{}
	if err := json.Unmarshal(rr.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if got["auto_refresh_tokens"] != true {
		t.Fatalf("default auto_refresh_tokens = %v, want true", got["auto_refresh_tokens"])
	}

	// Disable
	body := strings.NewReader(`{"auto_refresh_tokens":false}`)
	req = httptest.NewRequest(http.MethodPut, "/api/settings", body)
	req.Header.Set("Content-Type", "application/json")
	rr = httptest.NewRecorder()
	h.UpdateSettings(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("PUT status %d body %s", rr.Code, rr.Body.String())
	}
	if s.AutoRefreshTokensEnabled() {
		t.Fatal("store still reports enabled after false")
	}

	// GET reflects off
	req = httptest.NewRequest(http.MethodGet, "/api/settings", nil)
	rr = httptest.NewRecorder()
	h.GetSettings(rr, req)
	got = map[string]interface{}{}
	_ = json.Unmarshal(rr.Body.Bytes(), &got)
	if got["auto_refresh_tokens"] != false {
		t.Fatalf("after disable auto_refresh_tokens = %v, want false", got["auto_refresh_tokens"])
	}
}

func TestHandler_UpdateSettings_MethodNotAllowed(t *testing.T) {
	t.Parallel()
	cfg := createTestConfigWithSynthetic()
	h := NewHandler(nil, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/settings", nil)
	rr := httptest.NewRecorder()

	// UpdateSettings checks for PUT method
	h.UpdateSettings(rr, req)

	if rr.Code != http.StatusMethodNotAllowed {
		t.Errorf("expected status 405, got %d", rr.Code)
	}
}

func TestHandler_UpdateSettings_StoreNotAvailable(t *testing.T) {
	t.Parallel()
	cfg := createTestConfigWithSynthetic()
	h := NewHandler(nil, nil, nil, nil, cfg)

	body := `{"timezone":"UTC"}`
	req := httptest.NewRequest(http.MethodPut, "/api/settings", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Requested-With", "XMLHttpRequest")
	w := httptest.NewRecorder()

	h.UpdateSettings(w, req)

	if w.Code != http.StatusInternalServerError {
		t.Errorf("expected 500 for no store, got %d", w.Code)
	}
}

// TestHandler_SettingsPage_ReturnsHTMLWithCacheControl verifies cache-control header is set.
func TestHandler_SettingsPage_ReturnsHTMLWithCacheControl(t *testing.T) {
	t.Parallel()
	cfg := createTestConfigWithSynthetic()
	h := NewHandler(nil, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/settings", nil)
	rr := httptest.NewRecorder()
	h.SettingsPage(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}

	cc := rr.Header().Get("Cache-Control")
	if cc != "no-store" {
		t.Errorf("expected Cache-Control: no-store, got %s", cc)
	}

	body := rr.Body.String()
	if !strings.Contains(body, "<!DOCTYPE html>") {
		t.Error("expected HTML document in response")
	}
}

// TestHandler_SettingsPage_WithVersion verifies version is passed to template.
func TestHandler_SettingsPage_WithVersion(t *testing.T) {
	t.Parallel()
	cfg := createTestConfigWithSynthetic()
	h := NewHandler(nil, nil, nil, nil, cfg)
	h.SetVersion("1.2.3")

	req := httptest.NewRequest(http.MethodGet, "/settings", nil)
	rr := httptest.NewRecorder()
	h.SettingsPage(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}

	body := rr.Body.String()
	if !strings.Contains(body, "1.2.3") {
		t.Errorf("expected version 1.2.3 in response body")
	}
}

// TestHandler_UpdateSettings_InvalidJSON returns 400.
func TestHandler_UpdateSettings_InvalidJSON(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithSynthetic()
	h := NewHandler(s, nil, nil, nil, cfg)

	body := strings.NewReader(`{invalid`)
	req := httptest.NewRequest(http.MethodPut, "/api/settings", body)
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()
	h.UpdateSettings(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Errorf("expected status 400, got %d", rr.Code)
	}
}

// TestHandler_UpdateSettings_NilStore returns 500.
func TestHandler_UpdateSettings_NilStore(t *testing.T) {
	t.Parallel()
	cfg := createTestConfigWithSynthetic()
	h := NewHandler(nil, nil, nil, nil, cfg)

	body := strings.NewReader(`{"notification_email": "test@example.com"}`)
	req := httptest.NewRequest(http.MethodPut, "/api/settings", body)
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()
	h.UpdateSettings(rr, req)

	if rr.Code != http.StatusInternalServerError {
		t.Errorf("expected status 500, got %d; body: %s", rr.Code, rr.Body.String())
	}
}

// TestHandler_GetSettings_NilStore returns 200 with empty data (nil store is tolerated).
func TestHandler_GetSettings_NilStore(t *testing.T) {
	t.Parallel()
	cfg := createTestConfigWithSynthetic()
	h := NewHandler(nil, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/settings", nil)
	rr := httptest.NewRecorder()
	h.GetSettings(rr, req)

	// nil store is tolerated - handler returns 200 with empty/default settings
	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}

	var response map[string]interface{}
	if err := json.Unmarshal(rr.Body.Bytes(), &response); err != nil {
		t.Fatalf("failed to parse JSON: %v", err)
	}
	if _, ok := response["timezone"]; !ok {
		t.Error("expected timezone field in settings response")
	}
}

// TestHandler_UpdateSettings_NilStoreExtra covers nil store returns 500.
func TestHandler_UpdateSettings_NilStoreExtra(t *testing.T) {
	t.Parallel()
	cfg := createTestConfigWithSynthetic()
	h := NewHandler(nil, nil, nil, nil, cfg)

	body := strings.NewReader(`{"timezone":"America/New_York"}`)
	req := httptest.NewRequest(http.MethodPut, "/api/settings", body)
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()
	h.UpdateSettings(rr, req)

	if rr.Code != http.StatusInternalServerError {
		t.Errorf("expected 500, got %d", rr.Code)
	}
}

// TestHandler_UpdateSettings_MethodNotAllowedExtra covers the 405 path (second variant).
func TestHandler_UpdateSettings_MethodNotAllowedExtra(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithSynthetic()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/settings", nil)
	rr := httptest.NewRecorder()
	h.UpdateSettings(rr, req)

	if rr.Code != http.StatusMethodNotAllowed {
		t.Errorf("expected 405, got %d", rr.Code)
	}
}

// TestHandler_GetSettings_WithData exercises the full path with real settings.
func TestHandler_GetSettings_WithData(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	// Set some settings
	s.SetSetting("timezone", "America/New_York")
	s.SetSetting("smtp", `{"host":"smtp.example.com","port":587,"username":"user","password":"secret"}`)
	s.SetSetting("notifications", `{"email":true,"push":false}`)
	s.SetSetting("hidden_insights", `["cycle_utilization"]`)

	cfg := createTestConfigWithSynthetic()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/settings", nil)
	rr := httptest.NewRecorder()
	h.GetSettings(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected 200, got %d; body: %s", rr.Code, rr.Body.String())
	}

	var response map[string]interface{}
	if err := json.Unmarshal(rr.Body.Bytes(), &response); err != nil {
		t.Fatalf("failed to parse JSON: %v", err)
	}

	if response["timezone"] != "America/New_York" {
		t.Errorf("expected timezone America/New_York, got %v", response["timezone"])
	}
	smtp, ok := response["smtp"].(map[string]interface{})
	if !ok {
		t.Fatal("expected smtp map in response")
	}
	if smtp["password"] != "" {
		t.Error("expected masked password to be empty string")
	}
	if smtp["password_set"] != true {
		t.Error("expected password_set to be true")
	}
}

// TestHandler_SettingsPage_WithStore exercises the settings page with a store.
func TestHandler_SettingsPage_WithStore(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithAllProviders()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/settings", nil)
	rr := httptest.NewRecorder()
	h.SettingsPage(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected 200, got %d; body: %s", rr.Code, rr.Body.String())
	}
}

// TestHandler_SettingsPage_WithAllFields exercises SettingsPage with all template data.
func TestHandler_SettingsPage_WithAllFields(t *testing.T) {
	t.Parallel()
	cfg := createTestConfigWithSynthetic()
	h := NewHandler(nil, nil, nil, nil, cfg)
	h.SetVersion("2.0.0")

	req := httptest.NewRequest(http.MethodGet, "/settings", nil)
	rr := httptest.NewRecorder()
	h.SettingsPage(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}

	body := rr.Body.String()
	if !strings.Contains(body, "2.0.0") {
		t.Error("expected version 2.0.0 in response")
	}

	ct := rr.Header().Get("Content-Type")
	if !strings.Contains(ct, "text/html") {
		t.Errorf("expected text/html content type, got %s", ct)
	}

	cc := rr.Header().Get("Cache-Control")
	if cc != "no-store" {
		t.Errorf("expected Cache-Control no-store, got %s", cc)
	}
}

// TestHandler_GetSettings_NilStore exercises nil store in GetSettings.
func TestHandler_GetSettings_NilStoreCov(t *testing.T) {
	t.Parallel()
	h := NewHandler(nil, nil, nil, nil, createTestConfigWithSynthetic())

	req := httptest.NewRequest(http.MethodGet, "/api/settings", nil)
	rr := httptest.NewRecorder()
	h.GetSettings(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}
}

// TestHandler_SettingsPage_Render exercises SettingsPage rendering.
func TestHandler_SettingsPage_Render(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	h := NewHandler(s, nil, nil, nil, createTestConfigWithSynthetic())

	req := httptest.NewRequest(http.MethodGet, "/settings", nil)
	rr := httptest.NewRecorder()
	h.SettingsPage(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}
	ct := rr.Header().Get("Content-Type")
	if !strings.Contains(ct, "text/html") {
		t.Errorf("expected text/html content type, got %s", ct)
	}
}

// TestHandler_UpdateSettings_NilStore exercises nil store branch.
func TestHandler_UpdateSettings_NilStoreCov(t *testing.T) {
	t.Parallel()
	h := NewHandler(nil, nil, nil, nil, createTestConfigWithSynthetic())

	body := `{"timezone":"UTC"}`
	req := httptest.NewRequest(http.MethodPut, "/api/settings", strings.NewReader(body))
	rr := httptest.NewRecorder()
	h.UpdateSettings(rr, req)

	if rr.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d", rr.Code)
	}
}

// TestHandler_UpdateSettings_MultipleFields exercises saving multiple settings in one request.
func TestHandler_UpdateSettings_MultipleFields(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	h := NewHandler(s, nil, nil, nil, createTestConfigWithSynthetic())

	body := `{"timezone":"UTC","hidden_insights":["variance"],"provider_visibility":{"synthetic":{"dashboard":true}}}`
	req := httptest.NewRequest(http.MethodPut, "/api/settings", strings.NewReader(body))
	rr := httptest.NewRecorder()
	h.UpdateSettings(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rr.Code, rr.Body.String())
	}
}

func TestHandler_SettingsPage_NoAuth(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithSynthetic()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/settings", nil)
	rr := httptest.NewRecorder()
	h.SettingsPage(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", rr.Code)
	}
}

func TestHandler_GetSettings_StoreError(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	s.Close()
	cfg := createTestConfigWithSynthetic()
	h := NewHandler(s, nil, nil, nil, cfg)
	req := httptest.NewRequest(http.MethodGet, "/api/settings", nil)
	rr := httptest.NewRecorder()
	h.GetSettings(rr, req)
	// GetSettings may return partial data on store error
	if rr.Code != http.StatusOK && rr.Code != http.StatusInternalServerError {
		t.Errorf("expected 200 or 500, got %d", rr.Code)
	}
}
