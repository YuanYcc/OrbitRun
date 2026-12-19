// SPDX-License-Identifier: AGPL-3.0-only
package web

import (
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
)

func (h *Handler) DSHWalletConnection(w http.ResponseWriter, r *http.Request) {
	if !h.desktopUI || h.dshManager == nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	if r.Method != "POST" {
		w.Header().Set("Allow", "POST")
		w.WriteHeader(405)
		return
	}
	origin := r.Header.Get("Origin")
	if origin != "" {
		u, e := url.Parse(origin)
		if e != nil || u.Scheme != "http" || u.Host != r.Host || u.User != nil {
			http.Error(w, "origin rejected", 403)
			return
		}
	}
	if r.Header.Get("X-Requested-With") != "soundingline" || r.Header.Get("Sec-Fetch-Site") == "cross-site" || !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
		http.Error(w, "local action required", 403)
		return
	}
	var in struct {
		Action  string `json:"action"`
		Consent bool   `json:"use_current_dsh_account"`
	}
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 192))
	d.DisallowUnknownFields()
	if d.Decode(&in) != nil || d.Decode(new(any)) != io.EOF {
		respondError(w, 400, "Invalid wallet action")
		return
	}
	switch {
	case in.Action == "detect" && !in.Consent:
		respondJSON(w, 200, h.dshManager.Detect())
	case in.Action == "connect" && in.Consent:
		respondJSON(w, 200, h.dshManager.Connect())
	case in.Action == "disconnect" && !in.Consent:
		respondJSON(w, 200, h.dshManager.Disconnect())
	default:
		respondError(w, 400, "Explicit connect or disconnect required")
	}
}
