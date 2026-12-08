// Package sounding predicts whether a task fits in a quota window from local
// history. It fits an ordinary least-squares line. It does not call a model
// provider and it never invents a limit, a reset time, or a sample.
package sounding

import (
	"fmt"
	"math"
	"sort"
	"time"
)

const (
	// MinSamples is the smallest series that can support a line.
	MinSamples = 4

	VerdictFits         = "fits"
	VerdictTight        = "tight"
	VerdictExceeds      = "exceeds"
	VerdictInsufficient = "insufficient_data"
	VerdictUnknownLimit = "unknown_limit"
	VerdictUnknownReset = "unknown_reset"
	VerdictUnknownScale = "unknown_scale"

	MethodOLS = "ordinary_least_squares"
)

// Sample is one local observation. Used and Limit share a unit. A non-positive
// Limit means this observation did not carry a limit.
type Sample struct {
	At    time.Time
	Used  float64
	Limit float64
}

// Result is the forecast. Numeric fields are omitted from the meaning of the
// verdict when Verdict is an unknown or insufficient state: callers must read
// Verdict and Reason before the numbers.
type Result struct {
	Verdict              string  `json:"verdict"`
	Reason               string  `json:"reason"`
	Method               string  `json:"method"`
	SampleCount          int     `json:"sample_count"`
	UsedSamples          int     `json:"used_samples"`
	Limit                float64 `json:"limit,omitempty"`
	TaskCost             float64 `json:"task_cost,omitempty"`
	SlopePerHour         float64 `json:"slope_per_hour,omitempty"`
	R2                   float64 `json:"r2,omitempty"`
	ResidualStdDev       float64 `json:"residual_std_dev,omitempty"`
	PredictedUsedAtReset float64 `json:"predicted_used_at_reset,omitempty"`
	RemainingNow         float64 `json:"remaining_now,omitempty"`
	HeadroomAtReset      float64 `json:"headroom_at_reset,omitempty"`
	ResetKnown           bool    `json:"reset_known"`
	Scale                string  `json:"scale,omitempty"`
	TaskType             string  `json:"task_type,omitempty"`
	Confidence           string  `json:"confidence,omitempty"`
}

// TaskTypes are the labels a forecast can be tagged with. An empty type is
// unspecified. Anything else is rejected rather than stored as a free-form guess.
var TaskTypes = []string{"bugfix", "ui", "refactor", "audit", "tests", "build"}

// Annotate tags a result and sets confidence from the sample count and R².
// Confidence is "none" when the verdict is not a numeric forecast.
func Annotate(r Result, taskType string) (Result, error) {
	if taskType != "" && !knownTaskType(taskType) {
		return r, fmt.Errorf("unknown task type %q", taskType)
	}
	r.TaskType = taskType
	r.Confidence = confidenceOf(r)
	return r, nil
}

func knownTaskType(t string) bool {
	for _, name := range TaskTypes {
		if name == t {
			return true
		}
	}
	return false
}

func confidenceOf(r Result) string {
	switch r.Verdict {
	case VerdictFits, VerdictTight, VerdictExceeds:
	default:
		return "none"
	}
	n := r.UsedSamples
	switch {
	case n >= 8 && r.R2 >= 0.7:
		return "high"
	case n >= 4 && r.R2 >= 0.4:
		return "medium"
	default:
		return "low"
	}
}

