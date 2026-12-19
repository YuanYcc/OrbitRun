//go:build !windows

// SPDX-License-Identifier: AGPL-3.0-only

package continuation

import "os"

func ownedDSHTestPipe() (*os.File, *os.File, error) { return os.Pipe() }
