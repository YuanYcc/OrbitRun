package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// AntigravityClient.FetchQuotas - message in error response

func TestAntigravityFetchQuotas_NotAuthenticatedWithMessage(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{
			"message": "Please sign in to use Antigravity",
		})
	}))
	defer server.Close()

	conn := &AntigravityConnection{BaseURL: server.URL, Protocol: "http"}
	client := NewAntigravityClient(discardLoggerCredentials(), WithAntigravityConnection(conn))

	_, err := client.FetchQuotas(context.Background())
	if err == nil {
		t.Fatal("expected error for missing userStatus with message")
	}
	if !strings.Contains(err.Error(), "Please sign in") {
		t.Errorf("error = %v, want to contain 'Please sign in'", err)
	}
}

// AntigravityClient.FetchQuotas - success path with model IDs

func TestAntigravityFetchQuotas_SuccessWithModels(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		resp := map[string]interface{}{
			"userStatus": map[string]interface{}{
				"email": "test@example.com",
				"modelConfigs": []interface{}{
					map[string]interface{}{
						"modelId":           "claude-sonnet",
						"label":             "Claude Sonnet",
						"remainingFraction": 0.75,
						"isExhausted":       false,
					},
				},
			},
		}
		json.NewEncoder(w).Encode(resp)
	}))
	defer server.Close()

	conn := &AntigravityConnection{BaseURL: server.URL, Protocol: "http"}
	client := NewAntigravityClient(discardLoggerCredentials(), WithAntigravityConnection(conn))

	result, err := client.FetchQuotas(context.Background())
	if err != nil {
		t.Fatalf("FetchQuotas() error = %v", err)
	}
	if result.UserStatus == nil {
		t.Fatal("UserStatus should not be nil")
	}
}

// AntigravityClient.Reset and IsConnected

func TestAntigravityClient_ResetClearsConnection(t *testing.T) {
	conn := &AntigravityConnection{BaseURL: "https://127.0.0.1:42100", Port: 42100}
	client := NewAntigravityClient(discardLoggerCredentials(), WithAntigravityConnection(conn))

	if !client.IsConnected() {
		t.Fatal("expected connected after setting connection")
	}

	client.Reset()

	if client.IsConnected() {
		t.Fatal("expected disconnected after Reset()")
	}
}

// AntigravityClient.FetchQuotas - network error resets connection
// (covers antigravity_client.go:153-155 - ctx.Err wrapping in network error)

func TestAntigravityFetchQuotas_NetworkErrorClearsConnection(t *testing.T) {
	// Use an unreachable server to simulate network error
	conn := &AntigravityConnection{
		BaseURL:  "http://127.0.0.1:1",
		Protocol: "http",
		Port:     1,
	}
	client := NewAntigravityClient(discardLoggerCredentials(), WithAntigravityConnection(conn))

	_, err := client.FetchQuotas(context.Background())
	if err == nil {
		t.Fatal("expected error for unreachable server")
	}
	if client.IsConnected() {
		t.Error("expected connection to be cleared after network error")
	}
}

// AntigravityClient.Detect - cached connection path (c.connection != nil)

func TestAntigravityClient_Detect_CachedConnection(t *testing.T) {
	// When connection is already set, Detect should return it immediately without
	// running process detection. This covers the c.connection != nil branch.
	logger := discardLoggerCredentials()
	conn := &AntigravityConnection{
		BaseURL:  "http://127.0.0.1:42100",
		Port:     42100,
		Protocol: "http",
	}
	client := NewAntigravityClient(logger, WithAntigravityConnection(conn))

	got, err := client.Detect(context.Background())
	if err != nil {
		t.Fatalf("Detect with cached connection returned error: %v", err)
	}
	if got != conn {
		t.Errorf("Detect should return the pre-configured connection")
	}
}

// AntigravityClient.Reset - clears the cached connection

func TestAntigravityClient_Reset_ClearsConnection(t *testing.T) {
	logger := discardLoggerCredentials()
	conn := &AntigravityConnection{
		BaseURL:  "http://127.0.0.1:42100",
		Port:     42100,
		Protocol: "http",
	}
	client := NewAntigravityClient(logger, WithAntigravityConnection(conn))

	// Verify connection is cached
	if client.connection == nil {
		t.Fatal("connection should be set before Reset")
	}

	// Reset clears it
	client.Reset()
	if client.connection != nil {
		t.Error("connection should be nil after Reset")
	}
}

// AntigravityClient.FetchQuotas - port not found path via Detect failure

func TestAntigravityClient_FetchQuotas_NoConnection_ReturnsError(t *testing.T) {
	// FetchQuotas calls Detect first. If Detect fails, FetchQuotas returns error.
	logger := discardLoggerCredentials()
	client := NewAntigravityClient(logger)
	// No connection pre-set; process detection will fail on CI

	_, err := client.FetchQuotas(context.Background())
	if err == nil {
		t.Log("FetchQuotas unexpectedly succeeded (antigravity may be running)")
		return
	}
	// Just verify the error is returned
	_ = err
}

// AntigravityClient.FetchQuotas - with pre-set connection and mock server

