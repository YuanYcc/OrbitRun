// SPDX-License-Identifier: AGPL-3.0-only
package web

import (
	"encoding/json"
	"io"
	"net/http"
	"regexp"
)

type uiAppearance struct {
	Mode           string  `json:"mode"`
	Accent         string  `json:"accent"`
	Background     string  `json:"background"`
	BackgroundMode string  `json:"backgroundMode"`
	Glass          float64 `json:"glass"`
	Blur           float64 `json:"blur"`
	Font           float64 `json:"font"`
	Density        float64 `json:"density"`
	Radius         float64 `json:"radius"`
	Motion         string  `json:"motion"`
	Perf           string  `json:"perf"`
}

const uiAppearanceKey = "desktop_ui_appearance"

var appearanceHex = regexp.MustCompile("^#[a-fA-F0-9]{6}$")

func (a uiAppearance) valid() bool {
	mode := func(s string) bool { return s == "system" || s == "light" || s == "dark" }
	hex := func(s string) bool { return s == "" || appearanceHex.MatchString(s) }
	between := func(v, min, max float64) bool { return v >= min && v <= max }
	return mode(a.Mode) && (a.BackgroundMode == "" || mode(a.BackgroundMode)) &&
		hex(a.Accent) && hex(a.Background) && between(a.Glass, 40, 100) && between(a.Blur, 0, 24) &&
		between(a.Font, 88, 124) && between(a.Density, .8, 1.25) && between(a.Radius, 0, 1.8) &&
		(a.Motion == "on" || a.Motion == "off") && (a.Perf == "off" || a.Perf == "low")
}

func (h *Handler) desktopAppearance() string {
	if !h.desktopUI || h.store == nil {
		return ""
	}
	raw, err := h.store.GetSetting(uiAppearanceKey)
	var a uiAppearance
	if err != nil || json.Unmarshal([]byte(raw), &a) != nil || !a.valid() {
		return ""
	}
	return raw
}

func (h *Handler) DesktopAppearance(w http.ResponseWriter, r *http.Request) {
	if !h.desktopUI || h.store == nil {
		http.NotFound(w, r)
		return
	}
	if r.Method != http.MethodPut {
		w.Header().Set("Allow", "PUT")
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	var a uiAppearance
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024))
	d.DisallowUnknownFields()
	if d.Decode(&a) != nil || !a.valid() || d.Decode(new(any)) != io.EOF {
		respondJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid UI appearance"})
		return
	}
	raw, err := json.Marshal(a)
	if err != nil || h.store.SetSetting(uiAppearanceKey, string(raw)) != nil {
		respondJSON(w, http.StatusInternalServerError, map[string]string{"error": "could not save UI appearance"})
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
