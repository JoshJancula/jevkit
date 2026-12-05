# Code reuse reference

## Clone types and how to find them

| Type | What it is | How to find it |
|------|------------|----------------|
| 1 | Exact copy (whitespace and comments aside) | `dupl`, `jscpd`, `rg -F` on a distinctive line |
| 2 | Copy with renamed identifiers or literals | `dupl` (token-based), `jscpd --mode weak`, search for the primitives it calls |
| 3 | Copy with lines added or removed | `jscpd --max-gap-lines`; reading; search for the primitives |
| 4 | Same behaviour, different code | Only by searching for intent and primitives (SKILL.md section 2). Tools do not find these, and agents write them most often. |

Type 4 is the main target. A tool that reports no clones does not mean there is
no duplication.

## Detection commands

Run these on the packages or directories you touched. The exact paths and any
make targets for this repo are in `reuse-map.md`.

### Go

```bash
# Token-based clone detection. golangci-lint v2 has no CLI flag for the dupl
# threshold, so use a throwaway config outside the repo:
cat > "${TMPDIR:-/tmp}/dupl.yml" <<'EOF'
version: "2"
linters:
  default: none
  enable: [dupl]
  settings:
    dupl:
      threshold: 100   # tokens; the default 150 misses short helpers
issues:
  max-issues-per-linter: 0
  max-same-issues: 0
EOF
golangci-lint run -c "${TMPDIR:-/tmp}/dupl.yml" --issues-exit-code=0 ./internal/<pkg>/...

# Unused code: unused params, values never read, functions nothing reaches.
golangci-lint run --default=none --enable=unused,unparam,ineffassign ./internal/<pkg>/...
go run golang.org/x/tools/cmd/deadcode@latest -test ./...   # whole-program reachability (RTA)

# Modernisation: newer stdlib APIs often replace hand-written helpers.
go fix -diff ./internal/<pkg>/...
```

`deadcode` starts from `main` (and from tests with `-test`), so it finds
functions no binary or test can reach. That includes exported ones, which
`unused` skips. It handles reflection conservatively and cannot see callers
through `go:linkname`, assembly, or cgo. Treat its output as a list of
candidates and check each one before deleting.

### TypeScript, Angular, NestJS

```bash
# Clone detection: a one-off run, not added to package.json.
npx jscpd@latest --min-tokens 50 --min-lines 5 --reporters console \
  --ignore "**/node_modules/**,**/dist/**,**/*.spec.ts" <dir>

# Unused files, exports, dependencies and types. Run it only if the repo has a
# knip config; otherwise treat its output as hints, because it misses Angular
# and Nest entry points.
npx knip

# A one-off unused locals and params check without changing tsconfig:
npx tsc -p <tsconfig> --noEmit --noUnusedLocals --noUnusedParameters
```

If running `npx` would download a package and network or download is not
allowed in this context, skip it and use search-based detection.

### Search-based detection (any language)

```bash
rg -n --type go 'os\.Rename\(' .                    # every hand-written atomic write
rg -n -g '*.ts' 'new Intl\.NumberFormat' .          # every byte or number formatter
rg -n -g '*.ts' -e 'toFixed\(' -e '1024' . | rg -i 'size|byte'
rg -c 'case "running":' -g '*.{go,ts}' .            # repeated status maps
```

## Decision table

| Situation | Action |
|-----------|--------|
| Need X; a shared helper does exactly X | Call it. |
| A shared helper does most of X | Extend it if every caller still makes sense (read them all). Otherwise compose it with a small local step. |
| A private helper in another package does X | Move it to the right shared home, export it, update the original caller, and delete the private copy. |
| Same knowledge already exists in one other place | Extract now (second-copy rule). |
| Same shape, different knowledge, two places | Leave it. Note it. |
| Same shape, third place | Extract, with parameters taken from the real differences. |
| Shared function has grown flags or caller-specific branches | Inline, prune per caller, re-extract (the "wrong abstraction" remedy). |
| Copies have drifted apart | Report the drift as a possible bug. Consolidate only after deciding which behaviour is correct. |
| Copies differ only by type | Go: type parameter. TS: generic function or utility type. |
| Copies differ by one step of behaviour | Pass a function, not a flag. |

## Extraction recipes by stack