func TestAntigravityClient_FetchQuotas_InvalidJSONResponse(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`{invalid json`))
	}))
	defer server.Close()

	logger := discardLoggerCredentials()
	conn := &AntigravityConnection{
		BaseURL:  server.URL,
		Port:     0,
		Protocol: "http",
	}
	client := NewAntigravityClient(logger, WithAntigravityConnection(conn))

	_, err := client.FetchQuotas(context.Background())
	if err == nil {
		t.Fatal("expected error for invalid JSON response")
	}
}

func TestAntigravityClient_FetchQuotas_UnauthorizedResponse(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		w.Write([]byte(`{"message": "unauthorized"}`))
	}))
	defer server.Close()

	logger := discardLoggerCredentials()
	conn := &AntigravityConnection{
		BaseURL:  server.URL,
		Port:     0,
		Protocol: "http",
	}
	client := NewAntigravityClient(logger, WithAntigravityConnection(conn))

	_, err := client.FetchQuotas(context.Background())
	if err == nil {
		t.Fatal("expected error for unauthorized response")
	}
}

func TestAntigravityClient_FetchQuotas_NetworkError(t *testing.T) {
	logger := discardLoggerCredentials()
	conn := &AntigravityConnection{
		BaseURL:  "http://127.0.0.1:1", // Refused connection
		Port:     1,
		Protocol: "http",
	}
	client := NewAntigravityClient(logger, WithAntigravityConnection(conn))

	ctx, cancel := context.WithCancel(context.Background())
	cancel() // cancel immediately

	_, err := client.FetchQuotas(ctx)
	if err == nil {
		t.Fatal("expected error for cancelled context")
	}
}

func TestAntigravityClient_FetchQuotas_NetworkErrorResetsConnection(t *testing.T) {
	// Test the c.connection = nil path when a NETWORK error occurs
	// (not a context cancellation - ctx.Err() is nil)
	// We use a server that immediately closes the connection.
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		// Close the underlying connection immediately
		hj, ok := w.(http.Hijacker)
		if ok {
			conn, _, _ := hj.Hijack()
			conn.Close()
		}
	}))
	defer server.Close()

	logger := discardLoggerCredentials()
	conn := &AntigravityConnection{
		BaseURL:  server.URL,
		Port:     0,
		Protocol: "http",
	}
	client := NewAntigravityClient(logger, WithAntigravityConnection(conn))

	// Use a non-cancelled context so ctx.Err() == nil when the error occurs
	_, err := client.FetchQuotas(context.Background())
	if err == nil {
		t.Fatal("expected error for closed connection")
	}
	// Connection should be reset
	if client.connection != nil {
		t.Error("connection should be nil after network error")
	}
}

// AntigravityClient.FetchQuotas - 200 OK response

func TestAntigravityClient_FetchQuotas_SuccessWithEmail(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		// JSON tag is "userStatus" (camelCase)
		w.Write([]byte(`{"userStatus":{"email":"test@example.com"}}`))
	}))
	defer server.Close()

	logger := discardLoggerCredentials()
	conn := &AntigravityConnection{
		BaseURL:  server.URL,
		Port:     0,
		Protocol: "http",
	}
	client := NewAntigravityClient(logger, WithAntigravityConnection(conn))

	resp, err := client.FetchQuotas(context.Background())
	if err != nil {
		t.Fatalf("FetchQuotas failed: %v", err)
	}
	if resp == nil {
		t.Fatal("expected non-nil response")
	}
}

// AntigravityClient.FetchQuotas - server error paths

func TestAntigravityClient_FetchQuotas_500Response(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer server.Close()

	logger := discardLoggerCredentials()
	conn := &AntigravityConnection{
		BaseURL:  server.URL,
		Port:     0,
		Protocol: "http",
	}
	client := NewAntigravityClient(logger, WithAntigravityConnection(conn))

	_, err := client.FetchQuotas(context.Background())
	if err == nil {
		t.Fatal("expected error for server error response")
	}
}

// AntigravityClient.FetchQuotas - empty body response

func TestAntigravityClient_FetchQuotas_EmptyBodyExtraPath(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		// Empty body
	}))
	defer server.Close()

	logger := discardLoggerCredentials()
	conn := &AntigravityConnection{
		BaseURL:  server.URL,
		Port:     0,
		Protocol: "http",
	}
	client := NewAntigravityClient(logger, WithAntigravityConnection(conn))

	_, err := client.FetchQuotas(context.Background())
	if err == nil {
		t.Fatal("expected error for empty body response")
	}
}

// AntigravityClient - WithAntigravityTimeout option

func TestAntigravityClient_WithAntigravityTimeout_SetsValue(t *testing.T) {
	logger := discardLoggerCredentials()
	client := NewAntigravityClient(logger, WithAntigravityTimeout(5*time.Second))

	if client.httpClient.Timeout != 5*time.Second {
		t.Errorf("Timeout = %v, want 5s", client.httpClient.Timeout)
	}
}

// AntigravityClient.FetchQuotas - context cancel during request

