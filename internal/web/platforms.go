// SPDX-License-Identifier: AGPL-3.0-only

package web

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"

	"github.com/onllm-dev/onwatch/v2/internal/agents"
)

// Keep lifecycle and the existing poller flags in one SQLite setting. In
// particular, a crash cannot persist "trashed" without disabling polling.
type platformVisibility = map[string]map[string]bool

const workspaceKey = "_workspace"
const harnessKey = "deepseek-harness"

type platform struct {
	Key        string `json:"key"`
	Name       string `json:"name"`
	Agent      string `json:"agent,omitempty"`
	Configured bool   `json:"configured"`
	Pinned     bool   `json:"pinned"`
	Compact    bool   `json:"compact"`
	Hidden     bool   `json:"hidden"`
	Trashed    bool   `json:"trashed"`
	Polling    bool   `json:"polling"`
	Dashboard  bool   `json:"dashboard"`
}
type platformSnapshot struct {
	Platforms   []platform `json:"platforms"`
	Revision    string     `json:"revision"`
	Chosen      bool       `json:"chosen"`
	StartFailed bool       `json:"startFailed,omitempty"`
}
type platformChange struct {
	Action    string   `json:"action"`
	Provider  string   `json:"provider"`
	Providers []string `json:"providers"`
	Revision  string   `json:"revision"`
}

func (h *Handler) readVisibility() (platformVisibility, error) {
	if h.store == nil {
		return nil, errors.New("store not available")
	}
	raw, err := h.store.GetSetting("provider_visibility")
	if err != nil {
		return nil, err
	}
	v := platformVisibility{}
	if raw != "" {
		if err = json.Unmarshal([]byte(raw), &v); err != nil || v == nil {
			return nil, errors.New("invalid visibility data")
		}
	}
	return v, nil
}

func visibilityRevision(v platformVisibility) string {
	b, _ := json.Marshal(v)
	return fmt.Sprintf("%x", sha256.Sum256(b))
}

func (h *Handler) platformView(v platformVisibility) platformSnapshot {
	out := platformSnapshot{Chosen: v[workspaceKey]["chosen"], Revision: visibilityRevision(v)}
	agentKeys := map[string]agents.Spec{}
	for _, a := range agents.Supported() {
		agentKeys[a.Provider] = a
	}
	if h.config != nil {
		h.config.ReadLock()
		defer h.config.ReadUnlock()
	}
	for _, p := range append(providerCatalog(), providerCatalogItem{Key: harnessKey, Name: "DeepSeek Harness"}) {
		f := v[p.Key]
		a := agentKeys[p.Key]
		if a.Name != "" {
			p.Name = a.Name
		}
		configured := false
		if h.config != nil {
			configured, _ = h.providerConfiguredFromConfig(p.Key)
		}
		out.Platforms = append(out.Platforms, platform{Key: p.Key, Name: p.Name, Agent: a.ID, Configured: configured,
			Pinned: f["pinned"], Compact: f["compact"], Hidden: f["hidden"], Trashed: f["trashed"],
			Polling: h.providerPollingEnabled(p.Key, v), Dashboard: h.providerDashboardVisible(p.Key, v)})
	}
	return out
}

func flags(v platformVisibility, key string) map[string]bool {
	if v[key] == nil {
		v[key] = map[string]bool{}
	}
	f := v[key]
	for _, k := range []string{"dashboard", "polling"} {
		if _, ok := f[k]; !ok {
			f[k] = true
		}
	}
	return f
}

func setPlatformHidden(f map[string]bool, hide bool) {
	if hide == f["hidden"] {
		return
	}
	if hide {
		f["beforeHide"] = f["dashboard"]
		f["dashboard"] = false
		f["hidden"] = true
	} else {
		f["dashboard"] = f["beforeHide"]
		delete(f, "beforeHide")
		delete(f, "hidden")
	}
}

