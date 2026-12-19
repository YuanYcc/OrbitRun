// SPDX-License-Identifier: AGPL-3.0-only
package desktoppet

import (
	"errors"
	"golang.org/x/sys/unix"
	"os"
)

func trySlot(f *os.File) (bool, error) {
	e := unix.Flock(int(f.Fd()), unix.LOCK_EX|unix.LOCK_NB)
	if errors.Is(e, unix.EWOULDBLOCK) {
		return false, nil
	}
	return e == nil, e
}
