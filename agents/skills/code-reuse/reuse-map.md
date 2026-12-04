# Jevkit reuse map

This file is specific to this repository. Search these locations before
writing new code. Update this file when you add, move, or consolidate shared
code.

## Go shared packages (`internal/`)

| Need | Use |
|------|-----|
| Atomic file replace in CLI code | `app.WriteAtomic(path, data, perm)` |
| Bound SDLC state text | `route.Bound(text, maxBytes)` |
| Interpret boolean environment flags in CLI code | `app.Truthy` |
| Strict YAML decoding (unknown fields rejected) | `yaml.NewDecoder` with `KnownFields(true)` as in `internal/security/config` |
| Persist usage, decisions, or MCP audit records | `usage.Append`, `usage.AppendHook`, `registry.AppendDecision`, or `mcp.AppendAudit` for the existing record type |
| Cross-process file lock | `filelock.Acquire` / `Lock.Release` |
| Policy globs | `globmatch.Compile`, `globmatch.Segments` |
| Secret redaction (fail-closed) | `internal/redact` |
| API key resolution | `internal/keystore` |
| Circuit breaker | `internal/breaker` |
| Prevent idle sleep during long work | `keepawake.Hold` |
| Running planner-proposed commands safely | `security.RequireCommandAuthorization`, `security.RunArgv` |
| CLI command tests | `cmd/jevkit/internal/testkit` (`NewApp`, `RunWith`, `MustRunWith`, `CLIApp`, `WriteFile`, `ReadFile`, `NoSecret`) |

Search the current branch for a helper with the right behavior before adding one.
Prefer the existing package that owns the behavior when callers can share it.

## Repo rules that override the generic skills

- Plugin packages under `plugins/jevkit/` are generated from
  `plugins/templates/`. Edit the templates and run `make plugins`. Never
  hand-edit the generated copies.
- `.claude/`, `.codex/`, and `.mcp.json` are machine-local and gitignored.
  Never commit them.
- PR titles follow Conventional Commits.

## Checks

```bash
make lint test                     # golangci-lint run ./... ; go test ./...
go test ./internal/<pkg>/...
golangci-lint run -c "${TMPDIR:-/tmp}/dupl.yml" --issues-exit-code=0 ./...   # config in code-reuse/reference.md
go fix -diff ./internal/<pkg>/...
make plugins                       # after changing plugin templates
```

## Known duplication (consolidate when you touch it)

Search the touched packages for existing implementations and use the clone check
when changing shared behavior. Document a specific duplication when you can show
both copies and the behavior their callers need.
