//go:build linux

// SPDX-License-Identifier: AGPL-3.0-only
//
package crossreview

import (
	"os"
	"syscall"
)

// SystemPacketGit is a packet reader only, never a review transport. No PATH,
// user-supplied executable or fallback process. Require a package-managed
// binary and its parents, not writable by a non-root logged-in user.
func SystemPacketGit() string {
	const bin = "/usr/bin/git"
	for _, p := range []string{"/", "/usr", "/usr/bin", bin} {
		f, e := os.Lstat(p)
		if e != nil {
			return ""
		}
		st, ok := f.Sys().(*syscall.Stat_t)
		if !ok || st.Uid != 0 || f.Mode().Perm()&022 != 0 || f.Mode()&os.ModeSymlink != 0 {
			return ""
		}
		if p == bin {
			if !f.Mode().IsRegular() || f.Mode().Perm()&0111 == 0 || f.Mode()&(os.ModeSetuid|os.ModeSetgid) != 0 {
				return ""
			}
		} else if !f.IsDir() {
			return ""
		}
	}
	return bin
}
