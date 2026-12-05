package agents

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// RawResultTTL is how long the saved original of a compacted or withheld
// tool result is kept for the model or a reviewer to read back.
const RawResultTTL = 7 * 24 * time.Hour

// StoreRawResult saves body under <stateDir>/tool-results/<runtime>/ and
// returns its path, which compacted output points to. Each call also prunes
// saved results older than RawResultTTL, at most once an hour.
func StoreRawResult(stateDir, runtime, body string) (string, error) {
	if strings.TrimSpace(stateDir) == "" {
		return "", errors.New("state directory unavailable")
	}
	id := make([]byte, 12)
	if _, err := rand.Read(id); err != nil {
		return "", err
	}
	root := filepath.Join(stateDir, "tool-results")
	dir := filepath.Join(root, runtime)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	path := filepath.Join(dir, hex.EncodeToString(id)+".log")
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		return "", err
	}
	pruneRawResults(root, time.Now())
	return path, nil
}

// pruneRawResults removes saved results older than RawResultTTL. A stamp
// file limits the directory walk to once an hour across hook processes.
func pruneRawResults(root string, now time.Time) {
	stamp := filepath.Join(root, ".pruned")
	if fi, err := os.Stat(stamp); err == nil && now.Sub(fi.ModTime()) < time.Hour {
		return
	}
	if err := os.WriteFile(stamp, nil, 0o600); err != nil {
		return
	}
	_ = os.Chtimes(stamp, now, now)
	_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".log") {
			return nil
		}
		if info, err := d.Info(); err == nil && now.Sub(info.ModTime()) > RawResultTTL {
			_ = os.Remove(path)
		}
		return nil
	})
}

func rawResultTrailer(body, path string) string {
	return strings.TrimRight(body, "\n") + "\n[jevkit: shell output compacted; original: " + path + "]\n"
}

func joinToolStreams(stdout, stderr string) string {
	if stdout != "" && stderr != "" {
		return strings.TrimRight(stdout, "\n") + "\n" + stderr
	}
	return stdout + stderr
}
