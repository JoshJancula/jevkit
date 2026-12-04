# Go standards reference

## Hand-written pattern to standard library

| Instead of | Use (min Go) |
|------------|--------------|
| `for _, v := range s { if v == x { return true } }` | `slices.Contains(s, x)` (1.21) |
| Index loop to find the first match | `slices.Index` / `slices.IndexFunc` (1.21) |
| `sort.Slice(s, func(i, j int) bool {...})` | `slices.SortFunc(s, func(a, b T) int { return cmp.Compare(a.K, b.K) })` (1.21) |
| Collect map keys, then sort | `slices.Sorted(maps.Keys(m))` (1.23) |
| Copy loops for maps | `maps.Clone`, `maps.Copy` (1.21) |
| `if a < b { return a }; return b` | `min(a, b)` / `max(a, b)` (1.21) |
| `for k := range m { delete(m, k) }` | `clear(m)` (1.21) |
| `if s == "" { s = def }` chains | `s = cmp.Or(s, def)` (1.22) |
| `i := strings.Index(s, sep); a, b := s[:i], s[i+1:]` | `a, b, ok := strings.Cut(s, sep)` (1.18) |
| `if strings.HasPrefix(s, p) { s = strings.TrimPrefix(s, p) }` | `s, ok := strings.CutPrefix(s, p)` (1.20) |
| `strings.Split(s, "\n")` in a range loop | `for line := range strings.Lines(s)` or `strings.SplitSeq` (1.24) |
| `for i := 0; i < n; i++` with `i` unused or simple | `for i := range n` (1.22) |
| `v := v` inside loops | delete it (1.22 per-iteration variables) |
| `var t *MyErr; if errors.As(err, &t) {...}` | `if t, ok := errors.AsType[*MyErr](err); ok {...}` (1.26) |
| Combining several errors by hand | `errors.Join(errs...)` (1.20) |
| `wg.Add(1); go func() { defer wg.Done(); ... }()` | `wg.Go(func() { ... })` (1.25) |
| `sync.Once` plus a cached value and error | `sync.OnceValue` / `sync.OnceValues` (1.21) |
| `func ptr[T any](v T) *T { return &v }` helpers | `new(v)` / `new(expr)` (1.26) |
| `[]byte(fmt.Sprintf(...))` | `fmt.Appendf(nil, ...)` (1.19) |
| `fmt.Sprintf("%s:%d", host, port)` | `net.JoinHostPort(host, strconv.Itoa(port))` |
| `strings.Contains(p, "..")` path checks | `filepath.IsLocal(p)` (1.20), or `os.OpenRoot(dir)` and its methods (1.24, expanded in 1.25) |
| `interface{}` | `any` (1.18) |
| `json:",omitempty"` on structs or `time.Time` | `json:",omitzero"` (1.24) |
| Random token generation by hand | `crypto/rand.Text()` (1.24) |
| Fan-out logging handler by hand | `slog.NewMultiHandler` (1.26) |
| tools.go blank imports | `tool` directives in go.mod and `go tool <name>` (1.24) |
| `runtime.SetFinalizer` | `runtime.AddCleanup` (1.24) |
| `b.N` loops | `for b.Loop() { ... }` (1.24) |
| `context.WithCancel(context.Background())` in tests | `t.Context()` (1.24) |
| `time.Sleep` in concurrency tests | `synctest.Test(t, func(t *testing.T) { ...; synctest.Wait() })` (1.25) |
| HTTP router dependency for method and path params | `mux.HandleFunc("GET /items/{id}", h)` and `r.PathValue("id")` (1.22) |
| `httputil.ReverseProxy.Director` | `ReverseProxy.Rewrite` (Director deprecated in 1.26) |

## Interfaces: worked rule

```go
// Consumer package defines what it needs. It is small and unexported unless
// shared.
type clock interface{ Now() time.Time }

// Producer returns a concrete type.
func NewStore(dir string) (*Store, error)
```

Signals that an interface is speculative:

- It has exactly one implementation, and tests do not fake it.
- It is declared next to its implementation "for mocking".
- It mirrors every method of a concrete type.

Delete it and use the concrete type.

## Functional options vs options struct

```go
// Many callers set several fields: options struct. No context inside.
type RunOptions struct { Timeout time.Duration; Env []string; Dir string }
func Run(ctx context.Context, name string, opts RunOptions) error

// Most callers set nothing and options are rare: variadic options.
func NewClient(base string, opts ...Option) *Client
```

## Error wrapping examples

```go
// Good: adds what the callee does not know.
if err != nil { return fmt.Errorf("read job %s: %w", id, err) }
// Bad: no information added. Just return err.
if err != nil { return fmt.Errorf("failed to read: %w", err) }
// Sentinel only when a caller branches on it.
var ErrNotFound = errors.New("job not found")
if errors.Is(err, ErrNotFound) { ... }
```

## Review checklist

Design and reuse:

- [ ] Each new helper was searched for (stdlib table above, `code-reuse/reuse-map.md`).
- [ ] No new `util`/`common`/`helpers` package. Names do not stutter.
- [ ] Interfaces are consumer-side, small, and have more than one implementation or a real test seam.
- [ ] Generics are used only where code would otherwise repeat per type.
- [ ] No boolean or mode parameters that switch behaviour.
- [ ] No package-level mutable state or `init()` side effects.
- [ ] Unexported unless used outside the package.

Errors:

- [ ] Every error is handled or returned with useful context, using `%w` where callers inspect it.
- [ ] No string matching on errors. `errors.Is` / `errors.AsType` are used.
- [ ] No log-and-return. No silent `_` discards.

Concurrency and resources:

- [ ] Every goroutine has an owner and an exit. `-race` was run when concurrency changed.
- [ ] Context is the first parameter. It is not stored, and library code has no `context.Background()`.
- [ ] Child processes are bounded and always waited for. Files are closed, with writer `Close` errors checked.
- [ ] Untrusted paths are confined with `os.Root` / `filepath.IsLocal`.

Tests:

- [ ] Behaviour is tested through the API. Tables are used where cases share logic.
- [ ] No sleeps, and no copied fixtures. Shared helpers use `t.Helper()`.
- [ ] Failure messages show input, got, and want.

Hygiene:

- [ ] gofmt-clean, vet-clean, and lint-clean with the repo config.
- [ ] `go fix -diff` shows no pending modernisations in touched files.
- [ ] Doc comments on exported identifiers start with the name and are full sentences.

## Linters useful one-off (do not add to repo config without approval)

| Linter | Finds | Note |
|--------|-------|------|
| `dupl` | Token clones | Threshold 100 for helpers (default 150) |
| `unused` / `unparam` | Unused code, constant or unused params | |
| `goconst` | Repeated literals | Defaults: min length 3, 3 occurrences |
| `gocognit` / `cyclop` / `funlen` | Complexity | gocognit default 30; aim for 15-20 |
| `modernize` / `intrange` / `copyloopvar` | Pre-1.22+ idioms | Overlaps `go fix` |
| `errorlint` / `nilerr` | Error wrapping mistakes | |
| `gocritic` / `revive` | Broad style and bug checks | Noisy: read before acting |

Use `deadcode -test ./...` (golang.org/x/tools/cmd/deadcode) to find functions
that no binary or test can reach. It covers exported functions too.
