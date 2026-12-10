// SPDX-License-Identifier: AGPL-3.0-only
package web

import (
	"bytes"
	"encoding/json"
	"github.com/onllm-dev/onwatch/v2/internal/continuation"
	"github.com/onllm-dev/onwatch/v2/internal/dshmanaged"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestDesktopB3ReadOnlyReceiptRejectsPostedProof(t *testing.T) {
	metadataReads := 0
	h := &Handler{desktopUI: true, store: openRelayDesktopStore(t), dshManager: dshmanaged.NewWithDetector(func() (dshmanaged.Runtime, string) {
		metadataReads++
		return dshmanaged.Runtime{Home: "/must-not-leak", Version: "0.2.3-alpha.4"}, "detected"
	})}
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
	for _, k := range []string{"nativeRun", "target", "receipt", "senderFence", "approval", "host", "digest", "workspace"} {
		code, o = call(map[string]any{"action": "b-receipt-check", "id": id, k: strings.Repeat("a", 32)})
		if code != 400 {
			t.Fatal(k, code, o)
		}
	}
	code, o = call(map[string]any{"action": "b-receipt-check", "id": id})
	if code != 409 {
		t.Fatal(code, o)
	}
	if metadataReads != 1 {
		t.Fatalf("expected one local manifest read after rejected caller payloads, got %d", metadataReads)
	}
	install := o["dshInstall"].(map[string]any)
	if len(install) != 2 || install["state"] != "detected" || install["version"] != "0.2.3-alpha.4" {
		t.Fatal(install)
	}
	b := o["bReceipt"].(map[string]any)
	if b["reason"] != "original_product_source_required" || b["maySend"] != false || b["taskPassed"] != false || b["oneNativeAcceptance"] != false {
		t.Fatal(b)
	}
}
