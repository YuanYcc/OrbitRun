//go:build windows && orbitdesktop

// SPDX-License-Identifier: AGPL-3.0-only

package main

import (
	"image"
	"os"
	"runtime"
	"syscall"
	"time"
	"unsafe"

	"github.com/onllm-dev/onwatch/v2/internal/desktoppet"
	"golang.org/x/sys/windows"
)

// The pet is a separate native layered HWND. It is controlled through native
// menus, not a WebView RPC, and never touches provider data or the network.
const (
	petFrames      = 8
	petSystemMenu  = 0xAA10 // Private system-menu command, below 0xF000.
	petClass       = "OrbitRun.NativeDesktopPet"
	petFirstStyle  = 11
	petFirstSize   = 31
	petCloseMenu   = 52
	petImportMenu  = 53
	petWalkMenu    = 54
	petGestureMenu = 55
	petTimer       = 1
	petSubclassID  = 0xA771
)

// Keep the ordinary image importer alongside animated OPET packs.
const petBuiltinStyles = 0

var (
	petGDI       = windows.NewLazySystemDLL("gdi32.dll")
	petKernel    = windows.NewLazySystemDLL("kernel32.dll")
	petControls  = windows.NewLazySystemDLL("comctl32.dll")
	petWndProc   = syscall.NewCallback(desktopPetWindowProc)
	petOwnerProc uintptr
	petWindows   = map[uintptr]*desktopPetWindow{} // On the window GUI thread only.
	petUserCalls = map[string]*windows.LazyProc{}
	petGDICalls  = map[string]*windows.LazyProc{}
)

func init() {
	petOwnerProc = syscall.NewCallback(desktopPetOwnerProc)
}

type desktopPetBitmapInfo struct {
	Size                   uint32
	Width, Height          int32
	Planes, BitCount       uint16
	Compression, SizeImage uint32
	XPels, YPels           int32
	ColorsUsed, Important  uint32
}

type desktopPetClass struct {
	Size, Style             uint32
	Proc                    uintptr
	ClassExtra, WindowExtra int32
	Instance, Icon, Cursor  uintptr
	Background, Menu, Name  uintptr
	IconSmall               uintptr
}

type desktopPetMonitor struct {
	Size       uint32
	Area, Work desktopPetBounds
	Flags      uint32
}

type desktopPetWindow struct {
	lease                           *os.File
	hwnd, dc, bitmap, oldBitmap     uintptr
	pixels                          []uint32
	frames                          [petFrames][]uint32
	atlasFrames                     [][]uint32
	pack                            *desktoppet.Pack
	atlas                           image.Image
	animation                       desktoppet.Motion
	dimensions                      desktopPetPoint
	imported                        image.Image
	position, dragOrigin, mouseDown desktopPetPoint
	assetWork                       desktopPetBounds
	work                            desktopPetBounds
	direction                       int32
	frame, style, size              int
	dragging, dragMoved, menuOpen   bool
	reconfiguring                   bool
}

//go:uintptrescapes
func petW(name string, args ...uintptr) uintptr {
	proc := petUserCalls[name]
	if proc == nil {
		proc = desktopUser32.NewProc(name)
		petUserCalls[name] = proc
	}
	value, _, _ := proc.Call(args...)
	return value
}

//go:uintptrescapes
func petDraw(name string, args ...uintptr) uintptr {
	proc := petGDICalls[name]
	if proc == nil {
		proc = petGDI.NewProc(name)
		petGDICalls[name] = proc
	}
	value, _, _ := proc.Call(args...)
	return value
}

func showDesktopPetLauncher(hwnd uintptr) func() {
	menu := petW("GetSystemMenu", hwnd, 0)
	if menu == 0 {
		return func() {}
	}
	if ok, _, _ := petControls.NewProc("SetWindowSubclass").Call(hwnd, petOwnerProc, petSubclassID, 0); ok == 0 {
		return func() {}
	}
	// A real menu, searchable/discoverable via the standard Alt+Space path,
	// keeps the feature opt-in and available on every OrbitRun page.
	addDesktopPetMenu(menu, 0, petSystemMenu, "打开桌面桌宠… / Open desktop pet…")
	_ = petW("DrawMenuBar", hwnd)
	return func() {
		for handle := range petWindows {
			_ = petW("DestroyWindow", handle)
		}
		if petW("IsWindow", hwnd) != 0 {
			_, _, _ = petControls.NewProc("RemoveWindowSubclass").Call(hwnd, petOwnerProc, petSubclassID)
		}
	}
}

