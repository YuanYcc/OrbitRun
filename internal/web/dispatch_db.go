// SPDX-License-Identifier: AGPL-3.0-only
package web

import (
	"database/sql"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/onllm-dev/onwatch/v2/internal/continuation/localstore"
)

// The authenticated desktop dispatch interfaces share a single app-owned
// sidecar, never a caller-supplied location. No permission is implied by opening it.
func (h *Handler) openDispatchDB() (*sql.DB, error) {
	if h.store == nil || h.store.Path() == "" || h.store.Path() == ":memory:" {
		return nil, errors.New("storage unavailable")
	}
	path, e := filepath.Abs(h.store.Path())
	if e != nil {
		return nil, e
	}
	path += ".dispatch.sqlite"
	if _, e = os.Lstat(path); errors.Is(e, os.ErrNotExist) {
		if err := localstore.CreatePrivateFile(path); err != nil && !errors.Is(err, os.ErrExist) {
			return nil, err
		}
	}
	fi, e := os.Lstat(path)
	if e != nil {
		return nil, e
	}
	if !fi.Mode().IsRegular() {
		return nil, errors.New("not a regular dispatch store")
	}
	u := url.URL{Scheme: "file", Path: filepath.ToSlash(path)}
	if !strings.HasPrefix(u.Path, "/") {
		u.Path = "/" + u.Path
	}
	q := u.Query()
	// Queue initialization reads schema before writing. A deferred transaction
	// can fail immediately on that lock upgrade while a background runner is
	// writing, even with a busy timeout. Acquire the writer slot at BEGIN so
	// SQLite can wait without a read lock blocking the other writer's commit.
	q.Set("_txlock", "immediate")
	q.Add("_pragma", "busy_timeout(2500)")
	u.RawQuery = q.Encode()
	db, e := sql.Open("sqlite", u.String())
	if e == nil {
		db.SetMaxOpenConns(1)
	}
	return db, e
}
