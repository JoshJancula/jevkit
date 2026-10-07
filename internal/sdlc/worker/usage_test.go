package worker

import (
	"os"
	"path/filepath"
	"testing"
)

func TestFailedUsageParsesPerRuntimeCacheFields(t *testing.T) {
	tests := []struct {
		name        string
		runtime     string
		fixture     string
		input       int64
		output      int64
		cacheRead   *int64
		cacheCreate *int64
		provenance  string
		cost        *float64
	}{
		{
			name: "claude result cache", runtime: "claude", fixture: "claude.result.jsonl",
			input: 51, output: 20, cacheRead: new(int64(147615)), cacheCreate: new(int64(12190)),
			provenance: ProvenanceClaudeResult, cost: new(0.042),
		},
		{
			name: "claude without cache stays nil", runtime: "claude", fixture: "claude.no-cache.jsonl",
			input: 12, output: 4, provenance: ProvenanceClaudeResult,
		},
		{
			name: "codex cached_input_tokens is cache-read only", runtime: "codex", fixture: "codex.turn.completed.jsonl",
			input: 1200, output: 40, cacheRead: new(int64(900)), provenance: ProvenanceCodexTurnCompleted,
		},
		{
			name: "cursor camelCase cache read/write", runtime: "cursor", fixture: "cursor.result.jsonl",
			input: 1227, output: 13, cacheRead: new(int64(10624)), cacheCreate: new(int64(3136)),
			provenance: ProvenanceCursorResult,
		},
		{
			name: "opencode accumulates cache across step_finish", runtime: "opencode", fixture: "opencode.step_finish.jsonl",
			input: 711, output: 10, cacheRead: new(int64(21415)), cacheCreate: new(int64(100)),
			provenance: ProvenanceOpenCodeStepFinish, cost: new(0.0015),
		},
		{
			name: "antigravity omits cache when absent", runtime: "antigravity", fixture: "antigravity.result.jsonl",
			input: 30, output: 7, provenance: ProvenanceAntigravityResult,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			raw, err := os.ReadFile(filepath.Join("testdata", "usage", tc.fixture))
			if err != nil {
				t.Fatal(err)
			}
			got := failedUsage(tc.runtime, raw)
			if got.InputTokens == nil || *got.InputTokens != tc.input {
				t.Fatalf("input: got %v want %d", got.InputTokens, tc.input)
			}
			if got.OutputTokens == nil || *got.OutputTokens != tc.output {
				t.Fatalf("output: got %v want %d", got.OutputTokens, tc.output)
			}
			assertOptionalInt64(t, "cache-read", got.CacheReadTokens, tc.cacheRead)
			assertOptionalInt64(t, "cache-creation", got.CacheCreationTokens, tc.cacheCreate)
			if got.UsageProvenance != tc.provenance {
				t.Fatalf("provenance: got %q want %q", got.UsageProvenance, tc.provenance)
			}
			if tc.cost != nil {
				if !got.CostReported || got.CostUSD != *tc.cost {
					t.Fatalf("cost: reported=%v usd=%v want %v", got.CostReported, got.CostUSD, *tc.cost)
				}
			}
		})
	}
}

func assertOptionalInt64(t *testing.T, label string, got, want *int64) {
	t.Helper()
	if want == nil {
		if got != nil {
			t.Fatalf("%s: want nil, got %d", label, *got)
		}
		return
	}
	if got == nil || *got != *want {
		t.Fatalf("%s: got %v want %d", label, got, *want)
	}
}
