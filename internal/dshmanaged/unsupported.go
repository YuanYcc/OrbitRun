// SPDX-License-Identifier: AGPL-3.0-only
//go:build !windows && !linux

package dshmanaged

import (
	"errors"
	"os/exec"
)

func platformLayout() layout       { return layout{} }
func safeInstalled(string) bool    { return false }
func platformEnv(Runtime) []string { return nil }
func startChild(Runtime, string, []string, []string) (child, error) {
	return nil, errors.New("unsupported platform")
}

func tempBase() string { return "" }

func quietProbe(*exec.Cmd) {}
