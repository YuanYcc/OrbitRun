//go:build !windows

package api

import (
	"encoding/json"
	"testing"
	"time"
)

func TestParseMiniMaxTimestamp_MoreBranches(t *testing.T) {
	rfc := "2026-03-09T10:11:12Z"
	ms := int64(1773051072000)
	tests := []struct {
		name    string
		input   any
		wantNil bool
	}{
		{name: "rfc3339 string", input: rfc},
		{name: "trimmed rfc3339", input: "  \n\t" + rfc + "\r "},
		{name: "int64", input: ms},
		{name: "int", input: int(ms)},
		{name: "json number", input: json.Number("1773051072000")},
		{name: "invalid json number", input: json.Number("bad"), wantNil: true},
		{name: "invalid string", input: "bad-value", wantNil: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := parseMiniMaxTimestamp(tc.input)
			if tc.wantNil {
				if got != nil {
					t.Fatalf("parseMiniMaxTimestamp(%v) = %v, want nil", tc.input, got)
				}
				return
			}
			if got == nil {
				t.Fatalf("parseMiniMaxTimestamp(%v) returned nil", tc.input)
			}
			if got.Location() != time.UTC {
				t.Fatalf("timestamp location = %v, want UTC", got.Location())
			}
		})
	}
}
