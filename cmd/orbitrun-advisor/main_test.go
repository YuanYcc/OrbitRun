// SPDX-License-Identifier: AGPL-3.0-only
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
)

type requestFunc func(*http.Request) (*http.Response, error)

func (f requestFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

const valid = `{"role":"review","summary":"Review the algorithm design","candidates":[{"alias":1,"platform":"codex","model":"gpt-6.2-sol"},{"alias":2,"platform":"claude","model":"sonnet"}]}`
const key = "dedicated-test-key-not-real"
const model = "gpt-6.2-sol"

var approved = []string{"--model", model, "--allow-paid"}

func useKey(n string) string {
	if n == keyEnv {
		return key
	}
	return ""
}

func envelope(status, result string) string {
	b, _ := json.Marshal(result)
	return `{"status":"` + status + `","output":[{"type":"reasoning"},{"type":"message","status":"completed","role":"assistant","content":[{"type":"output_text","text":` + string(b) + `}]}]}`
}

func TestAdvisorCLIOneBoundedRequest(t *testing.T) {
	calls := 0
	transport := requestFunc(func(r *http.Request) (*http.Response, error) {
		calls++
		if r.Method != http.MethodPost || r.URL.String() != endpoint || r.GetBody != nil || r.Header.Get("Authorization") != "Bearer "+key {
			t.Fatal("wrong endpoint, method, key source, or replay behavior")
		}
		if _, ok := r.Context().Deadline(); !ok {
			t.Fatal("timeout missing")
		}
		var v struct {
			Model      string `json:"model"`
			Input      string `json:"input"`
			Store      *bool  `json:"store"`
			ToolChoice string `json:"tool_choice"`
			Tools      []any  `json:"tools"`
			Max        int    `json:"max_output_tokens"`
		}
		if err := json.NewDecoder(r.Body).Decode(&v); err != nil || v.Model != model || v.Store == nil || *v.Store ||
			v.ToolChoice != "none" || v.Tools == nil || len(v.Tools) != 0 || v.Max != 256 {
			t.Fatal("provider payload did not constrain output, storage, or tools")
		}
		if v.Input != valid || strings.Contains(v.Input, key) {
			t.Fatal("provider input must contain only the approved DTO")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(envelope("completed", `{"order":[2,1]}`)))}, nil
	})
	var out, errOut bytes.Buffer
	code := run(context.Background(), approved, strings.NewReader(valid), &out, &errOut, useKey, transport)
	if code != 0 || calls != 1 || out.String() != "{\"order\":[2,1]}\n" || errOut.Len() != 0 {
		t.Fatalf("code=%d calls=%d stdout=%q stderr=%q", code, calls, out.String(), errOut.String())
	}
}

func TestAdvisorCLIFailsClosedBeforeSpend(t *testing.T) {
	testCases := []struct {
		name string
		args []string
		data string
		key  func(string) string
	}{
		{"consent absent", approved[:2], valid, useKey},
		{"model absent", []string{"--allow-paid"}, valid, useKey},
		{"ambient credential only", approved, valid, func(n string) string {
			if n == "OPENAI_API_KEY" {
				return key
			}
			return ""
		}},
		{"password field", approved, strings.Replace(valid, `"alias":2`, `"alias":2,"account":"secret"`, 1), useKey},
		{"duplicate case folded", approved, strings.Replace(valid, `"alias":2`, `"alias":2,"Alias":2`, 1), useKey},
		{"summary secret", approved, strings.Replace(valid, "Review the algorithm design", "sk-1234567890abcdefghijkl", 1), useKey},
		{"bad role", approved, strings.Replace(valid, `"review"`, `"execute"`, 1), useKey},
		{"oversize", approved, valid + strings.Repeat(" ", requestLimit), useKey},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			transport := requestFunc(func(*http.Request) (*http.Response, error) {
				t.Fatal("invalid input must not reach provider")
				return nil, nil
			})
			var out, errOut bytes.Buffer
			if code := run(context.Background(), tc.args, strings.NewReader(tc.data), &out, &errOut, tc.key, transport); code != 2 || out.Len() > 0 || strings.Contains(errOut.String(), key) {
				t.Fatalf("unexpected code=%d stdout=%q stderr=%q", code, out.String(), errOut.String())
			}
		})
	}
}

func TestAdvisorCLIRejectsUntrustedOutputWithoutRetry(t *testing.T) {
	tests := []struct {
		name     string
		httpCode int
		response string
	}{
		{"redirect", 307, "private response body"},
		{"rate limit", 429, "private response body"},
		{"incomplete", 200, envelope("incomplete", `{"order":[1,2]}`)},
		{"duplicate", 200, envelope("completed", `{"order":[2,2]}`)},
		{"unlisted", 200, envelope("completed", `{"order":[2,3]}`)},
		{"extra actions", 200, envelope("completed", `{"order":[2,1],"dispatch":true}`)},
		{"duplicate key", 200, envelope("completed", `{"order":[2,1],"Order":[1,2]}`)},
		{"transport error", 0, "private response body"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			calls := 0
			transport := requestFunc(func(r *http.Request) (*http.Response, error) {
				calls++
				if tt.httpCode == 0 {
					return nil, errors.New("private response body")
				}
				return &http.Response{StatusCode: tt.httpCode, Header: http.Header{"Location": {"https://example.invalid/"}}, Body: io.NopCloser(strings.NewReader(tt.response))}, nil
			})
			var out, errOut bytes.Buffer
			if code := run(context.Background(), approved, strings.NewReader(valid), &out, &errOut, useKey, transport); code != 1 || calls != 1 || out.Len() != 0 || strings.Contains(errOut.String(), "private response body") {
				t.Fatalf("unexpected code=%d calls=%d stdout=%q stderr=%q", code, calls, out.String(), errOut.String())
			}
		})
	}
}
