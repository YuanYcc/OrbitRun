// SPDX-License-Identifier: AGPL-3.0-only
package web

import (
	"github.com/onllm-dev/onwatch/v2/internal/codexprobe"
	"github.com/onllm-dev/onwatch/v2/internal/dispatchadapter"
	"github.com/onllm-dev/onwatch/v2/internal/dispatchapp"
	"math"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

type dispatchObservedWindow struct {
	ID        string    `json:"id"`
	Remaining float64   `json:"remainingPercent"`
	At        time.Time `json:"sampledAt"`
	Fresh     bool      `json:"fresh"`
}
type dispatchObservation struct {
	Official     *codexprobe.Report       `json:"official,omitempty"`
	CLIOnPath    bool                     `json:"cliOnPath"`
	AccountScope string                   `json:"accountScope,omitempty"`
	Windows      []dispatchObservedWindow `json:"windows,omitempty"`
}

// Source-only diagnostics. Database IDs are NOT an entitlement assertion for a particular
// model, an executable binding, a cost forecast, or permission to start a turn.
func (h *Handler) observeNative(c dispatchapp.Choice, now time.Time) dispatchObservation {
	name, provider := "codex", "codex"
	if c.Platform == dispatchadapter.Claude {
		name, provider = "claude", "anthropic"
	}
	_, e := exec.LookPath(name)
	out := dispatchObservation{CLIOnPath: e == nil}
	if n := h.dispatchNative.Load(); n != nil && c.Platform == dispatchadapter.Codex {
		if registry, ok := n.resolver.(*codexprobe.Registry); ok {
			if observed, ok := registry.Last(c.Account, c.Model); ok {
				out.Official = &observed
			}
		}
	}
	if h.store == nil {
		return out
	}
	s, ok := strings.CutPrefix(c.Account, "db:")
	if !ok {
		return out
	}
	id, e := strconv.ParseInt(s, 10, 64)
	if e != nil || id < 1 || strconv.FormatInt(id, 10) != s {
		return out
	}
	out.AccountScope = c.Account
	var latest time.Time
	if provider == "codex" {
		snap, e := h.store.QueryLatestCodex(id)
		if e != nil || snap == nil || snap.AccountID != id {
			return out
		}
		latest = snap.CapturedAt
		for _, q := range snap.Quotas {
			appendObserved(&out, q.Name, q.Utilization, latest, q.ResetsAt, now)
		}
	} else {
		snap, e := h.store.QueryLatestAnthropicForAccount(id)
		if e != nil || snap == nil || snap.AccountID != id {
			return out
		}
		latest = snap.CapturedAt
		for _, q := range snap.Quotas {
			appendObserved(&out, q.Name, q.Utilization, latest, q.ResetsAt, now)
		}
	}
	return out
}
func appendObserved(out *dispatchObservation, name string, used float64, at time.Time, reset *time.Time, now time.Time) {
	if name != "five_hour" && name != "seven_day" || math.IsNaN(used) || math.IsInf(used, 0) || used < 0 || used > 100 || at.IsZero() || at.After(now) {
		return
	}
	out.Windows = append(out.Windows, dispatchObservedWindow{ID: name, Remaining: 100 - used, At: at, Fresh: now.Sub(at) <= 2*time.Minute && reset != nil && reset.After(now)})
}
