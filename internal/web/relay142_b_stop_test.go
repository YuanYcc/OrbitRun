// SPDX-License-Identifier: AGPL-3.0-only
package web

import (
	"bytes"
	"encoding/json"
	"github.com/onllm-dev/onwatch/v2/internal/continuation"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestDesktopBSourceInspectionSeamRejectsCallerEvidence(t *testing.T) {
	h := &Handler{desktopUI: true, store: openRelayDesktopStore(t)}
	call := func(m map[string]any) (int, map[string]any) {
		b, _ := json.Marshal(m)
		r := httptest.NewRequest("POST", "http://127.0.0.1:8192/api/v1/relay142", bytes.NewReader(b))
		r.RemoteAddr = "127.0.0.1:1111"
		r.Header.Set("Origin", "http://"+r.Host)
		r.Header.Set("X-OrbitRun-Relay", "1")
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		h.Relay142(w, r)
		var o map[string]any
		if e := json.Unmarshal(w.Body.Bytes(), &o); e != nil {
			t.Fatal(e)
		}
		return w.Code, o
	}
	code, o := call(map[string]any{"action": "draft", "spec": continuation.Example(time.Now())})
	if code != 200 {
		t.Fatal(code, o)
	}
	id := o["view"].(map[string]any)["id"]
	run := strings.Repeat("a", 32)
	for _, key := range []string{"workspace", "receipt", "stopAcknowledged", "destination", "digest"} {
		code, o = call(map[string]any{"action": "b-source-checkpoint", "id": id, "nativeRun": run, key: "fabricated"})
		if code != 400 {
			t.Fatal("client injection accepted", key, code, o)
		}
	}
	code, o = call(map[string]any{"action": "b-source-checkpoint", "id": id, "nativeRun": run})
	if code != 409 {
		t.Fatal(code, o)
	}
	b := o["bSource"].(map[string]any)
	if b["reason"] != "provider_source_task_required" || b["mayDispatch"] != false || b["destinationReceipt"] != false || b["nativeInterruptObserved"] != false {
		t.Fatal(b)
	}
}
