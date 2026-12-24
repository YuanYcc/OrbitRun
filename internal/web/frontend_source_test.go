package web

import (
	"io/fs"
	"os"
	"path/filepath"
)

// frontendSource reads the real dashboard modules for source-level assertions.
// Runtime tests import the modules directly in Vitest. The embedded bundle has
// separate HTTP and browser checks.
func frontendSource() ([]byte, error) {
	var out []byte
	err := filepath.WalkDir("frontend", func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			switch entry.Name() {
			case "node_modules", "test":
				return filepath.SkipDir
			}
			return nil
		}
		if filepath.Ext(path) != ".js" {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		out = append(out, data...)
		out = append(out, '\n')
		return nil
	})
	return out, err
}
