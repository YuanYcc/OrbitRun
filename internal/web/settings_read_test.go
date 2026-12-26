package web

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/onllm-dev/onwatch/v2/internal/config"
)

func TestSettingsUpdatePreservesUnreadableCredentials(t *testing.T) {
	h, db, _ := newReconcileHandler(t, &config.Config{}, map[string]bool{})
	const broken = `{"opencode":{"api_key":"private"}`
	if err := db.SetSetting("provider_settings", broken); err != nil {
		t.Fatal(err)
	}
	for _, body := range []string{`{"provider_settings":{}}`, `{"provider_settings":{"codex":{"pace_mode":"calendar"}}}`} {
		rr := httptest.NewRecorder()
		h.UpdateSettings(rr, httptest.NewRequest(http.MethodPut, "/api/settings", strings.NewReader(body)))
		if rr.Code != http.StatusInternalServerError || strings.Contains(rr.Body.String(), "private") {
			t.Fatalf("status %d, expected safe failure", rr.Code)
		}
		if got, err := db.GetSetting("provider_settings"); err != nil || got != broken {
			t.Fatal("corrupt settings were overwritten")
		}
	}
}

func TestAlibabaMetadataDoesNotUsePartialCookies(t *testing.T) {
	if alibabaAccountHasCookies(`{"cookies":"private","region":42}`) {
		t.Fatal("partial account was accepted")
	}
}

func TestSettingsEncodingFailure(t *testing.T) {
	h, _, _ := newReconcileHandler(t, &config.Config{}, map[string]bool{})
	rr := httptest.NewRecorder()
	value, ok := h.encodeForStorage(rr, make(chan int))
	if ok || value != nil || rr.Code != http.StatusInternalServerError {
		t.Fatalf("unsupported setting accepted, code %d", rr.Code)
	}
}
