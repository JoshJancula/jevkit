package agents

import (
	"strings"
)

// Install merges Antigravity hooks into .agents/hooks.json (project) or
// <ConfigDir>/.agents/hooks.json (user). It is idempotent: a second apply
// leaves a single managed group. DryRun computes the merge without writing.
func (a *Antigravity) Install(opts InstallOptions) error {
	path, err := antigravityHooksPath(opts)
	if err != nil {
		return err
	}
	binary := guarded(withBinary(opts.Binary, a.binary()), opts.InjectionGuard)
	return installFile(opts, path, func(existing []byte) ([]byte, error) {
		return mergeAntigravityHooks(existing, binary)
	})
}

// Uninstall removes jevkit-managed Antigravity hooks and restores the hooks
// file to the byte-exact original captured on first install.
func (a *Antigravity) Uninstall(opts InstallOptions) error {
	path, err := antigravityHooksPath(opts)
	if err != nil {
		return err
	}
	return uninstallFile(opts, path, func(existing []byte) ([]byte, error) {
		doc, err := decodeJSONObject(existing, "antigravity hooks")
		if err != nil {
			return nil, err
		}
		delete(doc, AntigravityHooksGroup)
		stripManagedAntigravityFromDoc(doc)
		if len(doc) == 0 {
			return nil, nil
		}
		return marshalSettings(doc)
	})
}

func antigravityHooksPath(opts InstallOptions) (string, error) {
	return hookConfigPath(AntigravityName, opts, ".agents", "hooks.json")
}

func antigravityHookCommand(binary string) string {
	return binary + " " + AntigravityPreToolMarker
}

func mergeAntigravityHooks(existing []byte, binary string) ([]byte, error) {
	doc, err := decodeJSONObject(existing, "antigravity hooks")
	if err != nil {
		return nil, err
	}

	// Drop prior managed group / stray managed commands, then upsert.
	delete(doc, AntigravityHooksGroup)
	stripManagedAntigravityFromDoc(doc)

	cmd := antigravityHookCommand(binary)
	doc[AntigravityHooksGroup] = map[string]any{
		"PreToolUse": []any{
			map[string]any{
				"matcher": antigravityRunCommandMatcher,
				"hooks": []any{
					map[string]any{
						"command": cmd,
						"timeout": antigravityPreToolTimeout,
					},
				},
			},
		},
	}
	return marshalSettings(doc)
}

func stripManagedAntigravityFromDoc(doc map[string]any) {
	for key, val := range doc {
		group, ok := val.(map[string]any)
		if !ok {
			continue
		}
		changed := false
		for event, ev := range group {
			entries := asSlice(ev)
			stripped := stripManaged(entries, isManagedAntigravityCommand)
			if len(stripped) == 0 {
				delete(group, event)
				changed = true
				continue
			}
			if len(stripped) != len(entries) {
				group[event] = stripped
				changed = true
			}
		}
		if changed && len(group) == 0 {
			delete(doc, key)
		}
	}
}

func isManagedAntigravityCommand(command string) bool {
	return strings.Contains(command, AntigravityHookMarker) || strings.Contains(command, legacyAntigravityHookMarker)
}
