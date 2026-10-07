package redact

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/JoshJancula/jevkit/internal/fsutil"

	"gopkg.in/yaml.v3"

	"github.com/JoshJancula/jevkit/cmd/jevkit/app"
	"github.com/JoshJancula/jevkit/internal/redact/config"
)

func (a *App) redactAddCmd() *cobra.Command {
	c := &cobra.Command{Use: "add", Short: "add an entry, keeping config comments"}
	fs := c.Flags()
	fs.String("pattern", "", "add a regex rule")
	fs.String("literal", "", "add a literal that must never be sent")
	fs.String("env", "", "add an env var name (glob) whose value is redacted")
	fs.String("never-send", "", "add a never_send command/path glob")
	fs.String("id", "", "rule id for --pattern (default: custom.rule-N)")
	fs.String("flags", "", "regex flags for --pattern: any of i, m, s")
	fs.String("replacement", "", "verbatim replacement for --pattern")
	fs.Bool("project", false, "edit .jevkit/redact.yaml instead of the user file")
	c.RunE = func(_ *cobra.Command, pos []string) error { return app.CodeErr(a.redactAdd(fs, pos)) }
	return c
}

func (a *App) redactAdd(fs *pflag.FlagSet, pos []string) int {
	pattern := flagString(fs, "pattern")
	literal := flagString(fs, "literal")
	env := flagString(fs, "env")
	never := flagString(fs, "never-send")
	id := flagString(fs, "id")
	flags := flagString(fs, "flags")
	repl := flagString(fs, "replacement")
	project := flagBool(fs, "project")
	set := map[string]bool{}
	fs.Visit(func(f *pflag.Flag) { set[f.Name] = true })
	kinds := 0
	for _, k := range []string{"pattern", "literal", "env", "never-send"} {
		if set[k] {
			kinds++
		}
	}
	if len(pos) > 0 || kinds != 1 {
		a.Errf("usage: jevkit redact add --pattern|--literal|--env|--never-send <value> [--project]\n")
		return app.ExitUsage
	}
	if !set["pattern"] && (set["id"] || set["flags"] || set["replacement"]) {
		a.Errf("jevkit redact add: --id, --flags and --replacement only apply to --pattern\n")
		return app.ExitUsage
	}
	path, err := a.Target(project)
	if err != nil {
		a.Errf("jevkit redact add: %v\n", err)
		return app.ExitFail
	}

	var (
		key, what string
		entry     *yaml.Node
		ruleID    string
	)
	switch {
	case set["pattern"]:
		key, ruleID = "rules", id
		entry = &yaml.Node{Kind: yaml.MappingNode}
		what = "rule"
	case set["literal"]:
		key, entry, what = "literals", scalar(literal), "literal"
	case set["env"]:
		key, entry, what = "env_values", scalar(env), "env_values entry"
	default:
		key, entry, what = "never_send", scalar(never), "never_send entry"
	}

	old, err := os.ReadFile(path)
	missing := errors.Is(err, os.ErrNotExist)
	switch {
	case missing:
		old = []byte("version: 1\n")
	case err != nil:
		a.Errf("jevkit redact add: %v\n", err)
		return app.ExitFail
	}
	if set["pattern"] {
		if ruleID == "" {
			ruleID = nextRuleID(old)
		}
		entry.Content = mapPairs("id", ruleID, "pattern", pattern)
		if flags != "" {
			entry.Content = append(entry.Content, scalar("flags"), scalar(flags))
		}
		if repl != "" {
			entry.Content = append(entry.Content, scalar("replacement"), scalar(repl))
		}
	}
	updated, added, err := addEntry(old, key, entry)
	if err != nil {
		a.Errf("jevkit redact add: %s: %v\n", path, err)
		return app.ExitFail
	}
	if !added {
		a.Outf("already present in %s; nothing changed\n", path)
		return app.ExitOK
	}

	// Validate the whole layered result before touching the real file.
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		a.Errf("jevkit redact add: %v\n", err)
		return app.ExitFail
	}
	perm := os.FileMode(0o600)
	if fi, err := os.Stat(path); err == nil && project {
		perm = fi.Mode().Perm()
	}
	tmp, err := fsutil.Stage(path, updated, perm)
	if err != nil {
		a.Errf("jevkit redact add: %v\n", err)
		return app.ExitFail
	}
	opts := a.LoadOptions()
	if project {
		opts.ProjectPath = tmp
	} else {
		opts.UserPath = tmp
	}
	if _, err := config.Load(opts); err != nil {
		_ = os.Remove(tmp)
		a.Errf("jevkit redact add: rejected, %s left unchanged: %s\n", path, strings.ReplaceAll(app.UnwrapReason(err).Error(), tmp, path))
		return app.ExitFail
	}
	if err := fsutil.Commit(tmp, path); err != nil {
		a.Errf("jevkit redact add: %v\n", err)
		return app.ExitFail
	}
	// Never echo a literal: it is the secret.
	switch key {
	case "literals":
		a.Outf("added 1 literal to %s\n", path)
	case "rules":
		a.Outf("added rule %s to %s\n", ruleID, path)
	default:
		a.Outf("added %s %q to %s\n", what, entry.Value, path)
	}
	return app.ExitOK
}

