//go:build linux || windows

// SPDX-License-Identifier: AGPL-3.0-only
package desktoppet

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

var ErrDesktopFull = errors.New("已有两只桌宠在桌面上。请先关闭其中一只。 / Two desktop pets are open. Close one first.")

// Each OS handle holds one slot until the real window closes or its process dies.
// Never delete the lock files: unlinking one would allow an independent lock inode.
func AcquireDesktopSlot() (*os.File, error) {
	dir, e := os.UserConfigDir()
	if e != nil {
		return nil, e
	}
	return acquireSlot(filepath.Join(dir, "OrbitRun", "runtime"))
}
func acquireSlot(dir string) (*os.File, error) {
	if e := os.MkdirAll(dir, 0700); e != nil {
		return nil, e
	}
	for i := 1; i <= 2; i++ {
		f, e := os.OpenFile(filepath.Join(dir, fmt.Sprintf("pet-%d.slot", i)), os.O_CREATE|os.O_RDWR, 0600)
		if e != nil {
			return nil, e
		}
		held, e := trySlot(f)
		if e != nil {
			f.Close()
			return nil, e
		}
		if held {
			return f, nil
		}
		f.Close()
	}
	return nil, ErrDesktopFull
}
