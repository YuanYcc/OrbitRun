// SPDX-License-Identifier: AGPL-3.0-only
package web

import "net/http"

// Legacy URLs are tombstones. Neither handler reads old rules, request data,
// tokens, provider configuration, nor credentials, for any experimental setting.
func (h *Handler) AutoRule(w http.ResponseWriter, _ *http.Request)  { retiredHandoff(w) }
func (h *Handler) AutoEvent(w http.ResponseWriter, _ *http.Request) { retiredHandoff(w) }

func retiredHandoff(w http.ResponseWriter) {
	w.Header().Set("Cache-Control", "no-store")
	respondError(w, http.StatusGone, "legacy_automatic_handoff_retired")
}
