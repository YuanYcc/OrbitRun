// SPDX-License-Identifier: AGPL-3.0-only

package main

import (
	"path/filepath"
	"testing"

	"github.com/onllm-dev/onwatch/v2/internal/queue"
)

func TestQueueCLIProtectsIdentifiersAndFractions(t *testing.T) {
	path := filepath.Join(t.TempDir(), "queue.json")
	add := func(args ...string) error {
		return runQueue(append([]string{"add", "--project", "Manual", "--reset", "2030-01-01T00:00:00Z", "--file", path}, args...))
	}
	if err := add("--id", "job-2"); err != nil {
		t.Fatal(err)
	}
	if err := add(); err != nil {
		t.Errorf("generated name collided: %v", err)
	}
	if err := add("--id", "job-2"); err == nil {
		t.Error("accepted duplicate ID")
	}
	for _, value := range []string{"-0.1", "1.2", "NaN", "Inf"} {
		if err := add("--reserved", value); err == nil {
			t.Errorf("accepted reservation %s", value)
		}
	}
	for _, value := range []string{"-1", "NaN", "Inf"} {
		if err := runQueue([]string{"decide", "--file", path, "--limit", value}); err == nil {
			t.Errorf("accepted capacity %s", value)
		}
	}
	f, err := queue.Load(path)
	if err != nil || len(f.Jobs) != 2 || f.Jobs[0].ID == f.Jobs[1].ID {
		t.Fatalf("jobs %+v err %v", f.Jobs, err)
	}
}
