//go:build !orbitdesktop || (!windows && (!linux || !cgo))

// SPDX-License-Identifier: AGPL-3.0-only

package main

func launchDesktopIfBuilt() bool { return false }
