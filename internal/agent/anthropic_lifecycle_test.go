package agent

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/onllm-dev/onwatch/v2/internal/api"
	"github.com/onllm-dev/onwatch/v2/internal/notify"
	"github.com/onllm-dev/onwatch/v2/internal/store"
	"github.com/onllm-dev/onwatch/v2/internal/testutil/testhome"
	"github.com/onllm-dev/onwatch/v2/internal/tracker"
)

func TestAnthropicAgent_SetPollingCheck_DisablesPolling(t *testing.T) {
	t.Parallel()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(anthropicResponse(45.2, 12.8)))
	}))
	defer server.Close()

	str, err := store.New(":memory:")
	if err != nil {
		t.Fatalf("store.New: %v", err)
	}
	defer str.Close()

	logger := slog.New(slog.NewJSONHandler(&bytes.Buffer{}, nil))
	client := api.NewAnthropicClient("test-token", logger, api.WithAnthropicBaseURL(server.URL+"/api/oauth/usage"))
	tr := tracker.NewAnthropicTracker(str, logger)

	agent := NewAnthropicAgent(client, str, tr, 50*time.Millisecond, logger, nil)
	agent.SetPollingCheck(func() bool { return false })

	ctx, cancel := context.WithTimeout(context.Background(), 800*time.Millisecond)
	defer cancel()

	errCh := make(chan error, 1)
	go func() {
		errCh <- agent.Run(ctx)
	}()
	<-ctx.Done()
	waitForAgentStop(t, errCh, 2*time.Second)

	latest, _ := str.QueryLatestAnthropic()
	if latest != nil {
		t.Error("expected no Anthropic snapshot when polling disabled")
	}
}

func TestAnthropicAgent_SetNotifier_NotifierCalledDuringPoll(t *testing.T) {
	t.Parallel()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(anthropicResponse(85.0, 30.0)))
	}))
	defer server.Close()

	str, err := store.New(":memory:")
	if err != nil {
		t.Fatalf("store.New: %v", err)
	}
	defer str.Close()

	logger := slog.New(slog.NewJSONHandler(&bytes.Buffer{}, nil))
	client := api.NewAnthropicClient("test-token", logger, api.WithAnthropicBaseURL(server.URL+"/api/oauth/usage"))
	tr := tracker.NewAnthropicTracker(str, logger)

	agent := NewAnthropicAgent(client, str, tr, 50*time.Millisecond, logger, nil)
	notifier := notify.New(str, logger)
	agent.SetNotifier(notifier)

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	errCh := make(chan error, 1)
	go func() {
		errCh <- agent.Run(ctx)
	}()

	waitUntil(t, 2*time.Second, func() bool {
		latest, _ := str.QueryLatestAnthropic()
		return latest != nil
	}, "anthropic snapshot to be stored")
	cancel()
	waitForAgentStop(t, errCh, 2*time.Second)

	latest, _ := str.QueryLatestAnthropic()
	if latest == nil {
		t.Fatal("expected Anthropic snapshot after poll with notifier set")
	}
}

func TestAnthropicAgent_SetCredentialsRefresh(t *testing.T) {
	t.Parallel()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(anthropicResponse(45.2, 12.8)))
	}))
	defer server.Close()

	str, err := store.New(":memory:")
	if err != nil {
		t.Fatalf("store.New: %v", err)
	}
	defer str.Close()

	logger := slog.New(slog.NewJSONHandler(&bytes.Buffer{}, nil))
	client := api.NewAnthropicClient("test-token", logger, api.WithAnthropicBaseURL(server.URL+"/api/oauth/usage"))
	tr := tracker.NewAnthropicTracker(str, logger)

	agent := NewAnthropicAgent(client, str, tr, 5*time.Second, logger, nil)

	// Set a credentials refresh function that returns non-expiring credentials
	agent.SetCredentialsRefresh(func() *api.AnthropicCredentials {
		return &api.AnthropicCredentials{
			AccessToken:  "test-token",
			RefreshToken: "test-refresh",
			ExpiresIn:    2 * time.Hour, // Not expiring soon
		}
	})

	// Run a single immediate poll
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	errCh := make(chan error, 1)
	go func() {
		errCh <- agent.Run(ctx)
	}()

	waitUntil(t, 4*time.Second, func() bool {
		latest, _ := str.QueryLatestAnthropic()
		return latest != nil
	}, "anthropic snapshot with credentials refresh to be stored")
	cancel()
	waitForAgentStop(t, errCh, 3*time.Second)

	// Verify poll completed
	latest, _ := str.QueryLatestAnthropic()
	if latest == nil {
		t.Fatal("expected Anthropic snapshot with credentials refresh set")
	}
}

