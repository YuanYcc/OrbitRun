// SPDX-License-Identifier: AGPL-3.0-only
package web

import (
	"database/sql"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"strings"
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
		f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if err == nil {
			if e = f.Close(); e != nil {
				return nil, e
			}
		} else if !errors.Is(err, os.ErrExist) {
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
	q.Add("_pragma", "busy_timeout(2500)")
	u.RawQuery = q.Encode()
	db, e := sql.Open("sqlite", u.String())
	if e == nil {
		db.SetMaxOpenConns(1)
	}
	return db, e
}
