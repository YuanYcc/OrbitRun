// SPDX-License-Identifier: AGPL-3.0-only

package queue

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestQueueUpdateCancellationAndRollback(t *testing.T) {
	path := filepath.Join(t.TempDir(), "jobs.json")
	original := File{Jobs: []Job{{ID: "original", Mode: ModeManual}}}
	if err := Save(path, original); err != nil {
		t.Fatal(err)
	}
	errAborted := errors.New("cancel write")
	_, err := Update(t.Context(), path, func(f *File) (bool, error) {
		f.Jobs[0].ID = "edited"
		ctx, cancel := context.WithTimeout(t.Context(), 20*time.Millisecond)
		defer cancel()
		_, inner := Update(ctx, path, func(f *File) (bool, error) { t.Fatal("lock lost"); return false, nil })
		if !errors.Is(inner, context.DeadlineExceeded) {
			t.Errorf("nested update %v", inner)
		}
		return true, errAborted
	})
	if !errors.Is(err, errAborted) {
		t.Fatal(err)
	}
	loaded, err := Load(path)
	if err != nil || len(loaded.Jobs) != 1 || loaded.Jobs[0].ID != "original" {
		t.Fatalf("rollback failed %v %v", loaded, err)
	}
	if err := os.WriteFile(path, []byte("corrupt input"), 0600); err != nil {
		t.Fatal(err)
	}
	_, err = Update(t.Context(), path, func(f *File) (bool, error) { t.Fatal("invalid file was accepted"); return true, nil })
	if err == nil {
		t.Fatal("expected read error")
	}
	if data, _ := os.ReadFile(path); string(data) != "corrupt input" {
		t.Fatal("corrupt file was replaced")
	}
}

func TestQueueAllocationPreservesHistoryAndPrecision(t *testing.T) {
	ran := Job{ID: "completed", Mode: ModeManual, Status: StatusRan, Reason: "historic output"}
	if got := Decide(ran, forecastFits(), time.Now()); got.Status != StatusRan || got.Reason != ran.Reason {
		t.Errorf("ran job was reclassified %+v", got)
	}
	jobs := AllocateWithBudgets([]Job{{Project: "one", Reserved: 0.1, Status: StatusReady}, {Project: "one", Reserved: 0.2, Status: StatusReady}}, 0.3, map[string]float64{"one": 0.3})
	if jobs[1].Status != StatusReady {
		t.Error("rounding error blocked a valid reservation")
	}
}

func TestQueueThresholdRounding(t *testing.T) {
	now := time.Now()
	job := Job{Mode: ModeManual, MinRemaining: 0.1, ResetsAt: now.Add(time.Hour)}
	fit := forecastFits()
	used := 0.9
	fit.RemainingNow = 1 - used
	if got := Decide(job, fit, now); got.Status != StatusReady {
		t.Errorf("rounding blocked valid threshold: %s", got.Reason)
	}
	fit.RemainingNow -= 0.001
	if got := Decide(job, fit, now); got.Status != StatusBlocked {
		t.Error("under threshold")
	}
}
