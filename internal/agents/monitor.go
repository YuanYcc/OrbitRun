// SPDX-License-Identifier: AGPL-3.0-only

package agents

import "time"

// Point is one stored observation. Utilization is the percent used (0-100).
type Point struct {
	At          time.Time
	Utilization float64
	ResetsAt    time.Time
	ResetKnown  bool
}

// Window is what a provider tracker has already stored.
type Window struct {
	Name   string
	Points []Point
	Named  map[string]Point
}

// Reader loads stored quota. A missing provider returns an empty window and a nil error.
type Reader interface {
	Window(provider string) (Window, error)
}

// Row is one agent on the monitor. Numbers are omitted when they are not known.
type Row struct {
	QuotaWindow      string             `json:"quota_window,omitempty"`
	Windows          map[string]Reading `json:"windows,omitempty"`
	ID               string             `json:"id"`
	Name             string             `json:"name"`
	Provider         string             `json:"provider"`
	Status           string             `json:"status"`
	Evidence         string             `json:"evidence,omitempty"`
	RemainingPercent *float64           `json:"remaining_percent,omitempty"`
	ResetsAt         string             `json:"resets_at,omitempty"`
	SecondsRemaining *int               `json:"seconds_remaining,omitempty"`
	LastUpdated      string             `json:"last_updated,omitempty"`
	Verdict          string             `json:"verdict"`
	Reason           string             `json:"reason"`
	Samples          int                `json:"samples"`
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
				row.Status = StatusUnavailable
				row.Reason = "quota source unavailable"
				rows = append(rows, row)
				continue
			}
		}
		row.QuotaWindow = win.Name
		for name, p := range win.Named {
			if r, ok := p.reading(now); ok {
				if row.Windows == nil {
					row.Windows = map[string]Reading{}
				}
				row.Windows[name] = r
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
		r, ok := last.reading(now)
		if !ok {
			row.Status = StatusUnavailable
			row.Reason = "invalid or future sample"
			rows = append(rows, row)
			continue
		}
		row.LastUpdated = r.ObservedAt
		row.RemainingPercent = &r.Percent
		row.ResetsAt = r.ResetsAt
		if r.Fresh {
			row.Status = StatusLive
			secs := int(last.ResetsAt.Sub(now).Seconds())
			row.SecondsRemaining = &secs
			row.Reason = "no task cost was given"
			if taskCost != nil {
				fit := win.Forecast(*taskCost, now)
				row.Verdict, row.Reason = fit.Verdict, fit.Reason
			}
		} else {
			row.Status = StatusHistory
			row.Reason = "stale sample or no future reset time"
		}
		rows = append(rows, row)
	}
	return rows, nil
}
