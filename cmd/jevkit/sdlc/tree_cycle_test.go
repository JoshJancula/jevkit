package sdlc

import (
	"testing"
	"time"
)

func TestRunTreeStopsAtRepeatedRun(t *testing.T) {
	a := newApp(t)
	seedRun(t, a, "run-a", "run-b", time.Now())
	seedRun(t, a, "run-b", "run-a", time.Now())
	runs, err := a.sdlcTree("run-a")
	if err != nil || len(runs) != 2 {
		t.Fatalf("tree: %v, %v", runs, err)
	}
	runs, err = newSdlcTreeWatcher("run-a").refresh(a)
	if err != nil || len(runs) != 2 {
		t.Fatalf("watch tree: %v, %v", runs, err)
	}
}
