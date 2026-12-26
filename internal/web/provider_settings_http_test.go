package web

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/onllm-dev/onwatch/v2/internal/config"
	"github.com/onllm-dev/onwatch/v2/internal/store"
	"github.com/onllm-dev/onwatch/v2/internal/testutil/testhome"
)

func TestProviderPollingValueCoverage(t *testing.T) {
	tests := []struct {
		name       string
		entry      interface{}
		wantValue  bool
		wantExists bool
	}{
		{
			name:       "map interface polling true",
			entry:      map[string]interface{}{"polling": true},
			wantValue:  true,
			wantExists: true,
		},
		{
			name:       "map interface polling false",
			entry:      map[string]interface{}{"polling": false},
			wantValue:  false,
			wantExists: true,
		},
		{
			name:       "map interface missing key",
			entry:      map[string]interface{}{"dashboard": false},
			wantValue:  true,
			wantExists: false,
		},
		{
			name:       "map interface bad type",
			entry:      map[string]interface{}{"polling": "yes"},
			wantValue:  false,
			wantExists: false,
		},
		{
			name:       "map bool polling false",
			entry:      map[string]bool{"polling": false},
			wantValue:  false,
			wantExists: true,
		},
		{
			name:       "map bool missing key",
			entry:      map[string]bool{"dashboard": true},
			wantValue:  false,
			wantExists: false,
		},
		{
			name:       "unsupported type",
			entry:      "invalid",
			wantValue:  true,
			wantExists: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gotValue, gotExists := providerPollingValue(tt.entry)
			if gotValue != tt.wantValue || gotExists != tt.wantExists {
				t.Fatalf("providerPollingValue() = (%v, %v), want (%v, %v)", gotValue, gotExists, tt.wantValue, tt.wantExists)
			}
		})
	}
}

func TestHandlerTryAutoDetectAdditionalCoverage(t *testing.T) {
	t.Run("nil config", func(t *testing.T) {
		h := NewHandler(nil, nil, nil, nil, nil)
		if h.tryAutoDetect("codex") {
			t.Fatal("expected auto-detect to fail with nil config")
		}
	})

	t.Run("anthropic and codex miss", func(t *testing.T) {
		home := t.TempDir()
		testhome.SetTestHome(t, home)
		t.Setenv("CODEX_HOME", filepath.Join(home, "codex-home"))

		h := NewHandler(nil, nil, nil, nil, &config.Config{})
		if h.tryAutoDetect("anthropic") {
			t.Fatal("expected anthropic auto-detect miss")
		}
		if h.tryAutoDetect("codex") {
			t.Fatal("expected codex auto-detect miss")
		}
	})

	t.Run("anthropic success from credentials file", func(t *testing.T) {
		home := t.TempDir()
		testhome.SetTestHome(t, home)
		credsDir := filepath.Join(home, ".claude")
		if err := os.MkdirAll(credsDir, 0o755); err != nil {
			t.Fatalf("MkdirAll: %v", err)
		}
		if err := os.WriteFile(filepath.Join(credsDir, ".credentials.json"), []byte(`{"claudeAiOauth":{"accessToken":"anth-auto-token"}}`), 0o600); err != nil {
			t.Fatalf("WriteFile: %v", err)
		}

		cfg := &config.Config{}
		h := NewHandler(nil, nil, nil, nil, cfg)
		if !h.tryAutoDetect("anthropic") {
			t.Fatal("expected anthropic auto-detect success")
		}
		if cfg.AnthropicToken != "anth-auto-token" || !cfg.AnthropicAutoToken {
			t.Fatalf("unexpected anthropic config: %+v", cfg)
		}
	})

	t.Run("antigravity case path", func(t *testing.T) {
		h := NewHandler(nil, nil, nil, nil, &config.Config{})
		_ = h.tryAutoDetect("antigravity")
	})
}

