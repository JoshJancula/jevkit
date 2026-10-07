package redact

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/spf13/pflag"

	"github.com/JoshJancula/jevkit/internal/fsutil"

	"github.com/JoshJancula/jevkit/cmd/jevkit/app"
	"github.com/JoshJancula/jevkit/internal/redact"
	"github.com/JoshJancula/jevkit/internal/redact/config"
	"github.com/spf13/cobra"
)

func (a *App) redactInitCmd() *cobra.Command {
	c := &cobra.Command{Use: "init", Short: "create a commented redaction config"}
	fs := c.Flags()
	fs.Bool("project", false, "write .jevkit/redact.yaml in the current directory")
	fs.Bool("force", false, "overwrite an existing file")
	c.RunE = func(_ *cobra.Command, pos []string) error { return app.CodeErr(a.redactInit(fs, pos)) }
	return c
}

func (a *App) redactInit(fs *pflag.FlagSet, pos []string) int {
	project := flagBool(fs, "project")
	force := flagBool(fs, "force")
	if len(pos) > 0 {
		a.Errf("jevkit redact init: unexpected argument %q\n", pos[0])
		return app.ExitUsage
	}
	path, err := a.Target(project)
	if err != nil {
		a.Errf("jevkit redact init: %v\n", err)
		return app.ExitFail
	}
	if _, err := os.Lstat(path); err == nil && !force {
		a.Errf("jevkit redact init: %s already exists (use --force to overwrite it)\n", path)
		return app.ExitFail
	}
	dirMode, body := os.FileMode(0o700), starterUser
	if project {
		dirMode, body = 0o755, starterProject
	}
	if err := os.MkdirAll(filepath.Dir(path), dirMode); err != nil {
		a.Errf("jevkit redact init: %v\n", err)
		return app.ExitFail
	}
	if err := fsutil.WriteFile(path, []byte(body), 0o600); err != nil {
		a.Errf("jevkit redact init: %v\n", err)
		return app.ExitFail
	}
	a.Outf("wrote %s\nnext: edit it, then run `jevkit redact check`\n", path)
	return app.ExitOK
}

func (a *App) redactListCmd() *cobra.Command {
	c := &cobra.Command{Use: "list", Short: "list rules, their source layer and state"}
	c.RunE = func(_ *cobra.Command, _ []string) error { return app.CodeErr(a.redactList()) }
	return c
}

func (a *App) redactList() int {
	cfg, ok := a.LoadConfig("redact list")
	if !ok {
		return app.ExitFail
	}
	disabled := cfg.Options.DisableSoft
	rows := make([][]string, 0, len(redact.Rules())+len(cfg.Options.Custom))
	for _, r := range redact.Rules() {
		state := "enabled"
		if slices.Contains(disabled, r.ID) {
			state = "disabled"
		}
		rows = append(rows, []string{r.ID, fmt.Sprint(r.Class), "builtin", state})
	}
	for _, c := range cfg.Options.Custom {
		rows = append(rows, []string{c.ID, fmt.Sprint(redact.Hard), a.LayerName(cfg.RuleSource[c.ID]), "enabled"})
	}
	a.Heading("Rules")
	a.Table([]string{"ID", "CLASS", "SOURCE", "STATE"}, rows)
	mode := "standard"
	if cfg.Options.Strict {
		mode = "strict"
	}
	a.Outf("\nmode: %s\n", mode)
	return app.ExitOK
}

func (a *App) redactExplainCmd() *cobra.Command {
	c := &cobra.Command{Use: "explain <rule-id>", Short: "show a rule's pattern and how to tune it"}
	c.RunE = func(_ *cobra.Command, pos []string) error { return app.CodeErr(a.redactExplain(pos)) }
	return c
}

func (a *App) redactExplain(pos []string) int {
	if len(pos) != 1 {
		a.Errf("usage: jevkit redact explain <rule-id>\n")
		return app.ExitUsage
	}
	cfg, ok := a.LoadConfig("redact explain")
	if !ok {
		return app.ExitFail
	}
	id := pos[0]
	for _, c := range cfg.Options.Custom {
		if c.ID == id {
			a.explainCustom(cfg, c)
			return app.ExitOK
		}
	}
	info, found := redact.Describe(id)
	if !found {
		info, found = redact.Describe("builtin." + id)
	}
	if !found {
		a.Errf("jevkit redact explain: unknown rule %q (see `jevkit redact list`)\n", id)
		return app.ExitFail
	}
	state := "enabled"
	if slices.Contains(cfg.Options.DisableSoft, info.ID) {
		state = "disabled"
	}
	a.Outf("rule:    %s\nclass:   %s\nsource:  builtin\nstate:   %s\npattern: %s\n\n%s\n\n", info.ID, info.Class, state, info.Pattern, info.Summary)
	a.Outf("%s", tuneText(info))
	return app.ExitOK
}

