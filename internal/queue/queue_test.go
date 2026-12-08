package queue

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/onllm-dev/onwatch/v2/internal/sounding"
)

func forecastFits() sounding.Result {
	return sounding.Result{
		Verdict:      sounding.VerdictFits,
		Limit:        1,
		RemainingNow: 0.97,
		Reason:       "fits",
		R2:           0.9,
		UsedSamples:  8,
	}
}

func TestAutoWithoutAuthorizationIsRefused(t *testing.T) {
	job := Decide(Job{Mode: ModeAuto, ResetsAt: time.Now().Add(-time.Minute), MinRemaining: 0.95}, forecastFits(), time.Now())
	if job.Status != StatusRefused {
		t.Fatalf("status %s (%s)", job.Status, job.Reason)
	}
}

func TestLargeTaskWaitsForNinetyFivePercent(t *testing.T) {
	now := time.Now()
	fit := forecastFits()
	fit.RemainingNow = 0.80
	job := Decide(Job{Mode: ModeManual, ResetsAt: now.Add(-time.Minute), MinRemaining: 0.95}, fit, now)
	if job.Status != StatusBlocked {
		t.Fatalf("status %s (%s)", job.Status, job.Reason)
	}
	fit.RemainingNow = 0.96
	job = Decide(Job{Mode: ModeRecommended, ResetsAt: now.Add(-time.Minute), MinRemaining: 0.95}, fit, now)
	if job.Status != StatusReady {
		t.Fatalf("recommended status %s (%s)", job.Status, job.Reason)
	}
}

func TestUnknownResetDoesNotRun(t *testing.T) {
	job := Decide(Job{Mode: ModeAuto, Authorized: true, MinRemaining: 0}, sounding.Result{Verdict: sounding.VerdictUnknownReset, Reason: "no reset"}, time.Now())
	if job.Status != StatusBlocked {
		t.Fatalf("status %s", job.Status)
	}
}

func TestAllocateGivesPriorityTheReservation(t *testing.T) {
	jobs := Allocate([]Job{
		{ID: "low", Priority: 1, Reserved: 0.2, TaskCost: 0.5, Status: StatusReady},
		{ID: "high", Priority: 10, Reserved: 0.6, TaskCost: 0.3, Status: StatusReady},
	}, 1)
	byID := map[string]Job{}
	for _, job := range jobs {
		byID[job.ID] = job
	}
	if byID["high"].Status != StatusReady {
		t.Fatalf("high %+v", byID["high"])
	}
	if byID["low"].Status != StatusBlocked {
		t.Fatalf("low should be blocked, %+v", byID["low"])
	}
}

func TestProjectBudgetCapsReservations(t *testing.T) {
	jobs := AllocateWithBudgets([]Job{
		{ID: "first", Project: "api", Priority: 10, Reserved: 0.2, Status: StatusReady},
		{ID: "second", Project: "api", Priority: 1, Reserved: 0.2, Status: StatusReady},
		{ID: "other", Project: "web", Priority: 5, Reserved: 0.2, Status: StatusReady},
	}, 1, map[string]float64{"api": 0.3})
	byID := map[string]Job{}
	for _, job := range jobs {
		byID[job.ID] = job
	}
	if byID["first"].Status != StatusReady || byID["other"].Status != StatusReady {
		t.Fatalf("first %+v other %+v", byID["first"], byID["other"])
	}
	if byID["second"].Status != StatusBlocked || byID["second"].Reason == "" {
		t.Fatalf("second %+v", byID["second"])
	}
}

func TestAuthorizedAutoRunsAfterReset(t *testing.T) {
	dir := t.TempDir()
	marker := filepath.Join(dir, "ran")
	job, err := Run(Job{
		Mode:       ModeAuto,
		Authorized: true,
		Status:     StatusReady,
		ResetsAt:   time.Now().Add(-time.Second),
		Command:    []string{"touch", marker},
	}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if job.Status != StatusRan {
		t.Fatalf("status %s %s", job.Status, job.Reason)
	}
	if _, err := os.Stat(marker); err != nil {
		t.Fatal(err)
	}
}

func TestManualDoesNotRun(t *testing.T) {
	job, err := Run(Job{Mode: ModeManual, Status: StatusReady, Command: []string{"false"}, ResetsAt: time.Now().Add(-time.Second)}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if job.Status != StatusReady {
		t.Fatalf("manual status changed to %s", job.Status)
	}
}

func TestQueueFileRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "queue.json")
	in := File{Jobs: []Job{{ID: "a", Mode: ModeManual, Project: "soundingline"}}}
	if err := Save(path, in); err != nil {
		t.Fatal(err)
	}
	out, err := Load(path)
	if err != nil || len(out.Jobs) != 1 || out.Jobs[0].Project != "soundingline" {
		t.Fatalf("%+v err %v", out, err)
	}
}
