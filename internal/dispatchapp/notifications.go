// SPDX-License-Identifier: AGPL-3.0-only
package dispatchapp

import (
	"context"
	n "github.com/onllm-dev/onwatch/v2/internal/dispatchnotify"
	"github.com/onllm-dev/onwatch/v2/internal/dispatchplan"
	"slices"
	"time"
)

func (s *Service) Notifications(ctx context.Context) (*n.Center, error) { return n.Open(ctx, s.db) }

// This hook observes a refused, explicit launch only, not GET/Inspect. A
// damaged inbox must not change the original authorization or quota decision.
func (s *Service) rejectExplicit(ctx context.Context, t Task, r Readiness) (Result, error) {
	e, ok := n.QuotaEvent(t.ID, t.Revision, r.Reasons)
	if ok {
		bounded, done := context.WithTimeout(ctx, 350*time.Millisecond)
		defer done()
		c, err := s.Notifications(bounded)
		if err == nil {
			err = c.Observe(bounded, e)
		}
		if err != nil {
			r.Reasons = append(slices.Clone(r.Reasons), dispatchplan.Reason{Code: "local_notification_store_unavailable"})
		}
	}
	return Result{t, r}, ErrBlocked
}
