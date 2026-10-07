package agents

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"

	"github.com/JoshJancula/jevkit/internal/fsutil"
)

// Every agent integration edits a config file it does not own. Install
// merges jevkit's entries in and, the first time, saves the file's exact
// prior content beside it; uninstall puts that content back. When no backup
// exists (it was deleted, or the file predates backups), uninstall instead
// strips jevkit's entries and leaves everything else as it is.

// backupSuffix names the sidecar holding a config file's pre-install bytes,
// or absentSentinel when the file did not exist.
const (
	backupSuffix   = ".jevkit-original"
	absentSentinel = "JEVKIT_ABSENT\n"
)

// installFile merges jevkit's entries into the file at path. With
// opts.DryRun it only reports the preview.
func installFile(opts InstallOptions, path string, merge func(existing []byte) ([]byte, error)) error {
	existing, err := fsutil.ReadOptional(path)
	if err != nil {
		return err
	}
	out, err := merge(existing)
	if err != nil {
		return err
	}
	reportPreview(opts, path, existing, out)
	if opts.DryRun || bytes.Equal(existing, out) {
		return nil
	}
	if err := ensureBackup(path, existing); err != nil {
		return err
	}
	return writeFileAtomic(path, out)
}

// uninstallFile restores the file at path from its backup, or strips
// jevkit's entries when there is none. strip returns nil to delete the file.
func uninstallFile(opts InstallOptions, path string, strip func(existing []byte) ([]byte, error)) error {
	existing, err := fsutil.ReadOptional(path)
	if err != nil {
		return err
	}
	bak := path + backupSuffix
	backup, err := fsutil.ReadOptional(bak)
	if err != nil {
		return err
	}
	var after []byte
	switch {
	case backup != nil:
		if string(backup) != absentSentinel {
			after = backup
		}
	case len(bytes.TrimSpace(existing)) == 0:
		return nil // nothing installed and nothing to restore
	default:
		if after, err = strip(existing); err != nil {
			return err
		}
	}
	reportPreview(opts, path, existing, after)
	if opts.DryRun {
		return nil
	}
	switch {
	case after == nil:
		if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	case !bytes.Equal(after, existing):
		if err := writeFileAtomic(path, after); err != nil {
			return err
		}
	}
	if backup != nil {
		return os.Remove(bak)
	}
	return nil
}

// ensureBackup records the pre-install content of path once; later installs
// keep the first snapshot.
func ensureBackup(path string, existing []byte) error {
	bak := path + backupSuffix
	if _, err := os.Stat(bak); err == nil {
		return nil
	} else if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	body := existing
	if len(existing) == 0 {
		if _, err := os.Stat(path); errors.Is(err, fs.ErrNotExist) {
			body = []byte(absentSentinel)
		} else if err != nil {
			return err
		}
	}
	return writeFileAtomic(bak, body)
}

// writeFileAtomic replaces a user config file, keeping its existing mode.
func writeFileAtomic(path string, body []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return fsutil.WriteFile(path, body, fsutil.Perm(path, 0o644))
}

// decodeJSONObject parses a JSON config file, keeping numbers exact. Empty
// input is an empty object.
func decodeJSONObject(data []byte, what string) (map[string]any, error) {
	doc := map[string]any{}
	if len(bytes.TrimSpace(data)) == 0 {
		return doc, nil
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	if err := dec.Decode(&doc); err != nil {
		return nil, fmt.Errorf("%s: not a JSON object: %w", what, err)
	}
	if doc == nil {
		return nil, fmt.Errorf("%s: not a JSON object", what)
	}
	return doc, nil
}

func marshalSettings(v any) ([]byte, error) {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(b, '\n'), nil
}

func asSlice(v any) []any {
	s, _ := v.([]any)
	return s
}

// stripManaged removes jevkit's entries from a hook list. An entry is a hook
// ({"command": ...}) or a matcher group ({"hooks": [hook, ...]}); a group
// whose hooks were all jevkit's is dropped, and anything else is kept as is.
func stripManaged(entries []any, managed func(command string) bool) []any {
	out := make([]any, 0, len(entries))
	for _, e := range entries {
		m, ok := e.(map[string]any)
		if !ok {
			out = append(out, e)
			continue
		}
		if cmd, _ := m["command"].(string); cmd != "" {
			if !managed(cmd) {
				out = append(out, e)
			}
			continue
		}
		hooks, ok := m["hooks"].([]any)
		if !ok {
			out = append(out, e)
			continue
		}
		kept := stripManaged(hooks, managed)
		if len(kept) == 0 {
			continue
		}
		cp := maps.Clone(m)
		cp["hooks"] = kept
		out = append(out, cp)
	}
	return out
}

// stripHookEvents removes jevkit's entries from doc["hooks"][event] for each
// event, dropping lists, the hooks object and (when dropEmpty) the whole
// document once they are empty. A nil result means delete the file.
func stripHookEvents(existing []byte, what string, events []string, managed func(string) bool, dropEmpty bool) ([]byte, error) {
	doc, err := decodeJSONObject(existing, what)
	if err != nil {
		return nil, err
	}
	hooks, _ := doc["hooks"].(map[string]any)
	if hooks == nil {
		return existing, nil
	}
	for _, event := range events {
		if kept := stripManaged(asSlice(hooks[event]), managed); len(kept) > 0 {
			hooks[event] = kept
		} else {
			delete(hooks, event)
		}
	}
	if len(hooks) == 0 {
		delete(doc, "hooks")
	}
	if dropEmpty && len(doc) == 0 {
		return nil, nil
	}
	return marshalSettings(doc)
}

// hookConfigPath is <scope base>/<dir>/<file>, the usual place an agent keeps
// its hooks.
func hookConfigPath(name string, opts InstallOptions, dir, file string) (string, error) {
	base, err := scopeBase(name, ResolveScope(opts), opts, dir)
	if err != nil {
		return "", err
	}
	return filepath.Join(base, file), nil
}

func withBinary(binary, fallback string) string {
	if binary == "" {
		return fallback
	}
	return binary
}

// guarded prefixes a hook command with the injection-guard switch.
func guarded(binary string, guard bool) string {
	if guard {
		return "JEVKIT_INJECTION_GUARD=1 " + binary
	}
	return binary
}
