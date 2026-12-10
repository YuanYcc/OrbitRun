// SPDX-License-Identifier: AGPL-3.0-only
package web

import (
	"encoding/json"
	"io"
	"mime"
	"net/http"
	"sync"
)

// Keep the acknowledgment confined to the displayed manual path. A change to
// unrelated release/build metadata does not change this scope or reset a tip.
const (
	claudeManualSettingKey  = "desktop_claude_manual_handoff"
	claudeManualRiskVersion = "1"
)

type claudeManualPreference struct {
	Enabled     bool   `json:"enabled"`
	SuppressTip bool   `json:"suppressTip"`
	RiskVersion string `json:"riskVersion"`
}

// Serializes the read/check/write used when enabling vs just changing a tip.
// The local DB retains the preference independently across desktop launches.
var claudeManualPreferenceMu sync.Mutex

func (h *Handler) currentClaudeManualPreference() (claudeManualPreference, error) {
	off := claudeManualPreference{RiskVersion: claudeManualRiskVersion}
	raw, err := h.store.GetSetting(claudeManualSettingKey)
	if err != nil || raw == "" {
		return off, err
	}
	var saved claudeManualPreference
	if json.Unmarshal([]byte(raw), &saved) != nil || !saved.Enabled || saved.RiskVersion != claudeManualRiskVersion {
		return off, nil
	}
	return saved, nil
}

// DesktopClaudeManual changes a local UI preference only, not authorization
// for dispatch, API sends, payment, credential access or launching a CLI.
func (h *Handler) DesktopClaudeManual(w http.ResponseWriter, r *http.Request) {
	if !h.nativeDispatchLocal(r) || h.store == nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	if r.Method != http.MethodGet && r.Method != http.MethodPut {
		w.Header().Set("Allow", "GET, PUT")
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	var input struct {
		Enabled      *bool  `json:"enabled"`
		SuppressTip  *bool  `json:"suppressTip"`
		Acknowledged bool   `json:"acknowledged"`
		RiskVersion  string `json:"riskVersion"`
	}
	if r.Method == http.MethodPut {
		content, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if err != nil || content != "application/json" || r.Header.Get("Origin") != "http://"+r.Host ||
			r.Header.Get("X-Requested-With") != "OrbitRun-Claude-Manual" {
			respondError(w, http.StatusForbidden, "claude_manual_same_origin_required")
			return
		}
		d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 256))
		d.DisallowUnknownFields()
		if d.Decode(&input) != nil || d.Decode(new(any)) != io.EOF || input.Enabled == nil || input.SuppressTip == nil ||
			input.RiskVersion != claudeManualRiskVersion {
			respondError(w, http.StatusBadRequest, "claude_manual_current_acknowledgment_required")
			return
		}
		claudeManualPreferenceMu.Lock()
		defer claudeManualPreferenceMu.Unlock()
	}
	state, err := h.currentClaudeManualPreference()
	if err != nil {
		respondError(w, http.StatusServiceUnavailable, "claude_manual_preference_unavailable")
		return
	}
	if r.Method == http.MethodPut {
		if *input.Enabled && !state.Enabled && (!input.Acknowledged || *input.SuppressTip) {
			// Suppression is a separate choice after first enabling. It cannot
			// substitute for acknowledgement or itself switch the feature on.
			respondError(w, http.StatusBadRequest, "claude_manual_current_acknowledgment_required")
			return
		}
		state.Enabled = *input.Enabled
		state.SuppressTip = state.Enabled && *input.SuppressTip
		val := ""
		if state.Enabled {
			raw, _ := json.Marshal(state) // only scalar fields
			val = string(raw)
		}
		if err := h.store.SetSetting(claudeManualSettingKey, val); err != nil {
			respondError(w, http.StatusServiceUnavailable, "claude_manual_preference_unavailable")
			return
		}
	}
	respondJSON(w, http.StatusOK, state)
}
