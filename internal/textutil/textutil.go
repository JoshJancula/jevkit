// Package textutil holds the small string helpers shared across jevkit.
package textutil

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Truncate cuts s to at most n bytes without splitting a UTF-8 sequence.
func Truncate(s string, n int) string {
	if n < 0 {
		n = 0
	}
	if len(s) <= n {
		return s
	}
	return s[:floorRune(s, n)]
}

// Ellipsis is Truncate followed by "…" when s was cut.
func Ellipsis(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return Truncate(s, n) + "…"
}

// Bound keeps the head and tail of text within maxBytes, replacing the middle
// with a marker naming how much was dropped; note, when set, is added to the
// marker. maxBytes <= 0 means unbounded. Neither end splits a UTF-8 sequence.
func Bound(text string, maxBytes int, note string) string {
	if maxBytes <= 0 || len(text) <= maxBytes {
		return text
	}
	if note != "" {
		note = "; " + note
	}
	marker := fmt.Sprintf("\n...[%d bytes omitted%s]...\n", len(text)-maxBytes, note)
	if len(marker) >= maxBytes {
		return Truncate(text, maxBytes)
	}
	remaining := maxBytes - len(marker)
	head := floorRune(text, remaining/2)
	tail := max(ceilRune(text, len(text)-(remaining-head)), head)
	return text[:head] + marker + text[tail:]
}

// SHA256Hex is the lowercase hex SHA-256 digest of data.
func SHA256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// ParseBool reads a 1/true/yes/on or 0/false/no/off switch, ignoring case and
// surrounding space. ok is false for anything else, including "".
func ParseBool(v string) (value, ok bool) {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "1", "true", "yes", "on":
		return true, true
	case "0", "false", "no", "off":
		return false, true
	}
	return false, false
}

// Truthy reports whether v is an "on" switch value.
func Truthy(v string) bool {
	on, _ := ParseBool(v)
	return on
}

// LookupEnv returns the last KEY=value entry for key in environ, as the
// process environment would resolve it.
func LookupEnv(environ []string, key string) (string, bool) {
	for _, e := range slices.Backward(environ) {
		if v, ok := strings.CutPrefix(e, key+"="); ok {
			return v, true
		}
	}
	return "", false
}

// floorRune returns the largest index <= n that starts a rune.
func floorRune(s string, n int) int {
	if n >= len(s) {
		return len(s)
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return max(n, 0)
}

// ceilRune returns the smallest index >= n that starts a rune.
func ceilRune(s string, n int) int {
	n = max(n, 0)
	for n < len(s) && !utf8.RuneStart(s[n]) {
		n++
	}
	return min(n, len(s))
}

// ShortHex clips a displayed digest to n characters.
func ShortHex(value string, n int) string { return Truncate(strings.TrimSpace(value), n) }

// PositiveInt parses a positive decimal setting, keeping fallback for invalid,
// nonpositive or overflowing values.
func PositiveInt[T ~int | ~int64](value string, fallback T) T {
	n, err := strconv.ParseInt(value, 10, 64)
	parsed := T(n)
	if err != nil || n <= 0 || int64(parsed) != n {
		return fallback
	}
	return parsed
}
