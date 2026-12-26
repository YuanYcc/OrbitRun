package web

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/onllm-dev/onwatch/v2/internal/store"
)

func TestHandlerHistoryMiniMaxAdditionalCoverage(t *testing.T) {
	t.Run("invalid range", func(t *testing.T) {
		s, err := store.New(":memory:")
		if err != nil {
			t.Fatalf("store.New: %v", err)
		}
		defer s.Close()

		h := NewHandler(s, nil, nil, nil, nil)
		rr := httptest.NewRecorder()
		h.historyMiniMax(rr, httptest.NewRequest(http.MethodGet, "/api/minimax/history?range=bad", nil))
		if rr.Code != http.StatusBadRequest {
			t.Fatalf("status = %d, want 400", rr.Code)
		}
	})

	t.Run("query error on closed store", func(t *testing.T) {
		s, err := store.New(":memory:")
		if err != nil {
			t.Fatalf("store.New: %v", err)
		}
		if err := s.Close(); err != nil {
			t.Fatalf("Close: %v", err)
		}
		h := NewHandler(s, nil, nil, nil, nil)
		rr := httptest.NewRecorder()
		h.historyMiniMax(rr, httptest.NewRequest(http.MethodGet, "/api/minimax/history?range=24h", nil))
		if rr.Code != http.StatusInternalServerError {
			t.Fatalf("status = %d, want 500", rr.Code)
		}
	})
}
