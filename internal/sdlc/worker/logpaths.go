package worker

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

var invocationPattern = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._-]*$`)

type LogFiles struct{ Meta, Stdout, Stderr, Lines string }

// LogPaths describes the saved files of an invocation. IDs must be validated
// before calling it with externally supplied metadata.
func LogPaths(dir, invocation string) LogFiles {
	base := filepath.Join(dir, invocation)
	return LogFiles{base + ".json", base + ".stdout", base + ".stderr", base + ".lines.jsonl"}
}

// ListLogMetas skips incomplete metadata and IDs that could escape dir.
func ListLogMetas(dir string) ([]LogMeta, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var out []LogMeta
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(dir, entry.Name()))
		if err != nil {
			continue
		}
		var meta LogMeta
		if json.Unmarshal(raw, &meta) != nil || !invocationPattern.MatchString(meta.Invocation) {
			continue
		}
		out = append(out, meta)
	}
	return out, nil
}
