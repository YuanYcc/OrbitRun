// SPDX-License-Identifier: AGPL-3.0-only
package web

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"time"

	"github.com/klauspost/compress/zstd"
	"github.com/onllm-dev/onwatch/v2/internal/handoff"
)

var dshLogName = regexp.MustCompile(`^session(?:\.v([1-9][0-9]*))?\.jsonl(?:\.zstd)?$`)

type localDSHSession struct {
	ID         string    `json:"id"`
	Updated    time.Time `json:"updated"`
	file       string
	generation int
}

func dshSessions(root *os.Root) []localDSHSession {
	byDir := map[string]localDSHSession{}
	visits := 0
	_ = fs.WalkDir(root.FS(), ".", func(p string, d fs.DirEntry, err error) error {
		visits++
		if visits > 4500 {
			return fs.SkipAll
		}
		if err != nil || d.IsDir() || !d.Type().IsRegular() {
			return nil
		}
		match := dshLogName.FindStringSubmatch(path.Base(p))
		if len(match) == 0 {
			return nil
		}
		metadata, e := d.Info()
		if e != nil || metadata.Size() > handoff.MaxArchive {
			return nil
		}
		dir := path.Dir(p)
		id := sha256.Sum256([]byte(dir))
		generation, _ := strconv.Atoi(match[1])
		previous, ok := byDir[dir]
		if !ok || generation > previous.generation || (generation == previous.generation && metadata.ModTime().After(previous.Updated)) {
			byDir[dir] = localDSHSession{ID: hex.EncodeToString(id[:16]), Updated: metadata.ModTime().UTC(), file: p, generation: generation}
		}
		return nil
	})
	result := make([]localDSHSession, 0, len(byDir))
	for _, entry := range byDir {
		result = append(result, entry)
	}
	sort.Slice(result, func(i, j int) bool {
		if result[i].Updated.Equal(result[j].Updated) {
			return result[i].ID < result[j].ID
		}
		return result[i].Updated.After(result[j].Updated)
	})
	if len(result) > 40 {
		result = result[:40]
	}
	return result
}
func readDSHLocal(root *os.Root, rel string) (handoff.Conversation, error) {
	f, err := root.Open(rel)
	if err != nil {
		return handoff.Conversation{}, err
	}
	defer f.Close()
	var reader io.Reader = f
	if filepath.Ext(rel) == ".zstd" {
		d, err := zstd.NewReader(f, zstd.WithDecoderMaxMemory(20<<20))
		if err != nil {
			return handoff.Conversation{}, err
		}
		defer d.Close()
		reader = d
	}
	raw, err := io.ReadAll(io.LimitReader(reader, handoff.MaxArchive+1))
	if err != nil || len(raw) > handoff.MaxArchive {
		return handoff.Conversation{}, errors.New("DSH log unreadable")
	}
	return handoff.ReadSource(raw)
}
func (h *Handler) HandoffLocalDSH(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if r.Method != http.MethodGet && r.Method != http.MethodPost {
		respondError(w, 405, "GET or POST required")
		return
	}
	home := os.Getenv("ORBITRUN_DSH_HOME")
	var entries []localDSHSession
	var dir *os.Root
	if filepath.IsAbs(home) {
		resolved, err := filepath.EvalSymlinks(home)
		if err == nil {
			// Open the selected home first, then open sessions relative to it.
			if owner, e := os.OpenRoot(resolved); e == nil {
				dir, _ = owner.OpenRoot("sessions")
				owner.Close()
			}
		}
	}
	if dir != nil {
		defer dir.Close()
		entries = dshSessions(dir)
	}
	if r.Method == http.MethodGet {
		if entries == nil {
			entries = []localDSHSession{}
		}
		respondJSON(w, 200, map[string]any{"enabled": dir != nil, "sessions": entries})
		return
	}
	var selection struct{ ID string }
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 256))
	d.DisallowUnknownFields()
	if d.Decode(&selection) != nil || d.Decode(new(any)) != io.EOF {
		handoffBad(w, "invalid session selection")
		return
	}
	for _, e := range entries {
		if e.ID != selection.ID {
			continue
		}
		c, err := readDSHLocal(dir, e.file)
		if err != nil {
			handoffBad(w, "DSH session unreadable or too large")
			return
		}
		respondJSON(w, 200, c)
		return
	}
	respondError(w, 404, "DSH session unavailable")
}