func desktopPetOwnerProc(hwnd uintptr, message uint32, wp, lp, id, data uintptr) uintptr {
	if message == 0x0112 && wp&0xfff0 == petSystemMenu { // WM_SYSCOMMAND
		startDesktopPet(hwnd)
		return 0
	}
	if message == 0x0082 { // WM_NCDESTROY
		for handle := range petWindows {
			_ = petW("DestroyWindow", handle)
		}
		_, _, _ = petControls.NewProc("RemoveWindowSubclass").Call(hwnd, petOwnerProc, id)
	}
	value, _, _ := petControls.NewProc("DefSubclassProc").Call(hwnd, uintptr(message), wp, lp)
	return value
}

func addDesktopPetMenu(menu, flags, id uintptr, label string) {
	wide, _ := windows.UTF16PtrFromString(label)
	_ = petW("AppendMenuW", menu, flags, id, uintptr(unsafe.Pointer(wide)))
	runtime.KeepAlive(wide)
}

func petWork(monitor uintptr) desktopPetBounds {
	info := desktopPetMonitor{Size: uint32(unsafe.Sizeof(desktopPetMonitor{}))}
	if monitor != 0 && petW("GetMonitorInfoW", monitor, uintptr(unsafe.Pointer(&info))) != 0 {
		return info.Work
	}
	var work desktopPetBounds
	if petW("SystemParametersInfoW", 0x0030, 0, uintptr(unsafe.Pointer(&work)), 0) == 0 {
		// A fallback is needed only on unusual desktop configurations.
		work.Right = int32(petW("GetSystemMetrics", 0))
		work.Bottom = int32(petW("GetSystemMetrics", 1))
	}
	return work
}

func desktopPetCursor() desktopPetPoint {
	var pos desktopPetPoint
	_ = petW("GetCursorPos", uintptr(unsafe.Pointer(&pos)))
	return pos
}

func petMonitorAt(point desktopPetPoint) uintptr {
	r := desktopPetBounds{point.X, point.Y, point.X + 1, point.Y + 1}
	return petW("MonitorFromRect", uintptr(unsafe.Pointer(&r)), 2) // nearest
}

func startDesktopPet(owner uintptr) {
	lease, slotErr := desktoppet.AcquireDesktopSlot()
	if slotErr != nil {
		desktopMessage(slotErr.Error())
		return
	}
	defer func() {
		if lease != nil {
			lease.Close()
		}
	}()

	class, _ := windows.UTF16PtrFromString(petClass)
	module, _, _ := petKernel.NewProc("GetModuleHandleW").Call(0)
	wc := desktopPetClass{
		Size: uint32(unsafe.Sizeof(desktopPetClass{})), Proc: petWndProc,
		Instance: module, Cursor: petW("LoadCursorW", 0, 32649), // IDC_HAND
		Name: uintptr(unsafe.Pointer(class)),
	}
	atom, _, err := desktopUser32.NewProc("RegisterClassExW").Call(uintptr(unsafe.Pointer(&wc)))
	if atom == 0 && err != windows.ERROR_CLASS_ALREADY_EXISTS {
		desktopMessage("Could not register the desktop pet window.")
		return
	}

	path, err := chooseDesktopPetImage(owner)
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
	p := &desktopPetWindow{style: importedPetStyle, direction: 1}
	size := 0
	if pack != nil {
		p.pack, p.atlas = pack, im
		size = 3
	} else {
		p.imported = im
	}
	p.work = petWork(petW("MonitorFromWindow", owner, 2))
	if !p.configure(importedPetStyle, size, p.work) {
		p.cleanup()
		desktopMessage("Could not initialize the desktop pet graphics.")
		return
	}
	p.position = clampDesktopPet(desktopPetPoint{p.work.Right - p.dimensions.X - 16 - int32(len(petWindows))*50, p.work.Bottom - p.dimensions.Y},
		p.work, p.dimensions.X, p.dimensions.Y)
	// WS_EX_NOACTIVATE | WS_EX_LAYERED | WS_EX_TOOLWINDOW | WS_EX_TOPMOST.
	// With alpha blending, transparent pixels don't intercept clicks.
	handle := petW("CreateWindowExW", 0x08080088, uintptr(unsafe.Pointer(class)),
		0, 0x80000000, uintptr(p.position.X), uintptr(p.position.Y), uintptr(p.dimensions.X), uintptr(p.dimensions.Y),
		0, 0, module, 0)
	runtime.KeepAlive(class)
	if handle == 0 {
		p.cleanup()
		desktopMessage("Could not open the desktop pet window.")
		return
	}
	p.hwnd = handle
	p.lease = lease
	lease = nil
	petWindows[handle] = p
	if !p.paint() {
		_ = petW("DestroyWindow", handle)
		desktopMessage("Could not display the desktop pet window.")
		return
	}
	_ = petW("ShowWindow", handle, 4) // SW_SHOWNOACTIVATE
	if p.pack != nil {
		p.animation.Rest(time.Now(), 400*time.Millisecond)
		p.armTimer(400 * time.Millisecond)
	}

}

