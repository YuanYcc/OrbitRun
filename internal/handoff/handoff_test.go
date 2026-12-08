// SPDX-License-Identifier: AGPL-3.0-only
package handoff

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const dshFixture = `{"type":"session","id":"fixture","version":4}
{"type":"user/message","surfaceOp":"append","data":{"source":{"kind":"runtime"},"content":[{"type":"text","text":"runtime private"}]}}
{"type":"user/message","surfaceOp":"append","data":{"source":{"kind":"user"},"content":[{"type":"text","text":"question A"}]}}
{"type":"assistant/message","surfaceOp":"append","data":{"message":{"source":{"provider":"deepseek-official","model":"model-a"},"content":[{"type":"reasoning","text":"private chain"},{"type":"text","text":"answer A"}]}}}
{"type":"user/message","surfaceOp":"append","data":{"source":{"kind":"user"},"content":[{"type":"text","text":"question B"}]}}
{"type":"assistant/message","surfaceOp":"append","data":{"message":{"source":{"provider":"deepseek-official","model":"model-b"},"content":[{"type":"text","text":"answer B"}]}}}
`

func TestSourceSelectsExactModelAndUserTurn(t *testing.T) {
	var data bytes.Buffer
	z := zip.NewWriter(&data)
	f, _ := z.Create("session.v4.jsonl")
	_, _ = f.Write([]byte(dshFixture))
	f, _ = z.Create("sub/session.v4.jsonl")
	_, _ = f.Write([]byte("must not read"))
	if z.Close() != nil {
		t.Fatal("zip")
	}
	c, e := ReadSource(data.Bytes())
	if e != nil || len(c.Sources) != 2 {
		t.Fatalf("%+v %v", c, e)
	}
	result, e := Select(c, Source{"deepseek-official", "model-b"})
	if e != nil || len(result) != 2 || result[0].Text != "question B" || result[1].Text != "answer B" {
		t.Fatalf("%+v %v", result, e)
	}
	encoded, _ := json.Marshal(c)
	for _, private := range []string{"runtime private", "private chain", "must not read"} {
		if bytes.Contains(encoded, []byte(private)) {
			t.Fatalf("released nonvisible content: %s", private)
		}
	}
}
func TestClaudeAndGeminiImport(t *testing.T) {
	for _, tc := range []struct {
		source string
		model  string
	}{
		{`{"type":"user","sessionId":"fixture","message":{"role":"user","content":"question"}}
{"type":"assistant","sessionId":"fixture","message":{"role":"assistant","model":"claude-stable","content":[{"type":"thinking","text":"hidden"},{"type":"text","text":"reply"}]}}`, "claude-stable"},
		{`{"sessionId":"fixture","projectHash":"project","messages":[{"type":"user","content":[{"text":"question"}]},{"type":"gemini","model":"gemini-exact","content":[{"text":"hidden","thought":true},{"text":"reply"}]}]}`, "gemini-exact"},
	} {
		imported, e := ReadSource([]byte(tc.source))
		if e != nil || len(imported.Sources) != 1 || imported.Sources[0].Model != tc.model || len(imported.Messages) != 2 || imported.Messages[1].Text != "reply" {
			t.Fatalf("%+v %v", imported, e)
		}
	}
}
func TestRouteRejectsHiddenCredentialsAndModelOverride(t *testing.T) {
	hits := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		var body map[string]any
		if json.NewDecoder(r.Body).Decode(&body) != nil || body["model"] != "exact-model" || body["tools"] != nil {
			t.Errorf("unexpected payload: %v", body)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"model":"exact-model","choices":[{"message":{"content":"received by selected model"}}]}`))
	}))
	defer server.Close()
	env := map[string]string{"ORBITRUN_HANDOFF_COMPAT_MODELS": "exact-model, exact-model, ../escaped", "ORBITRUN_HANDOFF_COMPAT_URL": server.URL + "/v1/chat/completions"}
	routes := Routes(func(key string) string { return env[key] })
	if len(routes) != 1 || len(routes[0].Models) != 1 {
		t.Fatalf("%+v", routes)
	}
	route := routes[0]
	ctx := context.Background()
	if _, _, err := route.Send(ctx, "wrong", "checking"); err == nil {
		t.Fatal("model override accepted")
	}
	if _, _, err := route.Send(ctx, "exact-model", "api_key=fixture_unsafe_secret_long"); err == nil {
		t.Fatal("credential accepted")
	}
	out, id, err := route.Send(ctx, "exact-model", "checking")
	if !strings.Contains(out, "received by") || id != "exact-model" || err != nil || hits != 1 {
		t.Fatalf("%q %q %v %d", out, id, err, hits)
	}
}
func TestCompatibilityEndpointIsExplicitAndSafe(t *testing.T) {
	for _, u := range []string{"http://example.com/v1/chat/completions", "https://u:p@example.com/chat/completions", "https://example.com/chat/completions?key=test", "file:///tmp/chat/completions"} {
		if validCompat(u) {
			t.Fatalf("accepted unsafe URL %q", u)
		}
	}
}
