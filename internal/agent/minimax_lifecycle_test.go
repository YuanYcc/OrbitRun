package agent

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/onllm-dev/onwatch/v2/internal/api"
	"github.com/onllm-dev/onwatch/v2/internal/store"
	"github.com/onllm-dev/onwatch/v2/internal/tracker"
)

func TestMiniMaxAgent_NewAndPollErrorBranches(t *testing.T) {
	a := NewMiniMaxAgent(nil, nil, nil, time.Second, nil, nil)
	if a.logger == nil {
		t.Fatal("expected default logger for nil input")
	}

	t.Run("fetch error", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusUnauthorized)
			fmt.Fprint(w, `{"base_resp":{"status_code":1004,"status_msg":"unauthorized"}}`)
		}))
		defer server.Close()

		s, err := store.New(":memory:")
		if err != nil {
			t.Fatalf("store.New: %v", err)
		}
		defer s.Close()

		client := api.NewMiniMaxClient("bad", slog.Default(), api.WithMiniMaxBaseURL(server.URL))
		tr := tracker.NewMiniMaxTracker(s, nil)
		ag := NewMiniMaxAgent(client, s, tr, time.Second, slog.Default(), nil)
		ag.poll(context.Background())

		latest, err := s.QueryLatestMiniMax(2)
		if err != nil {
			t.Fatalf("QueryLatestMiniMax: %v", err)
		}
		if latest != nil {
			t.Fatal("expected no snapshot on fetch error")
		}
	})

	t.Run("store/tracker errors are handled", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprint(w, `{"base_resp":{"status_code":0,"status_msg":"ok"},"model_remains":[{"model_name":"MiniMax-M2","start_time":1771218000000,"end_time":1771236000000,"remains_time":205310,"current_interval_total_count":15000,"current_interval_usage_count":14077}]}`)
		}))
		defer server.Close()

		s, err := store.New(":memory:")
		if err != nil {
			t.Fatalf("store.New: %v", err)
		}
		client := api.NewMiniMaxClient("ok", slog.Default(), api.WithMiniMaxBaseURL(server.URL))
		tr := tracker.NewMiniMaxTracker(s, nil)
		ag := NewMiniMaxAgent(client, s, tr, time.Second, slog.Default(), nil)

		_ = s.Close()
		ag.poll(context.Background()) // should not panic even when inserts/process fail
	})
}
