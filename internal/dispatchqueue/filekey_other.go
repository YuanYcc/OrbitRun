//go:build !linux && !darwin && !freebsd && !windows

// SPDX-License-Identifier: AGPL-3.0-only
package dispatchqueue

import "os"

// Unknown filesystem identity must never silently fall back to path equality.
func fileKey(_ *os.File, _ os.FileInfo) (string, error) { return "", ErrWorkspace }
