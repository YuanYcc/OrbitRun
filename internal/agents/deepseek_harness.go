// SPDX-License-Identifier: AGPL-3.0-only

// Package agents will hold one detector file per coding agent. Nothing in
// this package is shown to users until an adapter is verified and wired
// behind the experimental flag.
package agents

// StatusPlanned means the adapter is a stub. It must not be rendered.
const StatusPlanned = "planned"

// Adapter is one agent detector. UserVisible is false until the adapter
// reads a real quota source and has a test fixture.
type Adapter struct {
	ID          string
	Name        string
	Status      string
	UserVisible bool
}

// DeepSeekHarness is a placeholder. Detection paths and the DeepSeek balance
// mapping are not implemented. See docs/agents.md.
func DeepSeekHarness() Adapter {
	return Adapter{
		ID:          "deepseek-harness",
		Name:        "DeepSeek Harness",
		Status:      StatusPlanned,
		UserVisible: false,
	}
}

// Visible is the list a user may see. Planned adapters are omitted.
func Visible() []Adapter {
	all := []Adapter{DeepSeekHarness()}
	out := make([]Adapter, 0, len(all))
	for _, a := range all {
		if a.UserVisible && a.Status != StatusPlanned {
			out = append(out, a)
		}
	}
	return out
}
