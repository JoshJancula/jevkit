package sdlc

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/JoshJancula/jevkit/internal/sdlc/worker"
)

func TestWatchCacheRefreshesOutputAndInvocationState(t *testing.T) {
	a := newApp(t)
	agent := watchAgent{dir: t.TempDir(), meta: worker.LogMeta{Invocation: "invocation"}, active: true, current: "Waiting for runtime activity"}
	path := filepath.Join(agent.dir, "invocation.lines.jsonl")
	write := func(text string) {
		t.Helper()
		raw, err := json.Marshal(worker.LogLine{Stream: "stderr", Text: text})
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, append(raw, '\n'), 0o600); err != nil {
			t.Fatal(err)
		}
		// Explicit timestamps also cover same-size replacement on coarse filesystems.
		at := time.Now().Add(time.Duration(len(text)) * time.Second)
		if err := os.Chtimes(path, at, at); err != nil {
			t.Fatal(err)
		}
	}
	write("first")
	if got := a.loadWatchAgent(agent); !strings.Contains(got.current, "first") {
		t.Fatalf("missing first output: %+v", got)
	}
	if got := a.loadWatchAgent(agent); !strings.Contains(got.current, "first") {
		t.Fatalf("cache lost output: %+v", got)
	}
	write("second")
	if got := a.loadWatchAgent(agent); !strings.Contains(got.current, "second") {
		t.Fatalf("stale output: %+v", got)
	}
	agent.active = false
	if got := a.loadWatchAgent(agent); got.current != "Invocation finished" {
		t.Fatalf("stale invocation state: %+v", got)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	agent.active = true
	if got := a.loadWatchAgent(agent); len(got.history) != 0 {
		t.Fatalf("deleted log retained: %+v", got)
	}
}
