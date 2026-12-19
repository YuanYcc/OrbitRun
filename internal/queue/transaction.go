// SPDX-License-Identifier: AGPL-3.0-only

package queue

import (
	"context"
	"os"
	"path/filepath"
	"time"
)

// Update serializes the entire read-modify-write operation across HTTP and CLI
// writers. The lock lives on a separate, stable inode because Save replaces
// the queue by rename. Never remove that file while another writer may wait.
func Update(ctx context.Context, path string, edit func(*File) (bool, error)) (File, error) {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return File{}, err
	}
	lock, err := os.OpenFile(path+".lock", os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return File{}, err
	}
	defer lock.Close() // Also releases the OS lock if a callback fails.
	for {
		if err := ctx.Err(); err != nil {
			return File{}, err
		}
		locked, err := tryLock(lock)
		if err != nil {
			return File{}, err
		}
		if locked {
			break
		}
		select {
		case <-ctx.Done():
			return File{}, ctx.Err()
		case <-time.After(10 * time.Millisecond):
		}
	}
	f, err := Load(path)
	if err != nil {
		return File{}, err
	}
	changed, err := edit(&f)
	if err != nil {
		return File{}, err
	}
	if !changed {
		return f, nil
	}
	if err := ctx.Err(); err != nil {
		return File{}, err
	}
	if err := Save(path, f); err != nil {
		return File{}, err
	}
	return f, nil
}
