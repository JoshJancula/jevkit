package usage

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/JoshJancula/jevkit/cmd/jevkit/app"
)

func TestUsageNumberFormats(t *testing.T) {
	for n, want := range map[int64]string{0: "0", 9_999: "9,999", 23_467: "23.5K", 232_965: "233K", 41_940_915: "41.9M", 2_727_179_297: "2.7B"} {
		if got := usageShort(n); got != want {
			t.Errorf("usageShort(%d) = %q, want %q", n, got, want)
		}
	}
	for ms, want := range map[int64]string{0: "0s", 400: "<1s", 42_000: "42s", 192_000: "3m 12s", 3_840_000: "1h 04m", 93_780_000: "26h 03m"} {
		if got := usageDuration(ms); got != want {
			t.Errorf("usageDuration(%d) = %q, want %q", ms, got, want)
		}
	}
	for v, want := range map[float64]string{0: "$0.00", 4.405301: "$4.41", 0.000986: "$0.00099", 0.0042: "$0.0042"} {
		if got := usageUSD(v); got != want {
			t.Errorf("usageUSD(%v) = %q, want %q", v, got, want)
		}
	}
}

func TestWriteTableAlignedRightAlignsMarkedColumns(t *testing.T) {
	var b strings.Builder
	app.WriteTableAligned(&b, []string{"NAME", "CALLS"}, [][]string{{"a", "5"}, {"bb", "1,234"}}, []bool{false, true})
	if !strings.Contains(b.String(), "│ a    │     5 │") || !strings.Contains(b.String(), "│ bb   │ 1,234 │") {
		t.Fatalf("alignment:\n%s", b.String())
	}
}

func TestLoggedElapsedUsesLogStartAndLastLine(t *testing.T) {
	dir := t.TempDir()
	start := time.Date(2026, 10, 1, 12, 0, 0, 0, time.UTC)
	write := func(name, body string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("inv.json", `{"invocation":"inv","startedAt":"`+start.Format(time.RFC3339)+`"}`)
	write("inv.lines.jsonl", `{"at":`+itoa(start.Add(time.Second).UnixNano())+`,"stream":"stdout","text":"a"}`+"\n"+
		`{"at":`+itoa(start.Add(95*time.Second).UnixNano())+`,"stream":"stdout","text":"b"}`+"\n")
	if ms, ok := loggedElapsed(dir, "inv"); !ok || ms != 95_000 {
		t.Fatalf("loggedElapsed = %d %v", ms, ok)
	}
	if _, ok := loggedElapsed(dir, "missing"); ok {
		t.Fatal("pruned logs must leave time unreported")
	}
	if _, ok := loggedElapsed(dir, "../inv"); ok {
		t.Fatal("invocation IDs must not escape the log directory")
	}
}

func itoa(v int64) string { return strconv.FormatInt(v, 10) }
