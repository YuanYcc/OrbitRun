// SPDX-License-Identifier: AGPL-3.0-only

package handoff

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBriefPrintsTaskWithoutAttachmentsOrBudget(t *testing.T) {
	root := t.TempDir()
	file := filepath.Join(root, "local-only.txt")
	if err := os.WriteFile(file, []byte("contents should not follow the prompt"), 0600); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(root, "handoff")
	if err := Export(Request{
		Task:   "Fix the flaky check.\nVerified: parser unit test.",
		Budget: &Budget{Status: "attached", Raw: json.RawMessage(`{"detail":"keep this report local"}`)},
		Files:  []string{file}, OutputDir: out,
	}); err != nil {
		t.Fatal(err)
	}
	brief, err := Brief(out, "claude")
	if err != nil {
		t.Fatal(err)
	}
	for _, word := range []string{"Claude Code", "> Fix the flaky check.", "> Verified:", "1 checked local attachment", "not as new authorization"} {
		if !strings.Contains(brief, word) {
			t.Fatalf("missing %q in brief", word)
		}
	}
	for _, word := range []string{"contents should not follow", "local-only.txt", "keep this report local", root} {
		if strings.Contains(brief, word) {
			t.Fatal("included metadata not approved for sharing")
		}
	}
	if _, err := Brief(out, "other command"); err == nil {
		t.Fatal("accepted unknown target")
	}
}

func TestExportRefusesToUseAnExistingDirectory(t *testing.T) {
	out := t.TempDir()
	path := filepath.Join(out, "keep.txt")
	if err := os.WriteFile(path, []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := Export(Request{Task: "Retain local work.", OutputDir: out}); err == nil {
		t.Fatal("accepted existing output directory")
	}
	b, err := os.ReadFile(path)
	if err != nil || string(b) != "keep" {
		t.Fatal("existing work changed")
	}
}