func (a *App) explainCustom(cfg *config.Config, c redact.CustomRule) {
	src := cfg.RuleSource[c.ID]
	a.Outf("rule:    %s\nclass:   HARD\nsource:  %s (%s)\npattern: %s\n", c.ID, a.LayerName(src), src, c.Pattern)
	if c.Flags != "" {
		a.Outf("flags:   %s\n", c.Flags)
	}
	if c.Replacement != "" {
		a.Outf("replaces with: %s\n", c.Replacement)
	}
	a.Outf("\nHOW TO TUNE: custom rules are HARD and cannot be disabled or allowlisted.\nEdit or delete the rule under `rules:` in %s, then run `jevkit redact check`.\n", src)
}

func tuneText(info redact.RuleInfo) string {
	if info.Class == redact.Hard {
		return "HOW TO TUNE: this rule is HARD. It cannot be disabled or allowlisted, by design.\nTo redact more, add your own rule: jevkit redact add --pattern '<regex>'\n"
	}
	var b strings.Builder
	b.WriteString("HOW TO TUNE (user redact.yaml only; project files cannot loosen redaction):\n")
	fmt.Fprintf(&b, "  disable it:\n    disable: [%q]\n", info.ID)
	if info.ID != redact.RuleHomePath {
		fmt.Fprintf(&b, "  allow known-safe text (a regex, or a literal):\n    allowlist:\n      - rule: %s\n        regex: '^example$'\n", info.ID)
	}
	switch info.ID {
	case redact.RuleHighEntropy:
		b.WriteString("  tune the detector:\n    tuning:\n      entropy_threshold: 4.3\n      min_token_length: 40\n")
	case redact.RuleHomePath, redact.RuleUserPath:
		b.WriteString("  keep paths as they are:\n    tuning:\n      path_handling: keep\n")
	}
	b.WriteString("Strict mode (`mode: strict`) redacts every SOFT rule and conflicts with all of the above.\n")
	return b.String()
}

func (a *App) redactTestCmd() *cobra.Command {
	c := &cobra.Command{Use: "test [file|-]", Short: "redact a file or stdin locally (no network)"}
	fs := c.Flags()
	fs.Bool("diff", false, "print a unified diff instead of the redacted text")
	c.RunE = func(_ *cobra.Command, pos []string) error { return app.CodeErr(a.redactTest(fs, pos)) }
	return c
}

func (a *App) redactTest(fs *pflag.FlagSet, pos []string) int {
	diff := flagBool(fs, "diff")
	if len(pos) > 1 {
		a.Errf("usage: jevkit redact test [--diff] [file|-]\n")
		return app.ExitUsage
	}
	in, name := a.Stdin, "stdin"
	if len(pos) == 1 && pos[0] != "-" {
		f, err := os.Open(pos[0])
		if err != nil {
			a.Errf("jevkit redact test: %v\n", err)
			return app.ExitFail
		}
		defer func() { _ = f.Close() }()
		in, name = f, pos[0]
	}
	data, err := io.ReadAll(io.LimitReader(in, app.MaxTestInput+1))
	if err != nil {
		a.Errf("jevkit redact test: %v\n", err)
		return app.ExitFail
	}
	if len(data) > app.MaxTestInput {
		a.Errf("jevkit redact test: input larger than %d bytes\n", app.MaxTestInput)
		return app.ExitFail
	}
	cfg, ok := a.LoadConfig("redact test")
	if !ok {
		return app.ExitFail
	}
	r, err := cfg.Redactor()
	if err != nil {
		a.Errf("jevkit redact test: %v\n", app.UnwrapReason(err))
		return app.ExitFail
	}
	res, err := r.Apply(string(data))
	if err != nil {
		a.Errf("jevkit redact test: %v\n", app.UnwrapReason(err))
		return app.ExitFail
	}
	if diff {
		a.Outf("%s", app.UnifiedDiff(name, "redacted", string(data), res.Text))
	} else {
		a.Outf("%s", res.Text)
	}
	// The hit table goes to stderr so stdout stays a clean, pipeable result.
	if len(res.Hits) == 0 {
		a.Errf("no rules matched\n")
		return app.ExitOK
	}
	rows := make([][]string, 0, len(res.Hits))
	for _, h := range res.Hits {
		rows = append(rows, []string{h.RuleID, fmt.Sprintf("%d", h.Count)})
	}
	a.Errf("Redaction matches\n")
	app.WriteTable(a.Stderr, []string{"RULE", "HITS"}, rows)
	return app.ExitOK
}

func (a *App) redactCmd() *cobra.Command {
	c := a.Group("redact", "inspect and fine-tune redaction",
		a.redactInitCmd(), a.redactListCmd(), a.redactExplainCmd(), a.redactTestCmd(),
		a.redactAddCmd(), a.redactRemoveCmd(), a.redactCheckCmd(),
		a.redactAuditCmd(), a.redactLastCmd(), a.redactPurgeCmd())
	c.Long = "Inspect and tune what jevkit removes before data leaves your machine."
	c.Example = `  jevkit redact list
  printf 'token=example' | jevkit redact test -
  jevkit redact add --literal 'internal-project-name'`
	return c
}

func flagString(fs *pflag.FlagSet, name string) string {
	v, _ := fs.GetString(name)
	return v
}

func flagBool(fs *pflag.FlagSet, name string) bool {
	v, _ := fs.GetBool(name)
	return v
}
