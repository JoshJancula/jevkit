package agents

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestReplaceCursorToolOutputTextOverwritesTheFieldItRead(t *testing.T) {
	for _, raw := range []string{
		`{"text":"long output"}`,
		`{"output":"long output","exitCode":0}`,
		`{"result":{"success":{"content":"long output"}}}`,
		`{"content":[{"type":"text","text":"long output"}]}`,
	} {
		text, output, ok := extractCursorToolOutput(json.RawMessage(raw))
		if !ok || text != "long output" {
			t.Fatalf("%s: extract = %q, %v", raw, text, ok)
		}
		updated := replaceCursorToolOutputText(output, "short")
		b, _ := json.Marshal(updated)
		if strings.Contains(string(b), "long output") {
			t.Fatalf("%s: original text survived replacement: %s", raw, b)
		}
		var obj map[string]any
		_ = json.Unmarshal(b, &obj)
		if got, _ := cursorOutputText(obj); got != "short" {
			t.Fatalf("%s: replaced text = %q", raw, got)
		}
	}
}
