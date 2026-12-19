package web

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/onllm-dev/onwatch/v2/internal/api"
)

func TestAgentsMonitorUsesStoredCodexQuota(t *testing.T) {
	s := openV1Store(t)
	reset := time.Now().UTC().Add(2 * time.Hour).Truncate(time.Second)
	// End the series one minute before the read, not an hour in the future.
	start := reset.Add(-5*time.Hour - time.Minute)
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
	req := httptest.NewRequest(http.MethodGet, "/api/v1/agents?task_cost=5", nil)
	rr := httptest.NewRecorder()
	h.Agents(rr, req)
	body := rr.Body.String()
	if rr.Code != http.StatusOK || !strings.Contains(body, `"id":"codex"`) && !strings.Contains(body, `"id": "codex"`) {
		t.Fatalf("%d %s", rr.Code, body)
	}
	if strings.Contains(body, "deepseek-harness") {
		t.Fatal(body)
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
