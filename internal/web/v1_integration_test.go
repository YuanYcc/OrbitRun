// SPDX-License-Identifier: AGPL-3.0-only

package web

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/onllm-dev/onwatch/v2/internal/api"
	"github.com/onllm-dev/onwatch/v2/internal/config"
	"github.com/onllm-dev/onwatch/v2/internal/queue"
	"github.com/onllm-dev/onwatch/v2/internal/store"
)

func addQuotaObservation(t *testing.T, s *store.Store, account int64, name string, at, reset time.Time, used float64) {
	t.Helper()
	if _, err := s.InsertCodexSnapshot(&api.CodexSnapshot{
		CapturedAt: at, AccountID: account,
		Quotas: []api.CodexQuota{{Name: name, Utilization: used, ResetsAt: &reset}},
	}); err != nil {
		t.Fatal(err)
	}
}

func TestV1IntegrationNamedQuotaWindows(t *testing.T) {
	s := openV1Store(t)
	h := &Handler{store: s}
	now := time.Now().UTC().Truncate(time.Second)
	short, long := now.Add(3*time.Hour), now.Add(3*24*time.Hour)
	addQuotaObservation(t, s, 1, "seven_day", now.Add(-16*time.Minute), long, 100)
	addQuotaObservation(t, s, 2, "seven_day", now.Add(-3*time.Minute), long, 30)
	addQuotaObservation(t, s, 2, "five_hour", now.Add(-2*time.Minute), short, 40)
	addQuotaObservation(t, s, 1, "five_hour", now.Add(-time.Minute), short, 1)
	res := httptest.NewRecorder()
	h.Agents(res, httptest.NewRequest("GET", "/api/v1/agents?view=summary", nil))
	if res.Code != http.StatusOK || strings.Contains(res.Body.String(), "evidence") {
		t.Fatalf("unexpected summary %d %s", res.Code, res.Body)
	}
	type reading struct {
		Remaining *float64 `json:"remaining_percent"`
		Fresh     bool     `json:"fresh"`
		Updated   string   `json:"observed_at"`
		Reset     string   `json:"resets_at"`
	}
	var data struct {
		Agents []struct {
			ID        string
			Samples   int
			Window    string   `json:"quota_window"`
			Remaining *float64 `json:"remaining_percent"`
			Windows   map[string]reading
		}
	}
	if err := json.Unmarshal(res.Body.Bytes(), &data); err != nil {
		t.Fatal(err)
	}
	for _, a := range data.Agents {
		if a.ID != "codex" {
			continue
		}
		if a.Samples != 1 || a.Window != "five_hour" || a.Remaining == nil || *a.Remaining != 99 {
			t.Errorf("primary snapshot mixed accounts or guessed the scale: %+v", a)
		}
		f, w := a.Windows["five_hour"], a.Windows["seven_day"]
		if f.Remaining == nil || *f.Remaining != 99 || !f.Fresh || f.Reset != short.Format(time.RFC3339) || f.Updated != now.Add(-time.Minute).Format(time.RFC3339) {
			t.Errorf("short window %+v", f)
		}
		if w.Remaining == nil || *w.Remaining != 0 || w.Fresh || w.Reset != long.Format(time.RFC3339) || w.Updated != now.Add(-16*time.Minute).Format(time.RFC3339) {
			t.Errorf("weekly window %+v", w)
		}
		return
	}
	t.Fatal("no Codex row")
}

func TestV1IntegrationForecastUsesCurrentAccountAndWindow(t *testing.T) {
	s := openV1Store(t)
	h := &Handler{store: s}
	now := time.Now().UTC().Truncate(time.Second)
	reset := now.Add(2 * time.Hour)
	for i := 0; i < 4; i++ {
		at := now.Add(time.Duration(i-10) * time.Minute)
		addQuotaObservation(t, s, 2, "five_hour", at, reset, 1)
		addQuotaObservation(t, s, 1, "five_hour", at, reset.Add(-time.Hour), 1)
	}
	addQuotaObservation(t, s, 1, "five_hour", now.Add(-time.Minute), reset, 1)
	if f := h.queueForecast(t.Context()); f.Verdict != "insufficient_data" {
		t.Errorf("mixed reset cycles or accounts %+v", f)
	}
	v := h.quotaNow(t.Context(), "codex", "five_hour", nil, now.Add(20*time.Minute))
	if v["verdict"] != "unknown" || v["fresh"] != false {
		t.Errorf("unexpected summary %v", v)
	}
	v = h.quotaNow(t.Context(), "codex", "five_hour", ptrFloat(2), now.Add(20*time.Minute))
	if v["verdict"] != "unknown" {
		t.Errorf("stale forecast %v", v)
	}
	for i := 0; i < 3; i++ {
		addQuotaObservation(t, s, 1, "five_hour", now.Add(time.Duration(i-5)*time.Minute), reset, 1)
	}
	if f := h.queueForecast(t.Context()); f.Verdict != "fits" || f.RemainingNow != 0.99 {
		t.Errorf("1%% used should leave 99%%: %+v", f)
	}
	for _, cost := range []string{"NaN", "-1", "101", "Inf"} {
		for _, fn := range []http.HandlerFunc{h.QuotaNow, h.Agents} {
			res := httptest.NewRecorder()
			fn(res, httptest.NewRequest("GET", "/?task_cost="+cost, nil))
			if res.Code != http.StatusBadRequest {
				t.Errorf("accepted cost %s", cost)
			}
		}
	}
}

func ptrFloat(n float64) *float64 { return &n }

