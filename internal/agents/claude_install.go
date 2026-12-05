package agents

import (
	"maps"
	"strings"
)

// Install merges the Claude PostToolUse:Bash hook into
// .claude/settings.local.json (project) or <ConfigDir>/.claude/settings.json (user).
// It is idempotent: a second apply leaves a single managed entry. DryRun
// computes the merge without writing.
func (c *Claude) Install(opts InstallOptions) error {
	path, err := claudeSettingsPath(opts)
	if err != nil {
		return err
	}
	command := claudeHookCommand(withBinary(opts.Binary, "jevkit"))
	return installFile(opts, path, func(existing []byte) ([]byte, error) {
		return mergeClaudeSettingsGuard(existing, command, opts.InjectionGuard)
	})
}

// Uninstall removes jevkit-managed Claude hooks and restores the settings
// file to the byte-exact original captured on first install.
func (c *Claude) Uninstall(opts InstallOptions) error {
	path, err := claudeSettingsPath(opts)
	if err != nil {
		return err
	}
	return uninstallFile(opts, path, func(existing []byte) ([]byte, error) {
		return stripHookEvents(existing, "claude settings", []string{"PostToolUse", "PreToolUse"}, isManagedClaudeCommand, false)
	})
}

// claudeSettingsPath is the project-local settings file for project scope,
// which Claude keeps out of version control, and the user settings file
// otherwise.
func claudeSettingsPath(opts InstallOptions) (string, error) {
	file := "settings.json"
	if ResolveScope(opts) == "project" {
		file = "settings.local.json"
	}
	return hookConfigPath(ClaudeName, opts, ".claude", file)
}

func claudeHookCommand(binary string) string {
	return binary + " " + ClaudeHookMarker
}

func mergeClaudeSettingsGuard(existing []byte, command string, guard bool) ([]byte, error) {
	command = guarded(command, guard)
	doc, err := decodeJSONObject(existing, "claude settings")
	if err != nil {
		return nil, err
	}
	hooksObj, _ := doc["hooks"].(map[string]any)
	if hooksObj == nil {
		hooksObj = map[string]any{}
	}

	groups := stripManaged(asSlice(hooksObj["PostToolUse"]), isManagedClaudeCommand)
	groups = appendClaudeBashHook(groups, command)
	if guard {
		groups = appendClaudeMatcherHook(groups, "WebFetch|WebSearch|Read|Grep|mcp__.*", command)
	}
	hooksObj["PostToolUse"] = groups
	preGroups := stripManaged(asSlice(hooksObj["PreToolUse"]), isManagedClaudeCommand)
	preCommand := strings.Replace(command, ClaudeHookMarker, ClaudePreHookMarker, 1)
	if guard {
		preGroups = appendClaudeMatcherHook(preGroups, "*", preCommand)
	} else {
		preGroups = appendClaudeBashHook(preGroups, preCommand)
	}
	hooksObj["PreToolUse"] = preGroups
	doc["hooks"] = hooksObj
	return marshalSettings(doc)
}

func appendClaudeMatcherHook(groups []any, matcher, command string) []any {
	return append(groups, map[string]any{"matcher": matcher, "hooks": []any{map[string]any{"type": "command", "command": command}}})
}

func appendClaudeBashHook(groups []any, command string) []any {
	entry := map[string]any{
		"type":    "command",
		"command": command,
	}
	for i, g := range groups {
		gm, ok := g.(map[string]any)
		if !ok {
			continue
		}
		if matcher, _ := gm["matcher"].(string); matcher != "Bash" {
			continue
		}
		entries := asSlice(gm["hooks"])
		for _, e := range entries {
			if em, _ := e.(map[string]any); em != nil && em["command"] == command {
				return groups // already present
			}
		}
		cp := maps.Clone(gm)
		cp["hooks"] = append(entries, entry)
		groups[i] = cp
		return groups
	}
	return append(groups, map[string]any{
		"matcher": "Bash",
		"hooks":   []any{entry},
	})
}

func isManagedClaudeCommand(command string) bool {
	return strings.Contains(command, ClaudeHookMarker) || strings.Contains(command, ClaudePreHookMarker) || strings.Contains(command, legacyClaudeHookMarker)
}
