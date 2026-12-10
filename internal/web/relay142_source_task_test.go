// SPDX-License-Identifier: AGPL-3.0-only
package web

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/onllm-dev/onwatch/v2/internal/continuation"
	"github.com/onllm-dev/onwatch/v2/internal/dispatchadapter"
	"github.com/onllm-dev/onwatch/v2/internal/dispatchapp"
)

func TestRelay142DraftLinksOnlyTheExactExistingQueueTask(t *testing.T) {
	ctx := context.Background()
	h := &Handler{desktopUI: true, store: openRelayDesktopStore(t)}
	svc, done, e := h.openNativeDispatchService(ctx)
	if e != nil {
		t.Fatal(e)
	}
	source, e := svc.Create(ctx, dispatchapp.Choice{
		Platform: dispatchadapter.Codex, Account: "protected-account", Model: "test-model-42", Workspace: "draft-workspace",
	}, "do not copy original task prompt into the approved handoff text", "")
	done()
	if e != nil {
		t.Fatal(e)
	}
	spec := continuation.Example(time.Now().UTC())
	spec.Mode = "provider"
	spec.SourceTaskID = source.ID
	spec.Source = continuation.Target{Platform: "codex", Account: "protected-account", Model: "test-model-42"}
	spec.Destination = continuation.Target{Platform: "OpenAI-compatible", Account: "target-account", Model: "target-11"}
	spec.Workspace = "draft-workspace"

	run := func(spec continuation.Spec) (int, continuation.View) {
		t.Helper()
		payload, _ := json.Marshal(map[string]any{"action": "draft", "spec": spec})
		r := httptest.NewRequest("POST", "http://127.0.0.1:8993/api/v1/relay142", bytes.NewReader(payload))
		r.RemoteAddr = "127.0.0.1:1337"
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("X-OrbitRun-Relay", "1")
		r.Header.Set("Origin", "http://"+r.Host)
		w := httptest.NewRecorder()
		h.Relay142(w, r)
		var z struct{ View continuation.View }
		if e := json.Unmarshal(w.Body.Bytes(), &z); e != nil {
			t.Fatalf("bad response: %v %s", e, w.Body.String())
		}
		if bytes.Contains(w.Body.Bytes(), []byte("do not copy original task prompt")) {
			t.Fatal("queue prompt leaked")
		}
		return w.Code, z.View
	}
	bad := spec
	bad.Source.Model = "mismatched-3"
	if c, _ := run(bad); c != 400 {
		t.Fatalf("mismatched identity accepted: %d", c)
	}
	bad = spec
	bad.SourceTaskID = "00000000000000000000000000000000"
	if c, _ := run(bad); c != 400 {
		t.Fatalf("unknown source accepted: %d", c)
	}
	c, v := run(spec)
	if c != 200 || v.ID == "" || v.Plan.SourceTaskID != source.ID || v.APIAllowed ||
		v.SourceApproved || v.DestinationApproved || v.RunID != "" {
		t.Fatalf("source link failed or implied authorization: %d %+v", c, v)
	}
}
