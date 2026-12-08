//go:build !windows

package vault

import (
	"os"
	"os/exec"
	"runtime"
)

func openPlatform(dir string) (Store, error) {
	if os.Getenv("SOUNDINGLINE_VAULT_BACKEND") == "file" {
		return openFile(dir)
	}
	if runtime.GOOS == "linux" {
		if path, err := exec.LookPath(secretToolPath); err == nil && path != "" {
			if store, err := openSecretTool(dir); err == nil {
				return store, nil
			}
		}
	}
	return openFile(dir)
}
