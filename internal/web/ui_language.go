// SPDX-License-Identifier: AGPL-3.0-only
package web

import (
	"encoding/json"
	"io"
	"math"
	"net/http"
	"regexp"
	"time"
)

func validUILanguage(v string) bool {
	switch v {
	case "auto", "en", "zh-CN", "zh-TW", "ja":
		return true
	default:
		return false
	}
}

func (h *Handler) desktopLanguage() string {
	if !h.desktopUI || h.store == nil {
		return ""
	}
	value, err := h.store.GetSetting("desktop_ui_language")
	if err != nil || !validUILanguage(value) {
		return ""
	}
	return value
}

func (h *Handler) DesktopLanguage(w http.ResponseWriter, r *http.Request) {
	if !h.desktopUI || h.store == nil {
		http.NotFound(w, r)
		return
	}
	if r.Method != http.MethodPut {
		w.Header().Set("Allow", "PUT")
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	var in struct{ Language string }
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 256))
	d.DisallowUnknownFields()
	if d.Decode(&in) != nil || !validUILanguage(in.Language) || d.Decode(new(any)) != io.EOF {
		respondJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid UI language"})
		return
	}
	if err := h.store.SetSetting("desktop_ui_language", in.Language); err != nil {
		respondJSON(w, http.StatusInternalServerError, map[string]string{"error": "could not save UI language"})
		return
	}
	respondJSON(w, http.StatusOK, map[string]string{"language": in.Language})
}

func (h *Handler) DesktopAgentPrimary(w http.ResponseWriter, r *http.Request) {
	if !h.desktopUI || h.store == nil {
		http.NotFound(w, r)
		return
	}
	if r.Method != http.MethodPut {
		w.Header().Set("Allow", "PUT")
		w.WriteHeader(405)
		return
	}
	var in struct{ Primary string }
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 256))
	dec.DisallowUnknownFields()
	if dec.Decode(&in) != nil || dec.Decode(new(any)) != io.EOF || (in.Primary != "wallet" && in.Primary != "quota") {
		respondError(w, 400, "invalid primary field")
		return
	}
	if h.store.SetSetting("desktop_agent_primary", in.Primary) != nil {
		respondError(w, 500, "could not save preference")
		return
	}
	w.WriteHeader(204)
}

// Store display-only preferences, never imported amounts, credentials or task content.
type agentLayout struct {
	Order    []string `json:"order"`
	Currency string   `json:"currency"`
	Rate     float64  `json:"rate"`
	Day      string   `json:"day"`
}

var layoutID = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,96}$`)

func (h *Handler) DesktopAgentLayout(w http.ResponseWriter, r *http.Request) {
	if !h.desktopUI || h.store == nil {
		http.NotFound(w, r)
		return
	}
	if r.Method != http.MethodPut {
		w.Header().Set("Allow", "PUT")
		w.WriteHeader(405)
		return
	}
	var v agentLayout
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192))
	d.DisallowUnknownFields()
	if d.Decode(&v) != nil || d.Decode(new(any)) != io.EOF || len(v.Order) > 100 || (v.Currency != "CNY" && v.Currency != "USD" && v.Currency != "original") || math.IsNaN(v.Rate) || v.Rate < 0 || v.Rate > 1000 {
		respondError(w, 400, "invalid display preference")
		return
	}
	if v.Day != "" {
		if _, e := time.Parse("2006-01-02", v.Day); e != nil {
			respondError(w, 400, "invalid rate date")
			return
		}
	}
	seen := map[string]bool{}
	for _, id := range v.Order {
		if !layoutID.MatchString(id) || seen[id] {
			respondError(w, 400, "invalid agent order")
			return
		}
		seen[id] = true
	}
	b, _ := json.Marshal(v)
	if h.store.SetSetting("desktop_agent_layout", string(b)) != nil {
		respondError(w, 500, "could not save preference")
		return
	}
	w.WriteHeader(204)
}
