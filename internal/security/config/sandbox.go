package config

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/JoshJancula/jevkit/internal/fsutil"

	"github.com/JoshJancula/jevkit/internal/globmatch"
)

// Guard is a path-reference heuristic, not an operating-system sandbox.
type Guard struct {
	Workspace string
	AllowRead []string
}

var pathReference = regexp.MustCompile(`(?:^|[\s"'=;|()])((?:[A-Za-z]:[\\/]|\\\\|/|~/|\.\.[\\/]|\.[\\/])[^\s"';&|()]*)`)
var parentReference = regexp.MustCompile(`(?:^|[\s"'=;|()])([^\s"';&|()]*\.\.[^\s"';&|()]*)`)

func (g Guard) Check(text string) (string, bool) {
	r := g.resolve()
	seen := map[string]bool{}
	for _, match := range pathReference.FindAllStringSubmatch(text, -1) {
		raw := strings.TrimRight(match[1], ",:")
		if raw == "" {
			continue
		}
		seen[raw] = true
		if violation, ok := r.check(raw); !ok {
			return violation, false
		}
	}
	for _, match := range parentReference.FindAllStringSubmatch(text, -1) {
		raw := strings.TrimRight(match[1], ",:")
		if seen[raw] || !hasParentSegment(raw) {
			continue
		}
		if violation, ok := r.check(raw); !ok {
			return violation, false
		}
	}
	return "", true
}

func hasParentSegment(path string) bool {
	return slices.Contains(strings.FieldsFunc(path, func(r rune) bool { return r == '/' || r == '\\' }), "..")
}

func (g Guard) CheckPath(path string) (string, bool) {
	return g.resolve().check(path)
}

// resolvedGuard is a Guard with its workspace, home directory and allow-read
// entries resolved once, so checking every path in a command does not repeat
// the symlink resolution and glob compilation.
type resolvedGuard struct {
	workspace string // empty when unavailable
	home      string
	globs     []*regexp.Regexp
	dirs      []string
}

func (g Guard) resolve() *resolvedGuard {
	r := &resolvedGuard{}
	if ws, err := resolvePath(g.Workspace); err == nil {
		r.workspace = ws
	}
	r.home, _ = os.UserHomeDir()
	for _, allowed := range g.AllowRead {
		if allowed == "" {
			continue
		}
		if rest, ok := strings.CutPrefix(allowed, "~/"); ok {
			allowed = filepath.Join(r.home, rest)
		}
		if strings.ContainsAny(allowed, "*?") {
			if re, err := globmatch.Compile(allowed); err == nil {
				r.globs = append(r.globs, re)
			}
		} else if dir, err := resolvePath(allowed); err == nil {
			r.dirs = append(r.dirs, dir)
		}
	}
	return r
}

func (r *resolvedGuard) check(path string) (string, bool) {
	if r.workspace == "" {
		return "workspace is unavailable", false
	}
	if rest, ok := strings.CutPrefix(path, "~/"); ok {
		if r.home == "" {
			return path, false
		}
		path = filepath.Join(r.home, rest)
	}
	if !filepath.IsAbs(path) {
		path = r.workspace + string(filepath.Separator) + path
	}
	absolute, err := resolvePath(path)
	if err != nil {
		return path, false
	}
	if fsutil.Within(r.workspace, absolute) {
		return "", true
	}
	for _, re := range r.globs {
		if re.MatchString(absolute) {
			return "", true
		}
	}
	for _, dir := range r.dirs {
		if fsutil.Within(dir, absolute) {
			return "", true
		}
	}
	return fmt.Sprintf("path %q escapes workspace %q", absolute, r.workspace), false
}

func (g Guard) CheckWorkDir(dir string) (string, bool) {
	workspace, err := resolvePath(g.Workspace)
	if err != nil {
		return "workspace is unavailable", false
	}
	absolute, err := resolvePath(dir)
	if err != nil || !fsutil.Within(workspace, absolute) {
		return fmt.Sprintf("working directory %q escapes workspace %q", dir, workspace), false
	}
	return "", true
}

func resolvePath(path string) (string, error) {
	if path == "" {
		return "", fmt.Errorf("empty path")
	}
	// Windows accepts both separators. Normalize without cleaning so a parent
	// segment after a symlink is still resolved in order.
	path = filepath.FromSlash(path)
	absolute := path
	if !filepath.IsAbs(path) {
		wd, err := os.Getwd()
		if err != nil {
			return "", err
		}
		// String concatenation preserves parent segments until symlink
		// resolution; filepath.Join would clean them too early.
		absolute = wd + string(filepath.Separator) + path
	}
	volume := filepath.VolumeName(absolute)
	current := volume + string(filepath.Separator)
	rest := strings.TrimPrefix(absolute, current)
	for segment := range strings.SplitSeq(rest, string(filepath.Separator)) {
		switch segment {
		case "", ".":
			continue
		case "..":
			current = filepath.Dir(current)
		default:
			next := filepath.Join(current, segment)
			if real, err := filepath.EvalSymlinks(next); err == nil {
				current = real
			} else {
				current = next
			}
		}
	}
	return filepath.Clean(current), nil
}
