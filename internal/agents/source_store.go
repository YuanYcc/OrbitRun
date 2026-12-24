// SPDX-License-Identifier: AGPL-3.0-only

package agents

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/onllm-dev/onwatch/v2/internal/store"
)

// StoreReader reads quota windows that this tree already stores.
type StoreReader struct {
	DB      *store.Store
	Context context.Context // Optional for CLI calls. Per-request in the HTTP monitor.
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
	ctx := r.Context
	if ctx == nil {
		ctx = context.Background()
	}
	names, err := r.DB.QuotaNamesContext(ctx, provider)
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
	if slices.Contains(names, "five_hour") {
		name = "five_hour"
	}
	points, err := r.DB.QuotaHistoryContext(ctx, provider, name, -1, 50)
	if err != nil {
		if errors.Is(err, store.ErrHistoryUnsupported) {
			return Window{}, nil
		}
		return Window{}, err
	}
	return r.HistoryWithNamedWindows(provider, name, points)
}

// HistoryWithNamedWindows anchors both named windows to the account selected
// by the already-read primary observations. It never performs a second global
// account selection. A missing sibling is unknown, even if another account
// has a newer reading for that window. Account identifiers remain internal.
func (r StoreReader) HistoryWithNamedWindows(provider, name string, points []store.HistoryPoint) (Window, error) {
	out := HistoryWindow(name, points)
	if len(points) == 0 || (provider != "codex" && provider != "anthropic") {
		return out, nil
	}
	ctx := r.Context
	if ctx == nil {
		ctx = context.Background()
	}
	account := points[len(points)-1].AccountID
	if account < 0 || r.DB == nil {
		return out, nil
	}
	out.Named = map[string]Point{}
	for _, window := range []string{"five_hour", "seven_day"} {
		if name == window {
			out.Named[window] = out.Points[len(out.Points)-1]
			continue
		}
		other, err := r.DB.QuotaHistoryContext(ctx, provider, window, account, 1)
		if err != nil {
			return out, err
		}
		if len(other) > 0 && other[0].AccountID == account {
			out.Named[window] = fromHistory(other[0])
		}
	}
	return out, nil
}

// HistoryWindow anchors all observations to the newest primary account.
// Account identifiers are never copied to the public monitor.
func HistoryWindow(name string, points []store.HistoryPoint) Window {
	out := Window{Name: name}
	for _, p := range points {
		if p.AccountID == points[len(points)-1].AccountID {
			out.Points = append(out.Points, fromHistory(p))
		}
	}
	return out
}

func fromHistory(p store.HistoryPoint) Point {
	return Point{At: p.At, Utilization: p.Utilization, ResetsAt: p.ResetsAt, ResetKnown: p.ResetKnown}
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
	out := map[string]Reading{}
	for name, p := range primary.Named {
		if reading, ok := p.reading(now); ok {
			out[name] = reading
		}
	}
	return out
}
