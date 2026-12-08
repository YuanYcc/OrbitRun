// SPDX-License-Identifier: AGPL-3.0-only
package web

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/onllm-dev/onwatch/v2/internal/agents"
)

const dshPrefsKey = "orbitrun_dsh_monitor_v1"

type dshPrefs struct {
	Read bool   `json:"read"`
	Home string `json:"home"`
}

func (h *Handler) dshPreferences() dshPrefs {
	if !h.desktopUI || h.store == nil {
		return dshPrefs{}
	}
	raw, err := h.store.GetSetting(dshPrefsKey)
	var prefs dshPrefs
	if err == nil && len(raw) < 4600 {
		_ = json.Unmarshal([]byte(raw), &prefs)
	}
	return prefs
}
func (h *Handler) WalletPreferences(w http.ResponseWriter, r *http.Request) {
	if !h.desktopUI || h.store == nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	now := time.Now().UTC()
	if r.Method == http.MethodGet {
		home, _ := os.UserHomeDir()
		respondJSON(w, http.StatusOK, map[string]any{
			"dsh": h.dshPreferences(), "detected": agents.DetectDSH(home, os.Getenv, nil) != "",
			"minimax": (agents.StoreReader{DB: h.store}).Wallet("minimax", now),
		})
		return
	}
	if r.Method != http.MethodPut {
		w.Header().Set("Allow", "GET, PUT")
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	var in struct {
		Action   string    `json:"action"`
		DSH      *dshPrefs `json:"dsh,omitempty"`
		Amount   string    `json:"amount,omitempty"`
		Currency string    `json:"currency,omitempty"`
	}
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4600))
	d.DisallowUnknownFields()
	if d.Decode(&in) != nil || d.Decode(new(any)) != io.EOF {
		respondError(w, http.StatusBadRequest, "invalid input")
		return
	}
	var err error
	switch in.Action {
	case "dsh":
		if in.DSH == nil {
			respondError(w, http.StatusBadRequest, "invalid DSH settings")
			return
		}
		in.DSH.Home = strings.TrimSpace(in.DSH.Home)
		if in.DSH.Read && in.DSH.Home != "" && agents.SessionHome("", in.DSH.Home, true, nil) == "" {
			respondJSON(w, http.StatusBadRequest, map[string]string{"code": "invalid_home"})
			return
		}
		if !in.DSH.Read {
			in.DSH.Home = ""
		}
		b, _ := json.Marshal(in.DSH)
		err = h.store.SetSetting(dshPrefsKey, string(b))
	case "minimax":
		amount := agents.Money(strings.TrimSpace(in.Amount))
		if amount == nil || (in.Currency != "CNY" && in.Currency != "USD") {
			respondJSON(w, http.StatusBadRequest, map[string]string{"code": "invalid_amount"})
			return
		}
		err = agents.WriteWallet(h.store, "minimax", agents.Wallet{Source: "manual", ObservedAt: now, Amounts: []agents.WalletAmount{{Currency: in.Currency, Cash: amount}}})
	case "clear_minimax":
		err = h.store.SetSetting(agents.WalletKey("minimax"), "")
	default:
		respondError(w, http.StatusBadRequest, "invalid action")
		return
	}
	if err != nil {
		respondError(w, http.StatusInternalServerError, "could not save settings")
		return
	}
	respondJSON(w, http.StatusOK, map[string]bool{"ok": true})
}
