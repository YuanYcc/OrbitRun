// SPDX-License-Identifier: AGPL-3.0-only
//go:build !unix && !windows

package localstore

import "os"

func relayPrivate(string, os.FileInfo, bool) bool { return false }

// MkdirPrivate creates a new app-owned directory without altering an existing one.
func MkdirPrivate(path string) error { return os.Mkdir(path, 0700) }
