// SPDX-License-Identifier: AGPL-3.0-only

package web

import (
	"net/http"
	"os"
	"os/exec"
	"time"

	"github.com/onllm-dev/onwatch/v2/internal/agents"
)

// Agents is the monitor of coding agents that already have a quota tracker.
func (h *Handler) Agents(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		respondError(w, http.StatusMethodNotAllowed, "GET required")
		return
	}
	taskCost, ok := readTaskCost(w, r)
	if !ok {
		return
	}
	home, _ := os.UserHomeDir()
	var reader agents.Reader
	if h.store != nil {
		reader = agents.StoreReader{DB: h.store, Context: r.Context()}
	}
	rows, err := agents.Monitor(home, os.Getenv, func(name string) bool {
		_, err := exec.LookPath(name)
		return err == nil
	}, reader, taskCost, time.Now().UTC())
	if err != nil {
		respondError(w, http.StatusInternalServerError, "agent monitor failed")
		return
	}
	if r.URL.Query().Get("view") == "summary" {
		for i := range rows {
			rows[i].Evidence = ""
		}
	}
	w.Header().Set("Cache-Control", "private, no-store")
	respondJSON(w, http.StatusOK, map[string]any{"agents": rows})
}
