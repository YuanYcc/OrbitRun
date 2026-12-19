//go:build !windows

package api

import "os/exec"

func quietDiscoveryCommand(_ *exec.Cmd) {}
