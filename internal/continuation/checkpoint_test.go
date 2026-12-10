// SPDX-License-Identifier: AGPL-3.0-only
package continuation

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/onllm-dev/onwatch/v2/internal/handoff"
)

func TestCheckpointCanonicalReviewedScope(t *testing.T) {
	s := Example(time.Now())
	s.Goal = "Review backend.\r\nKeep user-approved scope."
	p, e := sourceInput(s)
	if e != nil {
		t.Fatal(e)
	}
	var raw map[string]json.RawMessage
	if e = json.Unmarshal(p, &raw); e != nil || len(raw) != 2 || raw["goal"] == nil || raw["steps"] == nil {
		t.Fatal("not exactly goal and steps")
	}
	for _, x := range []string{s.Source.Account, s.Destination.Account, s.Workspace, s.ExpectedResultSHA256, "ExpiresAt", "backend-ready"} {
		if bytes.Contains(p, []byte(x)) {
			t.Fatalf("scope leaked: %q", x)
		}
	}
	if _, _, e = makeEnvelope(s, []string{"native-session-injection"}); e == nil {
		t.Fatal("unapproved identifier accepted")
	}
	if _, _, e = makeEnvelope(s, []string{fixtureStep, fixtureStep}); e == nil {
		t.Fatal("duplicate id accepted")
	}
	data, d, e := makeEnvelope(s, []string{fixtureStep})
	if e != nil {
		t.Fatal(e)
	}
	env, e := ExtractEnvelope(data)
	if e != nil || env.SHA256 != d || env.Checkpoint.Source != s.Source.label() || env.Checkpoint.Destination != s.Destination.label() {
		t.Fatalf("wrong envelope %+v %v", env, e)
	}
	if env.Checkpoint.Steps[0].Status != "completed" || env.Checkpoint.Steps[1].Status != "pending" || strings.ContainsRune(env.Checkpoint.Goal, '\r') {
		t.Fatal("wrong statuses or normalization")
	}
	ordered, d2, e := makeEnvelope(s, []string{s.Steps[1].ID, s.Steps[0].ID})
	if e != nil {
		t.Fatal(e)
	}
	direct, d3, e := makeEnvelope(s, []string{s.Steps[0].ID, s.Steps[1].ID})
	if e != nil || d2 != d3 || !bytes.Equal(ordered, direct) {
		t.Fatal("order not canonical")
	}
	for _, corrupt := range [][]byte{
		bytes.Replace(data, []byte("Fixture-B"), []byte("Fixture-C"), 1),
		bytes.Replace(data, []byte("pending"), []byte("completed"), 1),
		append(append([]byte(nil), data...), '\n'),
		append(append([]byte(nil), data...), []byte("{}")...),
		bytes.Replace(data, []byte(`"goal":`), []byte(`"goal":"dup","Goal":`), 1),
		bytes.Replace(data, []byte(`"kind":`), []byte(`"nativeSession":"not-approved","kind":`), 1),
	} {
		if _, e = ExtractEnvelope(corrupt); e == nil {
			t.Fatal("ambiguous or tampered bytes accepted")
		}
	}
	env.Checkpoint.Steps[0].Status = "model says done"
	env.SHA256 = hash(env.Checkpoint)
	forged, _ := json.Marshal(env)
	if _, e = ExtractEnvelope(forged); e == nil {
		t.Fatal("valid checksum must not allow an unsupported status")
	}
	for _, format := range []string{"json", "text", "markdown"} {
		output, e := renderEnvelope(data, format)
		if e != nil {
			t.Fatal(e)
		}
		switch format {
		case "json":
			if !bytes.Equal(data, output) {
				t.Fatal("JSON output differs from validated envelope")
			}
		case "text":
			if !bytes.Contains(output, []byte("completed")) || !bytes.Contains(output, []byte("pending")) || bytes.Contains(output, []byte("SHA-256")) || bytes.Contains(output, []byte(s.Destination.Model)) {
				t.Fatal("text omits statuses or claims nonexistent check")
			}
		case "markdown":
			manual, e := handoff.ReadManual(output)
			if e != nil || manual.Digest == d || manual.Destination != s.Destination.label() || !strings.Contains(manual.Text, "[completed]") {
				t.Fatal("markdown lacks independent checked document", e)
			}
		}
	}
}

func TestCheckpointAllowsMaximumReviewedEscapeExpansion(t *testing.T) {
	s := Example(time.Now())
	s.Goal = strings.Repeat("&", 2048)
	s.Steps = nil
	for i := range 32 {
		s.Steps = append(s.Steps, Step{ID: fmt.Sprintf("s%d", i), Text: strings.Repeat("<", 512)})
	}
	p, err := sourceInput(s)
	if err != nil || len(p) > maxCheckpoint {
		t.Fatal("valid reviewed source plan exceeded the wire limit", err)
	}
	packet, _, err := makeEnvelope(s, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = ExtractEnvelope(packet); err != nil {
		t.Fatal(err)
	}
}