// redactRemove removes one user-selected entry and validates the complete
// layered result before committing it. Project-layer restrictions are enforced
// by config.Load exactly as they are for redact add.
func (a *App) redactRemoveCmd() *cobra.Command {
	c := &cobra.Command{Use: "remove", Short: "remove an entry after validating the result"}
	fs := c.Flags()
	fs.String("rule", "", "custom rule id to remove")
	fs.String("literal", "", "literal entry to remove")
	fs.String("env", "", "env_values entry to remove")
	fs.String("never-send", "", "never_send entry to remove")
	fs.Bool("project", false, "edit .jevkit/redact.yaml")
	c.RunE = func(_ *cobra.Command, pos []string) error { return app.CodeErr(a.redactRemove(fs, pos)) }
	return c
}

func (a *App) redactRemove(fs *pflag.FlagSet, pos []string) int {
	rule := flagString(fs, "rule")
	literal := flagString(fs, "literal")
	env := flagString(fs, "env")
	never := flagString(fs, "never-send")
	project := flagBool(fs, "project")
	if len(pos) != 0 {
		return app.ExitUsage
	}
	set := map[string]bool{}
	fs.Visit(func(f *pflag.Flag) { set[f.Name] = true })
	count := 0
	for _, k := range []string{"rule", "literal", "env", "never-send"} {
		if set[k] {
			count++
		}
	}
	if count != 1 {
		a.Errf("usage: jevkit redact remove --rule|--literal|--env|--never-send <value> [--project]\n")
		return app.ExitUsage
	}
	path, err := a.Target(project)
	if err != nil {
		a.Errf("jevkit redact remove: %v\n", err)
		return app.ExitFail
	}
	old, err := os.ReadFile(path)
	if err != nil {
		a.Errf("jevkit redact remove: %v\n", err)
		return app.ExitFail
	}
	key, value := "", ""
	if set["rule"] {
		key, value = "rules", rule
	} else if set["literal"] {
		key, value = "literals", literal
	} else if set["env"] {
		key, value = "env_values", env
	} else {
		key, value = "never_send", never
	}
	updated, found, err := removeEntry(old, key, value, key == "rules")
	if err != nil {
		a.Errf("jevkit redact remove: %v\n", err)
		return app.ExitFail
	}
	if !found {
		a.Errf("jevkit redact remove: entry not found\n")
		return app.ExitFail
	}
	perm := os.FileMode(0o600)
	if fi, err := os.Stat(path); err == nil {
		perm = fi.Mode().Perm()
	}
	tmp, err := fsutil.Stage(path, updated, perm)
	if err != nil {
		return app.ExitFail
	}
	opts := a.LoadOptions()
	if project {
		opts.ProjectPath = tmp
	} else {
		opts.UserPath = tmp
	}
	if _, err := config.Load(opts); err != nil {
		_ = os.Remove(tmp)
		a.Errf("jevkit redact remove: rejected: %s\n", strings.ReplaceAll(app.UnwrapReason(err).Error(), tmp, path))
		return app.ExitFail
	}
	if err := fsutil.Commit(tmp, path); err != nil {
		return app.ExitFail
	}
	if key == "literals" {
		a.Outf("removed 1 literal from %s\n", path)
	} else {
		a.Outf("removed %s %q from %s\n", key, value, path)
	}
	return app.ExitOK
}

