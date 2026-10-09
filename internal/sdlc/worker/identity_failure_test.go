package worker

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestCaptureIdentityDoesNotHideSnapshotFailure(t *testing.T) {
	workspace := t.TempDir()
	initGitRepo(t, workspace)
	missing := filepath.Join(t.TempDir(), "missing")
	t.Setenv("TMPDIR", missing)
	t.Setenv("TMP", missing)
	t.Setenv("TEMP", missing)
	if identity, err := CaptureWorktreeIdentity(context.Background(), workspace); err == nil || identity != "" {
		t.Fatalf("snapshot failure became a usable identity: %q, %v", identity, err)
	}
	// Restore a valid temp location for the explicit non-Git fallback.
	temp := filepath.Dir(missing)
	for _, key := range []string{"TMPDIR", "TMP", "TEMP"} {
		t.Setenv(key, temp)
	}
	nonGit := filepath.Join(temp, "non-git")
	if err := os.Mkdir(nonGit, 0o700); err != nil {
		t.Fatal(err)
	}
	if identity, err := CaptureWorktreeIdentity(context.Background(), nonGit); err != nil || identity == "" {
		t.Fatalf("non-git: %q, %v", identity, err)
	}
}
