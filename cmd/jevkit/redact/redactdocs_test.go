package redact

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/JoshJancula/jevkit/internal/redact/config"
)

const redactionDoc = "../../../docs/REDACTION.md"

// fence is one fenced code block of the doc.
type fence struct {
	info string
	body string
	line int
}

func fences(t *testing.T) []fence {
	t.Helper()
	data, err := os.ReadFile(redactionDoc)
	if err != nil {
		t.Fatal(err)
	}
	var out []fence
	var cur *fence
	for i, l := range strings.Split(string(data), "\n") {
		switch {
		case cur == nil && strings.HasPrefix(l, "```"):
			cur = &fence{info: strings.TrimSpace(strings.TrimPrefix(l, "```")), line: i + 1}
		case cur != nil && strings.HasPrefix(l, "```"):
			out = append(out, *cur)
			cur = nil
		case cur != nil:
			cur.body += l + "\n"
		}
	}
	if cur != nil {
		t.Fatalf("unterminated code fence at line %d", cur.line)
	}
	return out
}

// TestRedactionDocYAMLValid checks that every reference yaml fence parses and passes
// schema and semantic validation. A fence tagged "yaml project" is checked as
// an untrusted project file.
func TestRedactionDocYAMLValid(t *testing.T) {
	n := 0
	for _, f := range fences(t) {
		var trusted bool
		switch f.info {
		case "yaml":
			trusted = true
		case "yaml project":
		default:
			continue
		}
		n++
		dir := t.TempDir()
		file := filepath.Join(dir, "redact.yaml")
		if err := os.WriteFile(file, []byte(f.body), 0o600); err != nil {
			t.Fatal(err)
		}
		opts := config.LoadOptions{SaltPath: filepath.Join(dir, "salt")}
		if trusted {
			opts.UserPath = file
		} else {
			opts.ProjectPath = file
		}
		if _, err := config.Load(opts); err != nil {
			t.Errorf("yaml fence at line %d: %v\n%s", f.line, err, f.body)
		}
	}
	if n < 10 {
		t.Errorf("only %d yaml fences found; the doc should show every key", n)
	}
}

// TestRedactionDocSubcommandsExist checks every `jevkit redact <sub>` the doc
// mentions exists, and that the tuning commands are documented.
func TestRedactionDocSubcommandsExist(t *testing.T) {
	data, err := os.ReadFile(redactionDoc)
	if err != nil {
		t.Fatal(err)
	}
	subs := map[string]bool{}
	for _, m := range regexp.MustCompile("jevkit redact ([a-z]+)").FindAllStringSubmatch(string(data), -1) {
		subs[m[1]] = true
	}
	for _, want := range []string{"test", "check", "audit", "last", "purge", "init", "list", "explain", "add"} {
		if !subs[want] {
			t.Errorf("doc never mentions `jevkit redact %s`", want)
		}
	}
	cmd := newApp(t).redactCmd()
	for sub := range subs {
		if c, _, err := cmd.Find([]string{sub}); err != nil || c == cmd {
			t.Errorf("doc mentions `jevkit redact %s`, which does not exist", sub)
		}
	}
}