func (p *desktopPetWindow) hasDetailedArt(index int) bool {
	return index == importedPetStyle && (p.imported != nil || p.pack != nil)
}

func (p *desktopPetWindow) setStyle(index int) bool {
	size := p.size
	if size >= 2 && !p.hasDetailedArt(index) {
		size = 0
	}
	return p.configure(index, size, p.work)
}

func bgraDesktopPetFrame(rgba *image.RGBA, frameBounds image.Rectangle) []uint32 {
	w, h := frameBounds.Dx(), frameBounds.Dy()
	raster := make([]uint32, w*h)
	for y := range h {
		off := rgba.PixOffset(frameBounds.Min.X, frameBounds.Min.Y+y)
		for x := range w {
			r, g, b, a := rgba.Pix[off], rgba.Pix[off+1], rgba.Pix[off+2], rgba.Pix[off+3]
			// RGBA Pix already provides premultiplied alpha.
			raster[y*w+x] = uint32(a)<<24 | uint32(r)<<16 | uint32(g)<<8 | uint32(b)
			off += 4
		}
	}
	return raster
}

func (p *desktopPetWindow) configure(index, size int, work desktopPetBounds) bool {
	if p.reconfiguring || index < 0 || index > importedPetStyle || size < 0 || size >= len(desktopPetSizeDivisors) {
		return false
	}
	p.reconfiguring = true
	defer func() { p.reconfiguring = false }()
	if index != importedPetStyle || (p.imported == nil && p.pack == nil) {
		return false
	}
	var sourceWidth, sourceHeight int32
	if p.pack != nil {
		sourceWidth, sourceHeight = int32(p.pack.Width), int32(p.pack.Height)
	} else {
		sourceWidth, sourceHeight = int32(p.imported.Bounds().Dx()), int32(p.imported.Bounds().Dy())
	}
	dimensions := desktopPetDimensions(work, sourceWidth, sourceHeight, size)
	if p.pack != nil && dimensions.Y > sourceHeight {
		dimensions = desktopPetPoint{sourceWidth, sourceHeight}
	}
	if dimensions.X < 1 || dimensions.Y < 1 {
		return false
	}
	next := *p
	next.dc, next.bitmap, next.oldBitmap, next.pixels = 0, 0, 0, nil
	next.style, next.size, next.dimensions, next.work, next.assetWork = index, size, dimensions, work, work
	next.position = clampDesktopPet(desktopPetPoint{
		p.position.X + (p.dimensions.X-dimensions.X)/2,
		p.position.Y + p.dimensions.Y - dimensions.Y,
	}, work, dimensions.X, dimensions.Y)
	w, h := int(dimensions.X), int(dimensions.Y)
	if p.pack != nil {
		next.atlasFrames = renderDesktopPetAtlas(p.atlas, p.pack, w, h)
		if len(next.atlasFrames) != p.pack.Frames {
			return false
		}
		next.frame = next.idleFrame()
	} else {
		next.atlasFrames = nil
		next.frame = 0
		next.frames = renderImportedDesktopPet(p.imported, w, h)
	}
	if !next.initBitmap() || (next.hwnd != 0 && !next.paint()) {
		next.cleanup()
		return false
	}
	p.cleanup()
	*p = next
	return true
}

