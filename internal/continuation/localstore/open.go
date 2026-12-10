// SPDX-License-Identifier: AGPL-3.0-only
// Package localstore only opens approved private SQLite files, including sidecars.
package localstore

import (
	"context"
	"database/sql"
	"errors"
	_ "modernc.org/sqlite"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

func OpenDir(path string) (*os.Root, string, error) {
	if strings.Contains(path, "://") || strings.HasPrefix(path, "//") || strings.HasPrefix(path, `\\`) {
		return nil, "", errors.New("handoff relay: state directory must be local")
	}
	abs, e := filepath.Abs(path)
	if e != nil || filepath.Dir(abs) == abs {
		return nil, "", errors.New("handoff relay: use a private local directory")
	}
	resolved, e := filepath.EvalSymlinks(abs)
	if e != nil || resolved != abs {
		return nil, "", errors.New("handoff relay: state directory must already exist and not traverse symbolic links")
	}
	root, e := os.OpenRoot(abs)
	if e != nil {
		return nil, "", errors.New("handoff relay: could not open state directory")
	}
	info, e := root.Stat(".")
	if e != nil || !info.IsDir() || !relayPrivate(abs, info, true) {
		root.Close()
		return nil, "", errors.New("handoff relay: state directory must be private and owned by the current user")
	}
	return root, abs, nil
}

func OpenDB(ctx context.Context, root *os.Root, dir, name string, create bool) (*sql.DB, error) {
	if name != "relay.sqlite3" && name != "fixture-relay.sqlite3" && name != "fixture-provider.sqlite3" {
		return nil, errors.New("handoff relay: unknown state filename")
	}
	return openPrivateDB(ctx, root, dir, name, create)
}

// OpenDesktopLedger opens the same sidecar as the original desktop queue and
// review workbench. The application, not an HTTP parameter, derives its
// basename from the already-owned main profile database. The automatic path
// keeps the stronger sidecar and directory permission checks.
func OpenDesktopLedger(ctx context.Context, root *os.Root, dir, name string, create bool) (*sql.DB, error) {
	if name == "" || filepath.Base(name) != name || strings.ContainsAny(name, "/\\:") ||
		!strings.HasSuffix(name, ".dispatch.sqlite") || strings.HasPrefix(name, ".") {
		return nil, errors.New("handoff relay: invalid app ledger filename")
	}
	return openPrivateDB(ctx, root, dir, name, create)
}

func openPrivateDB(ctx context.Context, root *os.Root, dir, name string, create bool) (*sql.DB, error) {
	path := filepath.Join(dir, name)
	// These sidecars must be safe even if a prior process crashed and left them behind.
	for _, entry := range []string{name, name + "-wal", name + "-shm", name + "-journal"} {
		info, err := root.Lstat(entry)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil || !info.Mode().IsRegular() || !relayPrivate(filepath.Join(dir, entry), info, false) {
			return nil, errors.New("handoff relay: unsafe database file or sidecar")
		}
	}
	if create {
		f, e := root.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0600)
		if e == nil {
			if f.Close() != nil {
				return nil, errors.New("handoff relay: could not initialize state file")
			}
		}
		if e != nil && !errors.Is(e, os.ErrExist) {
			return nil, errors.New("handoff relay: could not initialize state file")
		}
	}
	info, e := root.Lstat(name)
	if e != nil || !info.Mode().IsRegular() || !relayPrivate(path, info, false) {
		return nil, errors.New("handoff relay: state database is missing or unsafe; draft first")
	}
	uri := url.URL{Scheme: "file", Path: filepath.ToSlash(path)}
	if !strings.HasPrefix(uri.Path, "/") {
		uri.Path = "/" + uri.Path
	}
	query := uri.Query()
	query.Set("mode", "rw")
	query.Add("_pragma", "busy_timeout(5000)")
	query.Add("_pragma", "foreign_keys(ON)")
	uri.RawQuery = query.Encode()
	db, e := sql.Open("sqlite", uri.String())
	if e != nil {
		return nil, errors.New("handoff relay: could not open state database")
	}
	db.SetMaxOpenConns(1)
	if e = db.PingContext(ctx); e != nil {
		db.Close()
		return nil, errors.New("handoff relay: could not read state database")
	}
	return db, nil
}
