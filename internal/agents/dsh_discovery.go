// SPDX-License-Identifier: AGPL-3.0-only
package agents

import (
	"os"
	"path/filepath"
	"strings"
)

func localAbs(path string) bool {
	return filepath.IsAbs(path) && !strings.HasPrefix(path, "\\\\") && !strings.HasPrefix(path, "//")
}
func localDSHDir(path string) bool {
	if !localAbs(path) {
		return false
	}
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}
func dshHomes(home string, getenv func(string) string) []string {
	var candidates []string
	for _, path := range []string{getenv("DSH_HOME"), getenv("ORBITRUN_DSH_HOME")} {
		if localAbs(path) {
			candidates = append(candidates, filepath.Clean(path))
		}
	}
	if home != "" {
		candidates = append(candidates, filepath.Join(home, ".dsh"))
	}
	return candidates
}

// DetectDSH only probes file metadata, never credentials or session contents.
func DetectDSH(home string, getenv func(string) string, lookPath func(string) bool) string {
	if getenv == nil {
		getenv = os.Getenv
	}
	for _, base := range dshHomes(home, getenv) {
		for _, marker := range []string{"sessions", "profiles"} {
			if localDSHDir(filepath.Join(base, marker)) {
				return "DSH data directory"
			}
		}
	}
	if appdata := getenv("APPDATA"); localAbs(appdata) {
		for _, path := range []string{
			filepath.Join(appdata, "@deepseek-ai", "dsh-desktop", "desktop", "settings.json"),
			filepath.Join(appdata, "npm", "dsh.cmd"),
		} {
			if fileExists(path) {
				return "DSH desktop or CLI metadata"
			}
		}
	}
	if local := getenv("LOCALAPPDATA"); localAbs(local) {
		if fileExists(filepath.Join(local, "Programs", "DeepSeek Harness", "DeepSeek Harness.exe")) {
			return "DSH desktop installation"
		}
	}
	if home != "" && fileExists(filepath.Join(home, "Library", "Application Support", "@deepseek-ai", "dsh-desktop", "desktop", "settings.json")) {
		return "DSH desktop metadata"
	}
	if lookPath != nil && (lookPath("dsh") || lookPath("dsh.cmd")) {
		return "command dsh"
	}
	return ""
}

// SessionHome searches default data roots only after opt-in.
func SessionHome(home, explicit string, enabled bool, getenv func(string) string) string {
	if getenv == nil {
		getenv = os.Getenv
	}
	if explicit != "" {
		if localAbs(explicit) && localDSHDir(filepath.Join(explicit, "sessions")) {
			return filepath.Clean(explicit)
		}
		return ""
	}
	if !enabled {
		return ""
	}
	for _, candidate := range dshHomes(home, getenv) {
		if localDSHDir(filepath.Join(candidate, "sessions")) {
			return candidate
		}
	}
	return ""
}
