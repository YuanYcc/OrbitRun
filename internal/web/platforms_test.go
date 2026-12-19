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

	"github.com/onllm-dev/onwatch/v2/internal/config"
)

func platformRequest(h *Handler, body string) *httptest.ResponseRecorder {
	method := http.MethodPost
	if body == "" {
		method = http.MethodGet
	}
	r := httptest.NewRequest(method, "/api/v1/platforms", strings.NewReader(body))
	w := httptest.NewRecorder()
	h.Platforms(w, r)
	return w
}
func changePlatform(t *testing.T, h *Handler, key, action string) {
	t.Helper()
	if w := platformRequest(h, fmt.Sprintf(`{"provider":%q,"action":%q}`, key, action)); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
}
func TestPlatformTrashRestore(t *testing.T) {
	h, s, m := newReconcileHandler(t, &config.Config{CodexToken: "configured"}, map[string]bool{"codex": true})
	if err := s.SetSetting("provider_visibility", `{"codex:1":{"polling":false,"dashboard":true},"codex":{"polling":true,"dashboard":false}}`); err != nil {
		t.Fatal(err)
	}
	for _, a := range []string{"pin", "compact", "hide"} {
		changePlatform(t, h, "codex", a)
	}
	if !m.IsRunning("codex") || len(m.stopped) != 0 {
		t.Fatal("visual changes stopped the poller")
	}
	changePlatform(t, h, "codex", "trash")
	if m.IsRunning("codex") || h.providerVisibilityMap()["codex"]["polling"] {
		t.Fatal("still collecting")
	}
	if w := platformRequest(h, `{"provider":"codex","action":"trash"}`); w.Code != 409 {
		t.Fatal(w.Code)
	}
	// A stale browser's settings form must not remove the tombstone or start a child account.
	w := httptest.NewRecorder()
	h.ToggleProvider(w, httptest.NewRequest("POST", "/api/providers/toggle", strings.NewReader(`{"provider":"codex:1","polling":true}`)))
	if w.Code != 409 {
		t.Fatal(w.Code)
	}
	w = httptest.NewRecorder()
	h.UpdateSettings(w, httptest.NewRequest("PUT", "/api/settings", strings.NewReader(`{"provider_visibility":{"codex":{"polling":true,"dashboard":true},"codex:1":{"polling":true}}}`)))
	if w.Code != 200 || m.IsRunning("codex") || !h.providerVisibilityMap()["codex"]["trashed"] {
		t.Fatal(w.Code, h.providerVisibilityMap())
	}
	changePlatform(t, h, "codex", "restore")
	state := h.providerVisibilityMap()
	v := state["codex"]
	if !m.IsRunning("codex") || !v["hidden"] || !v["compact"] || !v["pinned"] || state["codex:1"]["polling"] {
		t.Fatal(state)
	}
	changePlatform(t, h, "codex", "show")
	if h.providerVisibilityMap()["codex"]["dashboard"] {
		t.Fatal("overrode pre-existing tab preference")
	}
	changePlatform(t, h, "codex", "pause")
	changePlatform(t, h, "codex", "trash")
	changePlatform(t, h, "codex", "restore")
	if m.IsRunning("codex") || h.providerVisibilityMap()["codex"]["polling"] {
		t.Fatal("restored paused as running")
	}
}
func TestPlatformSelectionAndValidation(t *testing.T) {
	h := &Handler{store: openV1Store(t)}
	for _, bad := range []string{`{"action":"drop","provider":"codex"}`, `{"action":"trash","provider":"codex:1"}`, `{"action":"choose","providers":["unknown"]}`, `{"action":"choose"}`, `{"action":"hide","provider":"claude-code"}`, `{"action":"choose","providers":["codex","codex"]}`, `{"action":"hide","provider":"codex"}{}`} {
		if w := platformRequest(h, bad); w.Code != 400 {
			t.Fatalf("%q: %d", bad, w.Code)
		}
	}
	if len(h.providerVisibilityMap()) != 0 {
		t.Fatal("partial mutation")
	}
	w := platformRequest(h, `{"action":"choose","providers":["codex","anthropic"]}`)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	vis := h.providerVisibilityMap()
	if !vis["gemini"]["hidden"] || !vis["gemini"]["polling"] || vis["codex"]["hidden"] || vis["anthropic"]["hidden"] || vis["deepseek"]["hidden"] {
		t.Fatal(vis)
	}
	var data struct {
		Platforms []struct{ Key string }
		Revision  string
		Chosen    bool
	}
	json.Unmarshal(platformRequest(h, "").Body.Bytes(), &data)
	if len(data.Platforms) != len(providerCatalog())+1 || !data.Chosen || data.Revision == "" {
		t.Fatal(data)
	}
	changePlatform(t, h, "codex", "trash")
	if w := platformRequest(h, fmt.Sprintf(`{"action":"hide","provider":"anthropic","revision":%q}`, data.Revision)); w.Code != 409 {
		t.Fatal(w.Code)
	}
	if w := platformRequest(h, `{"action":"choose","providers":["codex"]}`); w.Code != 409 {
		t.Fatal(w.Code)
	}
	if !h.providerVisibilityMap()["codex"]["trashed"] {
		t.Fatal("resurrected by selection")
	}
}
func TestPlatformParallelEdits(t *testing.T) {
	h := &Handler{store: openV1Store(t)}
	var wg sync.WaitGroup
	for _, p := range providerCatalog() {
		wg.Go(func() {
			if w := platformRequest(h, fmt.Sprintf(`{"provider":%q,"action":"pin"}`, p.Key)); w.Code != 200 {
				t.Error(w.Code)
			}
		})
	}
	wg.Wait()
	vis := h.providerVisibilityMap()
	for _, p := range providerCatalog() {
		if !vis[p.Key]["pinned"] {
			t.Error(p.Key)
		}
	}
}
