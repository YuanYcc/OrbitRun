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
	vis := h.providerVisibilityMap()
	prefs := h.dshPreferences()
	var managed any
	var walletPath string
	var override bool
	if !vis[harnessKey]["trashed"] && h.desktopUI && h.dshManager != nil {
		managed, walletPath, override = h.dshManager.View()
	}
	env := func(key string) string {
		if key == "ORBITRUN_DSH_WALLET_FILE" && override {
			return walletPath
		}
		if prefs.Read {
			if key == "ORBITRUN_DSH_READ_LOCAL" {
				return "1"
			}
			if key == "ORBITRUN_DSH_HOME" && prefs.Home != "" {
				return prefs.Home
			}
		}
		return os.Getenv(key)
	}
	rows, err := agents.MonitorSelected(home, env, func(name string) bool {
		_, err := exec.LookPath(name)
		return err == nil
	}, reader, taskCost, time.Now().UTC(), func(key string) bool { return !vis[key]["trashed"] })
	if err != nil {
		respondError(w, http.StatusInternalServerError, "agent monitor failed")
		return
	}
	if r.URL.Query().Get("view") == "summary" {
		for i := range rows {
			rows[i].Evidence = ""
			rows[i].AccountWallet, rows[i].APIWallet, rows[i].LocalUsage, rows[i].Installation = nil, nil, nil, nil
			rows[i].AccountWalletState, rows[i].AccountStatus = "", ""
		}
	}
	w.Header().Set("Cache-Control", "private, no-store")
	result := map[string]any{"agents": rows}
	if r.URL.Query().Get("view") != "summary" {
		result["dsh_connection"] = managed
	}
	respondJSON(w, http.StatusOK, result)
}