func applyPlatformChange(v platformVisibility, c platformChange) int {
	if c.Revision != "" && c.Revision != visibilityRevision(v) {
		return http.StatusConflict
	}
	if c.Action == "choose" {
		// First-run choices only affect the Agent list. Never opt someone
		// into a new poller, or change unrelated API integrations.
		if c.Provider != "" || c.Providers == nil {
			return http.StatusBadRequest
		}
		wanted := map[string]bool{}
		for _, a := range agents.Supported() {
			wanted[a.Provider] = false
		}
		for _, key := range c.Providers {
			if selected, ok := wanted[key]; !ok || selected {
				return http.StatusBadRequest
			}
			if v[key]["trashed"] {
				return http.StatusConflict
			}
			wanted[key] = true
		}
		for key, show := range wanted {
			if !v[key]["trashed"] {
				setPlatformHidden(flags(v, key), !show)
			}
		}
	} else {
		known := c.Provider == harnessKey
		for _, p := range providerCatalog() {
			if c.Provider == p.Key {
				known = true
				break
			}
		}
		if !known || c.Providers != nil {
			return http.StatusBadRequest
		}
		f := flags(v, c.Provider)
		if f["trashed"] != (c.Action == "restore") {
			return http.StatusConflict
		}
		switch c.Action {
		case "pin", "unpin":
			f["pinned"] = c.Action == "pin"
		case "compact", "expand":
			f["compact"] = c.Action == "compact"
		case "hide", "show":
			setPlatformHidden(f, c.Action == "hide")
		case "pause", "resume":
			if c.Provider == harnessKey {
				return http.StatusBadRequest
			}
			f["polling"] = c.Action == "resume"
		case "trash":
			f["resumePolling"], f["resumeTab"] = f["polling"], f["dashboard"]
			f["trashed"], f["polling"], f["dashboard"] = true, false, false
		case "restore":
			f["polling"], f["dashboard"] = f["resumePolling"], f["resumeTab"]
			for _, k := range []string{"resumePolling", "resumeTab", "trashed"} {
				delete(f, k)
			}
		default:
			return http.StatusBadRequest
		}
	}
	v[workspaceKey] = map[string]bool{"chosen": true}
	return 0
}

// Platforms manages display and collection, never credentials or history.
func (h *Handler) Platforms(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	var c platformChange
	switch r.Method {
	case http.MethodGet:
	case http.MethodPost:
		d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
		d.DisallowUnknownFields()
		if d.Decode(&c) != nil || d.Decode(new(any)) != io.EOF {
			respondError(w, 400, "invalid platform change")
			return
		}
		h.platformMu.Lock()
		defer h.platformMu.Unlock()
	default:
		respondError(w, 405, "GET or POST required")
		return
	}
	v, err := h.readVisibility()
	if err != nil {
		respondError(w, 500, "cannot read platform settings")
		return
	}
	if r.Method == http.MethodGet {
		respondJSON(w, 200, h.platformView(v))
		return
	}
	key := c.Provider
	before := h.providerPollingEnabled(key, v)
	if status := applyPlatformChange(v, c); status != 0 {
		respondError(w, status, "invalid or outdated platform change")
		return
	}
	if err := h.saveProviderVisibility(v); err != nil {
		respondError(w, 500, "cannot save platform settings")
		return
	}
	if h.responses != nil {
		h.responses.invalidateAll()
	}
	after := h.providerPollingEnabled(key, v)
	out := h.platformView(v)
	if h.agentManager != nil && key != "" && key != harnessKey {
		if !after && (before || c.Action == "trash") {
			h.agentManager.Stop(key)
		}
		if after && !before && h.isProviderConfigured(key) {
			// Keep the preference for startup, but never report a failed start as live.
			if err := h.agentManager.Start(key); err != nil {
				out.StartFailed = true
			}
		}
	}
	respondJSON(w, 200, out)
}

// Settings clients only own the original visibility controls. Preserve
// account-level choices and lifecycle metadata when an old tab submits.
func mergeVisibility(current, posted platformVisibility) {
	for key, entry := range posted {
		parent := current[providerKeyBase(key)]
		if key == workspaceKey || parent["trashed"] {
			continue
		}
		if current[key] == nil {
			current[key] = map[string]bool{}
		}
		for k, b := range entry {
			switch k {
			case "hidden", "pinned", "compact", "trashed", "resumePolling", "resumeTab", "beforeHide":
				continue
			case "dashboard":
				if parent["hidden"] {
					continue
				}
			}
			current[key][k] = b
		}
	}
}
