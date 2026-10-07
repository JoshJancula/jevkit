package audit

import (
	"bytes"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"slices"
	"time"

	"github.com/JoshJancula/jevkit/internal/filelock"
	"github.com/JoshJancula/jevkit/internal/fsutil"
)

// Purge removes audit records older than before, or every record when before
// is zero, and reports how many it removed. Lines it cannot parse have no
// time, so they are removed only by a full purge. It holds the same lock as
// Append, so a send during a purge is never lost.
func (l *Log) Purge(before time.Time) (removed int, err error) {
	lock, err := filelock.Acquire(l.Path + ".lock")
	if errors.Is(err, fs.ErrNotExist) {
		return 0, nil // no state directory, so no log
	}
	if err != nil {
		return 0, err
	}
	defer lock.Release()
	data, err := os.ReadFile(l.Path)
	if errors.Is(err, fs.ErrNotExist) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	var kept bytes.Buffer
	for line := range bytes.Lines(data) {
		if len(bytes.TrimSpace(line)) == 0 {
			continue
		}
		var r Record
		if !before.IsZero() && (json.Unmarshal(line, &r) != nil || !r.Time.Before(before)) {
			kept.Write(line)
			continue
		}
		removed++
	}
	if kept.Len() == 0 {
		if err := os.Remove(l.Path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return 0, err
		}
		return removed, nil
	}
	if removed == 0 {
		return 0, nil
	}
	return removed, fsutil.WriteFile(l.Path, kept.Bytes(), 0o600)
}

// Purge removes stored payloads older than before, or all of them when before
// is zero, and reports how many it removed, counting any that had already
// expired. It works whether or not review mode is on, so payloads stored
// earlier can always be deleted.
func (r *Review) Purge(before time.Time) (removed int, err error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	data, err := os.ReadFile(r.Path)
	if errors.Is(err, fs.ErrNotExist) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	var stored []Entry
	_ = json.Unmarshal(data, &stored) // a corrupt store is purged whole
	kept, _, err := r.load()
	if err != nil {
		return 0, err
	}
	if before.IsZero() {
		kept = nil
	}
	kept = slices.DeleteFunc(kept, func(e Entry) bool { return e.Time.Before(before) })
	return max(len(stored)-len(kept), 0), r.save(kept)
}
