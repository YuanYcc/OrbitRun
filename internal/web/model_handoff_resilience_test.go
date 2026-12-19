// SPDX-License-Identifier: AGPL-3.0-only
package web

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/onllm-dev/onwatch/v2/internal/handoff"
)

func selectedSource() transferRequest {
	a := handoff.Source{Provider: "local", Model: "source-a"}
	b := handoff.Source{Provider: "local", Model: "source-b"}
	return transferRequest{Source: b, Conversation: handoff.Conversation{Session: "private-session-id", Sources: []handoff.Source{a, b}, Messages: []handoff.Message{
		{Role: "user", Text: "private from A"}, {Role: "assistant", Text: "other answer", Model: &a},
		{Role: "user", Text: "question B"}, {Role: "assistant", Text: "answer B", Model: &b},
	}}}
}
func postTransfer(t *testing.T, h http.HandlerFunc, in transferRequest) *httptest.ResponseRecorder {
	t.Helper()
	body, err := json.Marshal(in)
	if err != nil {
		t.Fatal(err)
	}
	rr := httptest.NewRecorder()
	h(rr, httptest.NewRequest("POST", "/", bytes.NewReader(body)))
	return rr
}
func TestSourceExportWithoutProviderIsFilteredAndReimportable(t *testing.T) {
	h := &Handler{}
	in := selectedSource()
	rr := postTransfer(t, h.HandoffExportSource, in)
	c, err := handoff.ReadSource(rr.Body.Bytes())
	if rr.Code != 200 || rr.Header().Get("Cache-Control") != "no-store" || err != nil || len(c.Sources) != 1 || c.Sources[0] != in.Source || len(c.Messages) != 2 || c.Messages[0].Text != "question B" || c.Messages[1].Text != "answer B" {
		t.Fatalf("bad export %d: %s", rr.Code, rr.Body.String())
	}
	for _, v := range []string{"private-session-id", "private from A", "other answer", "source-a"} {
		if strings.Contains(rr.Body.String(), v) {
			t.Errorf("included unselected metadata/text %s", v)
		}
	}
	in.Conversation.Messages[3].Text = "api_key=fixture-credential-long-123"
	rr = postTransfer(t, h.HandoffExportSource, in)
	if rr.Code != 400 || strings.Contains(rr.Body.String(), "fixture-credential") {
		t.Fatalf("credential guard failed %d", rr.Code)
	}
}
func TestProviderFailureRequiresExplicitSwitch(t *testing.T) {
	var left, right atomic.Int32
	broken := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		left.Add(1)
		if r.Header.Get("Authorization") != "Bearer fixture-primary" {
			t.Error("wrong primary auth")
		}
		http.Error(w, "provider unavailable", 503)
	}))
	defer broken.Close()
	backup := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		right.Add(1)
		if r.Header.Get("Authorization") != "Bearer fixture-secondary" {
			t.Error("wrong alternative auth")
		}
		data, _ := io.ReadAll(r.Body)
		if !bytes.Contains(data, []byte("question B")) || bytes.Contains(data, []byte("private from A")) {
			t.Error("wrong selection sent")
		}
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"local success"}}]}`))
	}))
	defer backup.Close()
	t.Setenv("ORBITRUN_HANDOFF_COMPAT_PROFILES", "PRIMARY,BACKUP")
	for name, params := range map[string][2]string{"PRIMARY": {broken.URL, "fixture-primary"}, "BACKUP": {backup.URL, "fixture-secondary"}} {
		prefix := "ORBITRUN_HANDOFF_COMPAT_" + name
		t.Setenv(prefix+"_URL", params[0]+"/v1/chat/completions")
		t.Setenv(prefix+"_MODELS", "exact-model")
		t.Setenv(prefix+"_API_KEY", params[1])
	}
	h := &Handler{}
	in := selectedSource()
	in.Model = "exact-model"
	in.Target = "Compatible: PRIMARY"
	if rr := postTransfer(t, h.HandoffTransfer, in); rr.Code != 502 || left.Load() != 1 || right.Load() != 0 {
		t.Fatalf("unexpected downstream result: %d hits %d,%d", rr.Code, left.Load(), right.Load())
	}
	if rr := postTransfer(t, h.HandoffExportSource, in); rr.Code != 200 || left.Load() != 1 || right.Load() != 0 {
		t.Fatal("offline save performed a model request")
	}
	in.Target = "Compatible: BACKUP"
	in.Model = "not-configured"
	if rr := postTransfer(t, h.HandoffTransfer, in); rr.Code != 400 || right.Load() != 0 {
		t.Fatal("unapproved model substituted")
	}
	in.Model = "exact-model"
	if rr := postTransfer(t, h.HandoffTransfer, in); rr.Code != 200 || !strings.Contains(rr.Body.String(), "local success") || right.Load() != 1 || left.Load() != 1 {
		t.Fatal("explicit switch failed")
	}
}
func TestSlowDestinationCannotBlockAlternativeAndCancelFreesCapacity(t *testing.T) {
	type request struct {
		cancel context.CancelFunc
		done   chan int
	}
	waiting := make(chan struct{}, 2)
	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		waiting <- struct{}{}
		select {
		case <-r.Context().Done():
		case <-time.After(10 * time.Second):
		}
	}))
	defer slow.Close()
	fast := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"ok"}}]}`))
	}))
	defer fast.Close()
	t.Setenv("ORBITRUN_HANDOFF_COMPAT_PROFILES", "SLOW,FAST")
	for name, url := range map[string]string{"SLOW": slow.URL, "FAST": fast.URL} {
		p := "ORBITRUN_HANDOFF_COMPAT_" + name
		t.Setenv(p+"_URL", url+"/chat/completions")
		t.Setenv(p+"_MODELS", "m")
	}
	h := &Handler{}
	in := selectedSource()
	in.Target = "Compatible: SLOW"
	in.Model = "m"
	var pending []request
	for i := 0; i < 2; i++ {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		data, _ := json.Marshal(in)
		req := httptest.NewRequest("POST", "/", bytes.NewReader(data)).WithContext(ctx)
		rr := httptest.NewRecorder()
		done := make(chan int, 1)
		go func() { h.HandoffTransfer(rr, req); done <- rr.Code }()
		pending = append(pending, request{cancel, done})
		select {
		case <-waiting:
		case <-time.After(2 * time.Second):
			t.Fatal("slow endpoint was not reached")
		}
	}
	if rr := postTransfer(t, h.HandoffTransfer, in); rr.Code != 429 {
		t.Fatalf("third slow call returned %d", rr.Code)
	}
	if rr := postTransfer(t, h.HandoffExportSource, in); rr.Code != 200 {
		t.Fatal("offline export blocked by slow provider")
	}
	in.Target = "Compatible: FAST"
	if rr := postTransfer(t, h.HandoffTransfer, in); rr.Code != 200 {
		t.Fatal("slow provider blocked independent route")
	}
	for _, p := range pending {
		p.cancel()
		select {
		case <-p.done:
		case <-time.After(2 * time.Second):
			t.Fatal("cancel did not release request")
		}
	}
	if !handoffCapacity.take("Compatible: SLOW") {
		t.Fatal("slots leaked after cancellation")
	}
	handoffCapacity.release("Compatible: SLOW")
}
