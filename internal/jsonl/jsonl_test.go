package jsonl

import (
	"os"
	"path/filepath"
	"sync"
	"testing"
)

type rec struct {
	N int `json:"n"`
}

func TestAppendReadRoundTripSkipsBadLines(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "log.jsonl")
	if got, skipped, err := Read[rec](path); got != nil || skipped != 0 || err != nil {
		t.Fatalf("missing file: %v %d %v", got, skipped, err)
	}
	var wg sync.WaitGroup
	for i := range 20 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := Append(path, rec{N: i}); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = f.WriteString("not json\n\n")
	_ = f.Close()

	got, skipped, err := Read[rec](path)
	if err != nil || len(got) != 20 || skipped != 1 {
		t.Fatalf("Read = %d records, %d skipped, %v", len(got), skipped, err)
	}
}
