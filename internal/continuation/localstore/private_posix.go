// SPDX-License-Identifier: AGPL-3.0-only
//go:build unix

package localstore

import (
	"os"
	"path/filepath"
	"syscall"
)

func relayPrivate(path string, info os.FileInfo, directory bool) bool {
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok || int(st.Uid) != os.Geteuid() || info.Mode().Perm()&0077 != 0 {
		return false
	}
	if !directory {
		return st.Nlink == 1
	}
	// SQLite opens its files by path, so prevent substitution via an untrusted
	// parent. Sticky directories may only expose children to their owner.
	for p := filepath.Dir(path); ; p = filepath.Dir(p) {
		s, e := os.Lstat(p)
		if e != nil || !s.IsDir() {
			return false
		}
		owner, ok := s.Sys().(*syscall.Stat_t)
		if !ok || (owner.Uid != 0 && int(owner.Uid) != os.Geteuid()) || (s.Mode().Perm()&0022 != 0 && s.Mode()&os.ModeSticky == 0) {
			return false
		}
		if p == filepath.Dir(p) {
			return true
		}
	}
}

// MkdirPrivate creates a new app-owned directory without altering an existing one.
func MkdirPrivate(path string) error { return os.Mkdir(path, 0700) }

func createPrivateFile(root *os.Root, _ string, name string) error {
	f, err := root.OpenFile(name, os.O_RDWR|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	return f.Close()
}

// CreatePrivateFile creates only a new owner-readable/writable file.
func CreatePrivateFile(path string) error {
	f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	return f.Close()
}
