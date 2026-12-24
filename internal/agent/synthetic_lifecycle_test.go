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

func TestSyntheticAgent_PollErrorBranches(t *testing.T) {
	t.Run("fetch error", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusUnauthorized)
			fmt.Fprint(w, `{"error":"unauthorized"}`)
		}))
		defer server.Close()

		s, err := store.New(":memory:")
		if err != nil {
			t.Fatalf("store.New: %v", err)
		}
		defer s.Close()

		client := api.NewClient("bad", slog.Default(), api.WithBaseURL(server.URL))
		tr := tracker.New(s, nil)
		ag := New(client, s, tr, time.Second, slog.Default(), nil)
		ag.poll(context.Background())

		latest, err := s.QueryLatest()
		if err != nil {
			t.Fatalf("QueryLatest: %v", err)
		}
		if latest != nil {
			t.Fatal("expected no snapshot on fetch error")
		}
	})

	t.Run("store/tracker errors are handled", func(t *testing.T) {
		now := time.Now().UTC().Add(2 * time.Hour).Format(time.RFC3339Nano)
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprintf(w, `{"subscription":{"limit":1000,"requests":100,"renewsAt":"%s"},"search":{"hourly":{"limit":100,"requests":10,"renewsAt":"%s"}},"toolCallDiscounts":{"limit":100,"requests":5,"renewsAt":"%s"}}`, now, now, now)
		}))
		defer server.Close()

		s, err := store.New(":memory:")
		if err != nil {
			t.Fatalf("store.New: %v", err)
		}
		client := api.NewClient("ok", slog.Default(), api.WithBaseURL(server.URL))
		tr := tracker.New(s, nil)
		ag := New(client, s, tr, time.Second, slog.Default(), nil)

		_ = s.Close()
		ag.poll(context.Background()) // should not panic even when persistence fails
	})
}
