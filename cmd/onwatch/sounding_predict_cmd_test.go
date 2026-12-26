// SPDX-License-Identifier: AGPL-3.0-only
package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/onllm-dev/onwatch/v2/internal/quotapredict"
)

func TestSoundingPredictCLIHistory(t *testing.T) {
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	key := quotapredict.Key{Platform: "codex", Account: "local-alias", Model: "exact-model", TaskType: "tests", Window: "five_hour"}
	history := make([]quotapredict.Sample, 0, 11)
	for i := 0; i < 11; i++ {
		at := start.Add(time.Duration(i) * 24 * time.Hour)
		before, after := 20, 30+i
		history = append(history, quotapredict.Sample{Key: key, StartedAt: at, FinishedAt: at.Add(time.Hour), BeforeResetAt: at.Add(5 * time.Hour), AfterResetAt: at.Add(5 * time.Hour), BeforeUsedBPS: &before, AfterUsedBPS: &after, Attribution: "isolated_task"})
	}
	doc, err := json.Marshal(history)
	if err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(t.TempDir(), "history.json")
	if err = os.WriteFile(p, doc, 0600); err != nil {
		t.Fatal(err)
	}
	args := []string{"--history", p, "--platform", key.Platform, "--account", key.Account, "--model", key.Model, "--task-type", key.TaskType, "--window", key.Window, "--as-of", start.Add(10 * 24 * time.Hour).Format(time.RFC3339)}
	out := new(bytes.Buffer)
	if err := runSoundingPredict(args, out, start.Add(12*24*time.Hour)); err != nil {
		t.Fatal(err)
	}
	var f quotapredict.Result
	if err := json.Unmarshal(out.Bytes(), &f); err != nil {
		t.Fatal(err)
	}
	if !f.Available || f.Samples != 10 || f.P90BPS == nil || *f.P90BPS != 18 || f.Holdout.Scored != 0 || f.ValidationState != "unvalidated" {
		t.Fatalf("%s", out)
	}
	// Unrecognized keys, trailing JSON, and invalid top-level shapes fail rather
	// than silently predicting from a partly understood file.
	for _, bad := range []string{`[{"platform":"codex","api_key":"not-a-real-key"}]`, `[] {}`, `null`} {
		if err = os.WriteFile(p, []byte(bad), 0600); err != nil {
			t.Fatal(err)
		}
		if err := runSoundingPredict(args, out, start.Add(12*24*time.Hour)); err == nil {
			t.Fatalf("accepted invalid input %s", bad)
		}
	}
}
