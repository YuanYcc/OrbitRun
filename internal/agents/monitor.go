// SPDX-License-Identifier: AGPL-3.0-only

package agents

import (
	"math"
	"os"
	"time"

	"github.com/onllm-dev/onwatch/v2/internal/sounding"
)

// Point is one stored observation. Utilization is percent used on a 0–100 scale.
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

// Installation is executable metadata, not an authentication check or proof
// that a command can successfully run. Paths never leave the machine.
type Installation struct {
	Detected bool   `json:"detected"`
	Source   string `json:"source,omitempty"`
}
type Row struct {
	Installation       *Installation      `json:"installation,omitempty"`
	AccountStatus      string             `json:"account_status,omitempty"`
	Windows            map[string]Reading `json:"windows,omitempty"`
	ID                 string             `json:"id"`
	Name               string             `json:"name"`
	Provider           string             `json:"provider"`
	Status             string             `json:"status"`
	QuotaWindow        string             `json:"quota_window,omitempty"`
	AgeSeconds         *int               `json:"age_seconds,omitempty"`
	Evidence           string             `json:"evidence,omitempty"`
	RemainingPercent   *float64           `json:"remaining_percent,omitempty"`
	ResetsAt           string             `json:"resets_at,omitempty"`
	SecondsRemaining   *int               `json:"seconds_remaining,omitempty"`
	LastUpdated        string             `json:"last_updated,omitempty"`
	Verdict            string             `json:"verdict"`
	Reason             string             `json:"reason"`
	Samples            int                `json:"samples"`
	LocalUsage         *DSHUsage          `json:"local_usage,omitempty"`
	APIWallet          *Wallet            `json:"api_wallet,omitempty"`
	AccountWalletState string             `json:"account_wallet_state,omitempty"`
	AccountWallet      *DSHWallet         `json:"account_wallet,omitempty"`
}

// Monitor builds the user-visible rows. taskCost nil means the verdict stays unknown.
func Monitor(home string, getenv func(string) string, lookPath func(string) bool, reader Reader, taskCost *float64, now time.Time) ([]Row, error) {
	return monitor(home, getenv, lookPath, reader, taskCost, now, nil, func() string {
		if lookPath != nil && lookPath("codex") {
			return "path"
		}
		return ""
	})
}

// MonitorOnHost also considers the operating system's installation metadata.
// It does not run a provider, open its credentials, or change the profile.
func MonitorOnHost(home string, getenv func(string) string, lookPath func(string) bool, reader Reader, taskCost *float64, now time.Time) ([]Row, error) {
	return monitor(home, getenv, lookPath, reader, taskCost, now, nil, hostCodexSource)
}

// MonitorSelected skips archived providers before detection or reading any session data.
func MonitorSelected(home string, getenv func(string) string, lookPath func(string) bool, reader Reader, taskCost *float64, now time.Time, include func(string) bool) ([]Row, error) {
	return monitor(home, getenv, lookPath, reader, taskCost, now, include, hostCodexSource)
}

