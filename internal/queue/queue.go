// Package queue holds reset-aware tasks. A job runs only when its mode says
// so. Auto mode also requires Authorized, a known future-or-due resets_at,
// and remaining quota at or above the job's minimum.
package queue

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"time"

	"github.com/onllm-dev/onwatch/v2/internal/sounding"
)

const (
	// Fractions such as 0.1 and 1 - 0.9 can differ by a few ulps.
	fractionTolerance = 1e-12
	ModeManual        = "manual"
	ModeRecommended   = "recommended"
	ModeAuto          = "auto"

	StatusWaiting = "waiting"
	StatusReady   = "ready"
	StatusRan     = "ran"
	StatusBlocked = "blocked"
	StatusRefused = "refused"
)

// Job is one queued command. MinRemaining is a fraction of the limit still
// available, so 0.95 means the window must be at least 95% free.
type Job struct {
	ID           string    `json:"id"`
	Project      string    `json:"project"`
	TaskType     string    `json:"task_type,omitempty"`
	Command      []string  `json:"command"`
	ResetsAt     time.Time `json:"resets_at"`
	Mode         string    `json:"mode"`
	Authorized   bool      `json:"authorized"`
	Priority     int       `json:"priority"`
	Reserved     float64   `json:"reserved"`
	MinRemaining float64   `json:"min_remaining"`
	TaskCost     float64   `json:"task_cost"`
	Status       string    `json:"status"`
	Reason       string    `json:"reason,omitempty"`
}

// ProjectBudget is the fraction of the window reserved for one project.
// Jobs in that project share it, higher priority first.
type ProjectBudget struct {
	Project  string  `json:"project"`
	Reserved float64 `json:"reserved"`
}

// File is the on-disk queue.
type File struct {
	Jobs    []Job           `json:"jobs"`
	Budgets []ProjectBudget `json:"budgets,omitempty"`
}

// NextID avoids collisions with user-supplied IDs and gaps in imported files.
// Call it inside Update so another writer cannot claim the ID before saving.
func (f File) NextID() string {
	used := make(map[string]bool, len(f.Jobs))
	for _, job := range f.Jobs {
		used[job.ID] = true
	}
	for n := len(f.Jobs) + 1; ; n++ {
		id := fmt.Sprintf("job-%d", n)
		if !used[id] {
			return id
		}
	}
}

// Load reads a queue file. A missing file is an empty queue.
func Load(path string) (File, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return File{}, nil
	}
	if err != nil {
		return File{}, err
	}
	var f File
	if err := json.Unmarshal(data, &f); err != nil {
		return File{}, err
	}
	return f, nil
}

// Save writes the queue.
func Save(path string, f File) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	tmp, err := os.CreateTemp(filepath.Dir(path), ".queue-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err = tmp.Write(data); err == nil {
		err = tmp.Sync()
	}
	closeErr := tmp.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(tmp.Name(), path)
}

