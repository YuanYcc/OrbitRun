// SPDX-License-Identifier: AGPL-3.0-only

package store

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/onllm-dev/onwatch/v2/internal/api"
)

func TestQuotaHistoryDenseAndSparseWindows(t *testing.T) {
	s, err := New(filepath.Join(t.TempDir(), "usage.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	now := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	add := func(account int64, at time.Time, window string, value float64) {
		t.Helper()
		_, err := s.InsertCodexSnapshot(&api.CodexSnapshot{CapturedAt: at, AccountID: account, Quotas: []api.CodexQuota{{Name: window, Utilization: value}}})
		if err != nil {
			t.Fatal(err)
		}
	}
	add(2, now.Add(-time.Hour), "seven_day", 80)
	for i := 0; i < 12; i++ {
		add(2, now.Add(time.Duration(i-11)*time.Minute), "five_hour", float64(i))
	}
	// A same-second observation inserted later must anchor the next account.
	add(3, now, "five_hour", 39)
	// An older timestamp can be inserted after the latest observation.
	add(4, now.Add(-time.Hour), "five_hour", 44)
	for _, tc := range []struct {
		name         string
		account      int64
		limit, count int
		latest       float64
	}{
		{"five_hour", -1, 1, 1, 39},
		{"five_hour", 2, 4, 4, 11},
		{"seven_day", 2, 1, 1, 80},
		{"seven_day", 3, 1, 0, 0},
		{"five_hour", -1, 100, 14, 39},
		{"absent", -1, 1, 0, 0},
	} {
		points, err := s.QuotaHistory("codex", tc.name, tc.account, tc.limit)
		if err != nil || len(points) != tc.count || tc.count > 0 && points[tc.count-1].Utilization != tc.latest {
			t.Errorf("%+v got %+v, %v", tc, points, err)
		}
		for i, p := range points {
			if i > 0 && points[i-1].At.After(p.At) {
				t.Errorf("out of order: %+v", points)
			}
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := s.QuotaHistoryContext(ctx, "codex", "five_hour", -1, 1); !errors.Is(err, context.Canceled) {
		t.Errorf("history cancellation: %v", err)
	}
	if _, err := s.QuotaNamesContext(ctx, "codex"); !errors.Is(err, context.Canceled) {
		t.Errorf("names cancellation: %v", err)
	}
}
