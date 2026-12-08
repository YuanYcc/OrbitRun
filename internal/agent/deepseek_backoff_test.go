package agent

import (
	"testing"
	"time"

	"github.com/onllm-dev/onwatch/v2/internal/api"
	"github.com/onllm-dev/onwatch/v2/internal/retry"
)

func TestDeepSeekBackoffSkipsUntilDelayAndRecovers(t *testing.T) {
	a := NewDeepSeekAgent(nil, nil, nil, time.Minute, nil, nil)
	a.gate = retry.NewGate(retry.Policy{Base: time.Second, Max: time.Minute})
	now := time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC)
	if !a.pollAllowed(now) {
		t.Fatal("first poll should be allowed")
	}
	delay, class := a.notePollFailure(now, api.ErrDeepSeekRateLimited)
	if class != retry.ClassRetryable {
		t.Fatalf("class %s", class)
	}
	if a.pollAllowed(now.Add(delay / 2)) {
		t.Fatal("poll allowed during backoff")
	}
	if !a.pollAllowed(now.Add(delay)) {
		t.Fatal("poll not allowed after backoff")
	}
	a.notePollSuccess()
	if !a.pollAllowed(now) {
		t.Fatal("success did not clear the backoff")
	}
}

func TestDeepSeekAuthFailureIsLabeled(t *testing.T) {
	a := NewDeepSeekAgent(nil, nil, nil, time.Minute, nil, nil)
	a.gate = retry.NewGate(retry.Policy{Base: time.Second, Max: time.Hour})
	_, class := a.notePollFailure(time.Now(), api.ErrDeepSeekUnauthorized)
	if class != retry.ClassAuth {
		t.Fatalf("class %s", class)
	}
}
