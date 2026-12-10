//go:build linux && cgo && orbitdesktop

// SPDX-License-Identifier: AGPL-3.0-only

package main

/*
#cgo LDFLAGS: -ldl
#include <dlfcn.h>
#include <stdlib.h>
#include <string.h>

// GTK/WebKitGTK are loaded at runtime so the packaged executable does not
// require pkg-config or a developer SDK, and can still run CLI subcommands
// when those desktop libraries are not installed.
static void *gtk;
static void *webkit;
static void *window;
static const char *local_base, *pet_executable, *pet_download;
static int (*open_uri_fn)(const char *, void *, void **);
static int (*user_gesture_fn)(void *);
static int pet_x11;
static int (*pet_spawn)(const char *, char **, char **, int, void *, void *, void *, void **);
static void (*gtk_main_quit_fn)(void);
static unsigned int (*idle_add_fn)(int (*)(void *), void *);
static const char *(*request_uri_fn)(void *);
static void *(*navigation_action_fn)(void *);
static void *(*action_request_fn)(void *);
static void (*ignore_fn)(void *);
static void (*download_policy_fn)(void *);
static void *(*download_request_fn)(void *);
static void (*download_cancel_fn)(void *);
static void (*download_destination_fn)(void *, const char *);
static unsigned long (*signal_fn)(void *, const char *, void (*)(void), void *, void *, int);
static void *(*dialog_fn)(const char *, void *, int, const char *, ...);
static void (*dialog_name_fn)(void *, const char *);
static void (*dialog_confirm_fn)(void *, int);
static int (*dialog_run_fn)(void *);
static char *(*dialog_name_get_fn)(void *);
static void (*widget_destroy_fn)(void *);
static char *(*filename_uri_fn)(const char *, const char *, void *);
static void (*glib_free_fn)(void *);

static void *orbit_sym(const char *name) {
    void *p = dlsym(webkit, name);
    if (!p) p = dlsym(gtk, name);
    return p;
}
#define LOAD(ptr, name) do { *(void **)(&(ptr)) = orbit_sym(name); if (!(ptr)) return name; } while (0)

static const char *orbit_gtk_init(void) {
    gtk = dlopen("libgtk-3.so.0", RTLD_NOW | RTLD_LOCAL);
    if (!gtk) return "libgtk-3.so.0";
    webkit = dlopen("libwebkit2gtk-4.1.so.0", RTLD_NOW | RTLD_LOCAL);
    if (!webkit) return "libwebkit2gtk-4.1.so.0";
    int (*check)(int *, char ***);
    LOAD(check, "gtk_init_check");
    LOAD(idle_add_fn, "g_idle_add");
    LOAD(gtk_main_quit_fn, "gtk_main_quit");
    if (!check(NULL, NULL)) return "GDK_DISPLAY";
    return NULL;
}

static int has_local_path(const char *uri) {
    if (!uri || !local_base) return 0;
    size_t n = strlen(local_base);
    return strncmp(uri, local_base, n) == 0 && uri[n] == '/';
}

// Only WebKit's generated, same-origin blob URLs can become local export
// downloads. The destination callback separately allowlists the exact filenames.
static int local_export_blob(const char *uri) {
    if (!uri || strncmp(uri, "blob:", 5) != 0 || !has_local_path(uri + 5)) return 0;
    const char *id = uri + 5 + strlen(local_base) + 1;
    if (strlen(id) != 36) return 0;
    for (size_t i = 0; i < 36; i++) {
        const char c = id[i];
        if (i == 8 || i == 13 || i == 18 || i == 23) {
            if (c != '-') return 0;
        } else if (!((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F'))) {
            return 0;
        }
    }
    return 1;
}

static int desktop_policy(void *view, void *decision, int type, void *unused) {
    (void)view; (void)unused;
    // Type 0 is a navigation action. Always reject a new window (type
    // 1), and let WebKit handle response policy (type 2).
    if (type == 2) return 0;
    if (type == 0) {
        void *action = navigation_action_fn(decision);
        void *req = action ? action_request_fn(action) : NULL;
        const char *uri = req ? request_uri_fn(req) : NULL;
        if (local_export_blob(uri)) {
            if (action && user_gesture_fn(action)) download_policy_fn(decision);
            else ignore_fn(decision);
            return 1;
        }
        if (uri && pet_download && action && strcmp(uri, pet_download) == 0 && user_gesture_fn(action)) {
            open_uri_fn(pet_download, NULL, NULL);
        }
        if (uri && has_local_path(uri)) {
            if (strcmp(uri + strlen(local_base), "/_orbitrun/open-pet-picker") != 0) return 0;
            if (pet_x11 && pet_executable) {
                char *argv[] = {(char*)pet_executable, "desktop-pet", NULL};
                pet_spawn(NULL, argv, NULL, 0, NULL, NULL, NULL, NULL);
            }
        }
    }
    ignore_fn(decision);
    return 1;
}

static int desktop_download_destination(void *download, const char *name, void *unused) {
    (void)unused;
    if (!name || (strcmp(name, "OrbitRun-handoff.md") != 0 && strcmp(name, "OrbitRun-context.json") != 0)) {
        download_cancel_fn(download);
        return 1;
    }
    // GTK_FILE_CHOOSER_ACTION_SAVE = 1, GTK_RESPONSE_ACCEPT = -3.
    void *dialog = dialog_fn("Save OrbitRun export", window, 1,
        "_Cancel", -6, "_Save", -3, NULL);
    if (!dialog) { download_cancel_fn(download); return 1; }
    dialog_name_fn(dialog, name);
    dialog_confirm_fn(dialog, 1);
    char *filename = dialog_run_fn(dialog) == -3 ? dialog_name_get_fn(dialog) : NULL;
    char *uri = filename ? filename_uri_fn(filename, NULL, NULL) : NULL;
    if (uri) download_destination_fn(download, uri);
    else download_cancel_fn(download);
    if (uri) glib_free_fn(uri);
    if (filename) glib_free_fn(filename);
    widget_destroy_fn(dialog);
    return 1;
}

static void desktop_download_started(void *context, void *download, void *unused) {
    (void)context; (void)unused;
    void *req = download_request_fn(download);
    const char *uri = req ? request_uri_fn(req) : NULL;
    if (!local_export_blob(uri)) {
        download_cancel_fn(download);
        return;
    }
    signal_fn(download, "decide-destination", (void (*)(void))desktop_download_destination, NULL, NULL, 0);
}

static void desktop_destroyed(void *widget, void *unused) {
    (void)widget; (void)unused;
    window = NULL;
    gtk_main_quit_fn();
}
static int desktop_idle_quit(void *unused) {
    (void)unused;
    if (window) widget_destroy_fn(window);
    return 0;
}
static void orbit_gtk_quit_async(void) {
    idle_add_fn(desktop_idle_quit, NULL);
}

static const char *orbit_run_gtk(const char *base, const char *url, const char *exe, int allow_x11, const char *download_url) {
    void *(*window_new)(int), *(*context_new)(void), *(*view_new)(void *);
    void *(*manager_get)(void *), *(*script_new)(const char *, int, int, const char **, const char **);
    void (*title_set)(void *, const char *), (*size_set)(void *, int, int),
        (*min_size_set)(void *, int, int), (*add)(void *, void *), (*show)(void *),
        (*load)(void *, const char *), (*main_loop)(void), (*context_unref)(void *),
        (*script_add)(void *, void *), (*script_unref)(void *), (*proxy_set)(void *, int, void *);
    LOAD(window_new, "gtk_window_new");
    LOAD(title_set, "gtk_window_set_title");
    LOAD(size_set, "gtk_window_set_default_size");
    LOAD(min_size_set, "gtk_widget_set_size_request");
    LOAD(add, "gtk_container_add");
    LOAD(show, "gtk_widget_show_all");
    LOAD(main_loop, "gtk_main");
    LOAD(signal_fn, "g_signal_connect_data");
    LOAD(context_new, "webkit_web_context_new_ephemeral");
    LOAD(proxy_set, "webkit_web_context_set_network_proxy_settings");
    LOAD(view_new, "webkit_web_view_new_with_context");
    LOAD(manager_get, "webkit_web_view_get_user_content_manager");
    LOAD(script_new, "webkit_user_script_new");
    LOAD(script_add, "webkit_user_content_manager_add_script");
    LOAD(script_unref, "webkit_user_script_unref");
    LOAD(load, "webkit_web_view_load_uri");
    LOAD(navigation_action_fn, "webkit_navigation_policy_decision_get_navigation_action");
    LOAD(action_request_fn, "webkit_navigation_action_get_request");
    LOAD(request_uri_fn, "webkit_uri_request_get_uri");
    LOAD(ignore_fn, "webkit_policy_decision_ignore");
    LOAD(download_policy_fn, "webkit_policy_decision_download");
    LOAD(download_request_fn, "webkit_download_get_request");
    LOAD(download_cancel_fn, "webkit_download_cancel");
    LOAD(download_destination_fn, "webkit_download_set_destination");
    LOAD(dialog_fn, "gtk_file_chooser_dialog_new");
    LOAD(dialog_name_fn, "gtk_file_chooser_set_current_name");
    LOAD(dialog_confirm_fn, "gtk_file_chooser_set_do_overwrite_confirmation");
    LOAD(dialog_run_fn, "gtk_dialog_run");
    LOAD(dialog_name_get_fn, "gtk_file_chooser_get_filename");
    LOAD(filename_uri_fn, "g_filename_to_uri");
    LOAD(glib_free_fn, "g_free");
    LOAD(widget_destroy_fn, "gtk_widget_destroy");
    LOAD(context_unref, "g_object_unref");

    LOAD(open_uri_fn, "g_app_info_launch_default_for_uri");
    LOAD(user_gesture_fn, "webkit_navigation_action_is_user_gesture");
    LOAD(pet_spawn, "g_spawn_async");
    local_base = base;
    pet_executable = exe;
    pet_download = download_url;
    pet_x11 = allow_x11;
    void *ctx = context_new();
    if (!ctx) { local_base = NULL; return "creating the ephemeral WebKitGTK context"; }
    // NO_PROXY: local dashboard requests must not be sent to the system proxy.
    proxy_set(ctx, 1, NULL);
    void *view = view_new(ctx);
    window = window_new(0);
    if (!window || !view) {
        if (view) widget_destroy_fn(view);
        if (window) widget_destroy_fn(window);
        window = NULL;
        local_base = NULL;
        context_unref(ctx);
        return "creating the GTK window and web view";
    }
    signal_fn(ctx, "download-started", (void (*)(void))desktop_download_started, NULL, NULL, 0);
    signal_fn(view, "decide-policy", (void (*)(void))desktop_policy, NULL, NULL, 0);
    signal_fn(window, "destroy", (void (*)(void))desktop_destroyed, NULL, NULL, 0);
    title_set(window, "OrbitRun");
    size_set(window, 1160, 780);
    min_size_set(window, 480, 400);
    const char *js =
        "(() => { if (window.top !== window) return;"
        "const set=()=>document.documentElement.dataset.orbitNative='linux';"
        "if(document.documentElement)set();else document.addEventListener('DOMContentLoaded',set,{once:true});"

        "function guard(e){const a=e.target instanceof Element&&e.target.closest('a[href]');if(!a)return;"
        "if(a.protocol==='blob:'&&a.origin===location.origin&&"
        "(a.download==='OrbitRun-handoff.md'||a.download==='OrbitRun-context.json'))return;"
        "if(a.hasAttribute('data-pet-download')&&e.type==='click'&&e.isTrusted)return;"
        "if(a.origin!==location.origin||a.protocol==='blob:')e.preventDefault();"
        "else if(a.target||e.type==='auxclick'){e.preventDefault();if(e.type==='click')location.assign(a.href);}}"
        "document.addEventListener('click',guard,true);document.addEventListener('auxclick',guard,true);"
        "window.open=(href)=>{try{const u=new URL(href,location.href);if(u.origin===location.origin&&u.protocol==='http:')location.assign(u.href);}catch{}return null;};})();";
    void *script = script_new(js, 1, 0, NULL, NULL); // top frame, document start
    if (script) {
        script_add(manager_get(view), script);
        script_unref(script);
    }
    if (pet_x11) {
        script = script_new("document.addEventListener('DOMContentLoaded',()=>{const b=document.querySelector('[data-native-desktop-pet]');if(!b)return;b.hidden=false;b.addEventListener('click',e=>{if(e.isTrusted)location.assign('/_orbitrun/open-pet-picker');});},{once:true});", 1, 0, NULL, NULL);
        if (script) { script_add(manager_get(view), script); script_unref(script); }
    }

    add(window, view);
    show(window);
    load(view, url);
    main_loop();
    local_base = NULL;
    context_unref(ctx);
    return NULL;
}
*/
import "C"

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/unix"
)

