// SPDX-License-Identifier: AGPL-3.0-only
package web

import (
	"github.com/onllm-dev/onwatch/v2/internal/api"
	"github.com/onllm-dev/onwatch/v2/internal/tracker"
	"io/fs"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLocalBrowserQuotaAcceptance(t *testing.T) {
	if os.Getenv("ORBITRUN_BROWSER_TEST") != "1" {
		t.Skip("set ORBITRUN_BROWSER_TEST=1 to run embedded dashboard under Chromium")
	}
	cfg := createTestConfigWithCodex()
	cfg.CodexHasProfiles = true
	st := openV1Store(t)
	clock := time.Now().UTC()
	five, seven := clock.Add(2*time.Hour), clock.Add((7*24*time.Hour*28)/100)
	track := tracker.NewCodexTracker(st, nil)
	// Synthetic measurements; production storage, tracker, handlers, templates and chart.
	for _, at := range []time.Time{clock.Add(-52 * time.Hour), clock.Add(-30 * time.Minute), clock} {
		sample := &api.CodexSnapshot{CapturedAt: at, PlanType: "plus", Quotas: []api.CodexQuota{
			{Name: "five_hour", Utilization: 0, ResetsAt: &five},
			{Name: "seven_day", Utilization: 100, ResetsAt: &seven},
			{Name: "code_review", Utilization: 3, ResetsAt: &seven},
		}}
		if _, err := st.InsertCodexSnapshot(sample); err != nil {
			t.Fatal(err)
		}
		if err := track.Process(sample); err != nil {
			t.Fatal(err)
		}
	}
	h := NewHandler(st, nil, slog.Default(), nil, cfg)
	h.SetCodexTracker(track)
	assets, e := fs.Sub(staticFS, "static")
	if e != nil {
		t.Fatal(e)
	}
	m := http.NewServeMux()
	m.Handle("/static/", http.StripPrefix("/static/", http.FileServer(http.FS(assets))))
	m.HandleFunc("/api/current", h.Current)
	m.HandleFunc("/api/codex/usage", h.CodexUsage)
	m.HandleFunc("/api/insights", h.Insights)
	m.HandleFunc("/api/history", h.History)
	m.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") {
			respondJSON(w, 200, map[string]any{})
			return
		}
		h.Dashboard(w, r)
	})
	srv := httptest.NewServer(m)
	defer srv.Close()
	script, _ := filepath.Abs("../../tests/browser/localized-usage.spec.cjs")
	cmd := exec.Command("node", script)
	cmd.Env = append(os.Environ(), "ORBITRUN_TEST_URL="+srv.URL)
	s, e := cmd.CombinedOutput()
	if e != nil {
		t.Fatalf("%v: %s", e, s)
	}
	t.Log(string(s))
}
