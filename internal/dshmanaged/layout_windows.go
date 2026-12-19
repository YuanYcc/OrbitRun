// SPDX-License-Identifier: AGPL-3.0-only
package dshmanaged

import (
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
	"os"
	"path/filepath"
	"strings"
	"unsafe"
)

func winFolder(id *windows.KNOWNFOLDERID) string { v, _ := windows.KnownFolderPath(id, 0); return v }
func registeredNodeRoots() []string {
	var out []string
	for _, view := range []uint32{registry.WOW64_64KEY, registry.WOW64_32KEY} {
		if k, e := registry.OpenKey(registry.LOCAL_MACHINE, `SOFTWARE\Node.js`, registry.QUERY_VALUE|view); e == nil {
			v, _, _ := k.GetStringValue("InstallPath")
			k.Close()
			if local(v) {
				out = append(out, v)
			}
		}
		if k, e := registry.OpenKey(registry.LOCAL_MACHINE, `SOFTWARE\Microsoft\Windows\CurrentVersion\App Paths\node.exe`, registry.QUERY_VALUE|view); e == nil {
			v, _, _ := k.GetStringValue("")
			k.Close()
			if local(v) && strings.EqualFold(filepath.Base(v), "node.exe") {
				out = append(out, filepath.Dir(v))
			}
		}
	}
	return out
}
func platformLayout() layout {
	roaming := winFolder(windows.FOLDERID_RoamingAppData)
	profile := winFolder(windows.FOLDERID_Profile)
	l := layout{home: profile}
	roots := registeredNodeRoots()
	for _, id := range []*windows.KNOWNFOLDERID{windows.FOLDERID_ProgramFiles, windows.FOLDERID_ProgramFilesX86} {
		if f := winFolder(id); f != "" {
			roots = append(roots, filepath.Join(f, "nodejs"))
		}
	}
	for _, d := range roots {
		l.nodes = append(l.nodes, filepath.Join(d, "node.exe"))
		l.roots = append(l.roots, filepath.Join(d, "node_modules", "@deepseek-ai", "dsh"))
	}
	if roaming != "" {
		l.roots = append(l.roots, filepath.Join(roaming, "npm", "node_modules", "@deepseek-ai", "dsh"))
	}
	// PATH is a detection hint, never an executable authority. An unregistered
	// portable prefix or an arbitrary project containing dsh.cmd is not eligible.
	for _, d := range pathDirs() {
		if exists(filepath.Join(d, "dsh.cmd")) || exists(filepath.Join(d, "dsh.exe")) {
			l.marker = true
		}
	}
	if loc := winFolder(windows.FOLDERID_LocalAppData); loc != "" && exists(filepath.Join(loc, "Programs", "DeepSeek Harness", "DeepSeek Harness.exe")) {
		l.marker = true
	}
	return l
}
func safeInstalled(p string) bool {
	s, e := os.Lstat(p)
	if e != nil || !s.Mode().IsRegular() {
		return false
	}
	cur, e := windows.GetCurrentProcessToken().GetTokenUser()
	if e != nil {
		return false
	}
	trusted := map[string]bool{cur.User.Sid.String(): true, "S-1-5-18": true, "S-1-5-32-544": true, "S-1-5-80-956008885-3418522649-1831038044-1853292631-2271478464": true}
	for q := p; q != filepath.Dir(q); q = filepath.Dir(q) {
		u, e := windows.UTF16PtrFromString(q)
		if e != nil {
			return false
		}
		a, e := windows.GetFileAttributes(u)
		if e != nil || a&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 {
			return false
		}
		sd, e := windows.GetNamedSecurityInfo(q, windows.SE_FILE_OBJECT, windows.OWNER_SECURITY_INFORMATION|windows.DACL_SECURITY_INFORMATION)
		if e != nil {
			return false
		}
		owner, _, e := sd.Owner()
		if e != nil || owner == nil || !trusted[owner.String()] {
			return false
		}
		acl, _, e := sd.DACL()
		if e != nil || acl == nil || acl.AceCount == 0 {
			return false
		}
		// READ/EXECUTE by other users is fine; changing or replacing executable
		// data or a path component is not. Ignore inherit-only entries on this object.
		mask := uint32(windows.GENERIC_ALL | windows.GENERIC_WRITE | windows.WRITE_DAC | windows.WRITE_OWNER | windows.DELETE | windows.FILE_WRITE_ATTRIBUTES | windows.FILE_WRITE_EA | 0x0040 /* FILE_DELETE_CHILD */)
		if q == p {
			mask |= windows.FILE_WRITE_DATA | windows.FILE_APPEND_DATA
		}
		for i := uint16(0); i < acl.AceCount; i++ {
			var ace *windows.ACCESS_ALLOWED_ACE
			if windows.GetAce(acl, uint32(i), &ace) != nil || ace == nil {
				return false
			}
			if ace.Header.AceFlags&windows.INHERIT_ONLY_ACE != 0 || ace.Header.AceType == windows.ACCESS_DENIED_ACE_TYPE {
				continue
			}
			if ace.Header.AceType != windows.ACCESS_ALLOWED_ACE_TYPE {
				return false
			}
			if uint32(ace.Mask)&mask != 0 && !trusted[(*windows.SID)(unsafe.Pointer(&ace.SidStart)).String()] {
				return false
			}
		}
	}
	return true
}
func platformEnv(r Runtime) []string {
	env := []string{"USERPROFILE=" + r.Home, "HOME=" + r.Home, "DSH_HOME=" + filepath.Join(r.Home, ".dsh"), "APPDATA=" + winFolder(windows.FOLDERID_RoamingAppData), "LOCALAPPDATA=" + winFolder(windows.FOLDERID_LocalAppData)}
	if sys, e := windows.GetSystemDirectory(); e == nil {
		env = append(env, "SystemRoot="+filepath.Dir(sys), "PATH="+filepath.Dir(r.Node)+";"+sys)
	}
	return append(env, "TEMP="+os.TempDir(), "TMP="+os.TempDir())
}

func tempBase() string {
	if d := winFolder(windows.FOLDERID_LocalAppData); local(d) {
		return filepath.Join(d, "Temp")
	}
	return "!invalid-private-temp-root!"
}