// Decide updates job status from the forecast and the clock. It does not run
// the command. Auto mode without Authorized is refused.
func Decide(job Job, forecast sounding.Result, now time.Time) Job {
	if job.Status == StatusRan {
		return job
	}
	if job.Mode != ModeManual && job.Mode != ModeRecommended && job.Mode != ModeAuto {
		job.Status = StatusRefused
		job.Reason = "mode must be manual, recommended, or auto"
		return job
	}
	if job.ResetsAt.IsZero() {
		job.Status = StatusBlocked
		job.Reason = "resets_at is unknown"
		return job
	}
	if job.Mode == ModeAuto && !job.Authorized {
		job.Status = StatusRefused
		job.Reason = "auto mode requires explicit authorization"
		return job
	}
	if forecast.Verdict == sounding.VerdictExceeds || forecast.Verdict == sounding.VerdictUnknownLimit || forecast.Verdict == sounding.VerdictInsufficient || forecast.Verdict == sounding.VerdictUnknownReset || forecast.Verdict == sounding.VerdictUnknownScale {
		job.Status = StatusBlocked
		job.Reason = forecast.Reason
		if job.Reason == "" {
			job.Reason = forecast.Verdict
		}
		return job
	}
	if job.MinRemaining > 0 && forecast.Limit > 0 {
		remainingFrac := forecast.RemainingNow / forecast.Limit
		if remainingFrac+fractionTolerance < job.MinRemaining {
			job.Status = StatusBlocked
			job.Reason = fmt.Sprintf("remaining %.0f%% is below the %.0f%% start threshold", remainingFrac*100, job.MinRemaining*100)
			return job
		}
	}
	if now.Before(job.ResetsAt) && job.Mode != ModeManual {
		job.Status = StatusWaiting
		job.Reason = "waiting for the reset"
		return job
	}
	switch job.Mode {
	case ModeManual:
		job.Status = StatusReady
		job.Reason = "manual mode does not run the command"
	case ModeRecommended:
		job.Status = StatusReady
		job.Reason = "recommended; waiting for a person to run it"
	case ModeAuto:
		job.Status = StatusReady
		job.Reason = "authorized auto job is ready"
	}
	return job
}

// Allocate applies higher-priority reservations first. A job whose task cost
// no longer fits in what remains after higher reservations is blocked.
// Reserved and TaskCost are fractions of the same limit.
func Allocate(jobs []Job, limit float64) []Job {
	return AllocateWithBudgets(jobs, limit, nil)
}

// AllocateWithBudgets is Allocate plus a per-project cap. A nil map leaves
// project caps unset. A project with a cap cannot reserve more than that
// fraction, even when the window still has room.
func AllocateWithBudgets(jobs []Job, limit float64, budgets map[string]float64) []Job {
	out := append([]Job(nil), jobs...)
	order := make([]int, len(out))
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(a, b int) bool {
		return out[order[a]].Priority > out[order[b]].Priority
	})
	left := limit
	used := map[string]float64{}
	for _, idx := range order {
		job := out[idx]
		if job.Status == StatusRefused || job.Status == StatusBlocked || job.Status == StatusRan {
			continue
		}
		need := job.Reserved
		if job.TaskCost > need {
			need = job.TaskCost
		}
		if job.Project != "" && budgets != nil {
			if cap, ok := budgets[job.Project]; ok && used[job.Project]+need > cap+fractionTolerance {
				job.Status = StatusBlocked
				job.Reason = "this exceeds the reserved budget for the project"
				out[idx] = job
				continue
			}
		}
		if need > left+fractionTolerance {
			job.Status = StatusBlocked
			job.Reason = "higher-priority reservations leave too little of the window"
			out[idx] = job
			continue
		}
		left -= job.Reserved
		if job.Project != "" {
			used[job.Project] += job.Reserved
		}
	}
	return out
}

// Run executes a ready, authorized auto job. Other modes return the job unchanged
// and a nil error.
func Run(job Job, now time.Time) (Job, error) {
	if job.Mode != ModeAuto || !job.Authorized || job.Status != StatusReady {
		return job, nil
	}
	if job.ResetsAt.IsZero() || now.Before(job.ResetsAt) {
		job.Status = StatusWaiting
		job.Reason = "reset has not passed"
		return job, nil
	}
	if len(job.Command) == 0 {
		job.Status = StatusRefused
		job.Reason = "command is empty"
		return job, nil
	}
	cmd := exec.Command(job.Command[0], job.Command[1:]...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		job.Status = StatusBlocked
		job.Reason = fmt.Sprintf("command failed: %s", trim(string(out), err))
		return job, err
	}
	job.Status = StatusRan
	job.Reason = trim(string(out), nil)
	return job, nil
}

func trim(s string, err error) string {
	if len(s) > 200 {
		s = s[:200]
	}
	if err != nil && s == "" {
		return err.Error()
	}
	return s
}
