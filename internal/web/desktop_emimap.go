// SPDX-License-Identifier: AGPL-3.0-only

package web

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"sync"

	"github.com/onllm-dev/onwatch/v2/internal/continuation/localstore"
	"github.com/onllm-dev/onwatch/v2/internal/store"
)

const (
	emimapFile       = "emimap-link.json"
	emimapPermission = "desktop_emimap_allow_v1"
)

// Only the boolean preference survives a restart. The random port and key
// describe this listener, never a bearer credential for the dashboard.
type desktopEMIMAP struct {
	mu        sync.RWMutex
	root      *os.Root
	dir       string
	port      int
	published os.FileInfo
	digest    [sha256.Size]byte
	key       []byte

	replayMu sync.Mutex
	seen     map[string]int64
}

func newDesktopEMIMAP(db *store.Store, port int) *desktopEMIMAP {
	path := db.Path()
	if !filepath.IsAbs(path) || filepath.Base(path) != "orbitrun.db" {
		return nil
	}
	link := &desktopEMIMAP{port: port}
	root, dir, err := localstore.OpenDir(filepath.Dir(path))
	if err != nil {
		return link
	}
	link.root, link.dir = root, dir
	allowed, err := db.GetSetting(emimapPermission)
	if err != nil || link.publish(allowed == "1") != nil {
		link.close()
	}
	return link
}

// The profile directory was checked for ownership and permissions. Create a
// new file with an explicit private Windows ACL or POSIX 0600, then replace
// the manifest atomically. An interrupted write can never truncate a live key.
func (link *desktopEMIMAP) publish(enabled bool) error {
	var key []byte
	if enabled {
		key = make([]byte, 32)
		rand.Read(key)
	}
	manifest := struct {
		Version int    `json:"version"`
		Port    int    `json:"port"`
		Key     string `json:"key,omitempty"`
	}{1, link.port, hex.EncodeToString(key)}
	body, err := json.Marshal(manifest)
	if err != nil {
		return err
	}
	tmp := ".emimap-" + rand.Text()
	if err := localstore.CreatePrivateFile(filepath.Join(link.dir, tmp)); err != nil {
		return err
	}
	defer link.root.Remove(tmp)
	file, err := link.root.OpenFile(tmp, os.O_WRONLY, 0)
	if err != nil {
		return err
	}
	_, err = file.Write(body)
	if err == nil {
		err = file.Sync()
	}
	info, statErr := file.Stat()
	if err = errors.Join(err, statErr, file.Close()); err != nil {
		return err
	}
	if err = link.root.Rename(tmp, emimapFile); err != nil {
		return err
	}
	link.key, link.published, link.digest = key, info, sha256.Sum256(body)
	link.seen = make(map[string]int64)
	return nil
}

// An old listener must not unlink somebody else's replacement. A file ID
// can be reused immediately after unlink, so verify the published bytes too.
func (link *desktopEMIMAP) ownsManifest() bool {
	if link.published == nil {
		return false
	}
	current, err := link.root.Lstat(emimapFile)
	if err != nil || !current.Mode().IsRegular() || !os.SameFile(current, link.published) || current.Size() != link.published.Size() {
		return false
	}
	file, err := link.root.Open(emimapFile)
	if err != nil {
		return false
	}
	defer file.Close()
	raw, err := io.ReadAll(io.LimitReader(file, link.published.Size()+1))
	return err == nil && sha256.Sum256(raw) == link.digest
}

func (link *desktopEMIMAP) unpublish() {
	if link.ownsManifest() {
		link.root.Remove(emimapFile)
	}
	link.published = nil
	clear(link.key)
	link.key = nil
	link.seen = nil
}

func (link *desktopEMIMAP) close() {
	link.mu.Lock()
	defer link.mu.Unlock()
	link.unpublish()
	if link.root != nil {
		link.root.Close()
		link.root = nil
	}
}

func (link *desktopEMIMAP) enabled() (bool, bool) {
	link.mu.RLock()
	defer link.mu.RUnlock()
	return len(link.key) > 0, link.published != nil
}

func (link *desktopEMIMAP) set(db *store.Store, enabled bool) error {
	link.mu.Lock()
	defer link.mu.Unlock()
	if link.root == nil {
		return os.ErrPermission
	}
	if enabled && len(link.key) > 0 {
		return nil
	}
	if !enabled {
		// Revoke in memory even if the profile or database has become unwritable.
		clear(link.key)
		link.key = nil
		err := db.SetSetting(emimapPermission, "0")
		if e := link.publish(false); e != nil {
			link.unpublish()
			return e
		}
		return err
	}
	if err := link.publish(true); err != nil {
		return err
	}
	if err := db.SetSetting(emimapPermission, "1"); err != nil {
		if link.publish(false) != nil {
			link.unpublish()
		}
		return err
	}
	return nil
}

func emimapJSON(r *http.Request) bool {
	content, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	return err == nil && content == "application/json" && len(r.Header.Values("Content-Type")) == 1
}

// DesktopEMIMAP is exclusively for the signed-in desktop window. The narrow
// app-to-app protocol cannot read or grant this permission.
func (h *Handler) DesktopEMIMAP(w http.ResponseWriter, r *http.Request) {
	if !h.nativeDispatchLocal(r) || h.emimap == nil || r.URL.RawQuery != "" {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	cookie, err := r.Cookie(sessionCookieName)
	if err != nil || h.sessions == nil || !h.sessions.ValidateToken(cookie.Value) {
		respondError(w, 401, "desktop_session_required")
		return
	}
	switch r.Method {
	case http.MethodGet:
	case http.MethodPut:
		if !emimapJSON(r) || len(r.Header.Values("Origin")) != 1 || r.Header.Get("Origin") != "http://"+r.Host ||
			len(r.Header.Values("X-Requested-With")) != 1 || r.Header.Get("X-Requested-With") != "OrbitRun-EMIMAP" {
			respondError(w, 403, "same_origin_required")
			return
		}
		var enabled bool
		fields := map[string]any{"enabled": &enabled}
		if !emimapFields(http.MaxBytesReader(w, r.Body, 256), fields) || len(fields) != 0 {
			respondError(w, 400, "invalid_permission")
			return
		}
		if err := h.emimap.set(h.store, enabled); err != nil {
			respondError(w, 503, "permission_unavailable")
			return
		}
	default:
		w.Header().Set("Allow", "GET, PUT")
		w.WriteHeader(405)
		return
	}
	enabled, available := h.emimap.enabled()
	respondJSON(w, 200, map[string]bool{"enabled": enabled, "available": available, "queue": h.experimental()})
}
