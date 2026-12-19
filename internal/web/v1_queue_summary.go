// SPDX-License-Identifier: AGPL-3.0-only

package web

import (
	"errors"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/onllm-dev/onwatch/v2/internal/agents"
	"github.com/onllm-dev/onwatch/v2/internal/queue"
	"github.com/onllm-dev/onwatch/v2/internal/redact"
	"github.com/onllm-dev/onwatch/v2/internal/sounding"
)

// Summary is an opt-in response for other tools. Never include free-form
// command output, authorization flags, CLI arguments or arbitrary CLI IDs.
type jobSummary struct {
	ID           string  `json:"id,omitempty"`
	Project      string  `json:"project"`
	TaskType     string  `json:"task_type,omitempty"`
	Mode         string  `json:"mode"`
	Priority     int     `json:"priority"`
	Reserved     float64 `json:"reserved"`
	MinRemaining float64 `json:"min_remaining"`
	ResetsAt     string  `json:"resets_at,omitempty"`
	Status       string  `json:"status"`
	ReasonCode   string  `json:"reason_code,omitempty"`
}

var summaryName = regexp.MustCompile(`^[\p{L}\p{M}\p{N} ._()-]{1,80}$`)

func labelForSummary(s string) string {
	if s != "" && (!summaryName.MatchString(s) || redact.Redact(s) != s) {
		return "[hidden]"
	}
	return s
}

func summaryJob(j queue.Job, forecast sounding.Result) jobSummary {
	out := jobSummary{
		Project: labelForSummary(j.Project), TaskType: labelForSummary(j.TaskType), Mode: j.Mode,
		Priority: j.Priority, Reserved: j.Reserved, MinRemaining: j.MinRemaining, Status: j.Status,
	}
	if j.Mode != queue.ModeManual && j.Mode != queue.ModeRecommended && j.Mode != queue.ModeAuto {
		out.Mode = "unknown"
	}
	if !j.ResetsAt.IsZero() {
		out.ResetsAt = j.ResetsAt.UTC().Format(time.RFC3339Nano)
	}
	if j.Status != queue.StatusBlocked {
		return out
	}
	switch {
	case j.ResetsAt.IsZero():
		out.ReasonCode = "missing_reset"
	case strings.HasPrefix(j.Reason, "remaining "):
		out.ReasonCode = "threshold"
	case j.Reason == "this exceeds the reserved budget for the project":
		out.ReasonCode = "budget"
	case j.Reason == "higher-priority reservations leave too little of the window":
		out.ReasonCode = "capacity"
	case forecast.Reason == agents.StaleSampleReason:
		out.ReasonCode = "stale"
	default:
		out.ReasonCode = forecast.Verdict
	}
	return out
}

func queueSummary(f queue.File, forecast sounding.Result, receiptID string) map[string]any {
	const maxJobs = 40
	rows := make([]jobSummary, 0, min(len(f.Jobs), maxJobs))
	for _, j := range f.Jobs[max(0, len(f.Jobs)-maxJobs):] {
		rows = append(rows, summaryJob(j, forecast))
	}
	out := map[string]any{"jobs": rows, "total": len(f.Jobs), "idempotency_key": true, "verdict": forecast.Verdict}
	if receiptID != "" {
		for _, job := range f.Jobs {
			if job.ID == receiptID {
				receipt := summaryJob(job, forecast)
				receipt.ID = receiptID
				out["receipt"] = receipt
				break
			}
		}
	}
	return out
}

var errKeyConflict = errors.New("idempotency key already used for another reservation")

// Keep the request key on the job itself so retries survive restarts and no
// separate lock, recovery journal, user identity or session cache is required.
func (req queueAddRequest) reservation(key string) (*queue.Job, error) {
	if key != "" {
		id, err := uuid.Parse(key)
		if err != nil || id.String() != key || id.Version() != 4 || id.Variant() != uuid.RFC4122 || req.Mode != queue.ModeManual || req.Budget != 0 {
			return nil, errors.New("Idempotency-Key requires a v4 UUID and a manual reservation without a budget change")
		}
	}
	if req.Mode == "" && req.Reserved == 0 && req.TaskCost == 0 && req.Priority == 0 && req.ResetsAt == "" {
		if req.Budget == 0 {
			return nil, errors.New("a reservation or a budget is required")
		}
		return nil, nil
	}
	if req.Mode == "" {
		req.Mode = queue.ModeManual
	}
	if req.Mode != queue.ModeManual && req.Mode != queue.ModeRecommended && req.Mode != queue.ModeAuto {
		return nil, errors.New("mode must be manual, recommended, or auto")
	}
	var reset time.Time
	if req.ResetsAt != "" {
		var err error
		reset, err = time.Parse(time.RFC3339, req.ResetsAt)
		if err != nil {
			return nil, errors.New("resets_at must be RFC3339")
		}
	}
	if req.MinRemaining == 0 {
		req.MinRemaining = 0.95
	}
	j := &queue.Job{
		Project: req.Project, TaskType: req.TaskType, Mode: req.Mode, Priority: req.Priority, Reserved: req.Reserved,
		MinRemaining: req.MinRemaining, TaskCost: req.TaskCost, ResetsAt: reset, Status: queue.StatusWaiting,
	}
	if key != "" {
		j.ID = "manual-" + key
	}
	return j, nil
}

func appendReservation(f *queue.File, j queue.Job) (bool, error) {
	keyed := j.ID != ""
	if !keyed {
		j.ID = f.NextID()
	}
	for _, existing := range f.Jobs {
		if existing.ID != j.ID {
			continue
		}
		if keyed && existing.Project == j.Project && existing.Mode == j.Mode && existing.TaskType == j.TaskType &&
			existing.Priority == j.Priority && existing.Reserved == j.Reserved && existing.MinRemaining == j.MinRemaining &&
			existing.TaskCost == j.TaskCost && existing.ResetsAt.Equal(j.ResetsAt) && !existing.Authorized && len(existing.Command) == 0 {
			return false, nil
		}
		return false, errKeyConflict
	}
	f.Jobs = append(f.Jobs, j)
	return true, nil
}
