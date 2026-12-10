// SPDX-License-Identifier: AGPL-3.0-only
package web

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"strings"

	"github.com/onllm-dev/onwatch/v2/internal/agents"
	_ "golang.org/x/image/webp"
)

type portraitChoice struct {
	Mode  string `json:"mode"`
	Image string `json:"image,omitempty"`
}

func validPortrait(p portraitChoice) bool {
	switch p.Mode {
	case "off", "preset":
		return p.Image == ""
	case "custom":
		if len(p.Image) > 240000 {
			return false
		}
		meta, data, ok := strings.Cut(p.Image, ",")
		if !ok || (meta != "data:image/webp;base64" && meta != "data:image/png;base64" && meta != "data:image/jpeg;base64") {
			return false
		}
		raw, err := base64.StdEncoding.DecodeString(data)
		if err != nil {
			return false
		}
		c, kind, err := image.DecodeConfig(bytes.NewReader(raw))
		return err == nil && meta == "data:image/"+kind+";base64" &&
			c.Width > 0 && c.Width <= 192 && c.Height > 0 && c.Height <= 192
	}
	return false
}

func (h *Handler) Portraits(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if h.store == nil {
		respondError(w, http.StatusServiceUnavailable, "portrait storage unavailable")
		return
	}
	switch r.Method {
	case http.MethodGet:
		result := map[string]portraitChoice{}
		for _, a := range agents.Supported() {
			var p portraitChoice
			raw, err := h.store.GetSetting("orbitrun_portrait_" + a.ID)
			if err == nil && json.Unmarshal([]byte(raw), &p) == nil && validPortrait(p) && p.Mode != "off" {
				result[a.ID] = p
			}
		}
		respondJSON(w, http.StatusOK, result)
	case http.MethodPut:
		key := r.URL.Query().Get("agent")
		known := false
		for _, a := range agents.Supported() {
			if a.ID == key {
				known = true
				break
			}
		}
		var p portraitChoice
		body := json.NewDecoder(http.MaxBytesReader(w, r.Body, 240128))
		body.DisallowUnknownFields()
		if !known || body.Decode(&p) != nil || body.Decode(new(any)) != io.EOF || !validPortrait(p) {
			respondError(w, http.StatusBadRequest, "invalid agent portrait")
			return
		}
		payload, _ := json.Marshal(p)
		if h.store.SetSetting("orbitrun_portrait_"+key, string(payload)) != nil {
			respondError(w, http.StatusInternalServerError, "could not save portrait")
			return
		}
		respondJSON(w, http.StatusOK, p)
	default:
		w.Header().Set("Allow", "GET, PUT")
		respondError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}
