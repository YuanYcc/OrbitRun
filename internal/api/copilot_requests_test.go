package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// Copilot FetchQuotas - unexpected status code

func TestCopilotFetchQuotas_UnexpectedStatusCode(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusTeapot)
	}))
	defer server.Close()

	client := NewCopilotClient("gho_test", discardLoggerCredentials(), WithCopilotBaseURL(server.URL))
	_, err := client.FetchQuotas(context.Background())
	if err == nil {
		t.Fatal("expected error for 418")
	}
	if !strings.Contains(err.Error(), "unexpected status code 418") {
		t.Errorf("error = %v, want to contain 'unexpected status code'", err)
	}
}

// Copilot FetchQuotas - network error

func TestCopilotFetchQuotas_NetworkError(t *testing.T) {
	client := NewCopilotClient("gho_test", discardLoggerCredentials(), WithCopilotBaseURL("http://127.0.0.1:1"))
	_, err := client.FetchQuotas(context.Background())
	if err == nil {
		t.Fatal("expected error for unreachable server")
	}
}

// Copilot FetchQuotas - create request error (covers copilot_client.go:80-82)

func TestCopilotFetchQuotas_CreateRequestError(t *testing.T) {
	client := NewCopilotClient("token", discardLoggerCredentials(), WithCopilotBaseURL("http://[::1]%25/invalid"))
	_, err := client.FetchQuotas(context.Background())
	if err == nil {
		t.Fatal("expected error for invalid URL")
	}
}
