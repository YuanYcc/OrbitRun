package web

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/onllm-dev/onwatch/v2/internal/api"
)

// The current endpoint uses camelCase while chart series retain snake_case.
func TestBalanceCurrentAndHistoryContract(t *testing.T) {
	h, s := newBalanceTestHandler(t)
	now := time.Now().UTC().Truncate(time.Second)
	for i, total := range []float64{12.5, 7.25, 0} {
		at := now.Add(time.Duration(i-3) * time.Minute)
		insertDeepSeekUSD(t, h, s, at, total)
		snap := &api.MoonshotSnapshot{CapturedAt: at, AvailableBalance: total, CashBalance: total}
		if _, err := s.InsertMoonshotSnapshot(snap); err != nil {
			t.Fatal(err)
		}
		if err := h.moonshotTracker.Process(snap); err != nil {
			t.Fatal(err)
		}
		for _, tc := range []struct{ provider, field, series string }{
			{"deepseek", "total", "total_balance"}, {"moonshot", "available", "available_balance"},
		} {
			var current struct {
				CapturedAt string
				Balance    map[string]any
			}
			getJSON(t, h, "/api/current?provider="+tc.provider, &current)
			status := "healthy"
			if total == 0 {
				status = "critical"
			}
			if current.CapturedAt != at.Format(time.RFC3339) || current.Balance[tc.field] != total || current.Balance["status"] != status {
				t.Errorf("%s latest = %+v, want %v %s", tc.provider, current, total, status)
			}
			var history []map[string]any
			getJSON(t, h, "/api/history?provider="+tc.provider+"&range=6h", &history)
			if len(history) != i+1 || history[0][tc.series] != 12.5 || history[i][tc.series] != total || history[i]["capturedAt"] != current.CapturedAt {
				t.Errorf("%s chart series = %v", tc.provider, history)
			}
		}
	}
}

func TestMoonshotBalanceCycleAndInsightsContract(t *testing.T) {
	h, s := newBalanceTestHandler(t)
	var current struct{ Balance map[string]any }
	getJSON(t, h, "/api/current?provider=moonshot", &current)
	if _, ok := current.Balance["status"]; ok {
		t.Fatal("a placeholder must have no measured status")
	}
	var initial insightsResponse
	getJSON(t, h, "/api/insights?provider=moonshot", &initial)
	if len(initial.Stats) != 0 || len(initial.Insights) == 0 {
		t.Fatalf("unexpected first run insights: %+v", initial)
	}
	now := time.Now().UTC()
	for i, v := range []float64{12, 9, 15, 11} {
		snap := &api.MoonshotSnapshot{CapturedAt: now.Add(time.Duration(i-4) * time.Hour), AvailableBalance: v, CashBalance: v - 1, VoucherBalance: 1}
		if _, err := s.InsertMoonshotSnapshot(snap); err != nil {
			t.Fatal(err)
		}
		if err := h.moonshotTracker.Process(snap); err != nil {
			t.Fatal(err)
		}
	}
	var summary map[string]map[string]any
	getJSON(t, h, "/api/summary?provider=moonshot", &summary)
	if got := summary["balance"]; got["currentBalance"] != float64(11) || got["quotaType"] != "balance" {
		t.Errorf("balance summary: %v", got)
	}
	var cycles []map[string]any
	getJSON(t, h, "/api/cycles?provider=moonshot", &cycles)
	if len(cycles) < 2 || cycles[0]["cycleEnd"] != nil || cycles[1]["cycleEnd"] == nil {
		t.Fatalf("want active and completed cycles after top-up: %v", cycles)
	}
	for _, cycle := range cycles {
		if cycle["id"] == nil || cycle["id"] != cycle["cycleId"] {
			t.Errorf("cycle identifier: %v", cycle)
		}
	}
	var overview struct {
		Provider, GroupBy string
		Cycles            []json.RawMessage
	}
	getJSON(t, h, "/api/cycle-overview?provider=moonshot", &overview)
	if overview.Provider != "moonshot" || overview.GroupBy != "balance" || len(overview.Cycles) == 0 {
		t.Errorf("overview: %+v", overview)
	}
	var insights insightsResponse
	getJSON(t, h, "/api/insights?provider=moonshot", &insights)
	if len(insights.Stats) == 0 || insights.Stats[0].Value != "¥11.00" {
		t.Errorf("balance stats: %+v", insights.Stats)
	}
}

func TestBalanceReadFailureContract(t *testing.T) {
	h, s := newBalanceTestHandler(t)
	for _, provider := range []string{"deepseek", "moonshot"} {
		rec := httptest.NewRecorder()
		h.History(rec, httptest.NewRequest(http.MethodGet, "/api/history?provider="+provider+"&range=bad", nil))
		if rec.Code != http.StatusBadRequest || !json.Valid(rec.Body.Bytes()) {
			t.Fatalf("invalid range for %s: %d %s", provider, rec.Code, rec.Body)
		}
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	for _, provider := range []string{"deepseek", "moonshot"} {
		var current struct{ Balance map[string]any }
		getJSON(t, h, "/api/current?provider="+provider, &current)
		if current.Balance == nil || current.Balance["status"] != nil {
			t.Fatalf("%s storage outage must not appear healthy: %v", provider, current)
		}
		for path, handler := range map[string]http.HandlerFunc{"history": h.History, "cycles": h.Cycles, "logging-history": h.LoggingHistory} {
			rec := httptest.NewRecorder()
			handler(rec, httptest.NewRequest(http.MethodGet, "/api/"+path+"?provider="+provider+"&range=6h", nil))
			if rec.Code != http.StatusInternalServerError || !json.Valid(rec.Body.Bytes()) {
				t.Errorf("%s %s storage failure: %d %s", provider, path, rec.Code, rec.Body)
			}
		}
	}
}
