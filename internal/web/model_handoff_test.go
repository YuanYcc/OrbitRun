// SPDX-License-Identifier: AGPL-3.0-only
package web

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/onllm-dev/onwatch/v2/internal/handoff"
)

const localFixture = `{"type":"session","id":"fixture","version":4}
{"type":"user/message","surfaceOp":"append","data":{"source":{"kind":"user"},"content":[{"type":"text","text":"seed question"}]}}
{"type":"assistant/message","surfaceOp":"append","data":{"message":{"source":{"provider":"deepseek-official","model":"model-a"},"content":[{"type":"text","text":"model A result"}]}}}
`

func TestHandoffRealRequestUsesSelectedModel(t *testing.T) {
	h := &Handler{}
	home := t.TempDir()
	dir := filepath.Join(home, "sessions", "work", "latest")
	if os.MkdirAll(dir, 0700) != nil || os.WriteFile(filepath.Join(dir, "session.v4.jsonl"), []byte(localFixture), 0600) != nil {
		t.Fatal("could not create fixture")
	}
	t.Setenv("ORBITRUN_DSH_HOME", home)
	r := httptest.NewRecorder()
	h.HandoffLocalDSH(r, httptest.NewRequest("GET", "/", nil))
	var list struct{ Sessions []localDSHSession }
	if json.Unmarshal(r.Body.Bytes(), &list) != nil || len(list.Sessions) != 1 || strings.Contains(r.Body.String(), "seed question") {
		t.Fatal(r.Body.String())
	}
	req, _ := json.Marshal(map[string]string{"id": list.Sessions[0].ID})
	r = httptest.NewRecorder()
	h.HandoffLocalDSH(r, httptest.NewRequest("POST", "/", bytes.NewReader(req)))
	var contextDoc handoff.Conversation
	if json.Unmarshal(r.Body.Bytes(), &contextDoc) != nil || len(contextDoc.Sources) != 1 || contextDoc.Sources[0].Model != "model-a" {
		t.Fatal(r.Body.String())
	}
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Model    string
			Messages []struct{ Content string }
		}
		if json.NewDecoder(r.Body).Decode(&body) != nil || body.Model != "specific-target" || len(body.Messages) != 1 || !strings.Contains(body.Messages[0].Content, "seed question") {
			t.Error("wrong target or context")
		}
		_, _ = w.Write([]byte(`{"model":"specific-target","choices":[{"message":{"content":"accepted transfer"}}]}`))
	}))
	defer target.Close()
	t.Setenv("ORBITRUN_HANDOFF_COMPAT_URL", target.URL+"/v1/chat/completions")
	t.Setenv("ORBITRUN_HANDOFF_COMPAT_MODELS", "specific-target")
	input := transferRequest{Target: "OpenAI-compatible", Model: "specific-target", Source: contextDoc.Sources[0], Conversation: contextDoc}
	payload, _ := json.Marshal(input)
	r = httptest.NewRecorder()
	h.HandoffTransfer(r, httptest.NewRequest("POST", "/", bytes.NewReader(payload)))
	if r.Code != 200 || !strings.Contains(r.Body.String(), "accepted transfer") {
		t.Fatalf("%d %s", r.Code, r.Body.String())
	}
}
