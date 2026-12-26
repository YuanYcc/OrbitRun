package web

import (
	"encoding/json"
	"math"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/onllm-dev/onwatch/v2/internal/store"
)

func TestHandler_LoggingHistory_UnknownProviderReturnsError(t *testing.T) {
	t.Parallel()
	cfg := createTestConfigWithAll()
	h := NewHandler(nil, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/logging-history?provider=unknown", nil)
	rr := httptest.NewRecorder()
	h.LoggingHistory(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Fatalf("expected status 400, got %d", rr.Code)
	}

	var response map[string]string
	if err := json.Unmarshal(rr.Body.Bytes(), &response); err != nil {
		t.Fatalf("failed to parse JSON: %v", err)
	}
	if response["error"] != "unknown provider: unknown" {
		t.Fatalf("unexpected error message: %q", response["error"])
	}
}

func TestHandler_LoggingHistoryRangeAndLimit(t *testing.T) {
	t.Parallel()
	h := NewHandler(nil, nil, nil, nil, nil)

	t.Run("defaults", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/logging-history", nil)
		before := time.Now().UTC()
		start, end, limit := h.loggingHistoryRangeAndLimit(req)
		after := time.Now().UTC()

		if limit != 30*24*60 {
			t.Fatalf("default limit = %d, want %d", limit, 30*24*60)
		}
		if end.Before(before) || end.After(after) {
			t.Fatalf("end %v not within invocation window [%v, %v]", end, before, after)
		}

		expectDuration := 30 * 24 * time.Hour
		gotDuration := end.Sub(start)
		if math.Abs(gotDuration.Seconds()-expectDuration.Seconds()) > 2 {
			t.Fatalf("duration = %v, want about %v", gotDuration, expectDuration)
		}
	})

	t.Run("range and limit clamp", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/logging-history?range=7&limit=999999", nil)
		start, end, limit := h.loggingHistoryRangeAndLimit(req)

		if limit != 50000 {
			t.Fatalf("clamped limit = %d, want 50000", limit)
		}

		expectDuration := 7 * 24 * time.Hour
		gotDuration := end.Sub(start)
		if math.Abs(gotDuration.Seconds()-expectDuration.Seconds()) > 2 {
			t.Fatalf("duration = %v, want about %v", gotDuration, expectDuration)
		}
	})

	t.Run("invalid range keeps default and positive custom limit", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/logging-history?range=31&limit=123", nil)
		start, end, limit := h.loggingHistoryRangeAndLimit(req)

		if limit != 123 {
			t.Fatalf("limit = %d, want 123", limit)
		}

		expectDuration := 30 * 24 * time.Hour
		gotDuration := end.Sub(start)
		if math.Abs(gotDuration.Seconds()-expectDuration.Seconds()) > 2 {
			t.Fatalf("duration = %v, want about %v", gotDuration, expectDuration)
		}
	})
}

// TestHandler_LoggingHistory_DefaultUnknown returns an error for unknown provider.
func TestHandler_LoggingHistory_DefaultUnknown(t *testing.T) {
	t.Parallel()
	cfg := createTestConfigWithSynthetic()
	h := NewHandler(nil, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/logging-history?provider=unknown", nil)
	rr := httptest.NewRecorder()
	h.LoggingHistory(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Errorf("expected status 400, got %d", rr.Code)
	}

	var response map[string]string
	if err := json.Unmarshal(rr.Body.Bytes(), &response); err != nil {
		t.Fatalf("failed to parse JSON: %v", err)
	}
	if response["error"] != "unknown provider: unknown" {
		t.Errorf("unexpected error message: %q", response["error"])
	}
}

// TestHandler_LoggingHistory_WithLimitParam exercises custom limit.
func TestHandler_LoggingHistory_WithLimitParam(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithSynthetic()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/logging-history?provider=synthetic&range=1&limit=100", nil)
	rr := httptest.NewRecorder()
	h.LoggingHistory(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}
}

// TestHandler_LoggingHistory_DefaultProvider exercises the default switch branch.
func TestHandler_LoggingHistory_DefaultProvider(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	h := NewHandler(s, nil, nil, nil, createTestConfigWithSynthetic())

	req := httptest.NewRequest(http.MethodGet, "/api/logging-history?provider=unknown", nil)
	rr := httptest.NewRecorder()
	h.LoggingHistory(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", rr.Code)
	}

	var response map[string]string
	if err := json.Unmarshal(rr.Body.Bytes(), &response); err != nil {
		t.Fatalf("failed to parse JSON: %v", err)
	}
	if response["error"] != "unknown provider: unknown" {
		t.Fatalf("unexpected error message: %q", response["error"])
	}
}
