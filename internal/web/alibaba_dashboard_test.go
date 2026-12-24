package web

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	"github.com/onllm-dev/onwatch/v2/internal/api"
	"github.com/onllm-dev/onwatch/v2/internal/store"
	"github.com/onllm-dev/onwatch/v2/internal/tracker"
)

func TestAlibabaDashboardAccountViews(t *testing.T) {
	db, err := store.New(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	id := alibabaTestDefaultAccountID(t, db)
	h := NewHandler(db, nil, nil, nil, createTestConfigWithAlibaba())
	tr := tracker.NewAlibabaTracker(db, nil)
	h.SetAlibabaTracker(tr)
	now := time.Now().UTC()
	for _, offset := range []time.Duration{30 * time.Minute, 10 * time.Minute} {
		insertTestAlibabaSnapshot(t, db, id, now.Add(-offset))
		snap, err := db.QueryLatestAlibaba(id)
		if err != nil || snap == nil {
			t.Fatalf("latest: %v %v", snap, err)
		}
		if err := tr.Process(snap, id); err != nil {
			t.Fatal(err)
		}
	}
	accounts := h.alibabaUsageAccounts()
	if len(accounts) != 1 || alibabaUsageAccountID(accounts[0]) != id || alibabaUsageAccountName(accounts[0]) != "default" {
		t.Fatalf("default account missing: %v", accounts)
	}
	query := fmt.Sprintf("?provider=alibaba&account=%d", id)
	var summary map[string]map[string]any
	getJSON(t, h, "/api/summary"+query, &summary)
	if len(summary) != 3 || summary[api.AlibabaQuotaFiveHour]["currentUtil"] != 12.5 || summary[api.AlibabaQuotaWeekly]["resetsAt"] == nil {
		t.Fatalf("summary: %v", summary)
	}
	windows := []string{api.AlibabaQuotaFiveHour, api.AlibabaQuotaWeekly, api.AlibabaQuotaMonthly}
	for _, param := range []string{"groupBy", "group_by"} {
		var overview struct {
			Provider, GroupBy string
			QuotaNames        []string
			Cycles            []json.RawMessage
		}
		getJSON(t, h, "/api/cycle-overview"+query+"&"+param+"="+api.AlibabaQuotaWeekly, &overview)
		if overview.Provider != "alibaba" || overview.GroupBy != api.AlibabaQuotaWeekly || !slices.Equal(windows, overview.QuotaNames) || len(overview.Cycles) == 0 {
			t.Fatalf("overview for %s: %+v", param, overview)
		}
	}
	var history struct {
		Provider   string
		QuotaNames []string
		Logs       []json.RawMessage
	}
	getJSON(t, h, "/api/logging-history"+query+"&range=6h", &history)
	if history.Provider != "alibaba" || !slices.Equal(history.QuotaNames, windows) || len(history.Logs) != 2 {
		t.Fatalf("logging history: %+v", history)
	}
	var other map[string]map[string]any
	getJSON(t, h, fmt.Sprintf("/api/summary?provider=alibaba&account=%d", id+100), &other)
	if len(other) != 0 {
		t.Fatalf("unrelated account received default quota data: %v", other)
	}
}

func TestAlibabaDashboardAccountVisibility(t *testing.T) {
	switches := map[string]any{"alibaba": map[string]any{"polling": false}, "alibaba:2": map[string]any{"polling": true}}
	for _, v := range []any{2, int64(2), float64(2)} {
		id := alibabaUsageAccountID(map[string]any{"accountId": v})
		if id != 2 || !alibabaAccountTelemetryEnabled(switches, id) {
			t.Errorf("account override ignored for %T", v)
		}
	}
	if alibabaAccountTelemetryEnabled(switches, 3) || alibabaUsageAccountID(nil) != 0 || alibabaUsageAccountName(nil) != "" {
		t.Fatal("missing account must respect the provider default")
	}
	for _, v := range []any{-1, int64(-1), float64(0), "2"} {
		if id := alibabaUsageAccountID(map[string]any{"accountId": v}); id != 0 {
			t.Errorf("unexpected ID %d for %v", id, v)
		}
	}
}

func TestAlibabaDashboardSamplingPreservesEndpoints(t *testing.T) {
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	samples := make([]*api.AlibabaSnapshot, maxChartPoints*3+1)
	for i := range samples {
		samples[i] = &api.AlibabaSnapshot{CapturedAt: start.Add(time.Duration(i) * time.Minute), Quotas: []api.AlibabaQuota{{Name: api.AlibabaQuotaWeekly, Utilization: float64(i) / float64(len(samples))}}}
	}
	rows := alibabaFlatHistory(samples)
	if len(rows) < 2 || len(rows) >= len(samples) {
		t.Fatalf("not sampled: %d", len(rows))
	}
	for row, source := range map[int]int{0: 0, len(rows) - 1: len(samples) - 1} {
		if rows[row]["capturedAt"] != samples[source].CapturedAt.Format(time.RFC3339) || rows[row][api.AlibabaQuotaWeekly] != samples[source].Quotas[0].Utilization {
			t.Errorf("incorrect chart endpoint: %v", rows[row])
		}
	}
}

func TestAlibabaDashboardUnavailableStore(t *testing.T) {
	db, err := store.New(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	h := NewHandler(db, nil, nil, nil, createTestConfigWithAlibaba())
	h.SetAlibabaTracker(tracker.NewAlibabaTracker(db, nil))
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	for path, handler := range map[string]http.HandlerFunc{"cycle-overview": h.CycleOverview, "logging-history": h.LoggingHistory} {
		rec := httptest.NewRecorder()
		handler(rec, httptest.NewRequest(http.MethodGet, "/api/"+path+"?provider=alibaba&account=1", nil))
		if rec.Code != http.StatusInternalServerError || !json.Valid(rec.Body.Bytes()) {
			t.Errorf("%s: %d %s", path, rec.Code, rec.Body)
		}
	}
	var summary map[string]any
	getJSON(t, h, "/api/summary?provider=alibaba&account=1", &summary)
	if summary == nil || len(summary) != 0 {
		t.Errorf("expected empty summary on unavailable database: %v", summary)
	}
}
