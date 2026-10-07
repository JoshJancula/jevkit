package sdlc

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"time"

	"github.com/JoshJancula/jevkit/cmd/jevkit/app"
)

// editDiffLines renders an Edit/Write tool call as a unified-style diff. The
// common head and tail stay as context so the changed span reads in place.
func editDiffLines(path, oldText, newText string) []string {
	a, b := app.SplitLines(oldText), app.SplitLines(newText)
	head := 0
	for head < len(a) && head < len(b) && a[head] == b[head] {
		head++
	}
	tail := 0
	for tail < len(a)-head && tail < len(b)-head && a[len(a)-1-tail] == b[len(b)-1-tail] {
		tail++
	}
	out := []string{"--- " + path, "+++ " + path, "@@"}
	for _, l := range a[max(0, head-app.DiffContext):head] {
		out = append(out, " "+l)
	}
	for _, l := range a[head : len(a)-tail] {
		out = append(out, "-"+l)
	}
	for _, l := range b[head : len(b)-tail] {
		out = append(out, "+"+l)
	}
	for _, l := range a[len(a)-tail : min(len(a), len(a)-tail+app.DiffContext)] {
		out = append(out, " "+l)
	}
	if len(out) > 400 {
		out = append(out[:400], "… more in sdlc logs")
	}
	return out
}

type watchDiffKey struct {
	dir, path string
	mod       time.Time
	size      int64
}

var watchDiffCache = struct {
	sync.Mutex
	m map[watchDiffKey][]string
}{m: map[watchDiffKey][]string{}}

const maxWatchDiffLines = 300

// watchWorkDiff shows each changed file's current diff against HEAD. Runtimes
// such as Codex report only paths for an edit, so the watcher asks Git. The
// result is cached per file state because the view redraws every second.
func watchWorkDiff(workDir string, paths []string) []string {
	var out []string
	for _, path := range paths {
		if len(out) >= maxWatchDiffLines*2 {
			out = append(out, "… more changes in the workspace")
			break
		}
		key := watchDiffKey{dir: workDir, path: path}
		if info, err := os.Stat(filepath.Join(workDir, path)); err == nil {
			key.mod, key.size = info.ModTime(), info.Size()
		}
		watchDiffCache.Lock()
		cached, ok := watchDiffCache.m[key]
		watchDiffCache.Unlock()
		if !ok {
			cached = gitFileDiff(workDir, path, key.size > 0 || !key.mod.IsZero())
			watchDiffCache.Lock()
			if len(watchDiffCache.m) > 256 {
				clear(watchDiffCache.m)
			}
			watchDiffCache.m[key] = cached
			watchDiffCache.Unlock()
		}
		out = append(out, cached...)
	}
	return out
}

func gitFileDiff(workDir, path string, exists bool) []string {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	git := func(args ...string) ([]byte, error) {
		cmd := exec.CommandContext(ctx, "git", append([]string{"-c", "core.quotepath=off", "--no-pager"}, args...)...)
		cmd.Dir = workDir
		return cmd.Output()
	}
	raw, err := git("diff", "--no-ext-diff", "--no-textconv", "--no-color", "--unified=3", "HEAD", "--", path)
	if err != nil {
		return nil
	}
	if len(raw) == 0 && exists {
		if _, err := git("ls-files", "--error-unmatch", "--", path); err != nil {
			// Untracked: --no-index exits 1 whenever the files differ.
			raw, _ = git("diff", "--no-index", "--no-color", "--unified=3", "--", os.DevNull, path)
		}
	}
	if len(raw) > 64<<10 {
		raw = raw[:64<<10]
	}
	lines := app.SplitLines(string(raw))
	if len(lines) > maxWatchDiffLines {
		lines = append(lines[:maxWatchDiffLines], "… more of "+path+" in the workspace")
	}
	return lines
}