func (p *desktopPetWindow) initBitmap() bool {
	p.dc = petDraw("CreateCompatibleDC", 0)
	if p.dc == 0 {
		return false
	}
	bi := desktopPetBitmapInfo{
		Size:  uint32(unsafe.Sizeof(desktopPetBitmapInfo{})),
		Width: p.dimensions.X, Height: -p.dimensions.Y, Planes: 1, BitCount: 32,
	}
	var raw unsafe.Pointer
	p.bitmap = petDraw("CreateDIBSection", p.dc, uintptr(unsafe.Pointer(&bi)), 0, uintptr(unsafe.Pointer(&raw)), 0, 0)
	if p.bitmap == 0 || raw == nil {
		return false
	}
	p.oldBitmap = petDraw("SelectObject", p.dc, p.bitmap)
	if p.oldBitmap == 0 || p.oldBitmap == ^uintptr(0) {
		p.oldBitmap = 0
		return false
	}
	p.pixels = unsafe.Slice((*uint32)(raw), int(p.dimensions.X)*int(p.dimensions.Y))
	return true
}

func (p *desktopPetWindow) cleanup() {
	if p.oldBitmap != 0 {
		_ = petDraw("SelectObject", p.dc, p.oldBitmap)
	}
	p.pixels = nil
	if p.bitmap != 0 {
		_ = petDraw("DeleteObject", p.bitmap)
		p.bitmap = 0
	}
	if p.dc != 0 {
		_ = petDraw("DeleteDC", p.dc)
		p.dc = 0
	}
}

func (p *desktopPetWindow) paint() bool {
	if len(p.atlasFrames) != 0 {
		if p.frame < 0 || p.frame >= len(p.atlasFrames) {
			return false
		}
		source := p.atlasFrames[p.frame]
		if p.direction >= 0 {
			copy(p.pixels, source)
		} else {
			w, h := int(p.dimensions.X), int(p.dimensions.Y)
			for y := 0; y < h; y++ {
				for x := 0; x < w; x++ {
					p.pixels[y*w+x] = source[y*w+w-1-x]
				}
			}
		}
	} else {
		copy(p.pixels, p.frames[0])
	}
	dest, src, size := p.position, desktopPetPoint{}, p.dimensions
	blend := [4]byte{0, 0, 255, 1} // AC_SRC_OVER, full opacity, AC_SRC_ALPHA
	return petW("UpdateLayeredWindow", p.hwnd, 0,
		uintptr(unsafe.Pointer(&dest)), uintptr(unsafe.Pointer(&size)),
		p.dc, uintptr(unsafe.Pointer(&src)), 0, uintptr(unsafe.Pointer(&blend)), 2) != 0
}

func (p *desktopPetWindow) contextMenu() {
	menu := petW("CreatePopupMenu")
	if menu == 0 {
		return
	}
	defer petW("DestroyMenu", menu)
	sizeMenu := petW("CreatePopupMenu")
	if sizeMenu != 0 {
		p.addSizeMenu(sizeMenu)
		wide, _ := windows.UTF16PtrFromString("尺寸 / Size")
		if petW("AppendMenuW", menu, 0x0010, sizeMenu, uintptr(unsafe.Pointer(wide))) == 0 {
			_ = petW("DestroyMenu", sizeMenu)
		}
		runtime.KeepAlive(wide)
	}
	_ = petW("AppendMenuW", menu, 0x0800, 0, 0)
	if p.imported != nil || p.pack != nil {
		flags := uintptr(0)
		if p.style == importedPetStyle {
			flags = 8
		}
		addDesktopPetMenu(menu, flags, petFirstStyle+importedPetStyle, "自选图片 / Imported image")
	}
	addDesktopPetMenu(menu, 0, petImportMenu, "导入 OPET 或图片… / Import OPET or image…")
	if p.pack != nil {
		label := "暂停走动 / Pause"
		if p.animation.Paused {
			label = "继续走动 / Resume"
		}
		addDesktopPetMenu(menu, 0, petWalkMenu, label)
		if p.pack.Pose != nil {
			addDesktopPetMenu(menu, 0, petGestureMenu, "预览动作 / Preview gesture")
		}
	}
	_ = petW("AppendMenuW", menu, 0x0800, 0, 0)
	addDesktopPetMenu(menu, 0, petCloseMenu, "关闭桌宠 / Close pet")

	cursor := desktopPetCursor()
	p.menuOpen = true
	_ = petW("SetForegroundWindow", p.hwnd)
	selected := petW("TrackPopupMenu", menu, 0x0182, uintptr(cursor.X), uintptr(cursor.Y), 0, p.hwnd, 0)
	_ = petW("PostMessageW", p.hwnd, 0, 0, 0) // WM_NULL per TrackPopupMenu.
	p.menuOpen = false
	if petWindows[p.hwnd] != p {
		return
	}
	if selected >= petFirstStyle && selected <= petFirstStyle+importedPetStyle {
		if p.setStyle(int(selected - petFirstStyle)) {
			p.paint()
		}
		return
	}
	if selected >= petFirstSize && selected < petFirstSize+uintptr(len(desktopPetSizeDivisors)) {
		p.configure(p.style, int(selected-petFirstSize), p.work)
		return
	}
	switch selected {
	case petWalkMenu:
		p.toggleWalk()
	case petGestureMenu:
		p.startGesture()
	case petImportMenu:
		p.importImage()
	case petCloseMenu:
		_ = petW("DestroyWindow", p.hwnd)
	}
}