func removeEntry(data []byte, key, value string, rule bool) ([]byte, bool, error) {
	doc, root, err := rootMapping(data)
	if err != nil {
		return nil, false, err
	}
	seq := findKey(root, key)
	if seq == nil || seq.Kind != yaml.SequenceNode {
		return data, false, nil
	}
	out := make([]*yaml.Node, 0, len(seq.Content))
	found := false
	for _, n := range seq.Content {
		match := false
		if rule && n.Kind == yaml.MappingNode {
			id := findKey(n, "id")
			match = id != nil && id.Value == value
		} else {
			match = n.Kind == yaml.ScalarNode && n.Value == value
		}
		if match {
			found = true
			continue
		}
		out = append(out, n)
	}
	if !found {
		return data, false, nil
	}
	seq.Content = out
	var b bytes.Buffer
	enc := yaml.NewEncoder(&b)
	enc.SetIndent(2)
	if err := enc.Encode(doc); err != nil {
		return nil, false, err
	}
	if err := enc.Close(); err != nil {
		return nil, false, err
	}
	return b.Bytes(), true, nil
}

func scalar(v string) *yaml.Node { return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: v} }

func mapPairs(kv ...string) []*yaml.Node {
	var out []*yaml.Node
	for _, s := range kv {
		out = append(out, scalar(s))
	}
	return out
}

// rootMapping parses data and returns its top-level mapping, creating an empty
// one for an empty document.
func rootMapping(data []byte) (*yaml.Node, *yaml.Node, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return nil, nil, fmt.Errorf("invalid YAML: %w", err)
	}
	if doc.Kind == 0 {
		doc = yaml.Node{Kind: yaml.DocumentNode, Content: []*yaml.Node{{Kind: yaml.MappingNode}}}
	}
	if doc.Kind != yaml.DocumentNode || len(doc.Content) != 1 || doc.Content[0].Kind != yaml.MappingNode {
		return nil, nil, errors.New("must be a YAML mapping")
	}
	return &doc, doc.Content[0], nil
}

func findKey(m *yaml.Node, key string) *yaml.Node {
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			return m.Content[i+1]
		}
	}
	return nil
}

// addEntry appends entry to the sequence under key, editing the YAML node
// tree so every existing comment survives. added is false when an equal scalar
// is already listed.
func addEntry(data []byte, key string, entry *yaml.Node) (out []byte, added bool, err error) {
	doc, root, err := rootMapping(data)
	if err != nil {
		return nil, false, err
	}
	seq := findKey(root, key)
	switch {
	case seq == nil:
		seq = &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
		root.Content = append(root.Content, scalar(key), seq)
	case seq.Kind == yaml.ScalarNode && seq.Tag == "!!null":
		seq.Kind, seq.Tag, seq.Value = yaml.SequenceNode, "!!seq", ""
	case seq.Kind != yaml.SequenceNode:
		return nil, false, fmt.Errorf("key %q is not a list", key)
	}
	if entry.Kind == yaml.ScalarNode {
		for _, n := range seq.Content {
			if n.Kind == yaml.ScalarNode && n.Value == entry.Value {
				return data, false, nil
			}
		}
	}
	// An empty `key: []` is flow style; a grown list reads better as a block.
	seq.Style &^= yaml.FlowStyle
	seq.Content = append(seq.Content, entry)

	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(doc); err != nil {
		return nil, false, err
	}
	if err := enc.Close(); err != nil {
		return nil, false, err
	}
	return buf.Bytes(), true, nil
}

// nextRuleID returns the first unused custom.rule-N id in data.
func nextRuleID(data []byte) string {
	used := map[string]bool{}
	var spec struct {
		Rules []struct {
			ID string `yaml:"id"`
		} `yaml:"rules"`
	}
	_ = yaml.Unmarshal(data, &spec)
	for _, r := range spec.Rules {
		used[r.ID] = true
	}
	for n := 1; ; n++ {
		if id := fmt.Sprintf("custom.rule-%d", n); !used[id] {
			return id
		}
	}
}
