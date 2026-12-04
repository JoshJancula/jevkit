---
name: go-standards
description: Idiomatic Go 1.26 for implementing and reviewing Go code - stdlib-first reuse (slices, maps, iterators, errors.AsType, WaitGroup.Go, os.Root, new(expr)), package and interface design, generics, error wrapping, context and goroutine lifetimes, stdlib-only tests, and go fix modernisation. Use for any .go change or Go review.
globs:
  - "**/*.go"
---

# Go standards (Go 1.26)

This skill covers implementing and reviewing Go in this repo. It is based on
Effective Go, Go Code Review Comments, the Google Go style guide, "When To Use
Generics", and the Go 1.21-1.26 release notes. Follow the existing conventions
of the package you are in when they are consistent. These rules decide the
cases where conventions are missing or inconsistent. Read `code-reuse` before
adding any new symbol. `reference.md` has the API substitution table, examples,
and the full review checklist.

## Reuse through the language and standard library first

The module targets Go 1.26. Use the modern standard library instead of
hand-written loops and helpers:

- **Collections.** `slices` (`Contains`, `Index`, `IndexFunc`, `SortFunc`,
  `BinarySearch`, `Compact`, `Equal`, `Collect`, `Sorted`) and `maps` (`Keys`,
  `Values`, `Clone`, `Collect`). Builtins `min`, `max`, `clear`. Use
  `slices.Sorted(maps.Keys(m))` for ordered keys.
- **Strings.** `strings.Cut`, `CutPrefix`, `CutSuffix`, `Lines`, `SplitSeq`,
  `FieldsSeq`. `cmp.Or` returns the first non-zero value, which suits
  defaults. `cmp.Compare` for sort functions.
- **Errors.** `errors.Is`, `errors.AsType[E]` (1.26, replaces the
  `var target *T; errors.As(err, &target)` pattern), `errors.Join`.
- **Concurrency.** `sync.WaitGroup.Go` (1.25), `sync.OnceValue`,
  `sync.OnceValues`, `context.AfterFunc`, `context.WithoutCancel`,
  `context.WithTimeoutCause`, `signal.NotifyContext`.
- **Untrusted paths.** `os.Root` / `os.OpenRoot`, `filepath.IsLocal`.
- **Logging and encoding.** `log/slog` (`slog.NewMultiHandler` in 1.26),
  `encoding/json` `omitzero`, `fmt.Appendf`, `net.JoinHostPort`,
  `crypto/rand.Text`.
- **Iterators and loops.** `iter.Seq` / `iter.Seq2` for producers that
  callers range over. `for i := range n`. Loop variables are per iteration, so
  `x := x` copies are dead code.
- **New in 1.26.** `new(expr)` for pointers to computed values
  (`Timeout: new(30 * time.Second)`) replaces `ptr` helper functions.

`go fix -diff ./<pkg>/...` lists the modernisations that apply. Apply them to
files you are already changing. A repo-wide sweep is a separate change, one
analyzer per commit.

## Package and API design

- A package is named for what it provides, in short lowercase. Do not stutter
  (`fsutil.WriteFile`, not `fsutil.FsutilWriteFile`; `widget.New`, not
  `widget.NewWidget`). Do not create new `util`, `common`, `helpers`, `misc`,
  `types`, or `models` grab-bag packages. Extend the shared packages listed in
  `code-reuse/reuse-map.md`.
- Keep packages under `internal/` and binaries under `cmd/`. Split a package
  when it holds distinct concepts. Merge two packages when every caller has to
  import both. There is no one-type-per-file rule, but avoid single files of
  thousands of lines.
- Do not create import cycles. A cycle means a boundary is wrong. Move the
  shared piece down, or invert the dependency with a small interface on the
  consumer side.
- **Interfaces** are defined by the consumer, kept small, and added only when
  there are two or more real implementations or a seam you need to fake in
  tests (process, network, filesystem, clock). Constructors return concrete
  types. Do not export an interface just so it can be mocked.