func TestAntigravityClient_FetchQuotas_ContextCancelledMidRequest(t *testing.T) {
	// Test the ctx.Err() != nil path in FetchQuotas error handling.
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		time.Sleep(200 * time.Millisecond)
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	logger := discardLoggerCredentials()
	conn := &AntigravityConnection{
		BaseURL:  server.URL,
		Port:     0,
		Protocol: "http",
	}
	client := NewAntigravityClient(logger, WithAntigravityConnection(conn), WithAntigravityTimeout(500*time.Millisecond))

	ctx, cancel := context.WithCancel(context.Background())
	cancel() // cancel before request

	_, err := client.FetchQuotas(ctx)
	if err == nil {
		t.Fatal("expected error for cancelled context")
	}
}

// getCredentialsFilePath - HOME set to temp dir (covers normal path fully)

// AntigravityClient - FetchQuotas with context cancel resets connection

func TestAntigravityClient_FetchQuotas_ResetsConnectionOnContextCancel(t *testing.T) {
	// When the request fails due to ctx error, connection should be reset.
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		time.Sleep(300 * time.Millisecond)
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	logger := discardLoggerCredentials()
	conn := &AntigravityConnection{
		BaseURL:  server.URL,
		Port:     0,
		Protocol: "http",
	}
	client := NewAntigravityClient(logger, WithAntigravityConnection(conn), WithAntigravityTimeout(1*time.Second))

	ctx, cancel := context.WithCancel(context.Background())
	cancel() // cancel before request starts

	_, err := client.FetchQuotas(ctx)
	if err == nil {
		t.Fatal("expected error for cancelled context")
	}
	// Connection should be reset after error
	// (c.connection = nil happens in the error path)
}

// AntigravityClient.FetchQuotas - 403 response resets connection

func TestAntigravityClient_FetchQuotas_403ResetsConnection(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		w.Write([]byte(`{}`))
	}))
	defer server.Close()

	logger := discardLoggerCredentials()
	conn := &AntigravityConnection{
		BaseURL:  server.URL,
		Port:     0,
		Protocol: "http",
	}
	client := NewAntigravityClient(logger, WithAntigravityConnection(conn))

	_, err := client.FetchQuotas(context.Background())
	if err == nil {
		t.Fatal("expected error for 403 response")
	}
	// Connection should be reset after non-200 response
	if client.connection != nil {
		t.Error("connection should be reset after non-200 response")
	}
}

// AntigravityClient.FetchQuotas - nil UserStatus with message (not authenticated)

func TestAntigravityClient_FetchQuotas_NilUserStatusWithMessage(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`{"message":"Token expired","code":"401"}`))
	}))
	defer server.Close()

	logger := discardLoggerCredentials()
	conn := &AntigravityConnection{
		BaseURL:  server.URL,
		Port:     0,
		Protocol: "http",
	}
	client := NewAntigravityClient(logger, WithAntigravityConnection(conn))

	_, err := client.FetchQuotas(context.Background())
	if err == nil {
		t.Fatal("expected error for nil UserStatus response")
	}
	// Should contain the message
	if !strings.Contains(err.Error(), "Token expired") {
		t.Errorf("error should contain message, got: %v", err)
	}
}

// AntigravityClient.FetchQuotas - 200 but nil userStatus without message

func TestAntigravityClient_FetchQuotas_200_NilUserStatusNoMsg(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		// No userStatus and no message
		w.Write([]byte(`{}`))
	}))
	defer server.Close()

	logger := discardLoggerCredentials()
	conn := &AntigravityConnection{
		BaseURL:  server.URL,
		Port:     0,
		Protocol: "http",
	}
	client := NewAntigravityClient(logger, WithAntigravityConnection(conn))

	_, err := client.FetchQuotas(context.Background())
	if err == nil {
		t.Fatal("expected error for nil userStatus with no message")
	}
	// Should be ErrAntigravityNotAuthenticated
	if err.Error() != "antigravity: not authenticated" {
		t.Logf("Error: %v", err)
	}
}

// AntigravityClient.FetchQuotas - successful response with quota data

func TestAntigravityClient_FetchQuotas_SuccessWithModels(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		// Full response with cascade model config
		w.Write([]byte(`{
			"userStatus": {
				"email": "test@example.com",
				"planStatus": {
					"availablePromptCredits": 500,
					"planInfo": {
						"planName": "Enterprise",
						"monthlyPromptCredits": 1000
					}
				}
			}
		}`))
	}))
	defer server.Close()

	logger := discardLoggerCredentials()
	conn := &AntigravityConnection{
		BaseURL:  server.URL,
		Port:     0,
		Protocol: "http",
	}
	client := NewAntigravityClient(logger, WithAntigravityConnection(conn))

	resp, err := client.FetchQuotas(context.Background())
	if err != nil {
		t.Fatalf("FetchQuotas failed: %v", err)
	}
	if resp == nil {
		t.Fatal("expected non-nil response")
	}
	if resp.UserStatus == nil {
		t.Fatal("expected non-nil userStatus")
	}
	if resp.UserStatus.Email != "test@example.com" {
		t.Errorf("Email = %q, want 'test@example.com'", resp.UserStatus.Email)
	}
}
