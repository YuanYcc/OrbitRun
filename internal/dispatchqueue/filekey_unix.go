//go:build linux || darwin || freebsd

// SPDX-License-Identifier: AGPL-3.0-only
package dispatchqueue

import (
	"fmt"
	"os"
	"syscall"
)

func fileKey(_ *os.File, info os.FileInfo) (string, error) {
	s, ok := info.Sys().(*syscall.Stat_t)
	if !ok || s.Ino == 0 {
		return "", ErrWorkspace
	}
	return fmt.Sprintf("unix:%x:%x", s.Dev, s.Ino), nil
}
