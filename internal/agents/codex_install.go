package agents

import (
	"maps"
	"strings"
)

// Install merges Codex hooks into .codex/hooks.json (project) or
// <ConfigDir>/.codex/hooks.json (user). It is idempotent: a second apply
// leaves a single managed set. DryRun computes the merge without writing.
func (c *Codex) Install(opts InstallOptions) error {
	path, err := codexHooksPath(opts)
	if err != nil {
		return err
	}
	binary := guarded(withBinary(opts.Binary, c.binary()), opts.InjectionGuard)
	return installFile(opts, path, func(existing []byte) ([]byte, error) {
		return mergeCodexHooksGuard(existing, binary, opts.InjectionGuard)
	})
}

// Uninstall removes jevkit-managed Codex hooks and restores the hooks file
// to the byte-exact original captured on first install.
func (c *Codex) Uninstall(opts InstallOptions) error {
	path, err := codexHooksPath(opts)
	if err != nil {
		return err
	}
	return uninstallFile(opts, path, func(existing []byte) ([]byte, error) {
		return stripHookEvents(existing, "codex hooks", []string{"PreToolUse", "PostToolUse", "Stop"}, isManagedCodexCommand, true)
	})
}

func codexHooksPath(opts InstallOptions) (string, error) {
	return hookConfigPath(CodexName, opts, ".codex", "hooks.json")
}

func codexHookCommand(binary, marker string) string {
	return binary + " " + marker
}

func mergeCodexHooksGuard(existing []byte, binary string, guard bool) ([]byte, error) {
	doc, err := decodeJSONObject(existing, "codex hooks")
	if err != nil {
		return nil, err
	}

	hooksObj, _ := doc["hooks"].(map[string]any)
	if hooksObj == nil {
		hooksObj = map[string]any{}
	}

	preCmd := codexHookCommand(binary, CodexPreToolMarker)
	postCmd := codexHookCommand(binary, CodexPostToolMarker)

	preMatchers := []string{codexBashMatcher, codexCommandMatcher}
	if guard {
		preMatchers = []string{"*"}
	}
	hooksObj["PreToolUse"] = upsertCodexMatcherHooks(
		stripManaged(asSlice(hooksObj["PreToolUse"]), isManagedCodexCommand),
		preMatchers, preCmd,
	)
	hooksObj["PostToolUse"] = upsertCodexMatcherHooks(
		stripManaged(asSlice(hooksObj["PostToolUse"]), isManagedCodexCommand),
		[]string{codexBashMatcher, codexCommandMatcher},
		postCmd,
	)

	doc["hooks"] = hooksObj
	return marshalSettings(doc)
}

func upsertCodexMatcherHooks(groups []any, matchers []string, command string) []any {
	out := append([]any{}, groups...)
	entry := map[string]any{
		"type":    "command",
		"command": command,
		"timeout": codexHookTimeout,
	}
	for _, matcher := range matchers {
		if codexMatcherHasCommand(out, matcher, command) {
			continue
		}
		if idx := codexMatcherIndex(out, matcher); idx >= 0 {
			gm := out[idx].(map[string]any)
			cp := maps.Clone(gm)
			cp["hooks"] = append(asSlice(gm["hooks"]), maps.Clone(entry))
			out[idx] = cp
			continue
		}
		out = append(out, map[string]any{
			"matcher": matcher,
			"hooks":   []any{maps.Clone(entry)},
		})
	}
	return out
}

func codexMatcherIndex(groups []any, matcher string) int {
	for i, g := range groups {
		gm, ok := g.(map[string]any)
		if !ok {
			continue
		}
		m, _ := gm["matcher"].(string)
		if m == matcher {
			return i
		}
	}
	return -1
}

func codexMatcherHasCommand(groups []any, matcher, command string) bool {
	idx := codexMatcherIndex(groups, matcher)
	if idx < 0 {
		return false
	}
	gm, _ := groups[idx].(map[string]any)
	for _, e := range asSlice(gm["hooks"]) {
		em, ok := e.(map[string]any)
		if !ok {
			continue
		}
		cmd, _ := em["command"].(string)
		if cmd == command {
			return true
		}
	}
	return false
}

func isManagedCodexCommand(command string) bool {
	return strings.Contains(command, CodexHookMarker) || strings.Contains(command, legacyCodexHookMarker)
}
