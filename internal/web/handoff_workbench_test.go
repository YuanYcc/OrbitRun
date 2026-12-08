// SPDX-License-Identifier: AGPL-3.0-only

package web

import (
	"os"
	"strings"
	"testing"
)

func TestHandoffWorkbenchAvailableWithoutExperimentalMode(t *testing.T) {
	dashboard, err := os.ReadFile("templates/dashboard.html")
	if err != nil {
		t.Fatal(err)
	}
	layout, err := os.ReadFile("templates/layout.html")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`id="handoff-workbench"`, `id="handoff-preview" readonly`, `id="handoff-copy" type="button" disabled`} {
		if !strings.Contains(string(dashboard), want) {
			t.Errorf("missing %s", want)
		}
	}
	for _, want := range []string{`{{if ne .Title "Login"}}<div class="appearance-dialog"`, `>Liquid Glass</button>`, `static/handoff.js`} {
		if !strings.Contains(string(layout), want) {
			t.Errorf("missing %s", want)
		}
	}
}
