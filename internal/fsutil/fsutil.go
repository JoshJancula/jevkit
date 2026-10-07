// Package fsutil holds the file helpers shared across jevkit.
package fsutil

import (
	"os"
	"path/filepath"
	"runtime"
)

// WriteFile atomically replaces path with data: it writes a synced temp file
// beside path with mode perm and renames it into place, so a reader never sees
// a partial file. The parent directory must exist.
func WriteFile(path string, data []byte, perm os.FileMode) error {
	tmp, err := Stage(path, data, perm)
	if err != nil {
		return err
	}
	return Commit(tmp, path)
}

// Stage writes data to a synced temp file beside path and returns its name,
// for callers that validate the staged file before calling Commit.
func Stage(path string, data []byte, perm os.FileMode) (string, error) {
	f, err := os.CreateTemp(filepath.Dir(path), ".jevkit-*.tmp")
	if err != nil {
		return "", err
	}
	name := f.Name()
	fail := func(err error) (string, error) {
		_ = f.Close()
		_ = os.Remove(name)
		return "", err
	}
	// Windows only honours the read-only bit, so a failed chmod there is not
	// worth failing the write over.
	if err := f.Chmod(perm); err != nil && runtime.GOOS != "windows" {
		return fail(err)
	}
	if _, err := f.Write(data); err != nil {
		return fail(err)
	}
	if err := f.Sync(); err != nil {
		return fail(err)
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(name)
		return "", err
	}
	return name, nil
}

// Commit renames a file from Stage over path, removing it on failure.
func Commit(tmp, path string) error {
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}