func TestHandlerReloadProvidersCoverage(t *testing.T) {
	t.Run("rejects non-post", func(t *testing.T) {
		h := NewHandler(nil, nil, nil, nil, &config.Config{})
		rr := httptest.NewRecorder()
		h.ReloadProviders(rr, httptest.NewRequest(http.MethodGet, "/api/providers/reload", nil))
		if rr.Code != http.StatusMethodNotAllowed {
			t.Fatalf("status = %d, want 405", rr.Code)
		}
	})

	t.Run("fails without config", func(t *testing.T) {
		h := NewHandler(nil, nil, nil, nil, nil)
		rr := httptest.NewRecorder()
		h.ReloadProviders(rr, httptest.NewRequest(http.MethodPost, "/api/providers/reload", nil))
		if rr.Code != http.StatusInternalServerError {
			t.Fatalf("status = %d, want 500", rr.Code)
		}
	})

	t.Run("config load failure", func(t *testing.T) {
		t.Setenv("SYNTHETIC_API_KEY", "bad-key")
		t.Setenv("ONWATCH_PORT", "9211")
		t.Setenv("ONWATCH_POLL_INTERVAL", "120")

		h := NewHandler(nil, nil, nil, nil, &config.Config{})
		rr := httptest.NewRecorder()
		h.ReloadProviders(rr, httptest.NewRequest(http.MethodPost, "/api/providers/reload", nil))
		if rr.Code != http.StatusInternalServerError {
			t.Fatalf("status = %d, want 500 body=%s", rr.Code, rr.Body.String())
		}
	})

	t.Run("reloads and reconciles polling", func(t *testing.T) {
		oldWD, err := os.Getwd()
		if err != nil {
			t.Fatalf("Getwd: %v", err)
		}
		tmpWD := t.TempDir()
		if err := os.Chdir(tmpWD); err != nil {
			t.Fatalf("Chdir(tmp): %v", err)
		}
		defer func() {
			_ = os.Chdir(oldWD)
		}()

		home := t.TempDir()
		codexHome := t.TempDir()
		testhome.SetTestHome(t, home)
		t.Setenv("CODEX_HOME", codexHome)
		t.Setenv("SYNTHETIC_API_KEY", "syn_reload_key")
		t.Setenv("ZAI_API_KEY", "")
		t.Setenv("ANTHROPIC_TOKEN", "")
		t.Setenv("COPILOT_TOKEN", "")
		t.Setenv("CODEX_TOKEN", "")
		t.Setenv("MINIMAX_API_KEY", "")
		t.Setenv("ONWATCH_PORT", "9211")
		t.Setenv("ONWATCH_POLL_INTERVAL", "120")

		s, err := store.New(":memory:")
		if err != nil {
			t.Fatalf("store.New: %v", err)
		}
		defer s.Close()

		if err := s.SetSetting("provider_visibility", `{"synthetic":{"polling":true,"dashboard":true},"zai":{"polling":false,"dashboard":true}}`); err != nil {
			t.Fatalf("SetSetting(provider_visibility): %v", err)
		}

		controller := &mockProviderAgentController{running: map[string]bool{}}
		h := NewHandler(s, nil, nil, nil, &config.Config{})
		h.SetAgentManager(controller)

		rr := httptest.NewRecorder()
		h.ReloadProviders(rr, httptest.NewRequest(http.MethodPost, "/api/providers/reload", nil))
		if rr.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200 body=%s", rr.Code, rr.Body.String())
		}
		if !containsString(controller.started, "synthetic") {
			t.Fatalf("expected synthetic to start, started=%v", controller.started)
		}
		if !containsString(controller.stopped, "zai") {
			t.Fatalf("expected zai to be stopped, stopped=%v", controller.stopped)
		}
	})
}

func TestSanitizeProviderSettings_ValidValues(t *testing.T) {
	t.Parallel()
	settings := map[string]interface{}{
		"codex": map[string]interface{}{
			"display_mode": "available",
		},
		"anthropic": map[string]interface{}{
			"source":       "statusline",
			"cc_detection": "off",
		},
		"zai": map[string]interface{}{
			"region": "cn",
		},
	}

	sanitizeProviderSettings(settings)

	// Valid values should pass through unchanged
	codex := settings["codex"].(map[string]interface{})
	if codex["display_mode"] != "available" {
		t.Errorf("display_mode = %q, want %q", codex["display_mode"], "available")
	}
	anthropic := settings["anthropic"].(map[string]interface{})
	if anthropic["source"] != "statusline" {
		t.Errorf("source = %q, want %q", anthropic["source"], "statusline")
	}
	if anthropic["cc_detection"] != "off" {
		t.Errorf("cc_detection = %q, want %q", anthropic["cc_detection"], "off")
	}
	zai := settings["zai"].(map[string]interface{})
	if zai["region"] != "cn" {
		t.Errorf("zai region = %q, want %q", zai["region"], "cn")
	}
}

