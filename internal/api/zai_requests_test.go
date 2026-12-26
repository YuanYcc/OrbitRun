package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// redactZaiAPIKey - short key (<8 chars) path

func TestRedactZaiAPIKey_ShortKey(t *testing.T) {
	tests := []struct {
		name string
		key  string
		want string
	}{
		{name: "empty", key: "", want: "(empty)"},
		{name: "one_char", key: "a", want: "***...***"},
		{name: "seven_chars", key: "1234567", want: "***...***"},
		{name: "eight_chars", key: "12345678", want: "1234***...***678"},
		{name: "long_key", key: "sk-zai-abcdefghijk", want: "sk-z***...***ijk"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := redactZaiAPIKey(tt.key)
			if got != tt.want {
				t.Errorf("redactZaiAPIKey(%q) = %q, want %q", tt.key, got, tt.want)
			}
		})
	}
}

func TestZaiClient_WithTimeout_Configures(t *testing.T) {
	client := NewZaiClient("key", discardLoggerCredentials(), WithZaiTimeout(5*time.Second))
	if client.httpClient.Timeout != 5*time.Second {
		t.Errorf("Timeout = %v, want 5s", client.httpClient.Timeout)
	}
}

func TestZaiClient_WithBaseURL_Configures(t *testing.T) {
	client := NewZaiClient("key", discardLoggerCredentials(), WithZaiBaseURL("http://custom.example.com"))
	if client.baseURL != "http://custom.example.com" {
		t.Errorf("baseURL = %q, want http://custom.example.com", client.baseURL)
	}
}

// Zai FetchQuotas - unexpected status code

func TestZaiFetchQuotas_UnexpectedStatusCode(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusTeapot)
	}))
	defer server.Close()

	client := NewZaiClient("zai-key", discardLoggerCredentials(), WithZaiBaseURL(server.URL))
	_, err := client.FetchQuotas(context.Background())
	if err == nil {
		t.Fatal("expected error for 418")
	}
}

// Zai FetchQuotas - create request error (covers zai_client.go:81-83)

func TestZaiFetchQuotas_CreateRequestError(t *testing.T) {
	client := NewZaiClient("key", discardLoggerCredentials(), WithZaiBaseURL("http://[::1]%25/invalid"))
	_, err := client.FetchQuotas(context.Background())
	if err == nil {
		t.Fatal("expected error for invalid URL")
	}
}

// ZaiClient.FetchQuotas - additional coverage for error paths

func TestZaiClient_FetchQuotas_ExtraNetworkError(t *testing.T) {
	// Test network error path with refused connection
	client := NewZaiClient("api-key", discardLoggerCredentials(), WithZaiBaseURL("http://127.0.0.1:1"))

	_, err := client.FetchQuotas(context.Background())
	if err == nil {
		t.Fatal("expected error for refused connection")
	}
}