// Fit predicts usage at resetAt from samples and compares it with taskCost.
// now is the decision time. taskCost is in the same unit as Sample.Used.
func Fit(samples []Sample, taskCost float64, now, resetAt time.Time) Result {
	out := Result{
		Method:      MethodOLS,
		SampleCount: len(samples),
		TaskCost:    taskCost,
		ResetKnown:  !resetAt.IsZero(),
	}
	if taskCost < 0 || math.IsNaN(taskCost) || math.IsInf(taskCost, 0) {
		out.Verdict = VerdictInsufficient
		out.Reason = "task cost must be a finite non-negative number"
		return out
	}
	clean := make([]Sample, 0, len(samples))
	for _, s := range samples {
		if s.At.IsZero() || math.IsNaN(s.Used) || math.IsInf(s.Used, 0) || s.Used < 0 {
			continue
		}
		clean = append(clean, s)
	}
	sort.Slice(clean, func(i, j int) bool { return clean[i].At.Before(clean[j].At) })
	if len(clean) < MinSamples {
		out.Verdict = VerdictInsufficient
		out.Reason = "fewer than 4 usable local samples"
		out.UsedSamples = len(clean)
		return out
	}

	scale, scaled, divisor, errReason := normalizeScale(clean)
	if errReason != "" {
		out.Verdict = VerdictUnknownScale
		out.Reason = errReason
		out.UsedSamples = len(clean)
		return out
	}
	out.Scale = scale
	taskCost = taskCost / divisor

	limit, ok := consistentLimit(scaled)
	if !ok {
		out.Verdict = VerdictUnknownLimit
		out.Reason = "samples do not share one positive limit"
		out.UsedSamples = len(scaled)
		return out
	}
	out.Limit = limit

	window := afterLastReset(scaled, limit)
	out.UsedSamples = len(window)
	if len(window) < MinSamples {
		out.Verdict = VerdictInsufficient
		out.Reason = "a usage drop split the series and fewer than 4 samples remain in the current window"
		return out
	}
	if window[len(window)-1].At.Sub(window[0].At) <= 0 {
		out.Verdict = VerdictInsufficient
		out.Reason = "samples in the current window share one timestamp"
		return out
	}

	slope, intercept, r2, resid := leastSquares(window)
	out.SlopePerHour = slope
	out.R2 = r2
	out.ResidualStdDev = resid
	last := window[len(window)-1]
	out.RemainingNow = limit - last.Used
	if out.RemainingNow < 0 {
		out.RemainingNow = 0
	}

	if slope < -1e-6 {
		out.Verdict = VerdictInsufficient
		out.Reason = "usage fell across the current window, so a linear burn model does not apply"
		return out
	}
	if resetAt.IsZero() {
		out.Verdict = VerdictUnknownReset
		out.Reason = "no reset time was supplied, so the task cannot be judged against the window"
		return out
	}
	if !resetAt.After(now) {
		out.Verdict = VerdictUnknownReset
		out.Reason = "the reset time is not in the future, so this series does not prove the next window"
		return out
	}

	hours := resetAt.Sub(window[0].At).Hours()
	predicted := intercept + slope*hours
	if predicted < last.Used {
		// A non-negative slope from the first point can still sit below the
		// latest sample when the line is a poor fit. Do not predict a drop.
		predicted = last.Used
	}
	out.PredictedUsedAtReset = predicted
	headroom := limit - predicted
	out.HeadroomAtReset = headroom
	margin := 1.96 * resid
	need := taskCost

	switch {
	case predicted+need > limit:
		out.Verdict = VerdictExceeds
		out.Reason = "the projected usage at reset plus this task exceeds the limit"
	case predicted+need+margin > limit || (need > 0 && headroom < need*1.25):
		out.Verdict = VerdictTight
		out.Reason = "the task fits only inside the residual band, or with little headroom"
	default:
		out.Verdict = VerdictFits
		out.Reason = "projected usage at reset plus this task stays under the limit"
	}
	return out
}

func normalizeScale(samples []Sample) (string, []Sample, float64, string) {
	max := 0.0
	for _, s := range samples {
		if s.Used > max {
			max = s.Used
		}
		if s.Limit > max {
			max = s.Limit
		}
	}
	out := make([]Sample, len(samples))
	copy(out, samples)
	if max > 1.5 {
		for i := range out {
			out[i].Used = out[i].Used / 100
			if out[i].Limit > 0 {
				out[i].Limit = out[i].Limit / 100
			}
		}
		return "percent_0_100", out, 100, ""
	}
	return "fraction_0_1", out, 1, ""
}

func consistentLimit(samples []Sample) (float64, bool) {
	limit := 0.0
	for _, s := range samples {
		if s.Limit <= 0 {
			continue
		}
		if limit == 0 {
			limit = s.Limit
			continue
		}
		if math.Abs(s.Limit-limit)/limit > 0.01 {
			return 0, false
		}
	}
	if limit <= 0 {
		return 0, false
	}
	return limit, true
}

// afterLastReset keeps the samples after the last sharp drop. A drop of more
// than 20% of the limit is treated as a window reset, not as negative burn.
func afterLastReset(samples []Sample, limit float64) []Sample {
	cut := 0
	for i := 1; i < len(samples); i++ {
		if samples[i-1].Used-samples[i].Used > 0.20*limit {
			cut = i
		}
	}
	return samples[cut:]
}

func leastSquares(samples []Sample) (slope, intercept, r2, residStd float64) {
	n := float64(len(samples))
	t0 := samples[0].At
	var sumX, sumY, sumXX, sumXY float64
	ys := make([]float64, len(samples))
	xs := make([]float64, len(samples))
	for i, s := range samples {
		x := s.At.Sub(t0).Hours()
		y := s.Used
		xs[i] = x
		ys[i] = y
		sumX += x
		sumY += y
		sumXX += x * x
		sumXY += x * y
	}
	den := n*sumXX - sumX*sumX
	if den == 0 {
		mean := sumY / n
		return 0, mean, 1, 0
	}
	slope = (n*sumXY - sumX*sumY) / den
	intercept = (sumY - slope*sumX) / n

	var ssTot, ssRes float64
	mean := sumY / n
	for i := range samples {
		pred := intercept + slope*xs[i]
		d := ys[i] - pred
		ssRes += d * d
		t := ys[i] - mean
		ssTot += t * t
	}
	if ssTot == 0 {
		r2 = 1
	} else {
		r2 = 1 - ssRes/ssTot
	}
	if len(samples) > 2 {
		residStd = math.Sqrt(ssRes / float64(len(samples)-2))
	}
	return slope, intercept, r2, residStd
}
