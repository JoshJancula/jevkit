package textutil

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestTruncateNeverSplitsRunes(t *testing.T) {
	s := "aé界😀z"
	for n := range len(s) + 2 {
		got := Truncate(s, n)
		if !utf8.ValidString(got) || len(got) > n || !strings.HasPrefix(s, got) {
			t.Fatalf("Truncate(%q, %d) = %q", s, n, got)
		}
	}
	if got := Ellipsis("héllo", 2); got != "h…" {
		t.Fatalf("Ellipsis = %q", got)
	}
	if got := Ellipsis("hi", 2); got != "hi" {
		t.Fatalf("Ellipsis untouched = %q", got)
	}
}

func TestBoundKeepsBothEnds(t *testing.T) {
	text := strings.Repeat("界", 100)
	got := Bound(text, 120, "see logs")
	if len(got) > 120 || !utf8.ValidString(got) || !strings.Contains(got, "omitted; see logs]") {
		t.Fatalf("Bound = %q (%d bytes)", got, len(got))
	}
	if !strings.HasPrefix(got, "界") || !strings.HasSuffix(got, "界") {
		t.Fatalf("Bound lost an end: %q", got)
	}
	if Bound("short", 100, "") != "short" || Bound(text, 0, "") != text {
		t.Fatal("Bound changed text within budget")
	}
	if got := Bound(text, 10, ""); len(got) > 10 || !utf8.ValidString(got) {
		t.Fatalf("degenerate Bound = %q", got)
	}
}

func TestParseBoolAndLookupEnv(t *testing.T) {
	for in, want := range map[string][2]bool{"ON": {true, true}, " no ": {false, true}, "": {false, false}, "maybe": {false, false}} {
		if v, ok := ParseBool(in); v != want[0] || ok != want[1] {
			t.Errorf("ParseBool(%q) = %v, %v", in, v, ok)
		}
	}
	if v, ok := LookupEnv([]string{"A=1", "AB=2", "A=3"}, "A"); v != "3" || !ok {
		t.Fatalf("LookupEnv = %q, %v", v, ok)
	}
	if SHA256Hex([]byte("abc")) != "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad" {
		t.Fatal("SHA256Hex mismatch")
	}
}

func TestPositiveIntFallback(t *testing.T) {
	for _, value := range []string{"", "0", "-1", " 5 ", "1.5", "9223372036854775808"} {
		if got := PositiveInt(value, int64(23)); got != 23 {
			t.Fatalf("PositiveInt(%q) = %d", value, got)
		}
	}
	if got := PositiveInt("42", 23); got != 42 {
		t.Fatalf("valid setting = %d", got)
	}
	if got := PositiveInt("9223372036854775807", int64(23)); got != 9223372036854775807 {
		t.Fatalf("int64 limit = %d", got)
	}
}
