// SPDX-License-Identifier: AGPL-3.0-only
package dshmanaged

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

type layout struct {
	roots, nodes []string
	home         string
	marker       bool
}

func discover() (Runtime, string) { return fromLayout(platformLayout()) }
func fromLayout(l layout) (Runtime, string) {
	if !local(l.home) {
		return Runtime{}, "unverified"
	}
	state := "absent"
	if l.marker {
		state = "unverified"
	}
	for _, d := range l.roots {
		if !local(d) {
			continue
		}
		manifest := filepath.Join(d, "package.json")
		if !safeInstalled(manifest) {
			continue
		}
		raw, e := smallFile(manifest, 65536)
		if e != nil {
			continue
		}
		state = "unverified"
		var p struct {
			Name, Version string
			Engines       struct{ Node string }
			Bin           map[string]string
			Repository    struct{ URL, Directory string }
		}
		if json.Unmarshal(raw, &p) != nil || p.Name != "@deepseek-ai/dsh" || p.Bin["dsh"] != "lib/bin.js" || p.Repository.Directory != "apps/cli" || (p.Repository.URL != "git+https://github.com/deepseek-ai/deepseek-harness.git" && p.Repository.URL != "https://github.com/deepseek-ai/deepseek-harness.git") || !version.MatchString(p.Version) {
			continue
		}
		entry := filepath.Join(d, "lib", "bin.js")
		if !safeInstalled(entry) || p.Engines.Node == "" {
			continue
		}
		for _, n := range l.nodes {
			if !local(n) || !safeInstalled(n) {
				continue
			}
			return Runtime{Node: n, Entry: entry, Version: p.Version, Home: l.home, Engine: p.Engines.Node}, "detected"
		}
	}
	return Runtime{}, state
}
func pathDirs() []string {
	var out []string
	for _, dir := range filepath.SplitList(os.Getenv("PATH")) {
		if len(out) >= 60 {
			break
		}
		if local(dir) {
			out = append(out, filepath.Clean(dir))
		}
	}
	return out
}
func exists(p string) bool { s, e := os.Lstat(p); return e == nil && !s.IsDir() }
func under(path, root string) bool {
	if root == "" {
		return false
	}
	r, e := filepath.Rel(root, path)
	return e == nil && r != ".." && !strings.HasPrefix(r, ".."+string(os.PathSeparator)) && !filepath.IsAbs(r)
}
