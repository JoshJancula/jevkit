package fsutil

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestWriteFileReplacesAndSetsMode(t *testing.T) {
	path := filepath.Join(t.TempDir(), "f.json")
	if err := os.WriteFile(path, []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := WriteFile(path, []byte("new"), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(path)
	if err != nil || string(got) != "new" {
		t.Fatalf("got %q, %v", got, err)
	}
	if fi, _ := os.Stat(path); runtime.GOOS != "windows" && fi.Mode().Perm() != 0o600 {
		t.Fatalf("perm = %o", fi.Mode().Perm())
	}
	entries, _ := os.ReadDir(filepath.Dir(path))
	if len(entries) != 1 {
		t.Fatalf("temp file left behind: %v", entries)
	}
}

func TestPermAndReadOptional(t *testing.T) {
	dir := t.TempDir()
	missing := filepath.Join(dir, "missing")
	if got := Perm(missing, 0o640); got != 0o640 {
		t.Fatalf("Perm(missing) = %o", got)
	}
	if data, err := ReadOptional(missing); data != nil || err != nil {
		t.Fatalf("ReadOptional(missing) = %q, %v", data, err)
	}
}

func TestWithin(t *testing.T) {
	root := filepath.Join(string(filepath.Separator), "a", "b")
	for path, want := range map[string]bool{
		root:                                 true,
		filepath.Join(root, "c"):             true,
		filepath.Join(root, "..", "b2"):      false,
		filepath.Join(root, "..", "..", "x"): false,
		filepath.Join(root, "..c"):           true,
	} {
		if got := Within(root, path); got != want {
			t.Errorf("Within(%q, %q) = %v, want %v", root, path, got, want)
		}
	}
}
