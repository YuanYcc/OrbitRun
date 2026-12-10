//go:build windows && orbitdesktop

// SPDX-License-Identifier: AGPL-3.0-only

package main

import (
	"bytes"
	"errors"
	"image"
	imagedraw "image/draw"
	_ "image/jpeg"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
	"unicode/utf16"
	"unsafe"

	"github.com/onllm-dev/onwatch/v2/internal/desktoppet"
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
	filter := utf16.Encode([]rune("OPET / PNG / JPEG\x00*.opet;*.png;*.jpg;*.jpeg\x00\x00"))
	title, _ := windows.UTF16PtrFromString("打开本机桌宠 (.opet / PNG / JPEG)")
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

func localDesktopPetPath(path string) (string, error) {
	bad := errors.New("Choose a local PNG or JPEG image no larger than 4 MiB and 2048 × 2048 pixels.")
	volume := filepath.VolumeName(path)
	if len(volume) != 2 || volume[1] != ':' || !filepath.IsAbs(path) || strings.ContainsRune(path[2:], ':') {
		return "", bad
	}
	drive, _ := windows.UTF16PtrFromString(volume + `\`)
	kind, _, _ := petKernel.NewProc("GetDriveTypeW").Call(uintptr(unsafe.Pointer(drive)))
	runtime.KeepAlive(drive)
	if kind != 2 && kind != 3 && kind != 5 && kind != 6 {
		return "", bad // no remote, unknown, or device paths
	}
	// Resolve shortcuts/symlinks and verify the resolved drive again. Do not
	// read images via UNC paths, junctions, or mapped network drives.
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		return "", bad
	}
	resolvedVolume := filepath.VolumeName(resolved)
	if !strings.EqualFold(volume, resolvedVolume) {
		return "", bad
	}
	return resolved, nil
}
func readDesktopPetImage(path string) (image.Image, error) {
	bad := errors.New("Choose a local PNG or JPEG image no larger than 4 MiB and 2048 × 2048 pixels.")
	resolved, err := localDesktopPetPath(path)
	if err != nil {
		return nil, err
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
	if petWindows[p.hwnd] != p {
		return
	}
	if err != nil {
		desktopMessage(err.Error())
		return
	}
	if path == "" {
		return
	}
	im, pack, err := readDesktopPetAsset(path)
	if err != nil {
		desktopMessage(err.Error())
		return
	}
	// Keep the bounded original pixels in memory for the four independently
	// scaled sizes; there is no local copy or remembered import path.
	oldArt, oldAtlas, oldPack := p.imported, p.atlas, p.pack
	if pack != nil {
		p.imported = nil
		p.atlas = im
		p.pack = pack
	} else {
		p.imported = im
		p.atlas = nil
		p.pack = nil
	}
	if !p.setStyle(importedPetStyle) {
		p.imported, p.atlas, p.pack = oldArt, oldAtlas, oldPack
		desktopMessage("Could not display this desktop pet.")
		return
	}
	p.armTimer(0)
	p.animation = desktoppet.Motion{}
	if p.pack != nil {
		p.animation.Rest(time.Now(), 400*time.Millisecond)
		p.armTimer(400 * time.Millisecond)
	}
}

func readDesktopPetAsset(path string) (image.Image, *desktoppet.Pack, error) {
	if !strings.EqualFold(filepath.Ext(path), ".opet") {
		im, err := readDesktopPetImage(path)
		return im, nil, err
	}
	path, err := localDesktopPetPath(path)
	if err != nil {
		return nil, nil, err
	}
	p, err := desktoppet.Read(path)
	if err != nil {
		return nil, nil, err
	}
	atlas, err := png.Decode(bytes.NewReader(p.PNG))
	if err != nil {
		return nil, nil, err
	}
	p.PNG = nil
	return atlas, &p, nil
}
func renderDesktopPetAtlas(im image.Image, p *desktoppet.Pack, w, h int) [][]uint32 {
	if im == nil || p == nil {
		return nil
	}
	layers := make([][]uint32, p.Frames)
	rgba := image.NewRGBA(image.Rect(0, 0, w, h))
	for i := range layers {
		x, y := i%p.Columns*p.Width, i/p.Columns*p.Height
		draw.CatmullRom.Scale(rgba, rgba.Bounds(), im, image.Rect(x, y, x+p.Width, y+p.Height), imagedraw.Src, nil)
		layers[i] = bgraDesktopPetFrame(rgba, rgba.Bounds())
	}
	return layers
}
