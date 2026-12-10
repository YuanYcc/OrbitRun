// SPDX-License-Identifier: AGPL-3.0-only

// Package personalai is an advisory, offline planner. It has no executor,
// credential or provider client. Model-produced blueprints cannot grant a draft,
// change a budget, or submit a receipt. All content stays outside this package.
package personalai

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"regexp"
	"slices"
	"sort"
	"time"

	"github.com/onllm-dev/onwatch/v2/internal/dispatchplan"
)

const (
	MaxSteps   = 12
	MaxChoices = 4
	MaxReplans = 2
	MaxPlans   = 64
	MaxAge     = 2 * time.Minute
)

var (
	ErrInput   = errors.New("invalid_plan")
	ErrOff     = errors.New("personal_ai_disabled")
	ErrState   = errors.New("plan_changed_or_closed")
	ErrLimit   = errors.New("planning_limit")
	ErrBlocked = errors.New("plan_not_admissible")
	ErrReview  = errors.New("review_exact_plan_first")
)
var keyRE = regexp.MustCompile(`^(?:inspect|verify|outline|draft|review|first|second|reconcile|s(?:[1-9]|1[0-2]))$`)
var draftRE = regexp.MustCompile(`^[a-f0-9]{32}$`)
var digestRE = regexp.MustCompile(`^[a-f0-9]{64}$`)

// Blueprint is untrusted. Only these four read-only roles exist. There is no
// general prompt, shell instruction, URL, path, arbitrary tool or target here.
type Blueprint struct {
	Version int    `json:"version"`
	Steps   []Step `json:"steps"`
}
type Step struct {
	ID            string   `json:"id"`
	Role          string   `json:"role"`
	DependsOn     []string `json:"dependsOn,omitempty"`
	IndependentOf string   `json:"independentOf,omitempty"`
	ContextTokens int64    `json:"contextTokens"`
	Priority      int      `json:"priority"`
}

var capability = map[string]string{"analyze": "analysis", "compose": "editorial", "review": "review", "verify": "verification"}

type Policy struct {
	Drafts       map[string][]string `json:"drafts"`
	BudgetMicros int64               `json:"budgetMicros"`
} // User-selected draft allowlist, separate from the proposal.
type Draft struct {
	RequiredContext                      int64     // Conservative exact-draft floor from the local host, independent of the proposal.
	PriceObservedAt                      time.Time // Required for a positive metered quote. Included-only zero is a binding property.
	ID, InputHash, VerifyHash, Workspace string
	Revision                             int64
	Pending, Queued, Binding             bool
	Blocks                               []string
	Candidate                            dispatchplan.Candidate
}
type Option struct {
	QuoteMicros *int64   `json:"quoteMicros,omitempty"`
	HeadroomBPS *int     `json:"headroomBPS,omitempty"`
	Preference  *int     `json:"preference,omitempty"`
	ID          string   `json:"id"`
	Reasons     []string `json:"reasons,omitempty"`
}
type Decision struct {
	ID             string   `json:"id"`
	Role           string   `json:"role"`
	DependsOn      []string `json:"dependsOn,omitempty"`
	Selected       string   `json:"selected,omitempty"`
	Manual         string   `json:"manual,omitempty"`
	ManualRevision int64    `json:"manualRevision,omitempty"`
	Revision       int64    `json:"revision,omitempty"`
	Reasons        []string `json:"reasons,omitempty"`
	Options        []Option `json:"options,omitempty"`
}
type Report struct {
	EstimateComplete bool       `json:"estimateComplete"`
	Steps            []Decision `json:"steps"`
	EstimatedMicros  int64      `json:"estimatedMicros"`
	Queueable        bool       `json:"queueable"`
	ManualQueueable  bool       `json:"manualQueueable"`
}

