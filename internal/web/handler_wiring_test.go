package web

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/onllm-dev/onwatch/v2/internal/store"
	"github.com/onllm-dev/onwatch/v2/internal/tracker"
)

// TestNewHandler_WithAllFields exercises NewHandler with more optional fields set.
func TestNewHandler_WithAllFields(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	tr := tracker.New(s, nil)
	cfg := createTestConfigWithAllProviders()

	// Test with zaiTracker variadic arg
	zaiTr := tracker.NewZaiTracker(s, nil)
	h := NewHandler(s, tr, nil, nil, cfg, zaiTr)

	if h == nil {
		t.Fatal("expected non-nil handler")
	}

	// Test setting additional trackers
	anthTr := tracker.NewAnthropicTracker(s, nil)
	h.SetAnthropicTracker(anthTr)

	// Make a simple request to exercise the handler
	req := httptest.NewRequest(http.MethodGet, "/api/current?provider=synthetic", nil)
	rr := httptest.NewRecorder()
	h.Current(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", rr.Code)
	}
}
