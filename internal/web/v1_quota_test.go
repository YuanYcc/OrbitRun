package web

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/onllm-dev/onwatch/v2/internal/agents"
	"github.com/onllm-dev/onwatch/v2/internal/api"
	"github.com/onllm-dev/onwatch/v2/internal/store"
)

func TestQuotaNowReportsResetAndUnknownWithoutSamples(t *testing.T) {
	h := &Handler{store: openV1Store(t)}
	req := httptest.NewRequest(http.MethodGet, "/api/v1/quota?provider=codex&quota=missing", nil)
	rr := httptest.NewRecorder()
	h.QuotaNow(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatal(rr.Code)
	}
	if !strings.Contains(rr.Body.String(), "unknown") && !strings.Contains(rr.Body.String(), "no local samples") && !strings.Contains(rr.Body.String(), "no stored") {
		t.Fatalf("body %s", rr.Body.String())
	}
}

func TestQuotaNowCountdownFromStoredReset(t *testing.T) {
	s := openV1Store(t)
	reset := time.Now().UTC().Add(2 * time.Hour).Truncate(time.Second)
	start := reset.Add(-4 * time.Hour)
	for i, used := range []float64{10, 20, 30, 40} {
		at := start.Add(time.Duration(i) * time.Hour)
		resetAt := reset
		if _, err := s.InsertCodexSnapshot(&api.CodexSnapshot{
			CapturedAt: at,
			AccountID:  1,
			Quotas:     []api.CodexQuota{{Name: "five_hour", Utilization: used, ResetsAt: &resetAt}},
		}); err != nil {
			t.Fatal(err)
		}
	}
	h := &Handler{store: s}
	req := httptest.NewRequest(http.MethodGet, "/api/v1/quota?provider=codex&quota=five_hour&task_cost=5", nil)
	rr := httptest.NewRecorder()
	h.QuotaNow(rr, req)
	body := rr.Body.String()
	if !strings.Contains(body, `"reset":"known"`) && !strings.Contains(body, `"reset": "known"`) {
		t.Fatalf("reset not known: %s", body)
	}
	if !strings.Contains(body, "last_updated") {
		t.Fatal(body)
	}
	if strings.Contains(body, `"verdict":"fits"`) || strings.Contains(body, `"verdict": "fits"`) || strings.Contains(body, "tight") || strings.Contains(body, "exceeds") || strings.Contains(body, "insufficient") || strings.Contains(body, "unknown") {
		return
	}
	t.Fatalf("missing verdict %s", body)
}

func TestDashboardHTMLIncludesQuotaStrip(t *testing.T) {
	s := openV1Store(t)
	h := NewHandler(s, nil, slog.Default(), nil, createTestConfigWithSynthetic())
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rr := httptest.NewRecorder()
	h.Dashboard(rr, req)
	body := rr.Body.String()
	if rr.Code != http.StatusOK {
		t.Fatalf("status %d", rr.Code)
	}
	for _, want := range []string{"id=\"v1-strip\"", "id=\"v1-reset\"", "id=\"v1-verdict\"", "id=\"v1-updated\"", "id=\"v1-refresh-note\"", "id=\"v1-task-cost\"", "/static/v1.js"} {
		if !strings.Contains(body, want) {
			t.Fatalf("dashboard missing %s", want)
		}
	}
	js, err := staticFS.ReadFile("static/v1.js")
	if err != nil || !strings.Contains(string(js), "api/v1/quota") || !strings.Contains(string(js), "api/v1/refresh") {
		t.Fatalf("v1.js not embedded: %v", err)
	}
}

type fakeCodexRefresh struct{ calls int }

func (f *fakeCodexRefresh) RefreshNow(ctx context.Context) error {
	f.calls++
	return nil
}

func TestRefreshCodexAsksThePoller(t *testing.T) {
	f := &fakeCodexRefresh{}
	h := &Handler{codexRefresh: f}
	req := httptest.NewRequest(http.MethodPost, "/api/v1/refresh", nil)
	rr := httptest.NewRecorder()
	h.RefreshCodex(rr, req)
	if f.calls != 1 || !strings.Contains(rr.Body.String(), "requested") {
		t.Fatalf("calls %d body %s", f.calls, rr.Body.String())
	}
}