// Template decomposes a goal class without reading any source, using an API or
// sending a prompt. Each generated verification task still needs a precommitted verifier.
func Template(kind string) (Blueprint, error) {
	step := func(id, role string, priority int, deps ...string) Step {
		return Step{ID: id, Role: role, Priority: priority, ContextTokens: 1024, DependsOn: deps}
	}
	var s []Step
	switch kind {
	case "investigate":
		s = []Step{step("inspect", "analyze", 80), step("verify", "verify", 50, "inspect")}
	case "document":
		s = []Step{step("outline", "analyze", 80), step("draft", "compose", 65, "outline"), step("review", "review", 50, "draft")}
		s[2].IndependentOf = "draft"
	case "compare":
		s = []Step{step("first", "analyze", 70), step("second", "review", 70), step("reconcile", "verify", 50, "first", "second")}
		s[1].DependsOn = []string{"first"}
		s[1].IndependentOf = "first"
	default:
		return Blueprint{}, ErrInput
	}
	return Blueprint{Version: 1, Steps: s}, nil
}
func ordered(b Blueprint, p Policy) ([]Step, error) {
	if b.Version != 1 || len(b.Steps) == 0 || len(b.Steps) > MaxSteps || p.BudgetMicros < 0 || p.BudgetMicros > 1000000000 {
		return nil, ErrInput
	}
	steps := map[string]Step{}
	choices := map[string]bool{}
	var keys []string
	for _, s := range b.Steps {
		if !keyRE.MatchString(s.ID) || capability[s.Role] == "" || s.Priority < 0 || s.Priority > 100 || s.ContextTokens < 1 || s.ContextTokens > 1000000 || len(s.DependsOn) > MaxSteps-1 {
			return nil, ErrInput
		}
		if _, ok := steps[s.ID]; ok {
			return nil, ErrInput
		}
		deps := slices.Clone(s.DependsOn)
		sort.Strings(deps)
		if len(slices.Compact(slices.Clone(deps))) != len(deps) || s.IndependentOf != "" && !slices.Contains(deps, s.IndependentOf) {
			return nil, ErrInput
		}
		s.DependsOn = deps
		steps[s.ID] = s
		keys = append(keys, s.ID)
	}
	for id, ds := range p.Drafts {
		if _, ok := steps[id]; !ok || len(ds) > MaxChoices {
			return nil, ErrInput
		}
		for _, d := range ds {
			if !draftRE.MatchString(d) || choices[d] {
				return nil, ErrInput
			}
			choices[d] = true
		}
	}
	sort.Strings(keys)
	state := map[string]int{}
	var out []Step
	var visit func(string) bool
	visit = func(k string) bool {
		s, ok := steps[k]
		if !ok || state[k] == 1 {
			return false
		}
		if state[k] == 2 {
			return true
		}
		state[k] = 1
		for _, d := range s.DependsOn {
			if !visit(d) {
				return false
			}
		}
		state[k] = 2
		out = append(out, s)
		return true
	}
	for _, k := range keys {
		if !visit(k) {
			return nil, ErrInput
		}
	}
	return out, nil
}

type pool struct{ platform, account, window string }

