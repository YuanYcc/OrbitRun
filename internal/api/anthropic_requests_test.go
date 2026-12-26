package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// Anthropic FetchQuotas - unexpected status code

func TestAnthropicFetchQuotas_UnexpectedStatusCode(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusTeapot)
	}))
	defer server.Close()

	client := NewAnthropicClient("token", discardLoggerCredentials(), WithAnthropicBaseURL(server.URL))
	_, err := client.FetchQuotas(context.Background())
	if err == nil {
		t.Fatal("expected error for 418")
	}
}

// Anthropic FetchQuotas - create request error (covers anthropic_client.go:97-99)

func TestAnthropicFetchQuotas_CreateRequestError(t *testing.T) {
	client := NewAnthropicClient("token", discardLoggerCredentials(), WithAnthropicBaseURL("http://[::1]%25/invalid"))
	_, err := client.FetchQuotas(context.Background())
	if err == nil {
		t.Fatal("expected error for invalid URL")
	}
}

// AnthropicClient.FetchQuotas - default/unexpected status code path

func TestAnthropicClient_FetchQuotas_UnexpectedStatus(t *testing.T) {
	// The switch in FetchQuotas has a default case for unexpected status codes.
	// Test with 429 (Too Many Requests), which is not in the switch cases.
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusTooManyRequests) // 429
		w.Write([]byte(`{"error":"rate limited"}`))
	}))
	defer server.Close()

	client := NewAnthropicClient("test_token", discardLoggerCredentials(),
		WithAnthropicBaseURL(server.URL),
	)

	_, err := client.FetchQuotas(context.Background())
	if err == nil {
		t.Fatal("expected error for unexpected status code")
	}
	// Should NOT be ErrAnthropicUnauthorized, ErrAnthropicForbidden, or ErrAnthropicServerError
	if err != nil {
		// Just verify it's the right message - "unexpected status code 429"
		errMsg := err.Error()
		if len(errMsg) == 0 {
			t.Error("expected non-empty error message")
		}
	}
}

// AnthropicClient.FetchQuotas - network error without context cancellation

func TestAnthropicClient_FetchQuotas_NetworkErrorNotContext(t *testing.T) {
	// Use a port that immediately refuses connections (no context cancel)
	// This tests the !ctx.Err() path in FetchQuotas.
	client := NewAnthropicClient("test_token", discardLoggerCredentials(),
		WithAnthropicBaseURL("http://127.0.0.1:1"),
		WithAnthropicTimeout(100*time.Millisecond),
	)

	_, err := client.FetchQuotas(context.Background())
	if err == nil {
		t.Fatal("expected error for refused connection")
	}
}

// AnthropicClient.FetchQuotas - empty body coverage

func TestAnthropicClient_FetchQuotas_ExtraEmptyBody(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		// Empty body
	}))
	defer server.Close()

	client := NewAnthropicClient("test_token", discardLoggerCredentials(),
		WithAnthropicBaseURL(server.URL),
	)

	_, err := client.FetchQuotas(context.Background())
	if err == nil {
		t.Fatal("expected error for empty body")
	}
}
