package web

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/onllm-dev/onwatch/v2/internal/agents"
	"github.com/onllm-dev/onwatch/v2/internal/api"
)

func TestAgentsMonitorUsesStoredCodexQuota(t *testing.T) {
	s := openV1Store(t)
	reset := time.Now().UTC().Add(2 * time.Hour).Truncate(time.Second)
	start := time.Now().UTC().Add(-5 * time.Minute).Truncate(time.Second)
	for i, used := range []float64{10, 20, 30, 40} {
		at := start.Add(time.Duration(i) * time.Minute)
		resetAt := reset
		if _, err := s.InsertCodexSnapshot(&api.CodexSnapshot{
			CapturedAt: at,
			AccountID:  1,
			Quotas:     []api.CodexQuota{{Name: "five_hour", Utilization: used, ResetsAt: &resetAt}},
		}); err != nil {
			t.Fatal(err)
		}
	}
	weekAt := start.Add(-time.Hour)
	if _, err := s.InsertCodexSnapshot(&api.CodexSnapshot{
		CapturedAt: weekAt, AccountID: 1,
		Quotas: []api.CodexQuota{{Name: "seven_day", Utilization: 25, ResetsAt: &reset}},
	}); err != nil {
		t.Fatal(err)
	}

	h := &Handler{store: s}
	req := httptest.NewRequest(http.MethodGet, "/api/v1/agents?task_cost=5", nil)
	rr := httptest.NewRecorder()
	h.Agents(rr, req)
	body := rr.Body.String()
	if rr.Code != http.StatusOK || !strings.Contains(body, `"id":"codex"`) && !strings.Contains(body, `"id": "codex"`) {
		t.Fatalf("%d %s", rr.Code, body)
	}
	var result struct {
		Agents []agents.Row `json:"agents"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	dshFound := false
	for _, row := range result.Agents {
		if row.ID == "codex" {
			short, week := row.Windows["five_hour"], row.Windows["seven_day"]
			if !short.Fresh || short.ObservedAt != start.Add(3*time.Minute).Format(time.RFC3339) ||
				week.Fresh || week.ObservedAt != weekAt.Format(time.RFC3339) || week.Percent == nil || *week.Percent != 75 {
				t.Fatalf("windows did not retain independent sample timestamps: short=%+v week=%+v", short, week)
			}
		}

		if row.ID == "deepseek-harness" {
			dshFound = true
			if row.RemainingPercent != nil {
				t.Fatalf("DSH must not invent a balance: %#v", row)
			}
		}
	}
	if !dshFound {
		t.Fatal("DSH agent is not registered")
	}
	if !strings.Contains(body, `"status":"live"`) && !strings.Contains(body, `"status": "live"`) {
		t.Fatalf("codex not live: %s", body)
	}
}

func TestAgentsWithoutStoreDoesNotInventNumbers(t *testing.T) {
	h := &Handler{}
	req := httptest.NewRequest(http.MethodGet, "/api/v1/agents", nil)
	rr := httptest.NewRecorder()
	h.Agents(rr, req)
	if strings.Contains(rr.Body.String(), "remaining_percent") {
		t.Fatalf("%s", rr.Body.String())
	}
}

func TestCompareCodexUsesLatestAccountAndPercentWindow(t *testing.T) {
	s := openV1Store(t)
	now := time.Now().UTC().Truncate(time.Second)
	reset := now.Add(45 * time.Minute)
	for i, f := range []struct {
		id   int64
		used float64
	}{{1, 72}, {1, 75}, {1, 80}, {2, 1}} {
		_, err := s.InsertCodexSnapshot(&api.CodexSnapshot{
			CapturedAt: now.Add(time.Duration(i-4) * time.Minute),
			AccountID:  f.id,
			Quotas: []api.CodexQuota{
				{Name: "a-other", Utilization: 88, ResetsAt: &reset},
				{Name: "five_hour", Utilization: f.used, ResetsAt: &reset},
			},
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	h := &Handler{store: s}
	rr := httptest.NewRecorder()
	h.Agents(rr, httptest.NewRequest(http.MethodGet, "/api/v1/agents?task_cost=5", nil))
	var body struct {
		Agents []agents.Row `json:"agents"`
	}
	if rr.Code != http.StatusOK {
		t.Fatalf("HTTP %d: %s", rr.Code, rr.Body.String())
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	for _, row := range body.Agents {
		if row.ID != "codex" {
			continue
		}
		if row.QuotaWindow != "five_hour" || row.RemainingPercent == nil || *row.RemainingPercent != 99 ||
			row.AgeSeconds == nil || *row.AgeSeconds > 70 || row.Samples != 1 || row.Verdict != "unknown" {
			t.Fatalf("unexpected Codex comparison row: %+v", row)
		}
		return
	}
	t.Fatal("missing Codex row")
}
