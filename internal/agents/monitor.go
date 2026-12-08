// SPDX-License-Identifier: AGPL-3.0-only

package agents

import (
	"math"
	"time"

	"github.com/onllm-dev/onwatch/v2/internal/sounding"
)

// Point is one stored observation. Utilization is the raw stored value.
type Point struct {
	At          time.Time
	Utilization float64
	ResetsAt    time.Time
	ResetKnown  bool
}

// Window is what a provider tracker has already stored.
type Window struct {
	Points []Point
}

// Reader loads stored quota. A missing provider returns an empty window and a nil error.
type Reader interface {
	Window(provider string) (Window, error)
}

// Row is one agent on the monitor. Numbers are omitted when they are not known.
type Row struct {
	ID               string   `json:"id"`
	Name             string   `json:"name"`
	Provider         string   `json:"provider"`
	Status           string   `json:"status"`
	Evidence         string   `json:"evidence,omitempty"`
	RemainingPercent *float64 `json:"remaining_percent,omitempty"`
	ResetsAt         string   `json:"resets_at,omitempty"`
	SecondsRemaining *int     `json:"seconds_remaining,omitempty"`
	LastUpdated      string   `json:"last_updated,omitempty"`
	Verdict          string   `json:"verdict"`
	Reason           string   `json:"reason"`
	Samples          int      `json:"samples"`
}

// Monitor builds the user-visible rows. taskCost nil means the verdict stays unknown.
func Monitor(home string, getenv func(string) string, lookPath func(string) bool, reader Reader, taskCost *float64, now time.Time) ([]Row, error) {
	rows := make([]Row, 0, len(Supported()))
	for _, spec := range Supported() {
		row := Row{
			ID:       spec.ID,
			Name:     spec.Name,
			Provider: spec.Provider,
			Verdict:  "unknown",
			Reason:   "no stored quota",
		}
		row.Evidence = Evidence(spec, home, getenv, lookPath)
		var win Window
		var err error
		if reader != nil {
			win, err = reader.Window(spec.Provider)
			if err != nil {
				return nil, err
			}
		}
		row.Samples = len(win.Points)
		if len(win.Points) == 0 {
			if row.Evidence == "" {
				row.Status = StatusNotDetected
				row.Reason = "not detected on this machine, and no stored quota"
			} else {
				row.Status = StatusNoSample
				row.Reason = "detected, but this tracker has no stored sample yet"
			}
			rows = append(rows, row)
			continue
		}
		last := win.Points[len(win.Points)-1]
		row.LastUpdated = last.At.UTC().Format(time.RFC3339)
		if pct, ok := remainingPercent(last.Utilization); ok {
			row.RemainingPercent = &pct
		}
		if last.ResetKnown && last.ResetsAt.After(now) {
			row.Status = StatusLive
			row.ResetsAt = last.ResetsAt.UTC().Format(time.RFC3339)
			secs := int(last.ResetsAt.Sub(now).Seconds())
			row.SecondsRemaining = &secs
		} else {
			row.Status = StatusHistory
			row.Reason = "stored samples have no future reset time"
		}
		row.Verdict, row.Reason = verdict(win.Points, taskCost, now, last)
		rows = append(rows, row)
	}
	return rows, nil
}

func remainingPercent(util float64) (float64, bool) {
	if math.IsNaN(util) || math.IsInf(util, 0) || util < 0 {
		return 0, false
	}
	if util > 1.5 {
		if util >= 100 {
			return 0, true
		}
		return 100 - util, true
	}
	if util >= 1 {
		return 0, true
	}
	return (1 - util) * 100, true
}

func verdict(points []Point, taskCost *float64, now time.Time, last Point) (string, string) {
	if taskCost == nil {
		return "unknown", "no task cost was given, so remaining quota cannot be compared with a task"
	}
	if !last.ResetKnown || !last.ResetsAt.After(now) {
		return "unknown", "stored samples have no future reset time"
	}
	if len(points) < 4 {
		return "unknown", "fewer than 4 stored samples"
	}
	limit := 1.0
	if last.Utilization > 1.5 {
		limit = 100
	}
	samples := make([]sounding.Sample, len(points))
	for i, p := range points {
		samples[i] = sounding.Sample{At: p.At, Used: p.Utilization, Limit: limit}
	}
	fit := sounding.Fit(samples, *taskCost, now, last.ResetsAt)
	reason := fit.Reason
	if reason == "" {
		reason = fit.Verdict
	}
	return fit.Verdict, reason
}
