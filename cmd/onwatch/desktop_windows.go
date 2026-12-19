//go:build windows && orbitdesktop

// SPDX-License-Identifier: AGPL-3.0-only

package main

import (
	"context"
	"crypto/subtle"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"time"
	"unsafe"

	webview "github.com/jchv/go-webview2"
	"github.com/jchv/go-webview2/webviewloader"
	"github.com/onllm-dev/onwatch/v2/internal/continuation/localstore"
	"golang.org/x/sys/windows"
)

//go:embed assets/orbitrun-icon.dib
var desktopIconResource []byte

var desktopUser32 = windows.NewLazySystemDLL("user32.dll")

func launchDesktopIfBuilt() bool {
	if err := runDesktopWindow(); err != nil {
		desktopMessage(err.Error())
	}
	return true
}

func desktopMessage(message string) {
	title, _ := windows.UTF16PtrFromString("OrbitRun")
	body, _ := windows.UTF16PtrFromString(message)
	_, _, _ = desktopUser32.NewProc("MessageBoxW").Call(0, uintptr(unsafe.Pointer(body)), uintptr(unsafe.Pointer(title)), 0x10)
	runtime.KeepAlive(body)
	runtime.KeepAlive(title)
}

func runDesktopWindow() error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	name, _ := windows.UTF16PtrFromString(`Local\OrbitRun.Desktop.Preview`)
	mutex, err := windows.CreateMutex(nil, false, name)
	if mutex != 0 {
		defer windows.CloseHandle(mutex)
	}
	if errors.Is(err, windows.ERROR_ALREADY_EXISTS) {
		class, _ := windows.UTF16PtrFromString("webview")
		title, _ := windows.UTF16PtrFromString("OrbitRun")
		hwnd, _, _ := desktopUser32.NewProc("FindWindowW").Call(uintptr(unsafe.Pointer(class)), uintptr(unsafe.Pointer(title)))
		runtime.KeepAlive(class)
		runtime.KeepAlive(title)
		if hwnd != 0 {
			_, _, _ = desktopUser32.NewProc("ShowWindow").Call(hwnd, 9) // SW_RESTORE
			_, _, _ = desktopUser32.NewProc("SetForegroundWindow").Call(hwnd)
		}
		return nil
	}
	if err != nil {
		return fmt.Errorf("Could not lock the OrbitRun desktop app: %w", err)
	}
	if v, err := webviewloader.GetInstalledVersion(); err != nil || v == "" {
		return errors.New("Microsoft Edge WebView2 Runtime is missing. Install the official WebView2 Runtime, then reopen OrbitRun. No external browser was opened.")
	}
	local := os.Getenv("LOCALAPPDATA")
	if local == "" || !filepath.IsAbs(local) {
		return errors.New("Windows local app data folder was not found.")
	}
	root := filepath.Join(local, "OrbitRun", "DesktopPreview")
	if err := os.MkdirAll(filepath.Dir(root), 0700); err != nil {
		return err
	}
	if err := localstore.MkdirPrivate(root); err != nil && !errors.Is(err, os.ErrExist) {
		return err
	}
	instance, err := newDesktopInstance(root)
	if err != nil {
		return err
	}
	defer instance.listener.Close()
	desktopRun = instance
	done := make(chan struct{})
	var backendErr error
	go func() {
		defer close(done)
		backendErr = runWithCrashCapture()
	}()
	defer func() {
		close(instance.stop)
		select {
		case <-done:
		case <-time.After(6 * time.Second):
		}
	}()
	base := "http://" + instance.listener.Addr().String()
	if err := waitForDesktop(base, done); err != nil {
		select {
		case <-done:
			if backendErr != nil {
				return fmt.Errorf("The local dashboard could not start: %w", backendErr)
			}
		default:
		}
		return err
	}
	// Prevent Windows from stretching the layered sprite through DPI virtualization.
	// Unsupported Windows builds retain their default rather than failing startup.
	if proc := desktopUser32.NewProc("SetProcessDpiAwarenessContext"); proc.Find() == nil {
		_, _, _ = proc.Call(^uintptr(3)) // DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2
	}

	window := webview.NewWithOptions(webview.WebViewOptions{
		DataPath: filepath.Join(root, "WebView2"), AutoFocus: true,
		WindowOptions: webview.WindowOptions{Title: "OrbitRun", Width: 1160, Height: 780, Center: true},
	})
	if window == nil {
		return errors.New("OrbitRun could not initialize its WebView2 window.")
	}
	window.SetSize(480, 400, webview.HintMin)
	hwnd := uintptr(window.Window())
	defer showDesktopPetLauncher(hwnd)()
	// Narrow native bridge: no paths or commands can be supplied by the view.
	// The only side effect is the OS file picker, initiated by a local button.
	var pickerBusy bool
	petBridge := window.Bind("orbitrunChooseDesktopPet", func(token string) bool {
		if subtle.ConstantTimeCompare([]byte(token), []byte(instance.ticket)) != 1 {
			return false
		}
		window.Dispatch(func() {
			if pickerBusy || petW("IsWindow", hwnd) == 0 {
				return
			}
			pickerBusy = true
			defer func() { pickerBusy = false }()
			startDesktopPet(hwnd)
		})
		return true
	}) == nil
	_ = window.Bind("orbitrunDownloadDesktopPet", func(token string) bool {
		if subtle.ConstantTimeCompare([]byte(token), []byte(instance.ticket)) != 1 {
			return false
		}
		return windows.ShellExecute(0, windows.StringToUTF16Ptr("open"),
			windows.StringToUTF16Ptr(desktopPetDownloadURL), nil, nil, 1) == nil
	})
	petNonce, _ := json.Marshal(instance.ticket)
	if petBridge {
		encodedOrigin, _ := json.Marshal(base)
		window.Init(`(()=> {
		  if (window.top !== window || location.origin !== ` + string(encodedOrigin) + `) return;
		  document.addEventListener('DOMContentLoaded',()=>{
		    const button=document.querySelector('[data-native-desktop-pet]');
		    if (!button || typeof window.orbitrunChooseDesktopPet!=='function') return;
		    button.hidden=false;
		    button.addEventListener('click',e=>{if(e.isTrusted)window.orbitrunChooseDesktopPet(` + string(petNonce) + `).catch(()=>{});});
		  },{once:true});
		})();`)
	}
	// Keep the OS caption and resize behavior. Supply our own window/taskbar icon.
	icon, _, _ := desktopUser32.NewProc("CreateIconFromResourceEx").Call(
		uintptr(unsafe.Pointer(&desktopIconResource[0])), uintptr(len(desktopIconResource)), 1, 0x00030000, 32, 32, 0)
	if icon != 0 {
		defer desktopUser32.NewProc("DestroyIcon").Call(icon)
		_, _, _ = desktopUser32.NewProc("SendMessageW").Call(hwnd, 0x0080, 0, icon)
		_, _, _ = desktopUser32.NewProc("SendMessageW").Call(hwnd, 0x0080, 1, icon)
	}
	encodedBase, _ := json.Marshal(base)
	// Do not load third-party links inside the local app. The desktop pet link opens only the fixed ZIP URL in the default browser.
	window.Init(`(() => {
		if (location.origin !== ` + string(encodedBase) + `) return;
		if (document.documentElement) document.documentElement.dataset.orbitNative = "windows";
		else document.addEventListener("DOMContentLoaded", () => { document.documentElement.dataset.orbitNative = "windows"; }, { once: true });
		function local(href) { try { return new URL(href, location.href).origin === location.origin; } catch { return false; } }
		function guard(event) {
			const link = event.target instanceof Element && event.target.closest('a[href]');
			if (!link) return;
			if ((link.download === 'OrbitRun-handoff.md' || link.download === 'OrbitRun-context.json') && link.protocol === 'blob:' && local(link.href)) return;
			if (link.hasAttribute('data-pet-download')) {
				event.preventDefault();
				if (event.type === 'click' && event.isTrusted && typeof window.orbitrunDownloadDesktopPet === 'function') {
					window.orbitrunDownloadDesktopPet(` + string(petNonce) + `).catch(()=>{});
				}
				return;
			}
			if (!local(link.href) || link.protocol === 'blob:') { event.preventDefault(); return; }
			if (link.target || event.type === 'auxclick') { event.preventDefault(); if (event.type === 'click') location.assign(link.href); }
		}
		if (window.top !== window) return;
		document.addEventListener('click', guard, true);
		document.addEventListener('auxclick', guard, true);
		window.open = (href) => { if (href && local(href)) location.assign(href); return null; };
	})();`)
	// Let Windows draw its real caption buttons, resize frame, and snap layout.
	// Mica is available on supported Windows 11 builds; older systems keep
	// their default caption instead of emulating unsupported chrome.
	backdrop := int32(2)
	_, _, _ = windows.NewLazySystemDLL("dwmapi.dll").NewProc("DwmSetWindowAttribute").Call(
		uintptr(window.Window()), 38, uintptr(unsafe.Pointer(&backdrop)), unsafe.Sizeof(backdrop))
	runtime.KeepAlive(&backdrop)
	window.Navigate(base + "/_orbitrun/desktop/" + instance.ticket)
	go func() {
		select {
		case <-done:
			window.Destroy()
		case <-instance.stop:
		}
	}()
	window.Run()
	select {
	case <-done:
		if backendErr != nil {
			return fmt.Errorf("The local dashboard stopped: %w", backendErr)
		}
	default:
	}
	return nil
}

func waitForDesktop(base string, done <-chan struct{}) error {
	client := &http.Client{Transport: &http.Transport{}, Timeout: time.Second}
	defer client.CloseIdleConnections()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()
	for {
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, base+"/api/v1/health", nil)
		if resp, err := client.Do(req); err == nil {
			resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				return nil
			}
		}
		select {
		case <-done:
			return errors.New("The local OrbitRun dashboard stopped before it was ready.")
		case <-ctx.Done():
			return errors.New("The local OrbitRun dashboard did not start in time.")
		case <-ticker.C:
		}
	}
}
