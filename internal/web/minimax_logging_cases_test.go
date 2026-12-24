package web

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/onllm-dev/onwatch/v2/internal/store"
)

func TestHandlerLoggingHistoryMiniMaxCoverage(t *testing.T) {
	t.Run("nil store", func(t *testing.T) {
		h := NewHandler(nil, nil, nil, nil, nil)
		rr := httptest.NewRecorder()
		h.loggingHistoryMiniMax(rr, httptest.NewRequest(http.MethodGet, "/api/logging-history?provider=minimax", nil))
		if rr.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", rr.Code)
		}
	})

	t.Run("query error", func(t *testing.T) {
		s, err := store.New(":memory:")
		if err != nil {
			t.Fatalf("store.New: %v", err)
		}
		if err := s.Close(); err != nil {
			t.Fatalf("Close: %v", err)
		}
		h := NewHandler(s, nil, nil, nil, nil)
		rr := httptest.NewRecorder()
		h.loggingHistoryMiniMax(rr, httptest.NewRequest(http.MethodGet, "/api/logging-history?provider=minimax", nil))
		if rr.Code != http.StatusInternalServerError {
			t.Fatalf("status = %d, want 500", rr.Code)
		}
	})

	t.Run("non-shared logs", func(t *testing.T) {
		s, err := store.New(":memory:")
		if err != nil {
			t.Fatalf("store.New: %v", err)
		}
		defer s.Close()

		base := time.Now().UTC().Add(-2 * time.Hour).Truncate(time.Second)
		for i := 0; i < 3; i++ {
			snap := testMiniMaxNonSharedSnapshot(base.Add(time.Duration(i)*20*time.Minute), 120+i*20, 80+i*15)
			if _, err := s.InsertMiniMaxSnapshot(snap, 2); err != nil {
				t.Fatalf("InsertMiniMaxSnapshot(%d): %v", i, err)
			}
		}

		h := NewHandler(s, nil, nil, nil, nil)
		req := httptest.NewRequest(http.MethodGet, "/api/logging-history?provider=minimax&range=1&limit=100", nil)
		rr := httptest.NewRecorder()
		h.loggingHistoryMiniMax(rr, req)
		if rr.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200 body=%s", rr.Code, rr.Body.String())
		}

		var resp struct {
			QuotaNames []string `json:"quotaNames"`
			Logs       []struct {
				CrossQuotas []struct {
					Name    string  `json:"name"`
					Value   float64 `json:"value"`
					Limit   float64 `json:"limit"`
					Percent float64 `json:"percent"`
				} `json:"crossQuotas"`
			} `json:"logs"`
		}
		if err := json.Unmarshal(rr.Body.Bytes(), &resp); err != nil {
			t.Fatalf("Unmarshal: %v", err)
		}
		if len(resp.QuotaNames) == 0 || len(resp.Logs) == 0 {
			t.Fatalf("expected quota names and logs, got %+v", resp)
		}
	})
}
