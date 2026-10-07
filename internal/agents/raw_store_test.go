package agents

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestStoreRawResultPrunesExpiredResults(t *testing.T) {
	state := t.TempDir()
	old, err := StoreRawResult(state, "claude", "old output")
	if err != nil {
		t.Fatal(err)
	}
	expired := time.Now().Add(-RawResultTTL - time.Hour)
	if err := os.Chtimes(old, expired, expired); err != nil {
		t.Fatal(err)
	}
	// The first store stamped the prune; age the stamp so the next store walks.
	stamp := filepath.Join(state, "tool-results", ".pruned")
	if err := os.Chtimes(stamp, expired, expired); err != nil {
		t.Fatal(err)
	}
	fresh, err := StoreRawResult(state, "cursor", "new output")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(old); !os.IsNotExist(err) {
		t.Fatalf("expired result not pruned: %v", err)
	}
	if got, err := os.ReadFile(fresh); err != nil || string(got) != "new output" {
		t.Fatalf("fresh result = %q, %v", got, err)
	}
}