func adjusted(c dispatchplan.Candidate, spent map[pool]int) dispatchplan.Candidate {
	c.Samples = slices.Clone(c.Samples)
	for i, s := range c.Samples {
		if s.Target == c.Target {
			c.Samples[i].RemainingBPS -= spent[pool{c.Platform, c.Account, s.ID}]
		}
	}
	return c
}
func headroom(c dispatchplan.Candidate) int {
	n := 10000
	for _, w := range c.Windows {
		for _, s := range c.Samples {
			if s.Target == c.Target && w.ID == s.ID {
				n = min(n, s.RemainingBPS-w.EstimatedBPS-w.ReserveBPS)
			}
		}
	}
	return n
}
func Evaluate(b Blueprint, p Policy, drafts map[string]Draft, now time.Time) (Report, error) {
	steps, e := ordered(b, p)
	if e != nil || now.IsZero() {
		return Report{}, ErrInput
	}
	report := Report{EstimateComplete: true, Queueable: true, ManualQueueable: p.BudgetMicros == 0}
	manual := map[string]Draft{}
	chosen := map[string]Draft{}
	spent := map[pool]int{}
	for _, s := range steps {
		allow := slices.Clone(p.Drafts[s.ID])
		sort.Strings(allow)
		d := Decision{ID: s.ID, Role: s.Role, DependsOn: s.DependsOn}
		if len(allow) == 0 {
			d.Reasons = append(d.Reasons, "no_authorized_draft")
		}
		for _, dep := range s.DependsOn {
			if _, ok := chosen[dep]; !ok {
				d.Reasons = append(d.Reasons, "dependency_unassigned")
				break
			}
		}
		var input, ver, ws string
		for _, k := range allow {
			v, ok := drafts[k]
			if !ok || v.ID != k || !digestRE.MatchString(v.InputHash) || !digestRE.MatchString(v.VerifyHash) || v.Workspace == "" {
				continue
			}
			if input == "" {
				input, ver, ws = v.InputHash, v.VerifyHash, v.Workspace
			} else if input != v.InputHash || ver != v.VerifyHash || ws != v.Workspace {
				d.Reasons = append(d.Reasons, "alternatives_not_equivalent")
				break
			}
		}
		// Assess only explicitly selected drafts. No unrelated account ever appears in results.
		var ranked []Draft
		var allowedTargets []dispatchplan.Target
		counts := map[dispatchplan.Target]int{}
		for _, id := range allow {
			if v, ok := drafts[id]; ok {
				target := v.Candidate.Target
				allowedTargets = append(allowedTargets, target)
				counts[target]++
			}
		}
		for _, k := range allow {
			v, ok := drafts[k]
			opt := Option{ID: k}
			switch {
			case !ok || v.ID != k:
				opt.Reasons = []string{"draft_unavailable"}
			case !v.Pending || v.Queued:
				opt.Reasons = []string{"draft_not_pending"}
			case !digestRE.MatchString(v.InputHash) || !digestRE.MatchString(v.VerifyHash):
				opt.Reasons = []string{"verifier_required"}
			case v.Workspace == "":
				opt.Reasons = []string{"workspace_missing"}
			case !v.Binding || len(v.Blocks) > 0:
				for _, code := range v.Blocks {
					switch code {
					case "task_estimate_missing", "sample_stale", "sample_unknown", "window_exhausted", "below_window_floor", "task_exceeds_window", "task_cost_unknown", "task_would_use_reserve", "charge_unknown", "charge_exceeds_budget", "capability_missing", "adapter_unavailable", "account_capacity_or_new_measurement_required":
						if !slices.Contains(opt.Reasons, code) {
							opt.Reasons = append(opt.Reasons, code)
						}
					}
				}
				if len(opt.Reasons) == 0 {
					opt.Reasons = []string{"host_permission_unproven"}
				}
			case v.RequiredContext <= 0:
				opt.Reasons = []string{"task_estimate_missing"}
			case counts[v.Candidate.Target] > 1:
				opt.Reasons = []string{"ambiguous_target"}
			default:
				c := adjusted(v.Candidate, spent)
				if c.EstimatedChargeMicros > 0 && (v.PriceObservedAt.IsZero() || v.PriceObservedAt.After(now) || now.Sub(v.PriceObservedAt) > MaxAge) {
					opt.Reasons = append(opt.Reasons, "price_stale")
				}
				if len(c.Windows) == 0 {
					opt.Reasons = append(opt.Reasons, "applicable_windows_missing")
				} // No invented unlimited/zero usage.
				for _, dep := range s.DependsOn {
					if parent, ok := chosen[dep]; ok && v.Workspace != parent.Workspace {
						opt.Reasons = append(opt.Reasons, "dependency_workspace_differs")
						break
					}
				}
				if parent, ok := chosen[s.IndependentOf]; ok && parent.Candidate.Model == c.Model {
					opt.Reasons = append(opt.Reasons, "independent_model_required")
				}
				plan := dispatchplan.Evaluate(dispatchplan.Request{AuthorizedTargets: allowedTargets, Capabilities: []string{"read-only-native-turn", capability[s.Role]}, ContextTokens: max(s.ContextTokens, v.RequiredContext), MaxChargeMicros: p.BudgetMicros - report.EstimatedMicros, MaxSampleAge: MaxAge}, []dispatchplan.Candidate{c}, now)
				for _, r := range plan.Assessments[0].Reasons {
					if !slices.Contains(opt.Reasons, r.Code) {
						opt.Reasons = append(opt.Reasons, r.Code)
					}
				}
				if len(opt.Reasons) == 0 {
					v.Candidate = c
					price, margin, pref := c.EstimatedChargeMicros, headroom(c), c.Preference
					opt.QuoteMicros, opt.HeadroomBPS, opt.Preference = &price, &margin, &pref
					ranked = append(ranked, v)
				}
			}
			d.Options = append(d.Options, opt)
		}
		sort.Slice(ranked, func(i, j int) bool {
			a, b := ranked[i], ranked[j]
			x, y := a.Candidate, b.Candidate
			if x.EstimatedChargeMicros != y.EstimatedChargeMicros {
				return x.EstimatedChargeMicros < y.EstimatedChargeMicros
			}
			if x.Preference != y.Preference {
				return x.Preference > y.Preference
			}
			if m, n := headroom(x), headroom(y); m != n {
				return m > n
			}
			return a.ID < b.ID
		})
		if len(ranked) > 0 && len(d.Reasons) == 0 {
			pick := ranked[0]
			d.Selected, d.Revision = pick.ID, pick.Revision
			chosen[s.ID] = pick
			c := pick.Candidate
			report.EstimatedMicros += c.EstimatedChargeMicros
			if c.EstimatedChargeMicros != 0 {
				report.Queueable = false
				d.Reasons = append(d.Reasons, "paid_suggestion_only")
			}
			for _, w := range c.Windows {
				spent[pool{c.Platform, c.Account, w.ID}] += w.EstimatedBPS
			}
		} else {
			report.EstimateComplete = false
			report.Queueable = false
			if len(d.Reasons) == 0 {
				d.Reasons = []string{"no_eligible_draft"}
			}
		}
		// A reviewed single-choice draft may be stored offline without asserting an
		// actionable recommendation. Never implicitly resolve alternatives or bypass
		// future binding, authorization, quota, and exact-run confirmation.
		var single Draft
		if len(allow) == 1 {
			single = drafts[allow[0]]
		}
		manualOK := len(allow) == 1 && single.ID == allow[0] && single.Pending && !single.Queued && digestRE.MatchString(single.InputHash) && digestRE.MatchString(single.VerifyHash) && single.Workspace != "" && single.Candidate.Platform != "" && single.Candidate.Account != "" && single.Candidate.Model != "" && p.BudgetMicros == 0 && (!single.Candidate.ChargeKnown || single.Candidate.EstimatedChargeMicros == 0)
		for _, dep := range s.DependsOn {
			parent, ok := manual[dep]
			if !ok || single.Workspace != parent.Workspace || dep == s.IndependentOf && single.Candidate.Model == parent.Candidate.Model {
				manualOK = false
			}
		}
		if manualOK {
			d.Manual, d.ManualRevision = single.ID, single.Revision
			manual[s.ID] = single
		} else {
			report.ManualQueueable = false
		}
		report.Steps = append(report.Steps, d)
	}
	return report, nil
}
func fingerprint(args ...any) string {
	data, _ := json.Marshal(args)
	v := sha256.Sum256(data)
	return hex.EncodeToString(v[:])
}
