package web

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/onllm-dev/onwatch/v2/internal/api"
	"github.com/onllm-dev/onwatch/v2/internal/store"
)

func TestHandlerCyclesMiniMaxCoverage(t *testing.T) {
	t.Run("nil store", func(t *testing.T) {
		h := NewHandler(nil, nil, nil, nil, nil)
		rr := httptest.NewRecorder()
		h.cyclesMiniMax(rr, httptest.NewRequest(http.MethodGet, "/api/cycles?provider=minimax", nil))
		if rr.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", rr.Code)
		}
		if strings.TrimSpace(rr.Body.String()) != "[]" {
			t.Fatalf("expected empty list, got %s", rr.Body.String())
		}
	})

	t.Run("query latest error", func(t *testing.T) {
		s, err := store.New(":memory:")
		if err != nil {
			t.Fatalf("store.New: %v", err)
		}
		if err := s.Close(); err != nil {
			t.Fatalf("Close: %v", err)
		}

		h := NewHandler(s, nil, nil, nil, nil)
		rr := httptest.NewRecorder()
		h.cyclesMiniMax(rr, httptest.NewRequest(http.MethodGet, "/api/cycles?provider=minimax", nil))
		if rr.Code != http.StatusInternalServerError {
			t.Fatalf("status = %d, want 500", rr.Code)
		}
	})

	t.Run("shared quota path", func(t *testing.T) {
		s, err := store.New(":memory:")
		if err != nil {
			t.Fatalf("store.New: %v", err)
		}
		defer s.Close()

		base := time.Now().UTC().Add(-2 * time.Hour).Truncate(time.Second)
		for i, used := range []int{10, 30, 55} {
			snap := sharedMiniMaxSnapshot(base.Add(time.Duration(i)*20*time.Minute), used)
			if _, err := s.InsertMiniMaxSnapshot(snap, 2); err != nil {
				t.Fatalf("InsertMiniMaxSnapshot(%d): %v", i, err)
			}
		}

		h := NewHandler(s, nil, nil, nil, nil)
		req := httptest.NewRequest(http.MethodGet, "/api/cycles?provider=minimax&range=24h", nil)
		rr := httptest.NewRecorder()
		h.cyclesMiniMax(rr, req)
		if rr.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200 body=%s", rr.Code, rr.Body.String())
		}

		var rows []map[string]interface{}
		if err := json.Unmarshal(rr.Body.Bytes(), &rows); err != nil {
			t.Fatalf("Unmarshal: %v", err)
		}
		if len(rows) == 0 {
			t.Fatalf("expected shared cycles rows, body=%s", rr.Body.String())
		}
		if rows[0]["modelName"] != minimaxSharedQuotaDisplayName {
			t.Fatalf("unexpected modelName: %v", rows[0]["modelName"])
		}
	})

	t.Run("non-shared path with default model lookup", func(t *testing.T) {
		s, err := store.New(":memory:")
		if err != nil {
			t.Fatalf("store.New: %v", err)
		}
		defer s.Close()

		base := time.Now().UTC().Add(-2 * time.Hour).Truncate(time.Second)
		for i, used := range []int{40, 60, 120} {
			snap := testMiniMaxSingleModelSnapshot(base.Add(time.Duration(i)*15*time.Minute), used)
			if _, err := s.InsertMiniMaxSnapshot(snap, 2); err != nil {
				t.Fatalf("InsertMiniMaxSnapshot(%d): %v", i, err)
			}
		}

		h := NewHandler(s, nil, nil, nil, nil)
		req := httptest.NewRequest(http.MethodGet, "/api/cycles?provider=minimax&range=24h", nil)
		rr := httptest.NewRecorder()
		h.cyclesMiniMax(rr, req)
		if rr.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200 body=%s", rr.Code, rr.Body.String())
		}

		var rows []map[string]interface{}
		if err := json.Unmarshal(rr.Body.Bytes(), &rows); err != nil {
			t.Fatalf("Unmarshal: %v", err)
		}
		if len(rows) == 0 {
			t.Fatalf("expected non-shared cycles rows, body=%s", rr.Body.String())
		}
		if rows[0]["modelName"] != "MiniMax-M2" {
			t.Fatalf("unexpected modelName: %v", rows[0]["modelName"])
		}
	})
}

