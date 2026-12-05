package app

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	"github.com/JoshJancula/jevkit/internal/redact/audit"

	"github.com/JoshJancula/jevkit/internal/textutil"

	"github.com/JoshJancula/jevkit/internal/jev"
	"github.com/JoshJancula/jevkit/internal/redact"
)

// ReadInputSource reads path (or stdin, for "-"), bounded by maxTestInput.
func ReadInputSource(a *App, path string) (string, error) {
	in := a.Stdin
	if path != "-" {
		f, err := os.Open(path)
		if err != nil {
			return "", Failf("could not read %s: %v", path, err)
		}
		defer func() { _ = f.Close() }()
		in = f
	}
	data, err := io.ReadAll(io.LimitReader(in, MaxTestInput+1))
	if err != nil {
		return "", Failf("could not read input: %v", err)
	}
	if len(data) > MaxTestInput {
		return "", Failf("input larger than %d bytes", MaxTestInput)
	}
	return string(data), nil
}

// RedactText redacts a State or Instructions value: literal JSON text (the
// same shapes wireText treats as literal) is redacted recursively while
// preserving its JSON shape; anything else is redacted as a plain string,
// matching how the value will actually reach the wire. The redaction is
// noted on ctx for the audit log.
func RedactText(ctx context.Context, r *redact.Redactor, s string) (string, error) {
	if jev.IsLiteralJSON(s) {
		out, hits, err := r.ApplyJSON([]byte(strings.TrimSpace(s)))
		if err != nil {
			return "", err
		}
		audit.Note(ctx, s, string(out), hits)
		return string(out), nil
	}
	res, err := r.Apply(s)
	if err != nil {
		return "", err
	}
	audit.Note(ctx, s, res.Text, res.Hits)
	return res.Text, nil
}

func Truthy(value string) bool { return textutil.Truthy(value) }

func OrUnknown(s string) string {
	if s == "" {
		return "no reason recorded"
	}
	return s
}

func UsageCount(known int64, unknown int) string {
	if unknown > 0 {
		if known == 0 {
			return fmt.Sprintf("— (%d unavailable)", unknown)
		}
		return fmt.Sprintf("%s (+%d unavailable)", FormatInt(known), unknown)
	}
	return FormatInt(known)
}

func FormatInt(n int64) string {
	digits := strconv.FormatInt(n, 10)
	start := 0
	if digits[0] == '-' {
		start = 1
	}
	groups := (len(digits) - start - 1) / 3
	if groups == 0 {
		return digits
	}

	formatted := make([]byte, 0, len(digits)+groups)
	formatted = append(formatted, digits[:start]...)
	for i := start; i < len(digits); i++ {
		if i > start && (len(digits)-i)%3 == 0 {
			formatted = append(formatted, ',')
		}
		formatted = append(formatted, digits[i])
	}
	return string(formatted)
}

// MaxTestInput bounds what `redact test` reads.
const MaxTestInput = 8 << 20

func RedactRawJSON(r *redact.Redactor, raw json.RawMessage) (json.RawMessage, error) {
	if len(raw) == 0 {
		return raw, nil
	}
	out, _, err := r.ApplyJSON(raw)
	if err != nil {
		return nil, err
	}
	return out, nil
}

// PrintJSON writes an indented JSON value followed by a newline.
func (a *App) PrintJSON(v any) error {
	enc := json.NewEncoder(a.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

// ValidateFormat checks the common CLI output formats.
func ValidateFormat(format string) error {
	if format != "text" && format != "json" {
		return Usagef("--format must be text or json")
	}
	return nil
}
