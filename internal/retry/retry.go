// Package retry is a shared backoff gate for provider polls. A success clears
// the gate. Authentication failures back off too, and they are labeled so a
// caller does not treat them as a transient blip that will fix itself.
package retry

import (
	"sync"
	"time"
)

type Class int

const (
	ClassRetryable Class = iota
	ClassAuth
	ClassFatal
)

func (c Class) String() string {
	switch c {
	case ClassAuth:
		return "authentication"
	case ClassFatal:
		return "fatal"
	default:
		return "retryable"
	}
}

// Policy is the exponential schedule. Jitter is a fraction of the delay in
// [0, Jitter], applied by the caller-supplied random source. Tests leave
// Jitter at 0.
type Policy struct {
	Base   time.Duration
	Max    time.Duration
	Jitter float64
}

func DefaultPolicy() Policy {
	return Policy{Base: 2 * time.Second, Max: 15 * time.Minute, Jitter: 0}
}

// Gate remembers consecutive failures and the earliest time a poll may run.
type Gate struct {
	mu       sync.Mutex
	policy   Policy
	failures int
	next     time.Time
	class    Class
	now      func() time.Time
	rand     func() float64
}

func NewGate(policy Policy) *Gate {
	if policy.Base <= 0 {
		policy.Base = 2 * time.Second
	}
	if policy.Max < policy.Base {
		policy.Max = 15 * time.Minute
	}
	return &Gate{policy: policy, now: time.Now, rand: func() float64 { return 0 }}
}

// SetClock replaces the clock. Tests use it.
func (g *Gate) SetClock(now func() time.Time) {
	g.mu.Lock()
	g.now = now
	g.mu.Unlock()
}

// Allow reports whether a poll may run at now.
func (g *Gate) Allow(now time.Time) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.next.IsZero() || !now.Before(g.next)
}

// Failure records an error and returns how long the caller should wait.
func (g *Gate) Failure(now time.Time, class Class) (time.Duration, Class) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if class != ClassAuth && class != ClassFatal {
		class = ClassRetryable
	}
	g.class = class
	g.failures++
	if g.failures > 16 {
		g.failures = 16
	}
	base := g.policy.Base
	if class == ClassAuth {
		if base < time.Minute {
			base = time.Minute
		}
	}
	delay := base << (g.failures - 1)
	if delay <= 0 || delay > g.policy.Max {
		delay = g.policy.Max
	}
	if g.policy.Jitter > 0 && g.rand != nil {
		delay += time.Duration(g.policy.Jitter * float64(delay) * g.rand())
	}
	g.next = now.Add(delay)
	return delay, class
}

// Success clears the gate so the next poll can run immediately.
func (g *Gate) Success() {
	g.mu.Lock()
	g.failures = 0
	g.next = time.Time{}
	g.class = ClassRetryable
	g.mu.Unlock()
}

// Failures is the current consecutive failure count.
func (g *Gate) Failures() int {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.failures
}

// Class is the class of the latest failure.
func (g *Gate) LastClass() Class {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.class
}
