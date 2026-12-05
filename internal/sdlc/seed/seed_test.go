package seed

import "testing"

func TestParseFileArg(t *testing.T) {
	cases := []struct {
		raw, path, artifact string
	}{
		{"plan.md", "plan.md", ""},
		{"plan.md=spec.md", "plan.md", "spec.md"},
		{"./dir=with=equals/plan.md=spec.md", "./dir=with=equals/plan.md", "spec.md"},
	}
	for _, tc := range cases {
		got, err := ParseFileArg(tc.raw)
		if err != nil {
			t.Fatalf("ParseFileArg(%q): %v", tc.raw, err)
		}
		if got.Path != tc.path || got.Artifact != tc.artifact {
			t.Errorf("ParseFileArg(%q) = %+v, want {%q %q}", tc.raw, got, tc.path, tc.artifact)
		}
	}
}

func TestParseFileArgRejectsEmpty(t *testing.T) {
	for _, raw := range []string{"", "=spec.md", "plan.md="} {
		if _, err := ParseFileArg(raw); err == nil {
			t.Errorf("ParseFileArg(%q) should have failed", raw)
		}
	}
}
