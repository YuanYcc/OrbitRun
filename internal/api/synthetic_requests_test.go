package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// Client.FetchQuotas - unexpected status code (covers client.go:119-120)

func TestClient_FetchQuotas_UnexpectedStatusCode(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusTeapot) // 418
	}))
	defer server.Close()

	client := NewClient("syn_test_key_12345", discardLoggerCredentials(), WithBaseURL(server.URL))
	_, err := client.FetchQuotas(context.Background())
	if err == nil {
		t.Fatal("expected error for 418 status code")
	}
	if !strings.Contains(err.Error(), "unexpected status code 418") {
		t.Errorf("error = %v, want to contain 'unexpected status code 418'", err)
	}
}

// Synthetic Client FetchQuotas - create request error (covers client.go:81-83)

func TestClientFetchQuotas_CreateRequestError(t *testing.T) {
	client := NewClient("syn_key", discardLoggerCredentials(), WithBaseURL("http://[::1]%25/invalid"))
	_, err := client.FetchQuotas(context.Background())
	if err == nil {
		t.Fatal("expected error for invalid URL")
	}
}
