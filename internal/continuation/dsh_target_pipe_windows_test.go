// SPDX-License-Identifier: AGPL-3.0-only

package continuation

import (
	"crypto/rand"
	"os"

	"golang.org/x/sys/windows"
)

// os.Pipe creates synchronous Windows handles. The owner must be able to
// enforce the authorization deadline, so open a real overlapped writer.
func ownedDSHTestPipe() (*os.File, *os.File, error) {
	name := `\\.\pipe\orbitrun-dsh-test-` + rand.Text()
	path, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return nil, nil, err
	}
	h, err := windows.CreateNamedPipe(path,
		windows.PIPE_ACCESS_INBOUND|windows.FILE_FLAG_FIRST_PIPE_INSTANCE,
		windows.PIPE_TYPE_BYTE|windows.PIPE_READMODE_BYTE|windows.PIPE_REJECT_REMOTE_CLIENTS,
		1, 4096, 4096, 0, nil)
	if err != nil {
		return nil, nil, err
	}
	reader := os.NewFile(uintptr(h), name)
	writer, err := os.OpenFile(name, os.O_WRONLY|windows.O_FILE_FLAG_OVERLAPPED, 0600)
	if err != nil {
		reader.Close()
		return nil, nil, err
	}
	return reader, writer, nil
}
