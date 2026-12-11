// SPDX-License-Identifier: AGPL-3.0-only

package agents

import (
	"errors"
	"time"

	"github.com/onllm-dev/onwatch/v2/internal/store"
)

// StoreReader reads quota windows that this tree already stores.
type StoreReader struct {
	DB *store.Store
}

// Window returns stored points for one provider. An unmapped or empty
// provider is an empty window, not a fabricated sample.
func (r StoreReader) Window(provider string) (Window, error) {
	if r.DB == nil {
		return Window{}, nil
	}
	switch provider {
	case "antigravity":
		return r.antigravity()
	case "cursor":
		return r.cursor()
	default:
		return r.history(provider)
	}
}

func (r StoreReader) history(provider string) (Window, error) {
	names, err := r.DB.QuotaNames(provider)
	if err != nil {
		if errors.Is(err, store.ErrHistoryUnsupported) {
			return Window{}, nil
		}
		return Window{}, err
	}
	if len(names) == 0 {
		return Window{}, nil
	}
	name := names[0]
	for _, candidate := range names {
		if candidate == "five_hour" {
			name = candidate
			break
		}
	}
	points, err := r.DB.QuotaHistory(provider, name, -1, 50)
	if err != nil {
		if errors.Is(err, store.ErrHistoryUnsupported) {
			return Window{}, nil
		}
		return Window{}, err
	}
	out := Window{Name: name}
	if len(points) == 0 {
		return out, nil
	}
	// Use only the account which produced the newest snapshot. Mixing
	// accounts creates artificial changes in the estimated usage rate.
	account := points[len(points)-1].AccountID
	out.AccountID = &account
	for _, p := range points {
		if p.AccountID == account {
			out.Points = append(out.Points, Point{At: p.At, Utilization: p.Utilization, ResetsAt: p.ResetsAt, ResetKnown: p.ResetKnown})
		}
	}
	return out, nil
}

func (r StoreReader) antigravity() (Window, error) {
	snap, err := r.DB.QueryLatestAntigravity()
	if err != nil || snap == nil || len(snap.Models) == 0 {
		return Window{}, err
	}
	m := snap.Models[0]
	for _, candidate := range snap.Models {
		if candidate.ResetTime != nil {
			m = candidate
			break
		}
	}
	p := Point{At: snap.CapturedAt, Utilization: 100 - m.RemainingPercent}
	if m.ResetTime != nil {
		p.ResetsAt = *m.ResetTime
		p.ResetKnown = true
	}
	return Window{Name: m.ModelID, Points: []Point{p}}, nil
}

func (r StoreReader) cursor() (Window, error) {
	snap, err := r.DB.QueryLatestCursor()
	if err != nil || snap == nil || len(snap.Quotas) == 0 {
		return Window{}, err
	}
	q := snap.Quotas[0]
	util := q.Utilization
	if util == 0 && q.Limit > 0 {
		util = q.Used / q.Limit * 100
	}
	p := Point{At: snap.CapturedAt, Utilization: util}
	if q.ResetsAt != nil {
		p.ResetsAt = *q.ResetsAt
		p.ResetKnown = true
	}
	return Window{Name: q.Name, Points: []Point{p}}, nil
}

// Windows are independently sampled on the *same* account. Never return
// another account's weekly allowance or invent a window from the chosen one.
func (r StoreReader) NamedWindows(provider string, primary Window, now time.Time) map[string]Reading {
	if primary.AccountID == nil || r.DB == nil {
		return nil
	}
	id := *primary.AccountID
	out := map[string]Reading{}
	for _, name := range []string{"five_hour", "seven_day"} {
		points, err := r.DB.QuotaHistory(provider, name, id, 1)
		if err != nil || len(points) == 0 {
			continue
		}
		p := points[0]
		pct, ok := remainingPercent(p.Utilization)
		if !ok || p.Utilization > 100 || p.At.IsZero() || p.At.After(now) {
			continue
		}
		out[name] = Reading{State: "known", Percent: &pct, ObservedAt: p.At.UTC().Format(time.RFC3339), Fresh: p.ResetKnown && p.ResetsAt.After(now) && now.Sub(p.At) <= 15*time.Minute}
	}
	// No provider plan/entitlement in this reader proves that a missing window
	// cannot exist. Leave it absent/unknown, including on paid plans.
	return out
}
