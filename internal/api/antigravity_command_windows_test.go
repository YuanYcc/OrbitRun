//go:build windows

package api

import (
	"context"
	"os/exec"
	"testing"
)

func TestAntigravityDiscoveryRunsWithoutConsole(t *testing.T) {
	for _, name := range []string{"powershell", "wmic", "netstat"} {
		cmd := exec.CommandContext(context.Background(), name)
		quietDiscoveryCommand(cmd)
		if cmd.SysProcAttr == nil || !cmd.SysProcAttr.HideWindow || cmd.SysProcAttr.CreationFlags&0x08000000 == 0 {
			t.Fatal(name)
		}
	}
}
