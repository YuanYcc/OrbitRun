// SPDX-License-Identifier: AGPL-3.0-only
package continuation

import (
	"bytes"
	"encoding/json"
	"time"
)

type Rule struct {
	Kind     string `json:"kind"`
	Window   string `json:"window,omitempty"`
	BelowBPS int    `json:"belowBps"`
	Name     string `json:"name,omitempty"`
}
type Rules struct {
	Match      string `json:"match"`
	Conditions []Rule `json:"conditions"`
}
type Crossing struct {
	Window        string    `json:"window"`
	PreviousBPS   int       `json:"previousBps"`
	CurrentBPS    int       `json:"currentBps"`
	PreviousAt    time.Time `json:"previousAt"`
	CurrentAt     time.Time `json:"currentAt"`
	PreviousReset time.Time `json:"previousReset"`
	CurrentReset  time.Time `json:"currentReset"`
}
type Facts struct {
	Source     Target     `json:"source"`
	ObservedAt time.Time  `json:"observedAt"`
	State      string     `json:"state"`
	Milestones []string   `json:"milestones,omitempty"`
	Quota      []Crossing `json:"quota,omitempty"`
}
type Decision struct {
	Rule    Rule   `json:"condition"`
	Outcome string `json:"outcome"`
	Why     string `json:"reason"`
}
type Preview struct {
	Historical   bool       `json:"historical,omitempty"`
	Hypothetical bool       `json:"hypothetical"`
	Matched      bool       `json:"matched"`
	Why          string     `json:"reason"`
	Decisions    []Decision `json:"conditions"`
}

func (r Rules) validate() error {
	if len(r.Conditions) > 12 || (r.Match != "any" && r.Match != "all" && !(r.Match == "" && len(r.Conditions) == 0)) {
		return ErrInput
	}
	seen := map[Rule]bool{}
	for _, c := range r.Conditions {
		if seen[c] {
			return ErrInput
		}
		seen[c] = true
		switch c.Kind {
		case "quota-crossing":
			if (c.Window != "short" && c.Window != "weekly") || c.BelowBPS < 0 || c.BelowBPS >= 10000 || c.Name != "" {
				return ErrInput
			}
		case "milestone":
			if !slug.MatchString(c.Name) || c.Window != "" || c.BelowBPS != 0 {
				return ErrInput
			}
		case "source-stopped", "source-failed":
			if c.Name != "" || c.Window != "" || c.BelowBPS != 0 {
				return ErrInput
			}
		default:
			return ErrInput
		}
	}
	return nil
}
func fresh(at, now time.Time) bool {
	return !at.IsZero() && !at.After(now) && now.Sub(at) <= 2*time.Minute
}
func judge(s Spec, f Facts, now time.Time) Preview {
	p := Preview{Decisions: []Decision{}}
	if len(s.Rules.Conditions) == 0 {
		p.Why = "rules_off"
		return p
	}
	count := 0
	unknown := false
	for _, c := range s.Rules.Conditions {
		d := Decision{Rule: c, Outcome: "no", Why: "not_observed"}
		switch {
		case f.Source != s.Source:
			d.Outcome, d.Why = "unknown", "exact_source_not_observed"
		case !fresh(f.ObservedAt, now):
			d.Outcome, d.Why = "unknown", "stale_or_missing_observation"
		case f.State != "stopped" && f.State != "failed" && f.State != "running" && f.State != "returned":
			d.Outcome, d.Why = "unknown", "unrecognized_source_state"
		default:
			switch c.Kind {
			case "milestone":
				for _, m := range f.Milestones {
					if m == c.Name {
						d.Outcome, d.Why = "yes", "verified_milestone"
						break
					}
				}
			case "source-stopped", "source-failed":
				if "source-"+f.State == c.Kind {
					d.Outcome, d.Why = "yes", "verified_source_state"
				}
			case "quota-crossing":
				var w Crossing
				n := 0
				for _, v := range f.Quota {
					if v.Window == c.Window {
						w = v
						n++
					}
				}
				switch {
				case n != 1 || w.CurrentBPS < 0 || w.CurrentBPS > 10000 || w.PreviousBPS < 0 || w.PreviousBPS > 10000:
					d.Outcome, d.Why = "unknown", "missing_or_ambiguous_window"
				case !fresh(w.PreviousAt, now) || !fresh(w.CurrentAt, now) || !w.PreviousAt.Before(w.CurrentAt) || w.CurrentAt.After(f.ObservedAt) || !w.CurrentReset.Equal(w.PreviousReset) || !w.CurrentReset.After(now):
					d.Outcome, d.Why = "unknown", "stale_or_different_window"
				case w.PreviousBPS > c.BelowBPS && w.CurrentBPS <= c.BelowBPS:
					d.Outcome, d.Why = "yes", "crossed_from_above"
				default:
					d.Why = "no_threshold_crossing"
				}
			}
		}
		if d.Outcome == "yes" {
			count++
		}
		unknown = unknown || d.Outcome == "unknown"
		p.Decisions = append(p.Decisions, d)
	}
	p.Matched = !unknown && (s.Rules.Match == "all" && count == len(s.Rules.Conditions) || s.Rules.Match == "any" && count > 0)
	switch {
	case unknown:
		p.Why = "unknown_blocks_execution"
	case p.Matched:
		p.Why = "trigger_matched_not_permission"
	default:
		p.Why = "conditions_not_matched"
	}
	return p
}

// Keep a missing numeric measurement distinct from a genuine zero, including
// when an event is imported solely for hypothetical debugging.
func (r *Rule) UnmarshalJSON(data []byte) error {
	type value struct {
		Kind   string `json:"kind"`
		Window string `json:"window"`
		Below  *int   `json:"belowBps"`
		Name   string `json:"name"`
	}
	var v value
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	if d.Decode(&v) != nil || v.Kind == "quota-crossing" && v.Below == nil {
		return ErrInput
	}
	*r = Rule{Kind: v.Kind, Window: v.Window, Name: v.Name}
	if v.Below != nil {
		r.BelowBPS = *v.Below
	}
	return nil
}
func (c *Crossing) UnmarshalJSON(data []byte) error {
	type plain Crossing
	var v plain
	var nums struct {
		Previous *int `json:"previousBps"`
		Current  *int `json:"currentBps"`
	}
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	if d.Decode(&v) != nil || json.Unmarshal(data, &nums) != nil || nums.Previous == nil || nums.Current == nil {
		return ErrInput
	}
	*c = Crossing(v)
	return nil
}
