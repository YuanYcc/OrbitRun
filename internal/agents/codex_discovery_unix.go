//go:build !windows

// SPDX-License-Identifier: AGPL-3.0-only
package agents

import (
	"os"
	"os/exec"
	"path/filepath"
)

func hostCodexSource() string {
	p, err := exec.LookPath("codex")
	if err == nil && filepath.IsAbs(p) {
		if st, e := os.Stat(p); e == nil && st.Mode().IsRegular() {
			return "path"
		}
	}
	return ""
}
