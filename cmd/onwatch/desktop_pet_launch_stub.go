//go:build !linux || !cgo || !orbitdesktop

// SPDX-License-Identifier: AGPL-3.0-only
package main

import "errors"

func runDesktopPetCLI([]string) error {
	return errors.New("desktop-pet requires the OrbitRun Linux X11 desktop build")
}
