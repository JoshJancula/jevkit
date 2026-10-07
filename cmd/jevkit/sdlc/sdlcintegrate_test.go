package sdlc

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"

	"github.com/JoshJancula/jevkit/cmd/jevkit/app"

	"github.com/JoshJancula/jevkit/internal/sdlc/adaptive"
)

func TestParsePorcelainZHandlesRenamesAndSpaces(t *testing.T) {
	out := " M a file.go\x00R  new name.go\x00old name.go\x00?? untracked\x00"
	got := parsePorcelainZ(out)
	want := []string{"a file.go", "new name.go", "old name.go", "untracked"}
	if !slices.Equal(got, want) {
		t.Fatalf("parsePorcelainZ = %q, want %q", got, want)
	}
}

func TestApplyIntegrationPathsKeepsFileMode(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("no executable bit on Windows")
	}
	project, worktree := t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(worktree, "run.sh"), []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(project, "run.sh"), []byte("old\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	a := &App{App: &app.App{WorkDir: project}}
	rec := adaptive.IntegrationRecord{PathPlan: []adaptive.PathApply{{Path: "run.sh", Subtask: "s1", Action: "apply"}}}
	byID := map[string]adaptive.SubtaskContribution{"s1": {Workspace: worktree}}
	if err := a.applyIntegrationPaths(rec, byID); err != nil {
		t.Fatal(err)
	}
	fi, err := os.Stat(filepath.Join(project, "run.sh"))
	if err != nil || fi.Mode().Perm() != 0o755 {
		t.Fatalf("mode = %v, %v", fi.Mode(), err)
	}
}
