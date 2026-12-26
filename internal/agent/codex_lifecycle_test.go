package agent

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/onllm-dev/onwatch/v2/internal/api"
	"github.com/onllm-dev/onwatch/v2/internal/notify"
	"github.com/onllm-dev/onwatch/v2/internal/store"
	"github.com/onllm-dev/onwatch/v2/internal/tracker"
)

func TestCodexAgent_SetNotifier_NotifierCalledDuringPoll(t *testing.T) {
	t.Parallel()
	ag, st, _ := setupCodexTest(t)

	logger := slog.New(slog.NewJSONHandler(&bytes.Buffer{}, nil))
	notifier := notify.New(st, logger)
	ag.SetNotifier(notifier)

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	errCh := make(chan error, 1)
	go func() {
		errCh <- ag.Run(ctx)
	}()
	waitUntil(t, 2*time.Second, func() bool {
		latest, _ := st.QueryLatestCodex(store.DefaultCodexAccountID)
		return latest != nil
	}, "codex snapshot to be stored")
	cancel()
	waitForAgentStop(t, errCh, 2*time.Second)

	latest, _ := st.QueryLatestCodex(store.DefaultCodexAccountID)
	if latest == nil {
		t.Fatal("expected Codex snapshot after poll with notifier set")
	}
}

func TestCodexAgent_SetCredentialsRefresh(t *testing.T) {
	t.Parallel()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"plan_type":"pro","rate_limit":{"primary_window":{"used_percent":45.2,"reset_at":1766000000,"limit_window_seconds":18000}}}`))
	}))
	defer server.Close()

	str, err := store.New(":memory:")
	if err != nil {
		t.Fatalf("store.New: %v", err)
	}
	defer str.Close()

	logger := slog.New(slog.NewJSONHandler(&bytes.Buffer{}, nil))
	client := api.NewCodexClient("test-token", logger, api.WithCodexBaseURL(server.URL))
	tr := tracker.NewCodexTracker(str, logger)

	agent := NewCodexAgent(client, str, tr, 5*time.Second, logger, nil)

	// Set a credentials refresh function that returns non-expiring credentials.
	// The access token must be comfortably beyond the 6h refresh threshold, or
	// the proactive refresh path fires (and must not touch the real endpoint).
	agent.SetCredentialsRefresh(func() *api.CodexCredentials {
		return &api.CodexCredentials{
			AccessToken:  "test-token",
			RefreshToken: "test-refresh",
			ExpiresIn:    48 * time.Hour, // Not expiring soon
			ExpiresAt:    time.Now().Add(48 * time.Hour),
		}
	})
	// Safety net: a test must never reach the real OAuth endpoint.
	agent.oauthRefresh = func(ctx context.Context, refreshToken string) (*api.CodexOAuthTokenResponse, error) {
		return nil, api.ErrCodexOAuthRefreshFailed
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	errCh := make(chan error, 1)
	go func() {
		errCh <- agent.Run(ctx)
	}()
	<-ctx.Done()
	waitForAgentStop(t, errCh, 3*time.Second)

	latest, _ := str.QueryLatestCodex(1)
	if latest == nil {
		t.Fatal("expected Codex snapshot after poll")
	}
}

func TestCodexAgent_NewWithAccountAndAuthRetryNoToken(t *testing.T) {
	agent := NewCodexAgentWithAccount(nil, nil, nil, time.Second, nil, nil, 0)
	if agent.accountID != store.DefaultCodexAccountID {
		t.Fatalf("accountID = %d, want default %d", agent.accountID, store.DefaultCodexAccountID)
	}
	if agent.logger == nil {
		t.Fatal("expected default logger")
	}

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

	client := api.NewCodexClient("bad", slog.Default(), api.WithCodexBaseURL(server.URL))
	tr := tracker.NewCodexTracker(s, nil)
	ag := NewCodexAgent(client, s, tr, time.Second, slog.Default(), nil)
	ag.SetTokenRefresh(func() string { return "" }) // exercise "no token after re-read"

	ag.poll(context.Background())

	latest, err := s.QueryLatestCodex(store.DefaultCodexAccountID)
	if err != nil {
		t.Fatalf("QueryLatestCodex: %v", err)
	}
	if latest != nil {
		t.Fatal("expected no codex snapshot when auth retry has no token")
	}
}
