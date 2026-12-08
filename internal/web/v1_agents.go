// SPDX-License-Identifier: AGPL-3.0-only

package web

import (
	"net/http"
	"os"
	"os/exec"
	"strconv"
	"time"

	"github.com/onllm-dev/onwatch/v2/internal/agents"
)

// Agents is the monitor of coding agents that already have a quota tracker.
func (h *Handler) Agents(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		respondError(w, http.StatusMethodNotAllowed, "GET required")
		return
	}
	var taskCost *float64
	if raw := r.URL.Query().Get("task_cost"); raw != "" {
		v, err := strconv.ParseFloat(raw, 64)
		if err != nil {
			respondError(w, http.StatusBadRequest, "task_cost must be a number")
			return
		}
		taskCost = &v
	}
	home, _ := os.UserHomeDir()
	var reader agents.Reader
	if h.store != nil {
		reader = agents.StoreReader{DB: h.store}
	}
	rows, err := agents.Monitor(home, os.Getenv, func(name string) bool {
		_, err := exec.LookPath(name)
		return err == nil
	}, reader, taskCost, time.Now().UTC())
	if err != nil {
		respondError(w, http.StatusInternalServerError, "agent monitor failed")
		return
	}
	respondJSON(w, http.StatusOK, map[string]any{"agents": rows})
}
