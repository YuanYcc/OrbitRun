// SPDX-License-Identifier: AGPL-3.0-only

package agents

import (
	"math"
	"time"

	"github.com/onllm-dev/onwatch/v2/internal/sounding"
)

const maxObservationAge = 15 * time.Minute

// StaleSampleReason distinguishes invalid current data from a short history.
const StaleSampleReason = "stale or invalid sample"

// Reading is a snapshot of one quota window. The absence of a reading says
// nothing about plan entitlements. In particular, a missing value is not zero.
type Reading struct {
	State      string   `json:"state"`
	Percent    *float64 `json:"remaining_percent,omitempty"`
	Fresh      bool     `json:"fresh"`
	ObservedAt string   `json:"observed_at,omitempty"`
	ResetsAt   string   `json:"resets_at,omitempty"`
}

func (p Point) reading(now time.Time) (Reading, bool) {
	if p.At.IsZero() || p.At.After(now) || math.IsNaN(p.Utilization) || p.Utilization < 0 || p.Utilization > 100 {
		return Reading{}, false
	}
	pct := 100 - p.Utilization
	r := Reading{
		State:      "known",
		Percent:    &pct,
		ObservedAt: p.At.UTC().Format(time.RFC3339),
	}
	if p.ResetKnown && !p.ResetsAt.IsZero() {
		r.ResetsAt = p.ResetsAt.UTC().Format(time.RFC3339)
		r.Fresh = p.ResetsAt.After(now) && now.Sub(p.At) <= maxObservationAge
	}
	return r, true
}

// Current reports whether the latest primary sample can inform a reservation.
func (w Window) Current(now time.Time) bool {
	if len(w.Points) == 0 {
		return false
	}
	r, ok := w.Points[len(w.Points)-1].reading(now)
	return ok && r.Fresh
}

// Forecast only compares observations from the same account (selected in
// HistoryWindow) and reset cycle. The storage API reports percentage points,
// including when the user has consumed just 0.5% or 1%.
func (w Window) Forecast(cost float64, now time.Time) sounding.Result {
	if len(w.Points) == 0 {
		return sounding.Result{Verdict: sounding.VerdictInsufficient, Reason: "no local samples"}
	}
	last := w.Points[len(w.Points)-1]
	if !last.ResetKnown || !last.ResetsAt.After(now) {
		return sounding.Result{Verdict: sounding.VerdictUnknownReset, Reason: "stored samples have no future reset time"}
	}
	if !w.Current(now) {
		return sounding.Result{Verdict: sounding.VerdictInsufficient, Reason: StaleSampleReason}
	}
	samples := make([]sounding.Sample, 0, len(w.Points))
	for _, p := range w.Points {
		if _, ok := p.reading(now); ok && p.ResetKnown && p.ResetsAt.Equal(last.ResetsAt) {
			samples = append(samples, sounding.Sample{At: p.At, Used: p.Utilization, Limit: 100})
		}
	}
	return sounding.Fit(samples, cost, now, last.ResetsAt)
}