func monitor(home string, getenv func(string) string, lookPath func(string) bool, reader Reader, taskCost *float64, now time.Time, include func(string) bool, codexSource func() string) ([]Row, error) {
	if getenv == nil {
		getenv = os.Getenv
	}
	rows := make([]Row, 0, len(Supported()))
	for _, spec := range Supported() {
		if include != nil && !include(spec.Provider) {
			continue
		}
		row := Row{
			ID:       spec.ID,
			Name:     spec.Name,
			Provider: spec.Provider,
			Verdict:  "unknown",
			Reason:   "no stored quota",
		}
		if spec.ID == "codex" {
			source := codexSource()
			row.Installation = &Installation{Detected: source != "", Source: source}
			row.AccountStatus = "unverified"
			if source != "" {
				row.Evidence = "Codex CLI installation metadata"
			} else {
				// Legacy profile signals are retained for quota monitoring only.
				row.Evidence = Evidence(spec, home, getenv, nil)
			}
		} else {
			row.Evidence = Evidence(spec, home, getenv, lookPath)
		}
		if spec.ID == deepSeekHarnessID {
			// Installing dsh is not permission to read every session. The local
			// reader activates only for an explicitly configured absolute home.
			configured := getenv("ORBITRUN_DSH_HOME")
			if configured = SessionHome(home, configured, getenv("ORBITRUN_DSH_READ_LOCAL") == "1", getenv); configured != "" {
				row.LocalUsage = readDSHUsage(configured)
				if row.LocalUsage != nil {
					row.Evidence = "configured DSH session store"
				}
			}
			if rr, ok := reader.(interface {
				Wallet(string, time.Time) *Wallet
			}); ok {
				row.APIWallet = rr.Wallet("deepseek", now)
			}
			row.Windows = map[string]Reading{"five_hour": {State: "not_applicable"}, "seven_day": {State: "not_applicable"}}
			row.AccountWallet, row.AccountWalletState = inspectDSHWallet(getenv("ORBITRUN_DSH_WALLET_FILE"), now)
			if row.Evidence == "" && row.AccountWallet != nil {
				row.Evidence = "configured DSH account snapshot"
			}
			row.Status = StatusNotDetected
			if row.Evidence != "" {
				row.Status = StatusNoSample
			}
			row.Reason = "DSH has no reported 5-hour or weekly subscription windows; account cash and session tokens are separate"
			rows = append(rows, row)
			continue
		}
		walletProvider := map[string]string{"kimi": "moonshot", "minimax": "minimax"}[spec.ID]
		if rr, ok := reader.(interface {
			Wallet(string, time.Time) *Wallet
		}); ok && walletProvider != "" {
			row.APIWallet = rr.Wallet(walletProvider, now)
		}
		var win Window
		var err error
		if reader != nil {
			win, err = reader.Window(spec.Provider)
			if err != nil {
				// A failure in one integration must not blank the whole local board.
				// Do not expose raw database paths or even partial samples.
				row.Status = StatusUnavailable
				row.Reason = "quota source unavailable"
				rows = append(rows, row)
				continue
			}
		}
		if rr, ok := reader.(interface {
			NamedWindows(string, Window, time.Time) map[string]Reading
		}); ok {
			row.Windows = rr.NamedWindows(spec.Provider, win, now)
		}
		row.QuotaWindow = win.Name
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
		age := int(now.Sub(last.At).Seconds())
		row.AgeSeconds = &age
		row.RemainingPercent = r.Percent
		row.ResetsAt = r.ResetsAt
		if r.Fresh {
			row.Status = StatusLive
			secs := int(last.ResetsAt.Sub(now).Seconds())
			row.SecondsRemaining = &secs
			row.Reason = "no task cost was given"
			if taskCost != nil {
				row.Verdict, row.Reason = verdict(win.Points, taskCost, now, last)
			}
		} else {
			row.Status = StatusHistory
			row.Reason = "stale sample or no future reset time"
		}
		rows = append(rows, row)
	}
	return rows, nil
}

func remainingPercent(util float64) (float64, bool) {
	if math.IsNaN(util) || math.IsInf(util, 0) || util < 0 {
		return 0, false
	}
	return math.Max(0, 100-util), true
}

func verdict(points []Point, taskCost *float64, now time.Time, last Point) (string, string) {
	if taskCost == nil {
		return "unknown", "no task cost was given, so remaining quota cannot be compared with a task"
	}
	if !last.ResetKnown || !last.ResetsAt.After(now) {
		return "unknown", "stored samples have no future reset time"
	}
	if last.At.IsZero() || last.At.After(now) || now.Sub(last.At) > 15*time.Minute {
		return "unknown", "the latest sample is not within the past 15 minutes"
	}
	if _, ok := remainingPercent(last.Utilization); !ok {
		return "unknown", "the latest sample does not have valid quota usage"
	}
	samples := make([]sounding.Sample, 0, len(points))
	for _, p := range points {
		if _, ok := remainingPercent(p.Utilization); ok && !p.At.After(now) &&
			p.ResetKnown && p.ResetsAt.Equal(last.ResetsAt) {
			samples = append(samples, sounding.Sample{At: p.At, Used: p.Utilization, Limit: 100})
		}
	}
	if len(samples) < sounding.MinSamples {
		return "unknown", "fewer than 4 stored samples in this quota window"
	}
	fit := sounding.Fit(samples, *taskCost, now, last.ResetsAt)
	reason := fit.Reason
	if reason == "" {
		reason = fit.Verdict
	}
	return fit.Verdict, reason
}
