package agent

import (
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/onllm-dev/onwatch/v2/internal/api"
	"github.com/onllm-dev/onwatch/v2/internal/store"
	"github.com/onllm-dev/onwatch/v2/internal/tracker"
)

func TestZaiAgent_SetPollingCheck_DisablesPolling(t *testing.T) {
	t.Parallel()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(zaiResponse(200000000, 50000000, 1000, 19)))
	}))
	defer server.Close()

	str, err := store.New(":memory:")
	if err != nil {
		t.Fatalf("store.New: %v", err)
	}
	defer str.Close()

	logger := slog.New(slog.NewJSONHandler(&bytes.Buffer{}, nil))
	client := api.NewZaiClient("test-key", logger, api.WithZaiBaseURL(server.URL+"/monitor/usage/quota/limit"))
	tr := tracker.NewZaiTracker(str, logger)

	agent := NewZaiAgent(client, str, tr, 50*time.Millisecond, logger, nil)
	agent.SetPollingCheck(func() bool { return false })

	ctx, cancel := context.WithTimeout(context.Background(), 800*time.Millisecond)
	defer cancel()

	errCh := make(chan error, 1)
	go func() {
		errCh <- agent.Run(ctx)
	}()
	<-ctx.Done()
	waitForAgentStop(t, errCh, 2*time.Second)

	latest, _ := str.QueryLatestZai()
	if latest != nil {
		t.Error("expected no Z.ai snapshot when polling disabled")
	}
}
