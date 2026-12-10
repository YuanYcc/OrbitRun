// SPDX-License-Identifier: AGPL-3.0-only

// Package dispatchplan evaluates exact, pre-authorized execution targets. It
// does not launch processes, call providers, or grant permission to dispatch.
package dispatchplan

import (
	"sort"
	"strings"
	"time"
)

type Target struct {
	Platform string
	Account  string
	Model    string
}

// A capability requirement uses stable names from the adapter, not display labels.
type Request struct {
	AuthorizedTargets []Target
	Capabilities      []string
	ContextTokens     int64
	MaxChargeMicros   int64 // USD millionths; zero is subscription/no paid fallback only.
	MaxSampleAge      time.Duration
}

// Window describes only an applicable limit. An adapter must explicitly attest
// which windows apply rather than (for example) silently omit a missing weekly sample.
type WindowRule struct {
	ID            string
	FloorBPS      int
	EstimatedBPS  int // Conservative task estimate in the same window's units.
	EstimateKnown bool
	ReserveBPS    int // separate from start threshold; must remain after the conservative task estimate
}

type WindowSample struct {
	ID           string
	Target       Target
	RemainingBPS int
	ObservedAt   time.Time
	ResetsAt     time.Time
}

type Candidate struct {
	Target
	Healthy               bool
	CanStart              bool
	Capabilities          []string
	MaxContextTokens      int64
	ApplicableLimitsKnown bool
	Windows               []WindowRule
	Samples               []WindowSample
	ChargeKnown           bool
	EstimatedChargeMicros int64
	Preference            int
}

type Reason struct {
	Code   string `json:"code"`
	Window string `json:"window,omitempty"`
}

type Assessment struct {
	Target   Target   `json:"target"`
	Eligible bool     `json:"eligible"`
	Reasons  []Reason `json:"reasons,omitempty"`
}

type Plan struct {
	// Suggested is a candidate, never authorization to start paid/external work.
	Suggested   *Target      `json:"suggested,omitempty"`
	Assessments []Assessment `json:"assessments"`
}

func (t Target) valid() bool {
	return strings.TrimSpace(t.Platform) != "" && strings.TrimSpace(t.Account) != "" && strings.TrimSpace(t.Model) != ""
}
func includes[T comparable](items []T, want T) bool {
	for _, item := range items {
		if item == want {
			return true
		}
	}
	return false
}

func Evaluate(req Request, candidates []Candidate, now time.Time) Plan {
	seen := make(map[Target]int, len(candidates))
	accounts := make(map[string]string, len(req.AuthorizedTargets))
	ambiguousAccount := make(map[string]bool)
	for _, allowed := range req.AuthorizedTargets {
		if previous, ok := accounts[allowed.Platform]; ok && previous != allowed.Account {
			ambiguousAccount[allowed.Platform] = true
		}
		accounts[allowed.Platform] = allowed.Account
	}
	for _, c := range candidates {
		seen[c.Target]++
	}
	ranked := append([]Candidate(nil), candidates...)
	sort.SliceStable(ranked, func(i, j int) bool {
		a, b := ranked[i], ranked[j]
		if a.Preference != b.Preference {
			return a.Preference > b.Preference
		}
		if a.Platform != b.Platform {
			return a.Platform < b.Platform
		}
		if a.Account != b.Account {
			return a.Account < b.Account
		}
		return a.Model < b.Model
	})
	result := Plan{Assessments: make([]Assessment, 0, len(ranked))}
	for _, c := range ranked {
		a := Assessment{Target: c.Target}
		bad := func(code, window string) { a.Reasons = append(a.Reasons, Reason{Code: code, Window: window}) }
		switch {
		case now.IsZero() || req.MaxSampleAge <= 0 || req.MaxChargeMicros < 0 || req.ContextTokens < 0:
			bad("invalid_request", "")
		case seen[c.Target] != 1:
			bad("ambiguous_target", "")
		case ambiguousAccount[c.Platform]:
			bad("account_selection_required", "")
		case !c.Target.valid() || !includes(req.AuthorizedTargets, c.Target):
			bad("target_not_authorized", "")
		default:
			if !c.Healthy || !c.CanStart {
				bad("adapter_unavailable", "")
			}
			for _, capability := range req.Capabilities {
				if !includes(c.Capabilities, capability) {
					bad("capability_missing", capability)
				}
			}
			if req.ContextTokens > 0 && c.MaxContextTokens < req.ContextTokens {
				bad("context_capacity_missing", "")
			}
			if !c.ChargeKnown || c.EstimatedChargeMicros < 0 {
				bad("charge_unknown", "")
			} else if c.EstimatedChargeMicros > req.MaxChargeMicros {
				bad("charge_exceeds_budget", "")
			}
			if !c.ApplicableLimitsKnown {
				bad("applicable_limits_unknown", "")
			}
			windowIDs := map[string]bool{}
			for _, w := range c.Windows {
				if windowIDs[w.ID] || w.ID == "" || w.FloorBPS < 0 || w.FloorBPS > 10000 || w.ReserveBPS < 0 || w.ReserveBPS > 10000 {
					bad("invalid_window", w.ID)
					continue
				}
				windowIDs[w.ID] = true
				var s WindowSample
				count := 0
				for _, candidate := range c.Samples {
					if candidate.ID == w.ID && candidate.Target == c.Target {
						s, count = candidate, count+1
					}
				}
				switch {
				case count != 1 || s.RemainingBPS < 0 || s.RemainingBPS > 10000:
					bad("sample_unknown", w.ID)
				case s.ObservedAt.IsZero() || now.Before(s.ObservedAt) || now.Sub(s.ObservedAt) > req.MaxSampleAge || !s.ResetsAt.After(now):
					bad("sample_stale", w.ID)
				case s.RemainingBPS == 0:
					bad("window_exhausted", w.ID)
				case s.RemainingBPS < w.FloorBPS:
					bad("below_window_floor", w.ID)
				case !w.EstimateKnown || w.EstimatedBPS < 0 || w.EstimatedBPS > 10000:
					bad("task_cost_unknown", w.ID)
				case w.EstimatedBPS > s.RemainingBPS:
					bad("task_exceeds_window", w.ID)
				case s.RemainingBPS-w.EstimatedBPS < w.ReserveBPS:
					bad("task_would_use_reserve", w.ID)
				}
			}
		}
		a.Eligible = len(a.Reasons) == 0
		if a.Eligible && result.Suggested == nil {
			pick := c.Target
			result.Suggested = &pick
		}
		result.Assessments = append(result.Assessments, a)
	}
	return result
}
