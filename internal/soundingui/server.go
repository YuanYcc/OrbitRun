// Package soundingui serves the task-fit page and the appearance controls.
// The page labels its built-in series as an example. A fit is computed only
// from the JSON the caller posts.
package soundingui

import (
	"embed"
	"encoding/json"
	"net/http"
	"time"

	"github.com/onllm-dev/onwatch/v2/internal/sounding"
)

//go:embed page.html
var files embed.FS

// Handler serves the page at / and the fit API at /api/fit.
func Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		page, err := files.ReadFile("page.html")
		if err != nil {
			http.Error(w, "page unavailable", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write(page)
	})
	mux.HandleFunc("/api/fit", fit)
	return mux
}

type fitRequest struct {
	TaskCost       float64       `json:"task_cost"`
	ResetAt        string        `json:"reset_at"`
	Samples        []sampleInput `json:"samples"`
	LabeledExample bool          `json:"labeled_example"`
}

type sampleInput struct {
	At    string  `json:"at"`
	Used  float64 `json:"used"`
	Limit float64 `json:"limit"`
}

type fitResponse struct {
	sounding.Result
	LabeledExample bool   `json:"labeled_example"`
	Source         string `json:"source"`
}

func fit(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST required", http.StatusMethodNotAllowed)
		return
	}
	var req fitRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
		writeResult(w, http.StatusBadRequest, fitResponse{Result: sounding.Result{Verdict: sounding.VerdictInsufficient, Reason: "the request body is not a fit payload"}, Source: "request"})
		return
	}
	samples := make([]sounding.Sample, 0, len(req.Samples))
	for _, s := range req.Samples {
		at, err := time.Parse(time.RFC3339, s.At)
		if err != nil {
			writeResult(w, http.StatusBadRequest, fitResponse{Result: sounding.Result{Verdict: sounding.VerdictInsufficient, Reason: "a sample time is not RFC3339"}, Source: "request"})
			return
		}
		samples = append(samples, sounding.Sample{At: at, Used: s.Used, Limit: s.Limit})
	}
	var reset time.Time
	if req.ResetAt != "" {
		parsed, err := time.Parse(time.RFC3339, req.ResetAt)
		if err != nil {
			writeResult(w, http.StatusBadRequest, fitResponse{Result: sounding.Result{Verdict: sounding.VerdictUnknownReset, Reason: "reset_at is not RFC3339"}, Source: "request"})
			return
		}
		reset = parsed
	}
	result := sounding.Fit(samples, req.TaskCost, time.Now().UTC(), reset)
	source := "posted_samples"
	if req.LabeledExample {
		source = "example_series"
	}
	writeResult(w, http.StatusOK, fitResponse{Result: result, LabeledExample: req.LabeledExample, Source: source})
}

func writeResult(w http.ResponseWriter, status int, body fitResponse) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}