func (p *desktopPetWindow) addSizeMenu(menu uintptr) {
	labels := [...]string{
		"Q 版 · 工作区高 1/5（默认） / 1/5 (default)",
		"Q 版 · 工作区高 1/4 / 1/4",
		"细节立绘 · 工作区高 1/3 / Detailed 1/3",
		"细节立绘 · 工作区高 1/2 / Detailed 1/2",
	}
	if p.style == importedPetStyle {
		labels = [...]string{"导入 · 1/5（默认） / Imported 1/5", "导入 · 1/4 / Imported 1/4", "导入 · 1/3 / Imported 1/3", "导入 · 1/2 / Imported 1/2"}
	}
	supportsDetail := p.hasDetailedArt(p.style)
	for i, label := range labels {
		flags := uintptr(0)
		if i == p.size {
			flags |= 8
		}
		if i >= 2 && !supportsDetail {
			flags |= 3 // MF_GRAYED | MF_DISABLED
			label += "（暂无立绘） / Art unavailable"
		}
		addDesktopPetMenu(menu, flags, petFirstSize+uintptr(i), label)
	}
}

func desktopPetWindowProc(hwnd uintptr, message uint32, wp, lp uintptr) uintptr {
	p := petWindows[hwnd]
	if p == nil || p.hwnd != hwnd || (p.reconfiguring && message != 0x0002) {
		return petW("DefWindowProcW", hwnd, uintptr(message), wp, lp)
	}
	switch message {
	case 0x0021: // WM_MOUSEACTIVATE: don't steal focus on ordinary interaction.
		return 3
	case 0x0201: // WM_LBUTTONDOWN
		cursor := desktopPetCursor()
		p.dragOrigin = desktopPetPoint{cursor.X - p.position.X, cursor.Y - p.position.Y}
		p.dragging = true
		p.dragMoved = false
		p.mouseDown = cursor
		p.armTimer(0)
		// A drag is an explicit user gesture. Windows only guarantees
		// capture outside the boundary for the foreground window.
		_ = petW("SetForegroundWindow", hwnd)
		_ = petW("SetCapture", hwnd)
		p.paint()
		return 0
	case 0x0200: // WM_MOUSEMOVE
		if p.dragging {
			cursor := desktopPetCursor()
			diff := cursor.X - p.mouseDown.X
			dy := cursor.Y - p.mouseDown.Y
			if diff > 6 || diff < -6 || dy > 6 || dy < -6 {
				p.dragMoved = true
			}
			if !p.dragMoved {
				return 0
			}
			p.work = petWork(petMonitorAt(cursor))
			p.position = clampDesktopPet(desktopPetPoint{cursor.X - p.dragOrigin.X, cursor.Y - p.dragOrigin.Y}, p.work, p.dimensions.X, p.dimensions.Y)
			p.paint()
		}
		return 0
	case 0x0202: // WM_LBUTTONUP
		if p.dragging {
			p.dragging = false
			_ = petW("ReleaseCapture")
			if p.assetWork != p.work {
				p.configure(p.style, p.size, p.work)
			}
			if p.pack != nil {
				if !p.dragMoved {
					p.direction = 1
					if p.mouseDown.X < p.position.X+p.dimensions.X/2 {
						p.direction = -1
					}
					p.paint()
					p.startGreeting()
				} else if !p.animation.Paused {
					p.animation.Rest(time.Now(), 2*time.Second)
					p.armTimer(2 * time.Second)
				}
			}
		}
		return 0
	case 0x0215, 0x001F: // WM_CAPTURECHANGED, WM_CANCELMODE
		if p.dragging {
			p.dragging = false
			if p.pack != nil && !p.animation.Paused {
				p.animation.Rest(time.Now(), 2*time.Second)
				p.armTimer(2 * time.Second)
			}
		}
		return 0
	case 0x0207: // WM_MBUTTONDOWN
		p.startGesture()
		return 0
	case 0x0113: // WM_TIMER
		if wp == petTimer {
			p.tick()
			return 0
		}
	case 0x0205: // WM_RBUTTONUP
		p.contextMenu()
		return 0
	case 0x001A, 0x007E, 0x02E0: // work-area, display or DPI change
		work := petWork(petW("MonitorFromWindow", hwnd, 2))
		if work != p.assetWork {
			if p.dragging || !p.configure(p.style, p.size, work) {
				p.work = work
				p.position = clampDesktopPet(p.position, p.work, p.dimensions.X, p.dimensions.Y)
				p.paint()
			}
		}
		return 0
	case 0x0002: // WM_DESTROY, not the main window: never post WM_QUIT.
		p.armTimer(0)
		p.cleanup()
		delete(petWindows, hwnd)
		if p.lease != nil {
			p.lease.Close()
			p.lease = nil
		}
		return 0
	}
	return petW("DefWindowProcW", hwnd, uintptr(message), wp, lp)
}

