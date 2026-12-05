package agents

import (
	_ "embed"
	"path/filepath"
	"strconv"
	"strings"
)

//go:embed opencodeplugin/jevkit-runtime-hooks.ts
var opencodePluginSource string

// Install stages the OpenCode TypeScript plugin under
// .opencode/plugins/jevkit-runtime-hooks.ts (project) or
// <ConfigDir>/.opencode/plugins/jevkit-runtime-hooks.ts (user).
// It is idempotent: a second apply leaves a single managed file. DryRun
// computes the rendered plugin without writing.
func (o *OpenCode) Install(opts InstallOptions) error {
	path, err := opencodePluginPath(opts)
	if err != nil {
		return err
	}
	out := renderOpenCodePlugin(withBinary(opts.Binary, o.binary()))
	return installFile(opts, path, func([]byte) ([]byte, error) { return out, nil })
}

// Uninstall removes the staged OpenCode plugin and restores any pre-install
// file captured on first install (or deletes the file when it was absent).
func (o *OpenCode) Uninstall(opts InstallOptions) error {
	path, err := opencodePluginPath(opts)
	if err != nil {
		return err
	}
	return uninstallFile(opts, path, func(existing []byte) ([]byte, error) {
		if strings.Contains(string(existing), OpenCodePluginMarker) {
			return nil, nil
		}
		return existing, nil
	})
}

func opencodePluginPath(opts InstallOptions) (string, error) {
	return hookConfigPath(OpenCodeName, opts, ".opencode", filepath.Join("plugins", OpenCodePluginFile))
}

// renderOpenCodePlugin injects the install-time binary into the embedded
// TypeScript source. The /*JEVKIT_BINARY*/ delimiters are the replace anchors.
func renderOpenCodePlugin(binary string) []byte {
	if strings.TrimSpace(binary) == "" {
		binary = "jevkit"
	}
	const open = "/*JEVKIT_BINARY*/"
	const close = "/*JEVKIT_BINARY*/"
	start := strings.Index(opencodePluginSource, open)
	if start < 0 {
		return []byte(opencodePluginSource)
	}
	start += len(open)
	end := strings.Index(opencodePluginSource[start:], close)
	if end < 0 {
		return []byte(opencodePluginSource)
	}
	end = start + end
	out := opencodePluginSource[:start] + strconv.Quote(binary) + opencodePluginSource[end:]
	return []byte(out)
}
