// Package jsonl appends to and reads the JSON-lines logs jevkit keeps under
// its state directory.
package jsonl

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/JoshJancula/jevkit/internal/filelock"
)

// Append writes v as one line of path under an exclusive lock on
// path+".lock", so concurrent writers never interleave. The parent directory
// is created 0700 and the file 0600.
func Append(path string, v any) error {
	return AppendWithLock(path, path+".lock", v)
}

// AppendWithLock uses a caller-owned lock path, allowing run ledgers to keep
// locks outside directories that can be pruned while other processes wait.
func AppendWithLock(path, lockPath string, v any) error {
	line, err := json.Marshal(v)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	l, err := filelock.Acquire(lockPath)
	if err != nil {
		return err
	}
	defer l.Release()
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	if _, err := f.Write(append(line, '\n')); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}

// Read decodes each line of path as a T, in file order. Blank lines are
// ignored and lines that fail to decode are counted in skipped. A missing
// file is empty, not an error.
func Read[T any](path string) (out []T, skipped int, err error) {
	f, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, 0, nil
	}
	if err != nil {
		return nil, 0, err
	}
	defer func() { _ = f.Close() }()
	r := bufio.NewReader(f)
	for {
		line, err := r.ReadBytes('\n')
		if line = bytes.TrimSpace(line); len(line) > 0 {
			var v T
			if json.Unmarshal(line, &v) == nil {
				out = append(out, v)
			} else {
				skipped++
			}
		}
		if err == io.EOF {
			return out, skipped, nil
		}
		if err != nil {
			return out, skipped, err
		}
	}
}
