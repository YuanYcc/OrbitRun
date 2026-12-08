package retry

import (
	"testing"
	"time"
)

func TestGateBackoffThenSuccessRecovers(t *testing.T) {
	g := NewGate(Policy{Base: time.Second, Max: 30 * time.Second})
	now := time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC)
	if !g.Allow(now) {
		t.Fatal("a fresh gate must allow a poll")
	}
	d1, class := g.Failure(now, ClassRetryable)
	if class != ClassRetryable || d1 != time.Second {
		t.Fatalf("first delay %s class %s", d1, class)
	}
	if g.Allow(now.Add(500 * time.Millisecond)) {
		t.Fatal("poll allowed inside the first backoff")
	}
	d2, _ := g.Failure(now.Add(time.Second), ClassRetryable)
	if d2 != 2*time.Second {
		t.Fatalf("second delay %s, want 2s", d2)
	}
	if !g.Allow(now.Add(time.Second + d2)) {
		t.Fatal("poll not allowed after the second backoff")
	}
	g.Success()
	if g.Failures() != 0 {
		t.Fatalf("failures %d after success", g.Failures())
	}
	if !g.Allow(now) {
		t.Fatal("success did not clear the gate")
	}
}

func TestGateAuthWaitsLongerAndStaysLabeled(t *testing.T) {
	g := NewGate(Policy{Base: time.Second, Max: time.Hour})
	now := time.Now()
	d, class := g.Failure(now, ClassAuth)
	if class != ClassAuth {
		t.Fatalf("class %s", class)
	}
	if d < time.Minute {
		t.Fatalf("auth delay %s, want at least a minute", d)
	}
	if g.LastClass() != ClassAuth {
		t.Fatal("class was not retained")
	}
}

func TestGateCapsAtMax(t *testing.T) {
	g := NewGate(Policy{Base: time.Minute, Max: 5 * time.Minute})
	now := time.Now()
	var last time.Duration
	for i := 0; i < 8; i++ {
		last, _ = g.Failure(now, ClassRetryable)
		now = now.Add(last)
	}
	if last != 5*time.Minute {
		t.Fatalf("capped delay %s", last)
	}
}
