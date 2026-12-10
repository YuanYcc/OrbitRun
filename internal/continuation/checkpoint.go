// SPDX-License-Identifier: AGPL-3.0-only
package continuation

import (
	"bytes"
	"encoding/json"
	"strings"

	"github.com/onllm-dev/onwatch/v2/internal/handoff"
)

const checkpointVersion = "orbitrun.continuation.checkpoint.v1"

// Room for worst-case JSON escaping of the validated goal and 32 steps.
const maxCheckpoint = 128 << 10

type sourcePlan struct {
	Goal  string `json:"goal"`
	Steps []Step `json:"steps"`
}

func sourceInput(s Spec) ([]byte, error) {
	if err := s.validate(); err != nil {
		return nil, err
	}
	return json.Marshal(sourcePlan{normalizeGoal(s.Goal), append([]Step(nil), s.Steps...)})
}
func normalizeGoal(s string) string { return strings.ReplaceAll(s, "\r\n", "\n") }

type CheckpointStep struct {
	ID     string `json:"id"`
	Text   string `json:"text"`
	Status string `json:"status"`
}
type Checkpoint struct {
	Kind        string           `json:"kind"`
	Source      handoff.Source   `json:"source"`
	Destination handoff.Source   `json:"destination"`
	Goal        string           `json:"goal"`
	Steps       []CheckpointStep `json:"steps"`
}
type Envelope struct {
	Checkpoint Checkpoint `json:"checkpoint"`
	SHA256     string     `json:"sha256"`
}

func makeEnvelope(s Spec, completed []string) ([]byte, string, error) {
	if err := s.validate(); err != nil {
		return nil, "", err
	}
	if len(completed) > len(s.Steps) {
		return nil, "", ErrInput
	}
	seen := map[string]bool{}
	for _, id := range completed {
		if !slug.MatchString(id) || seen[id] {
			return nil, "", ErrInput
		}
		seen[id] = true
	}
	out := Checkpoint{Kind: checkpointVersion, Source: s.Source.label(), Destination: s.Destination.label(), Goal: normalizeGoal(s.Goal), Steps: make([]CheckpointStep, 0, len(s.Steps))}
	for _, step := range s.Steps {
		status := "pending"
		if seen[step.ID] {
			status = "completed"
			delete(seen, step.ID)
		}
		out.Steps = append(out.Steps, CheckpointStep{step.ID, step.Text, status})
	}
	if len(seen) != 0 {
		return nil, "", ErrInput
	}
	digest := hash(out)
	enc, err := json.Marshal(Envelope{Checkpoint: out, SHA256: digest})
	if err != nil || len(enc) > maxCheckpoint {
		return nil, "", ErrInput
	}
	return enc, digest, nil
}

// ExtractEnvelope accepts exactly the selected schema's canonical bytes; an
// unkeyed digest detects tampering, not identity, consent, or provider delivery.
func ExtractEnvelope(encoded []byte) (Envelope, error) {
	var env Envelope
	if !canonicalDecode(encoded, &env) || !hex64.MatchString(env.SHA256) || hash(env.Checkpoint) != env.SHA256 {
		return Envelope{}, ErrInput
	}
	c := env.Checkpoint
	if c.Kind != checkpointVersion || !exactLabel(c.Source) || !exactLabel(c.Destination) || c.Source.Provider == c.Destination.Provider || !validSourcePlan(sourcePlan{Goal: c.Goal, Steps: plainSteps(c.Steps)}, c.Source, c.Destination) {
		return Envelope{}, ErrInput
	}
	for _, s := range c.Steps {
		if s.Status != "pending" && s.Status != "completed" {
			return Envelope{}, ErrInput
		}
	}
	return env, nil
}

func plainSteps(rows []CheckpointStep) []Step {
	out := make([]Step, 0, len(rows))
	for _, row := range rows {
		out = append(out, Step{ID: row.ID, Text: row.Text})
	}
	return out
}

func exactLabel(l handoff.Source) bool {
	if !slug.MatchString(l.Provider) || !slug.MatchString(l.Model) {
		return false
	}
	_, e := handoff.NewManual(l, l, "check label")
	return e == nil
}

func canonicalDecode(data []byte, dst any) bool {
	if len(data) == 0 || len(data) > maxCheckpoint || json.Unmarshal(data, dst) != nil {
		return false
	}
	expected, err := json.Marshal(dst)
	return err == nil && bytes.Equal(data, expected)
}

func validSourcePlan(p sourcePlan, from, to handoff.Source) bool {
	if len(p.Goal) > 2048 || normalizeGoal(p.Goal) != p.Goal || len(p.Steps) < 1 || len(p.Steps) > 32 {
		return false
	}
	if _, err := handoff.NewManual(from, to, p.Goal); err != nil {
		return false
	}
	seen := map[string]bool{}
	for _, step := range p.Steps {
		if !slug.MatchString(step.ID) || seen[step.ID] || len(step.Text) > 512 || strings.ContainsAny(step.Text, "\r\n\t") {
			return false
		}
		if _, err := handoff.NewManual(from, to, step.Text); err != nil {
			return false
		}
		seen[step.ID] = true
	}
	return true
}

// The text format contains only reviewed task text and status. Markdown adds
// the explicit source/destination labels and independent manual-file checksum.
func renderEnvelope(encoded []byte, format string) ([]byte, error) {
	env, err := ExtractEnvelope(encoded)
	if err != nil {
		return nil, err
	}
	if format == "json" {
		return bytes.Clone(encoded), nil
	}
	c := env.Checkpoint
	var b strings.Builder
	b.WriteString("Goal:\n" + c.Goal + "\n\nChecklist:\n")
	for _, step := range c.Steps {
		b.WriteString("- [" + step.Status + "] " + step.ID + ": " + step.Text + "\n")
	}
	switch format {
	case "text":
		return []byte(b.String()), nil
	case "markdown":
		p, e := handoff.NewManual(c.Source, c.Destination, b.String())
		if e != nil {
			return nil, e
		}
		return []byte(p.Document), nil
	default:
		return nil, ErrInput
	}
}
