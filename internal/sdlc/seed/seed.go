// Package seed parses `sdlc start --file` arguments.
package seed

import (
	"fmt"
	"strings"
)

// FileArg is one parsed `--file` value.
type FileArg struct {
	// Path is the local source file to seed.
	Path string
	// Artifact is the explicit "=artifact" target; empty for a bare --file,
	// which resolves only when the workflow declares exactly one seedable
	// artifact.
	Artifact string
}

// ParseFileArg parses "path" or "path=artifact". The split is on the last
// "=", so a path containing "=" before an explicit artifact name still
// parses correctly.
func ParseFileArg(raw string) (FileArg, error) {
	if raw == "" {
		return FileArg{}, fmt.Errorf("seed: --file value must not be empty")
	}
	if i := strings.LastIndex(raw, "="); i >= 0 {
		path, artifact := raw[:i], raw[i+1:]
		if path == "" || artifact == "" {
			return FileArg{}, fmt.Errorf("seed: --file %q: both the path and the artifact name must be non-empty", raw)
		}
		return FileArg{Path: path, Artifact: artifact}, nil
	}
	return FileArg{Path: raw}, nil
}