func TestSanitizeProviderSettings_InvalidValuesReset(t *testing.T) {
	t.Parallel()
	settings := map[string]interface{}{
		"codex": map[string]interface{}{
			"display_mode": "bogus",
		},
		"anthropic": map[string]interface{}{
			"source":       "invalid_source",
			"cc_detection": "maybe",
		},
		"zai": map[string]interface{}{
			"region": "mars",
		},
		"minimax": map[string]interface{}{
			"region": "eu",
		},
	}

	sanitizeProviderSettings(settings)

	codex := settings["codex"].(map[string]interface{})
	if codex["display_mode"] != "usage" {
		t.Errorf("display_mode = %q, want %q (should reset to default)", codex["display_mode"], "usage")
	}
	anthropic := settings["anthropic"].(map[string]interface{})
	if anthropic["source"] != "auto" {
		t.Errorf("source = %q, want %q (should reset to default)", anthropic["source"], "auto")
	}
	if anthropic["cc_detection"] != "on" {
		t.Errorf("cc_detection = %q, want %q (should reset to default)", anthropic["cc_detection"], "on")
	}
	zai := settings["zai"].(map[string]interface{})
	if zai["region"] != "global" {
		t.Errorf("zai region = %q, want %q (should reset to default)", zai["region"], "global")
	}
	minimax := settings["minimax"].(map[string]interface{})
	if minimax["region"] != "global" {
		t.Errorf("minimax region = %q, want %q (should reset to default)", minimax["region"], "global")
	}
}

func TestSanitizeProviderSettings_NonEnumFieldsUntouched(t *testing.T) {
	t.Parallel()
	settings := map[string]interface{}{
		"codex": map[string]interface{}{
			"profiles_dir": "/custom/path",
			"display_mode": "available",
		},
		"anthropic": map[string]interface{}{
			"api_poll_cycle_interval": float64(20),
			"staleness_minutes":       float64(10),
			"source":                  "api",
		},
	}

	sanitizeProviderSettings(settings)

	codex := settings["codex"].(map[string]interface{})
	if codex["profiles_dir"] != "/custom/path" {
		t.Errorf("profiles_dir should be untouched, got %q", codex["profiles_dir"])
	}
	anthropic := settings["anthropic"].(map[string]interface{})
	if anthropic["api_poll_cycle_interval"] != float64(20) {
		t.Errorf("api_poll_cycle_interval should be untouched, got %v", anthropic["api_poll_cycle_interval"])
	}
}

func TestSanitizeProviderSettings_EmptyAndMissing(t *testing.T) {
	t.Parallel()
	// Empty provider map
	settings := map[string]interface{}{
		"codex": map[string]interface{}{},
	}
	sanitizeProviderSettings(settings) // should not panic

	// Missing provider
	settings2 := map[string]interface{}{
		"openrouter": map[string]interface{}{
			"api_key": "sk-test",
		},
	}
	sanitizeProviderSettings(settings2) // should not panic

	// Non-map provider value
	settings3 := map[string]interface{}{
		"codex": "not-a-map",
	}
	sanitizeProviderSettings(settings3) // should not panic
}

func TestProviderSettings_CodexPaceMode(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()
	h := NewHandler(s, nil, nil, nil, createTestConfigWithCodex())

	// Save pace_mode via provider_settings
	body := `{"provider_settings":{"codex":{"pace_mode":"5-day"}}}`
	req := httptest.NewRequest(http.MethodPut, "/api/settings", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()
	h.UpdateSettings(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("save failed: %d %s", rr.Code, rr.Body.String())
	}

	// Verify getCodexPaceMode reads it
	if mode := h.getCodexPaceMode(); mode != "5-day" {
		t.Errorf("getCodexPaceMode() = %q, want 5-day", mode)
	}

	// Update to 6-day
	body = `{"provider_settings":{"codex":{"pace_mode":"6-day"}}}`
	req = httptest.NewRequest(http.MethodPut, "/api/settings", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rr = httptest.NewRecorder()
	h.UpdateSettings(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("save failed: %d %s", rr.Code, rr.Body.String())
	}

	if mode := h.getCodexPaceMode(); mode != "6-day" {
		t.Errorf("getCodexPaceMode() = %q, want 6-day", mode)
	}

	// Default when unset
	s2, _ := store.New(":memory:")
	defer s2.Close()
	h2 := NewHandler(s2, nil, nil, nil, createTestConfigWithCodex())
	if mode := h2.getCodexPaceMode(); mode != "calendar" {
		t.Errorf("default getCodexPaceMode() = %q, want calendar", mode)
	}
}