func (p *desktopPetWindow) idleFrame() int {
	if p.pack == nil || p.pack.Pose == nil {
		return 0
	}
	if p.pack.Pose.Seat != nil {
		return *p.pack.Pose.Seat
	}
	return p.pack.Pose.GestureStart
}
func (p *desktopPetWindow) armTimer(d time.Duration) {
	if p.hwnd == 0 {
		return
	}
	_ = petW("KillTimer", p.hwnd, petTimer)
	if d > 0 {
		_ = petW("SetTimer", p.hwnd, petTimer, uintptr(max(int64(10), d.Milliseconds())), 0)
	}
}
func (p *desktopPetWindow) toggleWalk() {
	if p.pack == nil {
		return
	}
	if p.animation.Paused {
		p.animation.StartWalk(time.Now())
		p.armTimer(10 * time.Millisecond)
		return
	}
	p.animation.Paused = true
	p.animation.Rest(time.Now(), 0)
	p.frame = p.idleFrame()
	p.armTimer(0)
	p.paint()
}
func (p *desktopPetWindow) startGreeting() {
	if p.pack == nil {
		return
	}
	p.animation.Greet(time.Now(), time.Duration(p.pack.Period)*time.Millisecond, p.pack.Pose != nil)
	p.armTimer(10 * time.Millisecond)
}
func (p *desktopPetWindow) startGesture() {
	if p.pack == nil || p.pack.Pose == nil {
		return
	}
	p.animation.StartGesture(time.Now())
	p.armTimer(10 * time.Millisecond)
}
func (p *desktopPetWindow) tick() {
	p.armTimer(0)
	if p.pack == nil || p.dragging {
		return
	}
	if p.menuOpen {
		p.armTimer(90 * time.Millisecond)
		return
	}
	period := time.Duration(p.pack.Period) * time.Millisecond
	speed := float64(p.pack.Step) * float64(p.dimensions.X) * 1000 / float64(p.pack.Width*p.pack.Period)
	if speed <= 0 {
		speed = float64(p.dimensions.X) / 3
	}
	f := p.animation.Tick(time.Now(), period, speed)
	oldFrame, oldPosition, oldDir := p.frame, p.position, p.direction
	p.frame = p.idleFrame()
	if f.Gesture && p.pack.Pose != nil {
		pose := p.pack.Pose
		p.frame = pose.GestureStart + int(f.Progress*float64(pose.GestureCount-1)+.5)
	}
	if f.Walk {
		p.frame = min(p.pack.WalkFrames-1, int(f.Progress*float64(p.pack.WalkFrames)))
		if f.Pixels > 0 {
			p.position, p.direction = walkDesktopPet(p.position, p.work, p.dimensions.X, p.dimensions.Y, p.direction, int32(f.Pixels))
		}
	}
	if p.frame != oldFrame || p.position != oldPosition || p.direction != oldDir {
		p.paint()
	}
	p.armTimer(f.Delay)
}
