// SPDX-License-Identifier: AGPL-3.0-only
package web

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/onllm-dev/onwatch/v2/internal/dispatchadapter"
	"github.com/onllm-dev/onwatch/v2/internal/dispatchapp"
)

// No executing host. A well-formed stale handle must reach the run-identity
// guard instead of being ignored, rejected as an unknown field, or returning
// the current job. Missing input and using nativeRun on other actions stay 400.
func TestDesktopReadOwnedRequiresOriginalRun(t *testing.T) {
	h := &Handler{desktopUI: true, store: openRelayDesktopStore(t)}
	s, closeDB, e := h.openNativeDispatchService(context.Background())
	if e != nil {
		t.Fatal(e)
	}
	task, e := s.Create(context.Background(), dispatchapp.Choice{Platform: dispatchadapter.Codex, Account: "fixture", Model: "test-model-1", Workspace: "scope-fixture"}, "synthetic", "")
	closeDB()
	if e != nil {
		t.Fatal(e)
	}
	for _, tc := range []struct {
		action, run string
		status      int
		reason      string
	}{
		{"codex-coding-read-owned", "", 400, "check_reviewed_input"},
		{"codex-coding-read-owned", strings.Repeat("c", 32), 409, "original_native_run_mismatch_do_not_retry"},
		{"reconcile", strings.Repeat("c", 32), 400, "invalid_desktop_request"},
	} {
		b, _ := json.Marshal(dispatchInput{Action: tc.action, ID: task.ID, Reviewed: true, NativeRun: tc.run})
		q := httptest.NewRequest("POST", "http://127.0.0.1:8099/api/v1/dispatch", strings.NewReader(string(b)))
		q.RemoteAddr = "127.0.0.1:9010"
		q.Header.Set("Origin", "http://127.0.0.1:8099")
		q.Header.Set("X-Requested-With", "OrbitRun-Dispatch")
		q.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		h.NativeDispatch(w, q)
		if w.Code != tc.status || !strings.Contains(w.Body.String(), tc.reason) || strings.Contains(w.Body.String(), task.ID) {
			t.Fatal(tc, w.Code, w.Body.String())
		}
	}
}
