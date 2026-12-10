// SPDX-License-Identifier: AGPL-3.0-only
//go:build !unix && !windows

package localstore

import "os"

func relayPrivate(string, os.FileInfo, bool) bool { return false }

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
