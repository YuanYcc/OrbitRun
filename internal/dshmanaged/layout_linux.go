// SPDX-License-Identifier: AGPL-3.0-only
package dshmanaged

import (
	"os"
	"os/user"
	"path/filepath"
	"syscall"
)

func platformLayout() layout {
	var l layout
	if u, e := user.Current(); e == nil {
		l.home = u.HomeDir
	}
	roots := []string{"/usr", "/usr/local", filepath.Join(l.home, ".local"), filepath.Join(l.home, ".npm-global")}
	// Non-standard per-user prefixes are accepted only for conventional version managers.
	for _, d := range pathDirs() {
		if exists(filepath.Join(d, "dsh")) {
			l.marker = true
		}
		if filepath.Base(d) == "bin" && under(d, filepath.Join(l.home, ".nvm", "versions", "node")) {
			roots = append(roots, filepath.Dir(d))
		}
	}
	for _, root := range roots {
		l.roots = append(l.roots, filepath.Join(root, "lib", "node_modules", "@deepseek-ai", "dsh"))
		l.nodes = append(l.nodes, filepath.Join(root, "bin", "node"))
	}
	return l
}
func safeInstalled(p string) bool {
	// Resolve common OS-owned node symlinks only to another ownership-checked path.
	resolved, e := filepath.EvalSymlinks(p)
	if e != nil {
		return false
	}
	for _, start := range []string{p, resolved} {
		for q := start; ; q = filepath.Dir(q) {
			f, e := os.Lstat(q)
			if e != nil {
				return false
			}
			s, ok := f.Sys().(*syscall.Stat_t)
			if !ok || (s.Uid != 0 && int(s.Uid) != os.Geteuid()) || (f.Mode()&os.ModeSymlink == 0 && f.Mode().Perm()&0022 != 0) {
				return false
			}
			if q == filepath.Dir(q) {
				break
			}
		}
	}
	f, e := os.Stat(resolved)
	return e == nil && f.Mode().IsRegular()
}
func platformEnv(r Runtime) []string {
	return []string{"HOME=" + r.Home, "PATH=" + filepath.Dir(r.Node) + ":/usr/bin:/bin", "LANG=C.UTF-8", "DSH_HOME=" + filepath.Join(r.Home, ".dsh")}
}

func tempBase() string { return os.TempDir() }
