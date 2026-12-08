// SPDX-License-Identifier: AGPL-3.0-only
package web

import (
	"encoding/json"
	"io"
	"net/http"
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
