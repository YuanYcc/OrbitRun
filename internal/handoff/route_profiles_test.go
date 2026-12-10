// SPDX-License-Identifier: AGPL-3.0-only
package handoff

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestProfilesAreSeparateSafeAndBackwardsCompatible(t *testing.T) {
	env := map[string]string{
		"ORBITRUN_HANDOFF_COMPAT_URL": "http://localhost:8080/v1/chat/completions", "ORBITRUN_HANDOFF_COMPAT_MODELS": "legacy",
		"ORBITRUN_HANDOFF_COMPAT_PROFILES": "BAD, Home ,Remote,HOME,garbage/name,NO_KEY",
		"ORBITRUN_HANDOFF_COMPAT_HOME_URL": "http://127.0.0.1:9999/chat/completions", "ORBITRUN_HANDOFF_COMPAT_HOME_MODELS": "local:v1,local:v1,../bad",
		"ORBITRUN_HANDOFF_COMPAT_REMOTE_URL": "https://example.invalid/v1/chat/completions", "ORBITRUN_HANDOFF_COMPAT_REMOTE_MODELS": "remote", "ORBITRUN_HANDOFF_COMPAT_REMOTE_API_KEY": "fixture-for-remote",
		"ORBITRUN_HANDOFF_COMPAT_BAD_URL": "http://example.invalid/chat/completions", "ORBITRUN_HANDOFF_COMPAT_BAD_MODELS": "bad", "ORBITRUN_HANDOFF_COMPAT_BAD_API_KEY": "irrelevant",
		"ORBITRUN_HANDOFF_COMPAT_NO_KEY_URL": "https://example.invalid/chat/completions", "ORBITRUN_HANDOFF_COMPAT_NO_KEY_MODELS": "bad",
	}
	routes := Routes(func(k string) string { return env[k] })
	if len(routes) != 3 || routes[0].ID != "OpenAI-compatible" || routes[1].ID != "Compatible: HOME" || routes[2].ID != "Compatible: REMOTE" {
		t.Fatalf("unexpected destinations: %v", publicIDs(routes))
	}
	if len(routes[1].Models) != 1 || routes[1].Models[0] != "local:v1" || routes[1].key != "" || routes[2].key != "fixture-for-remote" {
		t.Fatal("incorrect profile model or key scoping")
	}
	visible, _ := json.Marshal(routes)
	for _, hidden := range []string{"9999", "example.invalid", "fixture-for-remote"} {
		if strings.Contains(string(visible), hidden) {
			t.Fatal("private route config leaked")
		}
	}
}
func publicIDs(routes []Route) []string {
	var ids []string
	for _, r := range routes {
		ids = append(ids, r.ID)
	}
	return ids
}
