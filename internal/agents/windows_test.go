// SPDX-License-Identifier: AGPL-3.0-only

package agents

import (
	"errors"
	"math"
	"testing"
	"time"
)

func TestWindowFreshnessAndPercentScale(t *testing.T) {
	now := time.Date(2026, 2, 2, 12, 0, 0, 0, time.UTC)
	reset := now.Add(time.Hour)
	for _, tc := range []struct {
		desc         string
		point        Point
		valid, fresh bool
	}{
		{"exact freshness boundary", Point{At: now.Add(-15 * time.Minute), Utilization: 0.5, ResetKnown: true, ResetsAt: reset}, true, true},
		{"unknown reset", Point{At: now, Utilization: 100}, true, false},
		{"past reset", Point{At: now, Utilization: 0, ResetKnown: true, ResetsAt: now}, true, false},
		{"stale", Point{At: now.Add(-15*time.Minute - time.Second), Utilization: 1.1, ResetKnown: true, ResetsAt: reset}, true, false},
		{"invalid", Point{At: now, Utilization: 100.5}, false, false},
		{"invalid scale", Point{At: now, Utilization: math.NaN()}, false, false},
		{"future", Point{At: now.Add(time.Second), Utilization: 1, ResetKnown: true, ResetsAt: reset}, false, false},
		{"absent", Point{}, false, false},
	} {
		t.Run(tc.desc, func(t *testing.T) {
			reading, valid := tc.point.reading(now)
			if valid != tc.valid || reading.Fresh != tc.fresh || valid && (reading.Percent == nil || *reading.Percent != 100-tc.point.Utilization) {
				t.Errorf("reading %+v, valid %v", reading, valid)
			}
		})
	}
}

type partialReader struct{}

func (partialReader) Window(provider string) (Window, error) {
	if provider == "codex" {
		return Window{}, errors.New("private storage details")
	}
	return Window{}, nil
}

func TestMonitorReadErrorsStayLocal(t *testing.T) {
	rows, err := Monitor("", func(string) string { return "" }, nil, partialReader{}, nil, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range rows {
		if row.ID == "codex" {
			if row.Status != "unavailable" || row.RemainingPercent != nil || row.Reason == "private storage details" {
				t.Fatalf("unexpected row %+v", row)
			}
		} else if row.Status != StatusNotDetected {
			t.Fatalf("affected other tool %+v", row)
		}
	}
}