func TestBuildMiniMaxCycleOverviewRowsAdditionalCoverage(t *testing.T) {
	t.Run("nil store", func(t *testing.T) {
		h := NewHandler(nil, nil, nil, nil, nil)
		rows, names, groupBy, err := h.buildMiniMaxCycleOverviewRows("", 10, 2)
		if err != nil {
			t.Fatalf("buildMiniMaxCycleOverviewRows: %v", err)
		}
		if rows != nil || names != nil || groupBy != "" {
			t.Fatalf("unexpected result: rows=%v names=%v groupBy=%q", rows, names, groupBy)
		}
	})

	t.Run("shared latest with empty representative model", func(t *testing.T) {
		s, err := store.New(":memory:")
		if err != nil {
			t.Fatalf("store.New: %v", err)
		}
		defer s.Close()

		now := time.Now().UTC().Truncate(time.Second)
		reset := now.Add(2 * time.Hour)
		windowStart := now.Add(-time.Hour)
		windowEnd := reset
		snap := &api.MiniMaxSnapshot{
			CapturedAt: now,
			Models: []api.MiniMaxModelQuota{
				{
					ModelName:      "",
					Total:          1200,
					Used:           100,
					Remain:         1100,
					UsedPercent:    100.0 / 1200.0 * 100,
					ResetAt:        &reset,
					WindowStart:    &windowStart,
					WindowEnd:      &windowEnd,
					TimeUntilReset: 2 * time.Hour,
				},
				{
					ModelName:      "",
					Total:          1200,
					Used:           100,
					Remain:         1100,
					UsedPercent:    100.0 / 1200.0 * 100,
					ResetAt:        &reset,
					WindowStart:    &windowStart,
					WindowEnd:      &windowEnd,
					TimeUntilReset: 2 * time.Hour,
				},
			},
		}
		if _, err := s.InsertMiniMaxSnapshot(snap, 2); err != nil {
			t.Fatalf("InsertMiniMaxSnapshot: %v", err)
		}

		h := NewHandler(s, nil, nil, nil, nil)
		rows, names, groupBy, err := h.buildMiniMaxCycleOverviewRows("MiniMax-M2", 10, 2)
		if err != nil {
			t.Fatalf("buildMiniMaxCycleOverviewRows: %v", err)
		}
		if len(rows) != 0 {
			t.Fatalf("expected no rows, got %d", len(rows))
		}
		if len(names) != 1 || names[0] != minimaxSharedQuotaKey {
			t.Fatalf("unexpected names: %v", names)
		}
		if groupBy != minimaxSharedQuotaKey {
			t.Fatalf("groupBy = %q, want %q", groupBy, minimaxSharedQuotaKey)
		}
	})

	t.Run("non-shared rows and closed-store error", func(t *testing.T) {
		s, err := store.New(":memory:")
		if err != nil {
			t.Fatalf("store.New: %v", err)
		}

		base := time.Now().UTC().Add(-90 * time.Minute).Truncate(time.Second)
		snap := testMiniMaxNonSharedSnapshot(base, 220, 140)
		if _, err := s.InsertMiniMaxSnapshot(snap, 2); err != nil {
			t.Fatalf("InsertMiniMaxSnapshot: %v", err)
		}
		reset := base.Add(3 * time.Hour)
		if _, err := s.CreateMiniMaxCycle("MiniMax-M2", base.Add(-30*time.Minute), &reset, 2); err != nil {
			t.Fatalf("CreateMiniMaxCycle: %v", err)
		}
		if err := s.UpdateMiniMaxCycle("MiniMax-M2", 260, 120, 2); err != nil {
			t.Fatalf("UpdateMiniMaxCycle: %v", err)
		}

		h := NewHandler(s, nil, nil, nil, nil)
		rows, names, groupBy, err := h.buildMiniMaxCycleOverviewRows("MiniMax-M2", 10, 2)
		if err != nil {
			t.Fatalf("buildMiniMaxCycleOverviewRows: %v", err)
		}
		if len(rows) == 0 {
			t.Fatalf("expected rows, got none")
		}
		if len(names) == 0 {
			t.Fatalf("expected quota names, got none")
		}
		if groupBy != "MiniMax-M2" {
			t.Fatalf("groupBy = %q, want MiniMax-M2", groupBy)
		}

		if err := s.Close(); err != nil {
			t.Fatalf("Close: %v", err)
		}
		_, _, _, err = h.buildMiniMaxCycleOverviewRows("MiniMax-M2", 10, 2)
		if err == nil {
			t.Fatal("expected error after closing store")
		}
	})
}

func TestHandlerCycleOverviewMiniMaxAdditionalCoverage(t *testing.T) {
	t.Run("nil store", func(t *testing.T) {
		h := NewHandler(nil, nil, nil, nil, nil)
		rr := httptest.NewRecorder()
		h.cycleOverviewMiniMax(rr, httptest.NewRequest(http.MethodGet, "/api/cycle-overview?provider=minimax", nil))
		if rr.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", rr.Code)
		}
	})

	t.Run("closed store error", func(t *testing.T) {
		s, err := store.New(":memory:")
		if err != nil {
			t.Fatalf("store.New: %v", err)
		}
		if err := s.Close(); err != nil {
			t.Fatalf("Close: %v", err)
		}
		h := NewHandler(s, nil, nil, nil, nil)
		rr := httptest.NewRecorder()
		h.cycleOverviewMiniMax(rr, httptest.NewRequest(http.MethodGet, "/api/cycle-overview?provider=minimax", nil))
		if rr.Code != http.StatusInternalServerError {
			t.Fatalf("status = %d, want 500", rr.Code)
		}
	})
}
