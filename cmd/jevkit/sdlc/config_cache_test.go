package sdlc

import (
	"os"
	"path/filepath"
	"testing"
)

func TestPolicyCacheReloadsAndDoesNotShareMutableValues(t *testing.T) {
	a := newApp(t)
	p, err := a.policy()
	if err != nil {
		t.Fatal(err)
	}
	p.Roles["planner"].Via[0] = "edited"
	fresh, err := a.policy()
	if err != nil || fresh.Roles["planner"].Via[0] == "edited" {
		t.Fatalf("mutable cache: %+v, %v", fresh, err)
	}
	path := a.sdlcPolicyPath()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("version: 1\nmaxAssignments: 17\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	fresh, err = a.policy()
	if err != nil || fresh.MaxAssignments != 17 {
		t.Fatalf("not reloaded: %+v, %v", fresh, err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("version: 1\nmaxAssignments: 18\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, info.ModTime(), info.ModTime()); err != nil {
		t.Fatal(err)
	}
	fresh, err = a.policy()
	if err != nil || fresh.MaxAssignments != 18 {
		t.Fatalf("same-metadata rewrite was missed: %+v, %v", fresh, err)
	}
	if err := os.WriteFile(path, []byte("version: 999\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := a.policy(); err == nil {
		t.Fatal("invalid replacement used stale policy")
	}
}
