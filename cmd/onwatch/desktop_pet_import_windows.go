//go:build windows && orbitdesktop

// SPDX-License-Identifier: AGPL-3.0-only

package main

import (
	"bytes"
	"errors"
	"image"
	imagedraw "image/draw"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"unsafe"

	"golang.org/x/image/draw"
	"golang.org/x/sys/windows"
)

const (
	importedPetStyle      = petBuiltinStyles
	maxPetImportBytes     = 4 << 20
	maxPetImportDimension = 2048
)

var petFileDialog = windows.NewLazySystemDLL("comdlg32.dll")

type petOpenFileName struct {
	Size                    uint32
	Owner, Instance         uintptr
	Filter, CustomFilter    *uint16
	CustomSize, FilterIndex uint32
	File                    *uint16
	MaxFile                 uint32
	FileTitle               *uint16
	MaxFileTitle            uint32
	InitialDir, Title       *uint16
	Flags                   uint32
	FileOffset, FileExt     uint16
	DefaultExt              *uint16
	CustomData, Hook        uintptr
	Template                *uint16
	Reserved                uintptr
	ReservedFlags, FlagsEx  uint32
}

func chooseDesktopPetImage(hwnd uintptr) (string, error) {
	// OPENFILENAME filters are a sequence of NUL-terminated display/pattern
	// pairs terminated by a second NUL. No path or data comes from WebView.
	filter, _ := windows.UTF16FromString("PNG / JPEG")
	filter = append(filter, []uint16{'*', '.', 'p', 'n', 'g', ';', '*', '.', 'j', 'p', 'g', ';', '*', '.', 'j', 'p', 'e', 'g', 0, 0}...)
	title, _ := windows.UTF16PtrFromString("导入本机 PNG / JPEG 桌宠")
	buf := make([]uint16, 32768)
	ofn := petOpenFileName{
		Size: uint32(unsafe.Sizeof(petOpenFileName{})), Owner: hwnd,
		Filter: &filter[0], FilterIndex: 1, File: &buf[0], MaxFile: uint32(len(buf)), Title: title,
		// EXPLORER | NOCHANGEDIR | FILEMUSTEXIST | PATHMUSTEXIST |
		// HIDEREADONLY | NODEREFERENCELINKS.
		Flags: 0x00081000 | 0x00000800 | 0x0000000C | 0x00100000,
	}
	ok, _, _ := petFileDialog.NewProc("GetOpenFileNameW").Call(uintptr(unsafe.Pointer(&ofn)))
	runtime.KeepAlive(filter)
	runtime.KeepAlive(title)
	if ok == 0 {
		code, _, _ := petFileDialog.NewProc("CommDlgExtendedError").Call()
		if code != 0 {
			return "", errors.New("Could not open the local desktop-pet image picker.")
		}
		return "", nil // user cancelled
	}
	return windows.UTF16ToString(buf), nil
}

func readDesktopPetImage(path string) (image.Image, error) {
	bad := errors.New("Choose a local PNG or JPEG image no larger than 4 MiB and 2048 × 2048 pixels.")
	volume := filepath.VolumeName(path)
	if len(volume) != 2 || volume[1] != ':' || !filepath.IsAbs(path) || strings.ContainsRune(path[2:], ':') {
		return nil, bad
	}
	drive, _ := windows.UTF16PtrFromString(volume + `\`)
	kind := petW("GetDriveTypeW", uintptr(unsafe.Pointer(drive)))
	if kind != 2 && kind != 3 && kind != 5 && kind != 6 {
		return nil, bad // no remote, unknown, or device paths
	}
	// Resolve shortcuts/symlinks and verify the resolved drive again. Do not
	// read images via UNC paths, junctions, or mapped network drives.
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		return nil, bad
	}
	resolvedVolume := filepath.VolumeName(resolved)
	if !strings.EqualFold(volume, resolvedVolume) {
		return nil, bad
	}
	info, err := os.Stat(resolved)
	if err != nil || !info.Mode().IsRegular() || info.Size() > maxPetImportBytes {
		return nil, bad
	}
	f, err := os.Open(resolved)
	if err != nil {
		return nil, bad
	}
	defer f.Close()
	info, err = f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() > maxPetImportBytes {
		return nil, bad
	}
	// Decode from an immutable bounded snapshot. A file edited between
	// header validation and decode must not bypass the dimension limits.
	data, err := io.ReadAll(io.LimitReader(f, maxPetImportBytes+1))
	if err != nil || len(data) > maxPetImportBytes {
		return nil, bad
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || (format != "png" && format != "jpeg") || cfg.Width < 1 || cfg.Height < 1 ||
		cfg.Width > maxPetImportDimension || cfg.Height > maxPetImportDimension {
		return nil, bad
	}
	im, decodedFormat, err := image.Decode(bytes.NewReader(data))
	if err != nil || decodedFormat != format || im.Bounds().Dx() != cfg.Width || im.Bounds().Dy() != cfg.Height {
		return nil, bad
	}
	return im, nil
}

func renderImportedDesktopPet(im image.Image, w, h int) [petFrames][]uint32 {
	rgba := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.CatmullRom.Scale(rgba, rgba.Bounds(), im, im.Bounds(), imagedraw.Src, nil)
	pixels := bgraDesktopPetFrame(rgba, rgba.Bounds())
	var frames [petFrames][]uint32
	for i := range frames {
		frames[i] = pixels
	}
	return frames
}

func (p *desktopPetWindow) importImage() {
	p.menuOpen = true
	defer func() { p.menuOpen = false }()
	path, err := chooseDesktopPetImage(p.hwnd)
	if petActive != p {
		return
	}
	if err != nil {
		desktopMessage(err.Error())
		return
	}
	if path == "" {
		return
	}
	im, err := readDesktopPetImage(path)
	if err != nil {
		desktopMessage(err.Error())
		return
	}
	// Keep the bounded original pixels in memory for the four independently
	// scaled sizes; there is no local copy or remembered import path.
	previous := p.imported
	p.imported = im
	if !p.setStyle(importedPetStyle) {
		p.imported = previous
		desktopMessage("Could not display this desktop pet image.")
	}
}
