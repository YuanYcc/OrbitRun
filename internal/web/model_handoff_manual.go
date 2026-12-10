// SPDX-License-Identifier: AGPL-3.0-only
package web

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strings"

	"github.com/onllm-dev/onwatch/v2/internal/dispatchadapter"
	"github.com/onllm-dev/onwatch/v2/internal/handoff"
)

// Only within the user's authenticated local desktop application. No external
// host, executable, account registry or transfer path participates.
func (h *Handler) localManual(r *http.Request) bool {
	return h.nativeDispatchLocal(r) && r.Header.Get("Origin") == "http://"+r.Host && r.Header.Get("X-Requested-With") == "soundingline"
}
func (h *Handler) exportReviewedManual(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if r.Method != http.MethodPost {
		respondError(w, 405, "POST required")
		return
	}
	if !h.localManual(r) {
		http.NotFound(w, r)
		return
	}
	if strings.Split(r.Header.Get("Content-Type"), ";")[0] != "application/json" {
		respondError(w, 415, "application/json required")
		return
	}
	const maximum = 6 * handoff.MaxManualDocument
	data, e := io.ReadAll(http.MaxBytesReader(w, r.Body, maximum))
	var in struct {
		Source      handoff.Source `json:"source"`
		Destination handoff.Source `json:"destination"`
		Text        string         `json:"text"`
	}
	if e != nil || !dispatchadapter.UnambiguousObject(data, maximum) {
		respondError(w, 400, "invalid_manual_packet")
		return
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if dec.Decode(&in) != nil {
		respondError(w, 400, "invalid_manual_packet")
		return
	}
	if isManualClaude(in.Destination) {
		if h.store == nil {
			respondError(w, 403, "claude_manual_acknowledgment_required")
			return
		}
		preference, err := h.currentClaudeManualPreference()
		if err != nil || !preference.Enabled {
			respondError(w, 403, "claude_manual_acknowledgment_required")
			return
		}
	}
	packet, e := handoff.NewManual(in.Source, in.Destination, in.Text)
	if e != nil {
		respondError(w, 400, "invalid_or_sensitive_manual_packet")
		return
	}
	respondJSON(w, 200, packet)
}
func (h *Handler) readReviewedManual(w http.ResponseWriter, r *http.Request, b []byte) {
	if !h.localManual(r) {
		http.NotFound(w, r)
		return
	}
	packet, e := handoff.ReadManual(b)
	if e != nil {
		respondError(w, 400, "manual_packet_integrity_failed")
		return
	}
	respondJSON(w, 200, packet)
}

// This preference unlocks formatting only, never provider billing or a transfer.
// Inbound integrity checks remain possible when the Claude option is off.
func isManualClaude(destination handoff.Source) bool {
	name := strings.ToLower(strings.Join(strings.Fields(strings.ReplaceAll(destination.Provider, "-", " ")), ""))
	return name == "claude" || name == "claudecode" || name == "anthropic" || strings.HasPrefix(strings.ToLower(destination.Model), "claude-")
}