// withAnthropicOAuthRedirect points OAuth token refresh at a mock server, so
// the test never reaches the real Anthropic endpoint whatever its URL is.
func withAnthropicOAuthRedirect(t *testing.T, oauthServerURL string) {
	t.Helper()
	api.SetOAuthURLForTest(oauthServerURL)
	t.Cleanup(func() { api.SetOAuthURLForTest(api.AnthropicOAuthTokenURL) })
}

func TestAnthropicAgent_PollRateLimitAndNoRetryToken(t *testing.T) {
	t.Run("rate limit without creds refresh", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusTooManyRequests)
			fmt.Fprint(w, `{"error":"rate_limited"}`)
		}))
		defer server.Close()

		s, err := store.New(":memory:")
		if err != nil {
			t.Fatalf("store.New: %v", err)
		}
		defer s.Close()

		client := api.NewAnthropicClient("tok", slog.Default(), api.WithAnthropicBaseURL(server.URL))
		tr := tracker.NewAnthropicTracker(s, nil)
		ag := NewAnthropicAgent(client, s, tr, time.Second, slog.Default(), nil)

		ag.poll(context.Background())
		latest, err := s.QueryLatestAnthropic()
		if err != nil {
			t.Fatalf("QueryLatestAnthropic: %v", err)
		}
		if latest != nil {
			t.Fatal("expected no snapshot on rate limit error without bypass")
		}
	})

	t.Run("auth error without retry token", func(t *testing.T) {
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

		client := api.NewAnthropicClient("tok", slog.Default(), api.WithAnthropicBaseURL(server.URL))
		tr := tracker.NewAnthropicTracker(s, nil)
		ag := NewAnthropicAgent(client, s, tr, time.Second, slog.Default(), nil)
		ag.SetTokenRefresh(func() string { return "" })

		ag.poll(context.Background())
		if ag.authFailCount != 0 || ag.authPaused {
			t.Fatalf("expected no auth pause without retry token, got failCount=%d paused=%v", ag.authFailCount, ag.authPaused)
		}
	})
}

func TestAnthropicAgent_PollAuthPauseAndResume(t *testing.T) {
	var requestCount atomic.Int32
	var allowSuccess atomic.Bool

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requestCount.Add(1)
		if allowSuccess.Load() && r.Header.Get("Authorization") == "Bearer resumed-token" {
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprint(w, anthropicResponse(33.3, 44.4))
			return
		}
		w.WriteHeader(http.StatusUnauthorized)
		fmt.Fprint(w, `{"error":"unauthorized"}`)
	}))
	defer server.Close()

	s, err := store.New(":memory:")
	if err != nil {
		t.Fatalf("store.New: %v", err)
	}
	defer s.Close()

	client := api.NewAnthropicClient("initial-token", slog.Default(), api.WithAnthropicBaseURL(server.URL))
	tr := tracker.NewAnthropicTracker(s, nil)
	ag := NewAnthropicAgent(client, s, tr, time.Second, slog.Default(), nil)

	currentToken := &atomic.Value{}
	currentToken.Store("stale-token")
	ag.SetTokenRefresh(func() string {
		return currentToken.Load().(string)
	})

	// Hit max consecutive auth failures to trigger pause.
	for i := 0; i < maxAuthFailures; i++ {
		ag.poll(context.Background())
	}
	if !ag.authPaused {
		t.Fatalf("expected authPaused=true after %d failures", maxAuthFailures)
	}
	if ag.authFailCount != maxAuthFailures {
		t.Fatalf("authFailCount = %d, want %d", ag.authFailCount, maxAuthFailures)
	}
	if ag.lastFailedToken != "stale-token" {
		t.Fatalf("lastFailedToken = %q, want stale-token", ag.lastFailedToken)
	}

	// While paused and token unchanged, poll should short-circuit without fetch.
	before := requestCount.Load()
	ag.poll(context.Background())
	if after := requestCount.Load(); after != before {
		t.Fatalf("requestCount changed while paused: before=%d after=%d", before, after)
	}

	// New token should lift pause and allow a successful poll.
	currentToken.Store("resumed-token")
	allowSuccess.Store(true)
	ag.poll(context.Background())

	if ag.authPaused {
		t.Fatal("expected auth pause to be lifted after token change")
	}
	if ag.authFailCount != 0 {
		t.Fatalf("authFailCount = %d, want 0 after successful resume", ag.authFailCount)
	}

	latest, err := s.QueryLatestAnthropic()
	if err != nil {
		t.Fatalf("QueryLatestAnthropic: %v", err)
	}
	if latest == nil {
		t.Fatal("expected snapshot after successful resume poll")
	}
}