func TestHealthIsOkWithoutQuota(t *testing.T) {
	h := &Handler{}
	req := httptest.NewRequest(http.MethodGet, "/api/v1/health", nil)
	rr := httptest.NewRecorder()
	h.Health(rr, req)
	if rr.Code != http.StatusOK || !strings.Contains(rr.Body.String(), `"ok":true`) && !strings.Contains(rr.Body.String(), `"ok": true`) {
		t.Fatalf("%d %s", rr.Code, rr.Body.String())
	}
}

func TestRefreshCodexWithoutPollerDoesNotPretend(t *testing.T) {
	h := &Handler{}
	req := httptest.NewRequest(http.MethodPost, "/api/v1/refresh", nil)
	rr := httptest.NewRecorder()
	h.RefreshCodex(rr, req)
	if !strings.Contains(rr.Body.String(), "not running") {
		t.Fatalf("%s", rr.Body.String())
	}
}

func openV1Store(t *testing.T) *store.Store {
	t.Helper()
	t.Setenv("SOUNDINGLINE_VAULT_BACKEND", "file")
	s, err := store.New(filepath.Join(t.TempDir(), "onwatch.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func TestTaskEstimateSeparateWindows(t *testing.T) {
	short, week, cost, weekCost := 100., 0., 7., 2.
	w := map[string]agents.Reading{"five_hour": {State: "known", Fresh: true, Percent: &short}, "seven_day": {State: "known", Fresh: true, Percent: &week}}
	if got := taskBudget(w, nil, nil); got != "exhausted" {
		t.Fatal(got)
	}
	week = 1
	if got := taskBudget(w, &cost, nil); got != "low" {
		t.Fatal(got)
	}
	if got := taskBudget(w, &cost, &weekCost); got != "insufficient" {
		t.Fatal(got)
	}
	week = 35
	if got := taskBudget(w, &cost, nil); got != "unknown" {
		t.Fatal(got)
	}
	if got := taskBudget(w, &cost, &weekCost); got != "manualFit" {
		t.Fatal(got)
	}
	delete(w, "seven_day")
	if got := taskBudget(w, &cost, &weekCost); got != "unknown" {
		t.Fatal(got)
	}
	w["seven_day"] = agents.Reading{State: "not_applicable"}
	if got := taskBudget(w, &cost, nil); got != "manualFit" {
		t.Fatal(got)
	}
}

// A weekly view and its paired-window estimate must never choose different accounts.
func TestQuotaNowUsesOneSelectedAccount(t *testing.T) {
	s := openV1Store(t)
	h := &Handler{store: s}
	now := time.Now().UTC().Truncate(time.Second)
	short, long := now.Add(2*time.Hour), now.Add(3*24*time.Hour)
	// A has newer five-hour data and ample quota. B has newer weekly data
	// but has exhausted its own five-hour window. The weekly estimate must
	// not borrow A's five-hour capacity.
	addQuotaObservation(t, s, 1, "seven_day", now.Add(-4*time.Minute), long, 10)
	addQuotaObservation(t, s, 2, "five_hour", now.Add(-3*time.Minute), short, 100)
	addQuotaObservation(t, s, 2, "seven_day", now.Add(-2*time.Minute), long.Add(time.Hour), 10)
	addQuotaObservation(t, s, 1, "five_hour", now.Add(-time.Minute), short.Add(time.Hour), 10)
	for _, c := range []struct {
		quota, estimate string
		reset           time.Time
	}{
		{"seven_day", "exhausted", long.Add(time.Hour)},
		{"five_hour", "manualFit", short.Add(time.Hour)},
		{"missing", "unknown", time.Time{}},
	} {
		r := httptest.NewRecorder()
		h.QuotaNow(r, httptest.NewRequest(http.MethodGet, "/api/v1/quota?provider=codex&quota="+c.quota+"&task_cost=1&weekly_cost=2", nil))
		var body struct {
			Estimate string `json:"task_estimate"`
			Reset    string `json:"resets_at"`
		}
		if err := json.Unmarshal(r.Body.Bytes(), &body); err != nil || r.Code != 200 || body.Estimate != c.estimate {
			t.Errorf("%s: expected %s; got %s (%v)", c.quota, c.estimate, r.Body, err)
		}
		if !c.reset.IsZero() && body.Reset != c.reset.Format(time.RFC3339) {
			t.Errorf("%s: inconsistent reset: %s", c.quota, r.Body)
		}
	}
}

func TestQuotaNowMissingSiblingDoesNotFallBack(t *testing.T) {
	s := openV1Store(t)
	h := &Handler{store: s}
	now := time.Now().UTC().Truncate(time.Second)
	addQuotaObservation(t, s, 1, "five_hour", now.Add(-time.Minute), now.Add(time.Hour), 10)
	addQuotaObservation(t, s, 1, "seven_day", now.Add(-3*time.Minute), now.Add(24*time.Hour), 10)
	addQuotaObservation(t, s, 2, "seven_day", now.Add(-2*time.Minute), now.Add(48*time.Hour), 10)
	r := httptest.NewRecorder()
	h.QuotaNow(r, httptest.NewRequest("GET", "/api/v1/quota?quota=seven_day&task_cost=1&weekly_cost=1", nil))
	if !strings.Contains(r.Body.String(), `"task_estimate":"unknown"`) {
		t.Fatal(r.Body.String())
	}
}

func TestV1QuotaBasisPointsExplicitAndCompatible(t *testing.T) {
	s := openV1Store(t)
	h := &Handler{store: s}
	now := time.Now().UTC().Truncate(time.Second)
	addQuotaObservation(t, s, 1, "five_hour", now.Add(-time.Minute), now.Add(time.Hour), 98)
	addQuotaObservation(t, s, 1, "seven_day", now.Add(-time.Minute), now.Add(24*time.Hour), 80)
	for _, c := range []struct{ query, estimate string }{
		{"task_cost=0.5&weekly_cost=0.5", "manualFit"},
		{"task_cost_bps=50&weekly_cost_bps=50", "manualFit"},
		{"task_cost_bps=5000&weekly_cost_bps=50", "insufficient"},
		{"task_cost=0.5&weekly_cost_bps=5000", "insufficient"},
	} {
		r := httptest.NewRecorder()
		h.QuotaNow(r, httptest.NewRequest("GET", "/api/v1/quota?"+c.query, nil))
		if r.Code != 200 || !strings.Contains(r.Body.String(), `"task_estimate":"`+c.estimate+`"`) {
			t.Errorf("%s: %d %s", c.query, r.Code, r.Body)
		}
	}
	for _, query := range []string{"task_cost_bps=2.1", "task_cost_bps=-1", "task_cost_bps=10001", "task_cost_bps=", "task_cost_bps=10&task_cost=0.1", "task_cost_bps=1&task_cost_bps=2", "task_cost=1&task_cost=2"} {
		for _, fn := range []http.HandlerFunc{h.QuotaNow, h.Agents} {
			r := httptest.NewRecorder()
			fn(r, httptest.NewRequest("GET", "/?"+query, nil))
			if r.Code != 400 {
				t.Errorf("accepted ambiguous/invalid %s: %d", query, r.Code)
			}
		}
	}
	for _, query := range []string{"weekly_cost_bps=2.1", "weekly_cost_bps=10001", "weekly_cost_bps=1&weekly_cost=0.01"} {
		r := httptest.NewRecorder()
		h.QuotaNow(r, httptest.NewRequest("GET", "/?"+query, nil))
		if r.Code != 400 {
			t.Errorf("accepted invalid weekly cost %s", query)
		}
	}
}

func TestQuotaNowAnthropicSelectedWeekUsesSameAccount(t *testing.T) {
	s := openV1Store(t)
	h := &Handler{store: s}
	now := time.Now().UTC().Truncate(time.Second)
	short, long := now.Add(time.Hour), now.Add(24*time.Hour)
	insert := func(account int64, name string, age time.Duration, reset time.Time, used float64) {
		t.Helper()
		if _, e := s.InsertAnthropicSnapshot(&api.AnthropicSnapshot{CapturedAt: now.Add(-age), AccountID: account, Quotas: []api.AnthropicQuota{{Name: name, Utilization: used, ResetsAt: &reset}}}); e != nil {
			t.Fatal(e)
		}
	}
	insert(1, "seven_day", 4*time.Minute, long, 10)
	insert(2, "five_hour", 3*time.Minute, short, 100)
	insert(2, "seven_day", 2*time.Minute, long.Add(time.Hour), 10)
	insert(1, "five_hour", time.Minute, short.Add(time.Hour), 10)
	r := httptest.NewRecorder()
	h.QuotaNow(r, httptest.NewRequest("GET", "/api/v1/quota?provider=anthropic&quota=seven_day&task_cost=1&weekly_cost=1", nil))
	if r.Code != 200 || !strings.Contains(r.Body.String(), `"task_estimate":"exhausted"`) {
		t.Fatal(r.Code, r.Body)
	}
}