func launchDesktopIfBuilt() bool {
	if err := runDesktopLinux(); err != nil {
		fmt.Fprintf(os.Stderr, "OrbitRun desktop: %v\n", err)
		// Return to the ordinary CLI for headless users and missing GTK.
		if errors.Is(err, errLinuxDesktopUnavailable) {
			return false
		}
	}
	return true
}

var errLinuxDesktopUnavailable = errors.New("desktop unavailable")

func runDesktopLinux() error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if why := C.orbit_gtk_init(); why != nil {
		return fmt.Errorf("%w: GTK 3 and WebKitGTK 4.1 are required in a graphical session (%s). No external browser was opened", errLinuxDesktopUnavailable, C.GoString(why))
	}

	data := os.Getenv("XDG_DATA_HOME")
	if !filepath.IsAbs(data) {
		home, err := os.UserHomeDir()
		if err != nil {
			return err
		}
		data = filepath.Join(home, ".local", "share")
	}
	root := filepath.Join(data, "OrbitRun", "DesktopPreview")
	if err := os.MkdirAll(root, 0700); err != nil {
		return err
	}
	fd, err := unix.Open(filepath.Join(root, ".lock"), unix.O_CREAT|unix.O_CLOEXEC|unix.O_NOFOLLOW|unix.O_RDWR, 0600)
	if err != nil {
		return err
	}
	defer unix.Close(fd)
	if err := unix.Flock(fd, unix.LOCK_EX|unix.LOCK_NB); err != nil {
		if errors.Is(err, unix.EWOULDBLOCK) {
			return errors.New("the OrbitRun desktop window is already open")
		}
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
	if err := waitForLinuxDesktop(base, done); err != nil {
		select {
		case <-done:
			if backendErr != nil {
				return fmt.Errorf("start local dashboard: %w", backendErr)
			}
		default:
		}
		return err
	}
	cBase := C.CString(base)
	url := C.CString(base + "/_orbitrun/desktop/" + instance.ticket)
	defer C.free(unsafe.Pointer(cBase))
	defer C.free(unsafe.Pointer(url))
	go func() {
		select {
		case <-done:
			C.orbit_gtk_quit_async()
		case <-instance.stop:
		}
	}()
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	cExe := C.CString(exe)
	defer C.free(unsafe.Pointer(cExe))
	allowX11 := C.int(0)
	if os.Getenv("DISPLAY") != "" && !strings.EqualFold(os.Getenv("XDG_SESSION_TYPE"), "wayland") {
		allowX11 = 1
	}
	downloadURL := C.CString(desktopPetDownloadURL)
	defer C.free(unsafe.Pointer(downloadURL))
	if why := C.orbit_run_gtk(cBase, url, cExe, allowX11, downloadURL); why != nil {
		return fmt.Errorf("could not initialize the native window: %s", C.GoString(why))
	}
	select {
	case <-done:
		return backendErr
	default:
		return nil
	}
}

func waitForLinuxDesktop(base string, done <-chan struct{}) error {
	client := &http.Client{Transport: &http.Transport{}, Timeout: time.Second}
	defer client.CloseIdleConnections()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()
	for {
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, base+"/api/v1/health", nil)
		if response, err := client.Do(req); err == nil {
			response.Body.Close()
			if response.StatusCode == http.StatusOK {
				return nil
			}
		}
		select {
		case <-done:
			return errors.New("the local dashboard stopped before it was ready")
		case <-ctx.Done():
			return errors.New("the local dashboard did not start in time")
		case <-ticker.C:
		}
	}
}