- **Go**
  - Extract a function in the same package.
  - Move it to a shared `internal/` package when a second package needs it.
  - Use a type parameter when the copies differ only by element type.
  - Use a function parameter when the copies differ by one step.
  - Define a small consumer-side interface only when there are two or more
    real implementations, or a process, network, filesystem, or clock seam to
    fake in tests.
  - Write a table (a map or a slice of structs) instead of a repeated switch.
- **TypeScript**
  - Write pure functions in a module of related functions, named for the
    concept. A static-only class is not a namespace.
  - Derive types instead of redeclaring them: `Pick`, `Omit`, `Partial`,
    `ReturnType`, `Awaited`, indexed access `T['k']`, `typeof CONST[number]`,
    `satisfies`.
  - Define one `as const` table plus a derived union, instead of a separate
    enum, switch, and label map.
- **Angular**
  - Repeated markup plus logic: a presentational component with signal
    `input()`/`output()`.
  - Repeated behaviour on host elements: an attribute directive, composed with
    `hostDirectives` where several components need it.
  - Repeated template value formatting: a pure pipe.
  - Repeated stateful logic or data access: an `@Service()`/`providedIn: 'root'`
    service, or a local provider.
  - Repeated injection-context setup: an `injectX()` function (for example
    `injectRouteParam('id')`).
  - Repeated styles: shared SCSS partials, mixins, and design tokens.
- **NestJS**
  - Repeated cross-cutting request logic: a guard (authorization), a pipe
    (transform or validate), an interceptor (wrap or map), or an exception
    filter (error shape).
  - Repeated decorator stacks: `applyDecorators`.
  - Repeated request data extraction: `createParamDecorator`.
  - Repeated DTO fields: `PartialType`, `PickType`, `OmitType`,
    `IntersectionType`.
  - Repeated module wiring: `ConfigurableModuleBuilder`.
  - Logic shared between modules: an exported provider from the module that
    owns the concept. Never import another module's internals.

## Commonly reinvented helpers (search these first)

These are the helpers agents most often re-implement in these stacks. Before
writing any of them, search for an existing one:

- **Files and paths**
  - Atomic file write (temp, sync, rename) and safe JSON or YAML read and write.
  - Path containment and traversal checks (`filepath.IsLocal`, `os.Root`,
    `Within`-style helpers).
  - App state, config, and log directory resolution.
  - JSON-lines append and read.
  - File locking.
- **Text and values**
  - String truncation, ellipsis, and byte bounding.
  - Hashing to short hex.
  - Boolean or integer env and flag parsing with fallbacks.
  - Byte-size, duration, relative-time, and percentage formatting.
- **Errors**
  - Mapping an error to a user-facing message, an i18n key, or an exit code.
  - Error modal or toast presentation.
- **Async and processes**
  - Retry with backoff.
  - Polling with cancel.
  - Sleep that respects cancellation.
  - Timeouts around child processes (`exec.CommandContext` plus wait).
- **HTTP and API**
  - API client wrappers.
  - Query string building.
  - Request de-duplication and caching.
- **UI**
  - Status-to-label, colour, or icon maps.
  - Theme and locale handling.
  - Confirm dialogs.
  - Loading, empty, and error states.
- **Security**
  - Redaction of secrets in logs and output.
- **Tests**
  - Temp dir, env, and clock setup.
  - Fake HTTP servers.
  - Translation stubs.
  - Router and Ionic stubs.

## Background

- Kent Beck, rules of simple design, in priority order: passes the tests,
  reveals intention, no duplication, fewest elements. Remove anything that does
  not serve the first three.
- Sandi Metz, "The Wrong Abstraction": duplication is far cheaper than the
  wrong abstraction. Her signal is parameters and conditionals added to shared
  code for particular callers. Her remedy is to inline into callers, delete
  what each caller does not use, and re-extract.
- Kent C. Dodds, "AHA" (Avoid Hasty Abstractions): optimise for change. Let the
  copies show what they share before abstracting, and use their differences to
  define the parameters.
- Go proverb: "a little copying is better than a little dependency." This
  covers small copies versus a new third-party dependency or a coupling across
  module boundaries. It does not justify copying logic within one module.
- GitClear's analyses of hundreds of millions of changed lines (2024-2026)
  report copy-and-paste lines overtaking moved lines in 2024, with sharply
  higher block duplication as AI assistants spread. This is the failure mode
  this skill guards against.
