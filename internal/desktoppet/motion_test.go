// SPDX-License-Identifier: AGPL-3.0-only
package desktoppet

import (
	"testing"
	"time"
)

func TestNativeTimerRestResumeAndGesture(t *testing.T) {
	now := time.Unix(12, 0)
	m := Motion{}
	m.Rest(now, 400*time.Millisecond)
	sample := func(dx time.Duration) Sample { return m.Tick(now.Add(dx), time.Second, 91) }
	if f := sample(60 * time.Millisecond); f.Walk || f.Delay < 200*time.Millisecond {
		t.Fatal(f)
	}
	if f := sample(410 * time.Millisecond); !f.Walk {
		t.Fatal(f)
	}
	if f := sample(450 * time.Millisecond); !f.Walk || f.Pixels < 3 || f.Progress <= 0 {
		t.Fatal(f)
	}
	m.Paused = true
	if f := sample(600 * time.Millisecond); f.Delay != 0 || f.Walk {
		t.Fatal(f)
	}
	m.StartGesture(now.Add(time.Second))
	if f := sample(1700 * time.Millisecond); !f.Gesture || f.Progress < .8 || f.Pixels != 0 {
		t.Fatal(f)
	}
	if f := sample(2700 * time.Millisecond); f.Gesture || f.Delay != 0 {
		t.Fatal(f)
	}
	m.StartWalk(now.Add(3 * time.Second))
	if f := sample(3050 * time.Millisecond); !f.Walk || f.Pixels != 4 {
		t.Fatal(f)
	}
	if f := sample(7150 * time.Millisecond); f.Walk || f.Delay < 20*time.Second {
		t.Fatal(f)
	}
	if f := sample(44 * time.Second); !f.Walk {
		t.Fatal(f)
	}
}

func TestGreetingWhilePausedStepsPosesThenRests(t *testing.T) {
	now := time.Unix(0, 0)
	m := Motion{Paused: true}
	m.Greet(now, time.Second, true)
	for _, d := range []time.Duration{80 * time.Millisecond, 200 * time.Millisecond} {
		s := m.Tick(now.Add(d), time.Second, 120)
		if !s.Walk || s.Pixels == 0 || s.Progress == 0 || s.Gesture {
			t.Fatalf("expected visible approach, got %+v", s)
		}
	}
	m.Tick(now.Add(510*time.Millisecond), time.Second, 120)
	s := m.Tick(now.Add(880*time.Millisecond), time.Second, 120)
	if !s.Gesture || s.Progress <= 0 || s.Walk {
		t.Fatal(s)
	}
	s = m.Tick(now.Add(4*time.Second), time.Second, 120)
	if !m.Paused || s.Gesture || s.Walk || s.Delay != 0 {
		t.Fatal(s)
	}
}
