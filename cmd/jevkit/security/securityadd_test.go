package security

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSecurityEditPreservesPolicyComments(t *testing.T) {
	a := newApp(t)
	path := filepath.Join(a.WorkDir, ".jevkit", "security.yaml")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	before := "# Keep this explanation\nversion: 1\nkillswitch:\n  - 'danger *' # Keep the old rule\n"
	if err := os.WriteFile(path, []byte(before), 0o600); err != nil {
		t.Fatal(err)
	}
	mustRun(t, a, "", 0, "security", "add", "--project", "--killswitch", "risky *")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Keep this explanation", "Keep the old rule", "danger *", "risky *"} {
		if !strings.Contains(string(raw), want) {
			t.Fatalf("lost %q: %s", want, raw)
		}
	}
	mustRun(t, a, "", 0, "security", "remove", "--project", "--killswitch", "risky *")
	raw, err = os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "risky *") || !strings.Contains(string(raw), "Keep the old rule") {
		t.Fatalf("bad removal: %s", raw)
	}
}
