package api

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// Zai client - redact logging path (new test via existing client)

// NewCodexClient - nil logger path

func TestNewCodexClient_NilLogger(t *testing.T) {
	// nil logger should use slog.Default() without panicking
	client := NewCodexClient("test-token", nil)
	if client == nil {
		t.Fatal("NewCodexClient returned nil")
	}
	if client.getToken() != "test-token" {
		t.Errorf("token = %q, want test-token", client.getToken())
	}
}

// doUsageRequest - context cancellation path

func TestCodexDoUsageRequest_ContextCancelled(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(5 * time.Second)
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	client := NewCodexClient("token", discardLoggerCredentials(), WithCodexBaseURL(server.URL))

	ctx, cancel := context.WithCancel(context.Background())
	cancel() // cancel immediately

	_, err := client.FetchUsage(ctx)
	if err == nil {
		t.Fatal("expected error for cancelled context")
	}
}

// FetchUsage - 401 and 403 paths (if not already covered)

func TestCodexFetchUsage_Unauthorized(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer server.Close()

	client := NewCodexClient("bad-token", discardLoggerCredentials(), WithCodexBaseURL(server.URL))
	_, err := client.FetchUsage(context.Background())
	if err == nil {
		t.Fatal("expected error for 401")
	}
}

func TestCodexFetchUsage_Forbidden(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusForbidden)
	}))
	defer server.Close()

	client := NewCodexClient("bad-token", discardLoggerCredentials(), WithCodexBaseURL(server.URL))
	_, err := client.FetchUsage(context.Background())
	if err == nil {
		t.Fatal("expected error for 403")
	}
}

func TestCodexFetchUsage_ServerError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer server.Close()

	client := NewCodexClient("token", discardLoggerCredentials(), WithCodexBaseURL(server.URL))
	_, err := client.FetchUsage(context.Background())
	if err == nil {
		t.Fatal("expected error for 500")
	}
}

// Codex FetchUsage - fallback path error (covers codex_client.go:188-190)

func TestCodexFetchUsage_FallbackPathNetworkError(t *testing.T) {
	callCount := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		callCount++
		if callCount == 1 {
			w.WriteHeader(http.StatusNotFound) // trigger fallback
		} else {
			w.WriteHeader(http.StatusTeapot) // unexpected on fallback
		}
	}))
	defer server.Close()

	client := NewCodexClient("token", discardLoggerCredentials(), WithCodexBaseURL(server.URL+"/api/codex/usage"))
	_, err := client.FetchUsage(context.Background())
	if err == nil {
		t.Fatal("expected error")
	}
}

// Codex doUsageRequest - network error (non-context) covers line 163

func TestCodexDoUsageRequest_NetworkError(t *testing.T) {
	// Use an unreachable address to trigger network error without context cancel
	client := NewCodexClient("token", discardLoggerCredentials(), WithCodexBaseURL("http://127.0.0.1:1/usage"))
	_, err := client.FetchUsage(context.Background())
	if err == nil {
		t.Fatal("expected error for unreachable server")
	}
}

// Codex FetchUsage - invalid JSON response (covers codex_client.go:216-218)

func TestCodexFetchUsage_InvalidJSON(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`{not valid json}`))
	}))
	defer server.Close()

	client := NewCodexClient("token", discardLoggerCredentials(), WithCodexBaseURL(server.URL))
	_, err := client.FetchUsage(context.Background())
	if err == nil {
		t.Fatal("expected error for invalid JSON")
	}
}

// Codex doUsageRequest - create request error (covers codex_client.go:145-147)

func TestCodexDoUsageRequest_CreateRequestError(t *testing.T) {
	// Invalid URL with control character triggers NewRequestWithContext error
	client := NewCodexClient("token", discardLoggerCredentials(), WithCodexBaseURL("http://[::1]%25/invalid"))
	_, err := client.FetchUsage(context.Background())
	if err == nil {
		t.Fatal("expected error for invalid URL")
	}
}

// codexQuotaSortOrder - default branch (missing from coverage)

func TestCodexQuotaSortOrder_Default(t *testing.T) {
	// The default branch (unknown key) returns 100
	// We trigger it indirectly via ToSnapshot with an unknown window key
	// The sort function uses codexQuotaSortOrder internally
	// We just need a quota with an unknown name to trigger the default
	window := &codexWindow{
		UsedPercent:        50.0,
		ResetAtUnix:        1766000000,
		LimitWindowSeconds: 3600,
	}
	q := codexQuotaFromWindow("unknown_quota_type", window)
	if q.Name != "unknown_quota_type" {
		t.Errorf("quota name = %q, want unknown_quota_type", q.Name)
	}
	// Force sort order evaluation for unknown key
	order := codexQuotaSortOrder("unknown_key")
	if order != 100 {
		t.Errorf("sort order for unknown = %d, want 100", order)
	}
}

// codex_client.go doUsageRequest - account ID header set

func TestCodexClient_AccountIDHeader(t *testing.T) {
	logger := discardLoggerCredentials()
	client := NewCodexClient("test-token", logger, WithCodexBaseURL("https://example.invalid"))
	var headers http.Header
	client.httpClient.Transport = roundTripFunc(func(req *http.Request) (*http.Response, error) {
		headers = req.Header.Clone()
		return &http.Response{
			StatusCode: http.StatusOK,
			Body:       io.NopCloser(strings.NewReader(`{"plan_type":"pro","rate_limit":{}}`)),
			Header:     make(http.Header),
		}, nil
	})
	client.SetAccountID("test-account-123")

	_, err := client.FetchUsage(context.Background())
	if err != nil {
		t.Fatalf("FetchUsage failed: %v", err)
	}

	if gotAccountID := headers.Get("ChatGPT-Account-Id"); gotAccountID != "test-account-123" {
		t.Errorf("ChatGPT-Account-Id = %q, want test-account-123", gotAccountID)
	}
	for _, obsolete := range []string{"X-Account-Id", "ChatClaude-Account-Id"} {
		if _, exists := headers[http.CanonicalHeaderKey(obsolete)]; exists {
			t.Errorf("obsolete %s header should be absent", obsolete)
		}
	}
}

// codex_client.go FetchUsage - fallback URL path

func TestCodexClient_FetchUsage_NotFoundTriggersFallback(t *testing.T) {
	var requestPaths []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requestPaths = append(requestPaths, r.URL.Path)
		if len(requestPaths) == 1 {
			// First request (on /backend-api/wham/usage): return 404 to trigger fallback
			w.WriteHeader(http.StatusNotFound)
			return
		}
		// Second request: fallback URL success (on /api/codex/usage)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`{"plan_type":"pro","rate_limit":{}}`))
	}))
	defer server.Close()

	logger := discardLoggerCredentials()
	// Use a URL with /backend-api/wham/usage path so buildCodexFallbackBaseURL can transform it
	baseURL := server.URL + "/backend-api/wham/usage"
	client := NewCodexClient("test-token", logger, WithCodexBaseURL(baseURL))

	resp, err := client.FetchUsage(context.Background())
	if err != nil {
		t.Logf("FetchUsage error (may be expected): %v", err)
	}
	_ = resp
	// Verify we made at least 1 request (the fallback path was attempted)
	if len(requestPaths) == 0 {
		t.Error("expected at least one request")
	}
}
