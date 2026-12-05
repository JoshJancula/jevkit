package security

import (
	"path/filepath"
	"time"

	"github.com/JoshJancula/jevkit/internal/jsonl"
)

// recordShadow is local telemetry only. A log failure never changes the
// command's allow/deny result.
func recordShadow(stateDir, reason, runtime string) {
	if stateDir == "" {
		return
	}
	_ = jsonl.Append(filepath.Join(stateDir, "jevkit", "security-shadow.jsonl"), map[string]any{
		"timestamp": time.Now().UTC().Format(time.RFC3339),
		"reason":    reason, "runtime": runtime,
	})
}
