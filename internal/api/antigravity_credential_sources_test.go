package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

// AntigravityClient.FetchQuotas - CSRF token header is sent

func TestAntigravityFetchQuotas_CSRFTokenSent(t *testing.T) {
	var gotCSRF string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotCSRF = r.Header.Get("X-Codeium-Csrf-Token")
		w.Header().Set("Content-Type", "application/json")
		resp := map[string]interface{}{
			"userStatus": map[string]interface{}{
				"email":        "test@example.com",
				"modelConfigs": []interface{}{},
			},
		}
		json.NewEncoder(w).Encode(resp)
	}))
	defer server.Close()

	conn := &AntigravityConnection{
		BaseURL:   server.URL,
		CSRFToken: "my-csrf-token",
		Protocol:  "http",
	}
	client := NewAntigravityClient(discardLoggerCredentials(), WithAntigravityConnection(conn))

	_, err := client.FetchQuotas(context.Background())
	if err != nil {
		t.Fatalf("FetchQuotas() error = %v", err)
	}
	if gotCSRF != "my-csrf-token" {
		t.Errorf("CSRF token = %q, want my-csrf-token", gotCSRF)
	}
}

// AntigravityClient.FetchQuotas - with CSRF token header

func TestAntigravityClient_FetchQuotas_WithCSRFToken(t *testing.T) {
	var gotCSRF string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotCSRF = r.Header.Get("X-Codeium-Csrf-Token")
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`{"userStatus":{"email":"csrf@example.com"}}`))
	}))
	defer server.Close()

	logger := discardLoggerCredentials()
	conn := &AntigravityConnection{
		BaseURL:   server.URL,
		CSRFToken: "my-csrf-token-123",
		Port:      0,
		Protocol:  "http",
	}
	client := NewAntigravityClient(logger, WithAntigravityConnection(conn))

	resp, err := client.FetchQuotas(context.Background())
	if err != nil {
		t.Fatalf("FetchQuotas with CSRF token failed: %v", err)
	}
	if resp == nil {
		t.Fatal("expected non-nil response")
	}
	if gotCSRF != "my-csrf-token-123" {
		t.Errorf("X-Codeium-Csrf-Token = %q, want 'my-csrf-token-123'", gotCSRF)
	}
}