- **Generics.** Use a type parameter when copies differ only by type (a
  container or slice or map algorithm). Do not use one when the code only
  calls methods (use an interface), when there is only one type argument, or
  when behaviour differs per type. Prefer a function parameter to a method
  constraint. Start from concrete code and generalise when the second type
  appears.
- **Configuration.** Use an options struct when most callers set several
  options. Use variadic functional options only when most callers set none.
  Do not build an options framework for one option. Do not use boolean
  parameters that switch behaviour; write two functions or pass a function.
- **Global state.** No package-level mutable state. Pass dependencies
  explicitly, including `io.Writer`, `func() time.Time`, and `getenv`, so
  tests do not need globals. Do not use `init()` for anything beyond
  registering constants.

## Errors

- Handle the error, or return it with context: `fmt.Errorf("load profile %s:
  %w", name, err)`. Context adds information. Do not write "failed to",
  "error", or repeat the path `os` already includes. Return `err` unchanged
  when you have nothing to add.
- Use `%w` when callers may inspect the cause. Use `%v` to deliberately hide
  it at a boundary.
- Use sentinel `var ErrX = errors.New(...)` or a struct error type only when
  callers branch on it. Callers check with `errors.Is` or `errors.AsType`.
  Never match on error strings.
- Error strings are lowercase with no trailing punctuation.
- Do not both log and return the same error.
- Never discard an error with `_` unless a comment says why that is safe.
- Do not `panic` for expected failures. Exported functions return `error`,
  never a concrete error type (the typed-nil trap).
- Handle errors first and return early. The happy path stays at minimal
  indentation, with no `else` after a return.

## Context, concurrency, resources

- `ctx context.Context` is the first parameter. Never store it in a struct.
  Library code does not call `context.Background()`. Use `t.Context()` in
  tests.
- Every goroutine has an owner, a stop condition, and a way to report errors.
  Use `wg.Go(func() { ... })`. Prefer synchronous APIs; callers can add
  concurrency. Do not copy values that contain a `sync.Mutex`. Keep a mutex
  next to the fields it guards.
- Child processes use `exec.CommandContext` with `cmd.WaitDelay`. Always
  `Wait`.
- `defer` cleanup right after acquiring the resource. Check `Close` errors on
  writers.
- Write files atomically through the repo's shared helper.

## Tests

- Use the standard `testing` package. These repos use no assertion or cmp
  library; do not add one. Compare with `==`, `slices.Equal`, `maps.Equal`, or
  `reflect.DeepEqual`. Failure messages read `Func(%q) = %v, want %v`.
- Use table-driven tests when cases share logic, with named subtests and no
  index-only names. Shared setup goes in `t.Helper()` helpers that do setup,
  not assertions. Reuse the repo's test-support helpers rather than copying
  fixtures.
- Use `t.TempDir`, `t.Setenv`, `t.Chdir`, `t.Context`, and `t.Cleanup`. Use
  `testing/synctest` (`synctest.Test`) for time and concurrency tests instead
  of sleeps. Benchmarks use `for b.Loop()`.
- Test behaviour through the package API. Inject process, network, and clock
  boundaries.

## Verify

```bash
gofmt -l <changed dirs>          # must print nothing
go vet ./<pkg>/...
go test ./<pkg>/...              # add -race when concurrency changed
golangci-lint run ./<pkg>/...    # repo config
go fix -diff ./<pkg>/...         # modernisations for touched files
```

Then run the clone and unused-code checks from `code-reuse/reuse-map.md`.

## Review focus

- Reinvented stdlib or shared helpers.
- Interfaces or generics with one use.
- Lost error context, or errors discarded.
- Goroutine or process leaks.
- `context.Background()` in library code.
- Package-level mutable state.
- Stutter.
- Modernisations available for touched lines.
- Tests that sleep, or that copy fixtures.

The full checklist is in `reference.md`.
