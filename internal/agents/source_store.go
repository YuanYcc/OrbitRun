// SPDX-License-Identifier: AGPL-3.0-only

package agents

import (
	"errors"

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
	points, err := r.DB.QuotaHistory(provider, names[0], -1, 50)
	if err != nil {
		if errors.Is(err, store.ErrHistoryUnsupported) {
			return Window{}, nil
		}
		return Window{}, err
	}
	out := Window{Points: make([]Point, len(points))}
	for i, p := range points {
		out.Points[i] = Point{At: p.At, Utilization: p.Utilization, ResetsAt: p.ResetsAt, ResetKnown: p.ResetKnown}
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
	return Window{Points: []Point{p}}, nil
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
	return Window{Points: []Point{p}}, nil
}
