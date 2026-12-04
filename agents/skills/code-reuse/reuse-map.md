# Jevkit reuse map

This file is specific to this repository. Search these locations before
writing new code. Update this file when you add, move, or consolidate shared
code.

## Go shared packages (`internal/`)

| Need | Use |
|------|-----|
| Atomic file replace | `fsutil.WriteFile(path, data, perm)`. For validate-then-commit, use `fsutil.Stage` followed by `fsutil.Commit`. |
| Keep the existing file mode | `fsutil.Perm(path, default)` |
| Read a file that may not exist | `fsutil.ReadOptional` |
| Path containment | `fsutil.Within(root, path)` |
| Truncation and bounding | `textutil.Truncate`, `Ellipsis`, `Bound`, `ShortHex` |
| Hashing | `textutil.SHA256Hex` |
| Env and flag parsing | `textutil.ParseBool`, `Truthy`, `LookupEnv`, `PositiveInt[T]` |
| Strict YAML decoding (unknown fields rejected) | `yamlutil.Decode` |
| JSON-lines logs, ledgers, and audits | `jsonl.Append`, `jsonl.AppendWithLock`, `jsonl.Read[T]` |
| Cross-process file lock | `filelock.Acquire` / `Lock.Release` |
| Policy globs | `globmatch.Compile`, `globmatch.Segments` |
| Secret redaction (fail-closed) | `internal/redact` |
| API key resolution | `internal/keystore` |
| Circuit breaker | `internal/breaker` |
| Prevent idle sleep during long work | `keepawake.Hold` |
| Running planner-proposed commands safely | `security.RequireCommandAuthorization`, `security.RunArgv` |
| CLI command tests | `cmd/jevkit/internal/testkit` (`NewApp`, `RunWith`, `MustRunWith`, `CLIApp`, `WriteFile`, `ReadFile`, `NoSecret`) |

These packages are the model for the rest of the repo. Callers use them
consistently (55 non-test files import `fsutil` or `textutil`). Keep it that
way. A new file, text, or JSONL helper goes into the matching package above,
not into a private copy. A new concept gets its own small package named for
what it provides.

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

Recorded 2026-11-30. Remove an entry once it is fixed.

- `internal/security/review/review.go` appends `injection-allowlist.jsonl`
  with a hand-written `os.OpenFile(... O_APPEND ...)` instead of
  `jsonl.Append`.
- `dupl` (threshold 100) reports 9 clone regions across the module. Check the
  touched packages before adding similar code.
