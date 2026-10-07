package agents

import (
	"maps"
	"strings"
)

// Install merges Cursor hooks into .cursor/hooks.json (project) or
// <ConfigDir>/.cursor/hooks.json (user). It is idempotent: a second apply
// leaves a single managed set. DryRun computes the merge without writing.
func (c *Cursor) Install(opts InstallOptions) error {
	path, err := cursorHooksPath(opts)
	if err != nil {
		return err
	}
	binary := guarded(withBinary(opts.Binary, c.binary()), opts.InjectionGuard)
	return installFile(opts, path, func(existing []byte) ([]byte, error) {
		return mergeCursorHooksGuard(existing, binary, opts.InjectionGuard)
	})
}

// Uninstall removes jevkit-managed Cursor hooks and restores the hooks file
// to the byte-exact original captured on first install.
func (c *Cursor) Uninstall(opts InstallOptions) error {
	path, err := cursorHooksPath(opts)
	if err != nil {
		return err
	}
	return uninstallFile(opts, path, func(existing []byte) ([]byte, error) {
		return stripHookEvents(existing, "cursor hooks", cursorHookEvents, isManagedCursorCommand, false)
	})
}

// cursorHookEvents are the hook lists jevkit may have written into.
var cursorHookEvents = []string{"preToolUse", "postToolUse", "afterShellExecution", "stop"}

func cursorHooksPath(opts InstallOptions) (string, error) {
	return hookConfigPath(CursorName, opts, ".cursor", "hooks.json")
}

func cursorHookCommand(binary, marker string) string {
	return binary + " " + marker
}

func mergeCursorHooksGuard(existing []byte, binary string, guard bool) ([]byte, error) {
	doc, err := decodeJSONObject(existing, "cursor hooks")
	if err != nil {
		return nil, err
	}

	// Cursor hooks.json is version 1 with camelCase event names.
	if _, ok := doc["version"]; !ok {
		doc["version"] = 1
	}

	hooksObj, _ := doc["hooks"].(map[string]any)
	if hooksObj == nil {
		hooksObj = map[string]any{}
	}

	preCmd := cursorHookCommand(binary, CursorPreToolMarker)
	postCmd := cursorHookCommand(binary, CursorPostToolMarker)

	preMatcher := cursorShellMatcher
	if guard {
		preMatcher = "*"
	}
	hooksObj["preToolUse"] = upsertCursorHookEntries(
		stripManaged(asSlice(hooksObj["preToolUse"]), isManagedCursorCommand),
		[]map[string]any{{"command": preCmd, "matcher": preMatcher}},
	)
	hooksObj["postToolUse"] = upsertCursorHookEntries(
		stripManaged(asSlice(hooksObj["postToolUse"]), isManagedCursorCommand),
		[]map[string]any{
			{"command": postCmd, "matcher": cursorShellMatcher},
			{"command": postCmd, "matcher": cursorNativeMatcher},
			{"command": postCmd, "matcher": cursorMCPMatcher},
		},
	)
	hooksObj["afterShellExecution"] = upsertCursorHookEntries(
		stripManaged(asSlice(hooksObj["afterShellExecution"]), isManagedCursorCommand),
		[]map[string]any{
			{"command": postCmd},
		},
	)

	doc["hooks"] = hooksObj
	return marshalSettings(doc)
}

func upsertCursorHookEntries(existing []any, managed []map[string]any) []any {
	out := append([]any{}, existing...)
	for _, entry := range managed {
		if cursorEntryPresent(out, entry) {
			continue
		}
		out = append(out, maps.Clone(entry))
	}
	return out
}

func cursorEntryPresent(entries []any, want map[string]any) bool {
	wantCmd, _ := want["command"].(string)
	wantMatcher, _ := want["matcher"].(string)
	for _, e := range entries {
		em, ok := e.(map[string]any)
		if !ok {
			continue
		}
		cmd, _ := em["command"].(string)
		matcher, _ := em["matcher"].(string)
		if cmd == wantCmd && matcher == wantMatcher {
			return true
		}
	}
	return false
}

func isManagedCursorCommand(command string) bool {
	return strings.Contains(command, CursorHookMarker) || strings.Contains(command, legacyCursorHookMarker)
}
