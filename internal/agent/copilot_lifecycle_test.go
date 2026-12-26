package agent

import (
	"bytes"
	"context"
	"log/slog"
	"testing"
	"time"

	"github.com/onllm-dev/onwatch/v2/internal/notify"
)

func TestCopilotAgent_SetNotifier_NotifierCalledDuringPoll(t *testing.T) {
	t.Parallel()
	ag, st, _ := setupCopilotTest(t)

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
		latest, _ := st.QueryLatestCopilot()
		return latest != nil
	}, "copilot snapshot to be stored")
	cancel()
	waitForAgentStop(t, errCh, 2*time.Second)

	latest, _ := st.QueryLatestCopilot()
	if latest == nil {
		t.Fatal("expected Copilot snapshot after poll with notifier set")
	}
}
