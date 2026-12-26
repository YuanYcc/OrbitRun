// SPDX-License-Identifier: AGPL-3.0-only

// Package quotapredict predicts per-task quota consumption from explicitly
// attributed measurements. It does not read accounts or authorize dispatch.
package quotapredict

import (
	"errors"
	"sort"
	"strings"
	"time"
)

const (
	MaxSamples = 1000
	MinSamples = 10
	maxHoldout = 20
	// This is a minimum for descriptive backtesting, not a statistical guarantee.
	minScoredHoldout = 10
)

type Key struct {
	Platform string `json:"platform"`
	Account  string `json:"account"`
	Model    string `json:"model"`
	TaskType string `json:"task_type"`
	Window   string `json:"window"`
}

func (k Key) valid() bool {
	for _, v := range [...]string{k.Platform, k.Account, k.Model, k.TaskType, k.Window} {
		if v == "" || len(v) > 120 || strings.TrimSpace(v) != v {
			return false
		}
	}
	return true
}

// Sample is one task's before/after usage, from user-supplied history. Timestamps
// bracket the isolated task. One basis point is 0.01 percentage point. Missing
// quota readings must remain nil, not zero. Reset identity is checked twice.
type Sample struct {
	Key
	StartedAt     time.Time `json:"started_at"`
	FinishedAt    time.Time `json:"finished_at"`
	BeforeResetAt time.Time `json:"before_reset_at"`
	AfterResetAt  time.Time `json:"after_reset_at"`
	BeforeUsedBPS *int      `json:"before_used_bps"`
	AfterUsedBPS  *int      `json:"after_used_bps"`
	Attribution   string    `json:"attribution"`
}

type Holdout struct {
	Scored       int      `json:"scored"`
	Covered      int      `json:"within_p90"`
	MedianMAEBPS *float64 `json:"model_median_mae_bps,omitempty"`
	LastMAEBPS   *float64 `json:"baseline_last_mae_bps,omitempty"`
}

type Result struct {
	Source          string    `json:"source"`
	AsOf            time.Time `json:"as_of"`
	Available       bool      `json:"available"`
	ValidationState string    `json:"validation_state"`
	Reason          string    `json:"reason,omitempty"`
	Samples         int       `json:"samples"`
	MinimumSamples  int       `json:"minimum_samples"`
	P50BPS          *int      `json:"p50_bps,omitempty"`
	P90BPS          *int      `json:"p90_bps,omitempty"`
	Holdout         Holdout   `json:"holdout"`
}

type point struct {
	started, finished time.Time
	cost              int
}

func (s Sample) interval() bool {
	return !s.StartedAt.IsZero() && s.FinishedAt.After(s.StartedAt)
}

func (s Sample) cost() (int, bool) {
	if !s.interval() || s.Attribution != "isolated_task" || !s.BeforeResetAt.Equal(s.AfterResetAt) || !s.BeforeResetAt.After(s.FinishedAt) ||
		s.BeforeUsedBPS == nil || s.AfterUsedBPS == nil {
		return 0, false
	}
	before, after := *s.BeforeUsedBPS, *s.AfterUsedBPS
	return after - before, before >= 0 && before <= after && after <= 10000
}

func sameAccountWindow(a, b Key) bool {
	return a.Platform == b.Platform && a.Account == b.Account && a.Window == b.Window
}

func overlaps(a, b Sample) bool {
	// A shared boundary doesn't identify which task moved a quota counter, so
	// skip it as well as strict overlap. Invalid/missing endpoints cannot prove
	// any particular overlap; complete overlapping rows still block even if
	// their quota readings/attribution are unknown.
	return b.interval() && !b.StartedAt.After(a.FinishedAt) && !a.StartedAt.After(b.FinishedAt)
}

// Forecast uses only tasks completed strictly before asOf. The holdout works
// forward through the last 20 scorable observations: for each, use only tasks
// completed before its start. No reported holdout is a guarantee of accuracy.
func Forecast(samples []Sample, key Key, asOf time.Time) (Result, error) {
	out := Result{Source: "operator_supplied_isolated_history", AsOf: asOf, MinimumSamples: MinSamples, ValidationState: "unavailable"}
	if !key.valid() || asOf.IsZero() || len(samples) > MaxSamples {
		return out, errors.New("predict requires an exact complete cohort, a cutoff and at most 1000 samples")
	}
	points := make([]point, 0, len(samples))
	for i, s := range samples {
		if s.Key != key || !s.FinishedAt.Before(asOf) {
			continue
		}
		cost, ok := s.cost()
		if !ok {
			continue
		}
		for j, b := range samples {
			if i != j && sameAccountWindow(key, b.Key) && overlaps(s, b) {
				ok = false
				break
			}
		}
		if ok {
			points = append(points, point{s.StartedAt, s.FinishedAt, cost})
		}
	}
	sort.Slice(points, func(i, j int) bool { return points[i].finished.Before(points[j].finished) })
	out.Samples = len(points)
	if len(points) < MinSamples {
		out.Reason = "insufficient_attributable_history"
		return out, nil
	}
	p50, p90 := ranks(points)
	out.Available = true
	out.ValidationState = "unvalidated"
	out.P50BPS, out.P90BPS = &p50, &p90
	var medianError, lastError int
	for i := max(MinSamples, len(points)-maxHoldout); i < len(points); i++ {
		p := points[i]
		end := sort.Search(i, func(j int) bool { return !points[j].finished.Before(p.started) })
		if end < MinSamples {
			continue
		}
		median, upper := ranks(points[:end])
		out.Holdout.Scored++
		if p.cost <= upper {
			out.Holdout.Covered++
		}
		medianError += abs(median - p.cost)
		lastError += abs(points[end-1].cost - p.cost)
	}
	if n := out.Holdout.Scored; n > 0 {
		m, l := float64(medianError)/float64(n), float64(lastError)/float64(n)
		out.Holdout.MedianMAEBPS, out.Holdout.LastMAEBPS = &m, &l
		// Validation state describes only the supplied chronological holdout.
		// It neither guarantees future coverage nor authorizes any budget.
		switch {
		case n < minScoredHoldout:
			out.ValidationState = "limited"
		case out.Holdout.Covered*10 < n*9 || m > l:
			out.ValidationState = "degraded"
		default:
			out.ValidationState = "validated"
		}
	}
	return out, nil
}

func ranks(points []point) (int, int) {
	costs := make([]int, len(points))
	for i, p := range points {
		costs[i] = p.cost
	}
	sort.Ints(costs)
	n := len(costs)
	return costs[(n+1)/2-1], costs[(9*n+9)/10-1]
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}
