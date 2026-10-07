package app

import (
	"os"

	"github.com/JoshJancula/jevkit/internal/sdlc/ledger"
)

// Store opens a run in the configured state directory.
func (a *App) RunStore(id string) *ledger.Store { return ledger.Open(a.SDLCRunsDir(), id) }

// LoadRuns reads valid run directories, skipping incomplete or unreadable runs.
func (a *App) LoadRuns() (map[string]ledger.Run, error) {
	entries, err := os.ReadDir(a.SDLCRunsDir())
	if err != nil {
		return nil, err
	}
	runs := make(map[string]ledger.Run, len(entries))
	for _, entry := range entries {
		if !entry.IsDir() || !RunIDPattern.MatchString(entry.Name()) {
			continue
		}
		if run, err := a.RunStore(entry.Name()).ReadRun(); err == nil {
			runs[run.RunID] = run
		}
	}
	return runs, nil
}
