// SPDX-License-Identifier: AGPL-3.0-only
package agents

import (
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
	"os"
	"path/filepath"
)

// Expand registered install locations against the real known folders, not the
// isolated preview's USERPROFILE. Only the resulting executable candidates are probed.
func codexRegString(root registry.Key, subkey, name string, view uint32, folders map[string]string) string {
	k, e := registry.OpenKey(root, subkey, registry.QUERY_VALUE|view)
	if e != nil {
		return ""
	}
	defer k.Close()
	s, typ, e := k.GetStringValue(name)
	if e != nil {
		return ""
	}
	if typ == registry.EXPAND_SZ {
		s, e = registry.ExpandString(expandCodexKnownFolders(s, folders))
		if e != nil {
			return ""
		}
	}
	return s
}
func hostCodexSource() string {
	// No full-disk search, registry enumeration, account reads, installs or shell.
	// Skip remote/mapped network drives; fixed disks and USB tools are eligible.
	drives := map[byte]bool{}
	regular := func(p string) bool {
		d := p[0]
		if d >= 'a' && d <= 'z' {
			d -= 'a' - 'A'
		}
		ok, known := drives[d]
		if !known {
			root, e := windows.UTF16PtrFromString(p[:3])
			if e != nil {
				return false
			}
			typ := windows.GetDriveType(root)
			ok = typ == windows.DRIVE_FIXED || typ == windows.DRIVE_REMOVABLE || typ == windows.DRIVE_RAMDISK
			drives[d] = ok
		}
		if !ok {
			return false
		}
		st, e := os.Stat(p)
		return e == nil && st.Mode().IsRegular()
	}
	fromPath := func(value, source string) []winCodexHint {
		var h []winCodexHint
		for _, p := range filepath.SplitList(value) {
			h = append(h, winCodexHint{source, p, false})
		}
		return h
	}
	if src := matchWinCodex(fromPath(os.Getenv("PATH"), "path"), regular); src != "" {
		return src
	}
	folders := map[string]string{}
	for env, id := range map[string]*windows.KNOWNFOLDERID{"APPDATA": windows.FOLDERID_RoamingAppData, "LOCALAPPDATA": windows.FOLDERID_LocalAppData, "USERPROFILE": windows.FOLDERID_Profile} {
		if p, e := windows.KnownFolderPath(id, windows.KF_FLAG_DONT_VERIFY); e == nil && p != "" {
			folders[env] = p
		}
	}
	var hints []winCodexHint
	const appPaths = `Software\Microsoft\Windows\CurrentVersion\App Paths\codex.exe`
	for _, scope := range []struct {
		k   registry.Key
		src string
	}{{registry.CURRENT_USER, "app_paths_user"}, {registry.LOCAL_MACHINE, "app_paths_machine"}} {
		for _, v := range []uint32{registry.WOW64_64KEY, registry.WOW64_32KEY} {
			hints = append(hints, winCodexHint{scope.src, codexRegString(scope.k, appPaths, "", v, folders), true})
		}
	}
	hints = append(hints, fromPath(codexRegString(registry.CURRENT_USER, `Environment`, "Path", 0, folders), "user_path")...)
	hints = append(hints, fromPath(codexRegString(registry.LOCAL_MACHINE, `SYSTEM\CurrentControlSet\Control\Session Manager\Environment`, "Path", 0, folders), "machine_path")...)
	hints = append(hints, winCodexInstallDirs(os.Getenv, folders)...)
	// Explorer may have been running before these installer preferences changed.
	for _, kv := range []struct{ name, src string }{{"CODEX_INSTALL_DIR", "standalone_override"}, {"NPM_CONFIG_PREFIX", "npm_prefix"}} {
		for _, k := range []struct {
			root registry.Key
			sub  string
		}{{registry.CURRENT_USER, `Environment`}, {registry.LOCAL_MACHINE, `SYSTEM\CurrentControlSet\Control\Session Manager\Environment`}} {
			hints = append(hints, winCodexHint{kv.src, codexRegString(k.root, k.sub, kv.name, 0, folders), false})
		}
	}
	return matchWinCodex(hints, regular)
}