func TestAnthropicAgent_PollRateLimitBypassWithOAuthRefresh(t *testing.T) {
	testhome.SetTestHome(t, t.TempDir())

	oauthServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"token_type":"Bearer","access_token":"oauth-new-token","refresh_token":"oauth-new-refresh","expires_in":3600,"scope":"user:inference"}`)
	}))
	defer oauthServer.Close()
	withAnthropicOAuthRedirect(t, oauthServer.URL)

	var quotaCalls atomic.Int32
	quotaServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := quotaCalls.Add(1)
		if n == 1 {
			w.WriteHeader(http.StatusTooManyRequests)
			fmt.Fprint(w, `{"error":"rate_limited"}`)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, anthropicResponse(22.2, 55.5))
	}))
	defer quotaServer.Close()

	s, err := store.New(":memory:")
	if err != nil {
		t.Fatalf("store.New: %v", err)
	}
	defer s.Close()

	client := api.NewAnthropicClient("stale-token", slog.Default(), api.WithAnthropicBaseURL(quotaServer.URL))
	tr := tracker.NewAnthropicTracker(s, nil)
	ag := NewAnthropicAgent(client, s, tr, time.Second, slog.Default(), nil)
	ag.isClaudeCodeRunning = func() bool { return false }
	ag.SetCredentialsRefresh(func() *api.AnthropicCredentials {
		return &api.AnthropicCredentials{
			AccessToken:  "stale-token",
			RefreshToken: "refresh-token",
			ExpiresAt:    time.Now().Add(2 * time.Hour),
			ExpiresIn:    2 * time.Hour,
		}
	})

	ag.poll(context.Background())

	if ag.lastToken != "oauth-new-token" {
		t.Fatalf("lastToken = %q, want oauth-new-token", ag.lastToken)
	}
	if quotaCalls.Load() < 2 {
		t.Fatalf("expected retry after refresh, got %d quota calls", quotaCalls.Load())
	}
	latest, err := s.QueryLatestAnthropic()
	if err != nil {
		t.Fatalf("QueryLatestAnthropic: %v", err)
	}
	if latest == nil {
		t.Fatal("expected snapshot after rate-limit bypass refresh")
	}
}

func TestAnthropicAgent_PollProactiveOAuthRefresh(t *testing.T) {
	testhome.SetTestHome(t, t.TempDir())

	oauthServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"token_type":"Bearer","access_token":"proactive-token","refresh_token":"proactive-refresh","expires_in":3600,"scope":"user:inference"}`)
	}))
	defer oauthServer.Close()
	withAnthropicOAuthRedirect(t, oauthServer.URL)

	quotaServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, anthropicResponse(11.1, 21.1))
	}))
	defer quotaServer.Close()

	s, err := store.New(":memory:")
	if err != nil {
		t.Fatalf("store.New: %v", err)
	}
	defer s.Close()

	client := api.NewAnthropicClient("old-token", slog.Default(), api.WithAnthropicBaseURL(quotaServer.URL))
	tr := tracker.NewAnthropicTracker(s, nil)
	ag := NewAnthropicAgent(client, s, tr, time.Second, slog.Default(), nil)

	// Disable Claude Code detection for tests
	ag.isClaudeCodeRunning = func() bool { return false }

	ag.SetCredentialsRefresh(func() *api.AnthropicCredentials {
		return &api.AnthropicCredentials{
			AccessToken:  "old-token",
			RefreshToken: "refresh-token",
			ExpiresAt:    time.Now().Add(2 * time.Minute),
			ExpiresIn:    2 * time.Minute,
		}
	})

	ag.poll(context.Background())

	if ag.lastToken != "proactive-token" {
		t.Fatalf("lastToken = %q, want proactive-token", ag.lastToken)
	}
	latest, err := s.QueryLatestAnthropic()
	if err != nil {
		t.Fatalf("QueryLatestAnthropic: %v", err)
	}
	if latest == nil {
		t.Fatal("expected snapshot after proactive refresh poll")
	}
}
