// SPDX-License-Identifier: AGPL-3.0-only
package desktoppet

import "time"

type Motion struct {
	start, end, last time.Time
	mode             byte // idle, walk, or gesture
	fraction         float64
	Paused           bool
}

type Sample struct {
	Walk, Gesture bool
	Progress      float64
	Pixels        int
	Delay         time.Duration
}

func (m *Motion) StartWalk(now time.Time) {
	m.Paused = false
	m.mode = 1
	m.start, m.end, m.last = now, now.Add(4100*time.Millisecond), now
	m.fraction = 0
}
func (m *Motion) StartGesture(now time.Time) {
	m.mode = 2
	m.start, m.end = now, now.Add(1600*time.Millisecond)
	m.fraction = 0
}
func (m *Motion) Rest(now time.Time, duration time.Duration) {
	m.mode = 0
	m.start, m.end, m.last = time.Time{}, now.Add(duration), time.Time{}
	m.fraction = 0
}
func (m *Motion) Tick(now time.Time, period time.Duration, speed float64) Sample {
	if m.mode == 2 {
		if now.Before(m.end) {
			u := float64(now.Sub(m.start)) / float64(1600*time.Millisecond)
			f := min(u/.44, (1-u)/.56)
			return Sample{Gesture: true, Progress: f * f * (3 - 2*f), Delay: 33 * time.Millisecond}
		}
		m.Rest(now, 20*time.Second)
	}
	if m.Paused {
		return Sample{}
	}
	if !now.Before(m.end) {
		if m.mode == 0 {
			m.StartWalk(now)
		} else {
			m.Rest(now, 20*time.Second+time.Duration(now.UnixMilli()%14000)*time.Millisecond)
			return Sample{Delay: m.end.Sub(now)}
		}
	}
	if m.mode == 0 {
		return Sample{Delay: m.end.Sub(now)}
	}
	if period < time.Millisecond {
		period = time.Second
	}
	m.fraction += speed * min(.12, max(0, now.Sub(m.last).Seconds()))
	m.last = now
	dx := int(m.fraction)
	m.fraction -= float64(dx)
	fraction := float64(now.Sub(m.start)%period) / float64(period)
	return Sample{Walk: true, Progress: fraction, Pixels: dx, Delay: 33 * time.Millisecond}
}