func queuePost(h *Handler, project, key string) *httptest.ResponseRecorder {
	body := fmt.Sprintf(`{"mode":"manual","project":%q,"task_type":"test","reserved":0.15,"priority":4,"min_remaining":0.33,"resets_at":"2031-02-23T01:00:00Z"}`, project)
	req := httptest.NewRequest("POST", "/api/v1/queue?view=summary", strings.NewReader(body))
	if key != "" {
		req.Header.Set("Idempotency-Key", key)
	}
	res := httptest.NewRecorder()
	h.QueueBoard(res, req)
	return res
}

func TestV1IntegrationQueueReceiptAndRetry(t *testing.T) {
	s := openV1Store(t)
	h := &Handler{store: s, config: &config.Config{Experimental: true}}
	path := queuePath(s.Path())
	var jobs []queue.Job
	for i := 0; i < 48; i++ {
		jobs = append(jobs, queue.Job{ID: fmt.Sprintf("job-%d", i), Project: "demo", Mode: queue.ModeManual, Command: []string{"private command"}, Reason: "private logs"})
	}
	if err := queue.Save(path, queue.File{Jobs: jobs}); err != nil {
		t.Fatal(err)
	}
	key := uuid.NewString()
	for i := 0; i < 2; i++ {
		h = &Handler{store: s, config: h.config}
		res := queuePost(h, "测试", key)
		if res.Code != 200 {
			t.Fatalf("status %d %s", res.Code, res.Body)
		}
		if strings.Contains(res.Body.String(), "private") || strings.Contains(res.Body.String(), "command") || strings.Contains(res.Body.String(), "authorized") {
			t.Fatal("summary leaked details")
		}
		var got struct {
			Total   int
			Jobs    []queue.Job
			Receipt *struct {
				ID      string
				Project string
				Status  string
			}
		}
		if err := json.Unmarshal(res.Body.Bytes(), &got); err != nil {
			t.Fatal(err)
		}
		if got.Total != 49 || len(got.Jobs) != 40 || got.Receipt == nil || got.Receipt.ID != "manual-"+key || got.Receipt.Project != "测试" || got.Receipt.Status != "blocked" {
			t.Fatalf("unexpected receipt %s", res.Body)
		}
	}
	if res := queuePost(h, "different", key); res.Code != 409 {
		t.Errorf("key collision returned %d", res.Code)
	}
	if res := queuePost(h, "bad", "not-a-uuid"); res.Code != 400 {
		t.Errorf("invalid request key returned %d", res.Code)
	}
	f, err := queue.Load(path)
	if err != nil || len(f.Jobs) != 49 {
		t.Fatalf("on-disk job count %d, error %v", len(f.Jobs), err)
	}
	j := f.Jobs[len(f.Jobs)-1]
	if j.Authorized || len(j.Command) != 0 || j.Mode != queue.ModeManual || j.MinRemaining != 0.33 || j.ResetsAt.IsZero() {
		t.Fatalf("unexpected saved job %+v", j)
	}
}

func TestV1IntegrationConcurrentReservations(t *testing.T) {
	s := openV1Store(t)
	const unique = 16
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := 0; i < unique; i++ {
		key, project := uuid.NewString(), fmt.Sprintf("Batch %d", i)
		for attempt := 0; attempt < 2; attempt++ {
			wg.Go(func() {
				<-start
				h := &Handler{store: s, config: &config.Config{Experimental: true}}
				if res := queuePost(h, project, key); res.Code != http.StatusOK {
					t.Errorf("status %d", res.Code)
				}
			})
		}
	}
	close(start)
	wg.Wait()
	f, err := queue.Load(queuePath(s.Path()))
	if err != nil {
		t.Fatal(err)
	}
	found := map[string]bool{}
	for _, j := range f.Jobs {
		found[j.Project] = true
	}
	if len(f.Jobs) != unique || len(found) != unique {
		t.Errorf("got %d jobs for %d projects", len(f.Jobs), len(found))
	}
}

func TestV1IntegrationManualHeadersAndLabels(t *testing.T) {
	s := openV1Store(t)
	h := &Handler{store: s, config: &config.Config{Experimental: true}}
	path := queuePath(s.Path())
	if err := queue.Save(path, queue.File{Jobs: []queue.Job{{ID: "job-2", Project: "/private/path", TaskType: "/private/command", Mode: queue.ModeManual}}}); err != nil {
		t.Fatal(err)
	}
	for _, input := range []struct {
		keys  []string
		extra string
	}{
		{[]string{""}, ""},
		{[]string{uuid.NewString(), uuid.NewString()}, ""},
		{[]string{uuid.NewString()}, `,"authorized":true`},
		{[]string{uuid.NewString()}, `,"command":["unexpected"]`},
	} {
		req := httptest.NewRequest("POST", "/api/v1/queue?view=summary", strings.NewReader(`{"mode":"manual","project":"test"`+input.extra+`}`))
		for _, key := range input.keys {
			req.Header.Add("Idempotency-Key", key)
		}
		res := httptest.NewRecorder()
		h.QueueBoard(res, req)
		if res.Code != 400 {
			t.Errorf("unexpected status %d", res.Code)
		}
	}
	res := queuePost(h, "test", "")
	if res.Code != 200 || strings.Contains(res.Body.String(), "/private/") {
		t.Errorf("unsafe or blocked summary %d %s", res.Code, res.Body.String())
	}
	f, err := queue.Load(path)
	if err != nil || len(f.Jobs) != 2 || f.Jobs[0].ID == f.Jobs[1].ID {
		t.Errorf("stored %d jobs, error %v", len(f.Jobs), err)
	}
}
