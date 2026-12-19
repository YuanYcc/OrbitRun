//go:build windows

// SPDX-License-Identifier: AGPL-3.0-only
package dispatchqueue

import (
	"fmt"
	"golang.org/x/sys/windows"
	"os"
)

func fileKey(f *os.File, _ os.FileInfo) (string, error) {
	var i windows.ByHandleFileInformation
	if err := windows.GetFileInformationByHandle(windows.Handle(f.Fd()), &i); err != nil || i.VolumeSerialNumber == 0 || i.FileIndexHigh == 0 && i.FileIndexLow == 0 {
		return "", ErrWorkspace
	}
	return fmt.Sprintf("win:%x:%x:%x", i.VolumeSerialNumber, i.FileIndexHigh, i.FileIndexLow), nil
}
