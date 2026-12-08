//go:build linux && cgo && orbitdesktop

// SPDX-License-Identifier: AGPL-3.0-only
package main

/*
#cgo LDFLAGS: -ldl
#include <stdlib.h>
const char *orp_pet_init(void);
char *orp_pet_picker(void);
void orp_pet_free(void *);
const char *orp_pet_run(const char *, const unsigned char *, unsigned long,
    int,int,int,int,int,int,int,int,int);
*/
import "C"

import (
	"errors"
	"fmt"
	"os"
	"runtime"
	"strings"
	"unsafe"

	"github.com/onllm-dev/onwatch/v2/internal/desktoppet"
)

func runDesktopPetCLI(args []string) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if os.Getenv("DISPLAY") == "" || strings.EqualFold(os.Getenv("XDG_SESSION_TYPE"), "wayland") {
		return errors.New("桌面浮窗目前需要 Linux X11 会话；原生 Wayland 暂不支持")
	}
	// This version relies on X11 work-area positioning and X11 input regions.
	if err := C.orp_pet_init(); err != nil {
		return errors.New(C.GoString(err))
	}
	var path string
	switch len(args) {
	case 0:
		f := C.orp_pet_picker()
		if f == nil {
			return nil
		}
		path = C.GoString(f)
		C.orp_pet_free(unsafe.Pointer(f))
	case 1:
		path = args[0]
	default:
		return errors.New("用法：OrbitRun desktop-pet [素材.opet]")
	}
	pack, err := desktoppet.Read(path)
	if err != nil {
		return fmt.Errorf("无法打开桌宠：%w", err)
	}
	name := C.CString(pack.Name)
	defer C.free(unsafe.Pointer(name))
	idle, gstart, gcount := 0, 0, 0
	if pack.Pose != nil {
		idle = pack.Pose.GestureStart
		if pack.Pose.Seat != nil {
			idle = *pack.Pose.Seat
		}
		gstart, gcount = pack.Pose.GestureStart, pack.Pose.GestureCount
	}
	if err := C.orp_pet_run(name, (*C.uchar)(unsafe.Pointer(&pack.PNG[0])), C.ulong(len(pack.PNG)),
		C.int(pack.Width), C.int(pack.Height), C.int(pack.Columns), C.int(pack.WalkFrames), C.int(pack.Period),
		C.int(pack.Step), C.int(idle), C.int(gstart), C.int(gcount)); err != nil {
		return errors.New(C.GoString(err))
	}
	return nil
}
