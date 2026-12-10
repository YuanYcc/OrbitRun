// SPDX-License-Identifier: AGPL-3.0-only
//go:build !unix && !windows

package localstore

import "os"

func relayPrivate(string, os.FileInfo, bool) bool { return false }
