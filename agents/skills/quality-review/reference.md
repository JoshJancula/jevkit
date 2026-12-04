# Quality review reference: smell catalog

The groups follow Fowler and refactoring.guru: bloaters, change preventers,
dispensables, couplers, and misused abstractions. Each entry gives the signals
to look for in Go, TypeScript, Angular, and NestJS code, and the usual fix.
A smell is a reason to look closer, not a defect in itself. Report it only
when you can name its cost.

## Bloaters

| Smell | Signals | Fix |
|-------|---------|-----|
| Long function | Does several things in sequence. Needs a comment to separate stages. More than one level of abstraction (parsing, policy, and I/O in one body). Cognitive complexity above about 15. | Extract well-named steps. Separate pure decisions from I/O. |
| Large type, component, or service | Many unrelated fields or methods. An Angular component that fetches, maps, validates, and renders. A Nest service spanning several concepts. A Go struct used as a bag of dependencies for unrelated methods. | Split by responsibility. Move data access and mapping into services or functions. Presentational versus container components. |
| Long parameter list | More than about 4 params. The same params passed together through several layers. | Introduce a parameter or options struct or object. Pass the owning object. |
| Data clump | The same 3 or more fields travel together (for example `host, port, tls`; `orgId, projectId, userId`). | Make it one named type and reuse it everywhere. |
| Primitive obsession | `string` or `number` for IDs, statuses, units, and paths. Validation of the same string format repeated at many sites. | Use a named type (Go `type JobID string`; TS union or branded type). Validate once at the boundary. |

## Change preventers

| Smell | Signals | Fix |
|-------|---------|-----|
| Shotgun surgery | Adding one status, field, or provider means editing many files with parallel switches or maps. | One table or registry as the source of truth, with everything else derived from it. |
| Divergent change | One file changes for many unrelated reasons (routing, formatting, persistence). | Split along those reasons. |
| Parallel hierarchies or contracts | A type exists on the Go side and again by hand on the TS side. The DTO is redeclared in the UI. | One contract source (shared package or schema). Derive or generate the others. |

## Dispensables

| Smell | Signals | Fix |
|-------|---------|-----|
| Duplicate code | See `code-reuse`. | Reuse or extract. |
| Dead code | Unreachable branches. Unused exports, params, or results. Feature flags that are always on. Commented-out code. | Delete it. Prove it is dead first (search for string, template, DI, and reflection references too). |
| Speculative generality | Interfaces or abstract classes with one implementation. Generic type params used with one type. Hooks, options, or plugin points nothing uses. | Inline them. Add them back when a second real case arrives. |
| Lazy element or middle man | A function, service, or class that only forwards to another. A Go package wrapping a stdlib call with no added policy. | Call the target directly. |
| Data class with logic elsewhere | Behaviour on a type is spread across callers as free functions that each reach into its fields. | Move the behaviour next to the data (method or module function). |
| Comment deodorant | A comment explaining what confusing code does. | Rename or extract until the comment is unnecessary. Keep comments that explain why. |

## Couplers

| Smell | Signals | Fix |
|-------|---------|-----|
| Feature envy | A method uses another type's fields more than its own. | Move it to the type whose data it uses. |
| Inappropriate intimacy | Importing another module's internals. Reaching into private state with casts. A Nest module importing another module's repository directly. | Go through the owning module's exported API. |
| Message chains | `a.b().c().d` or `x?.y?.z?.w` repeated at several sites. | Add a query method or a derived signal or computed value where the knowledge lives. |
| Hidden global state | Package-level mutable vars. Singletons mutated from many places. `process.env` read deep in logic. | Inject dependencies. Read config once at the boundary. |

## Misused abstractions

| Smell | Signals | Fix |
|-------|---------|-----|
| Flag argument | `doThing(x, true)`. A boolean or mode that switches behaviour inside. | Two functions, or pass the varying step as a function. |
| Switch on type or kind repeated | The same switch over a kind in several places. | Use a table, polymorphism through a small interface, or a discriminated union handled in one place with an exhaustive check. |
| Refused bequest | A subclass overrides or stubs most inherited behaviour. A base class with `if (this instanceof ...)`. | Use composition. Prefer functions or injected collaborators to inheritance. |
| Wrong abstraction | Shared code with caller-specific parameters and branches. | Inline, prune, re-extract (see `code-reuse`). |
| Wrong layer | Business rules in a controller, component, template, or cobra command. I/O inside a pure domain function. | Thin edges and a pure core. Move the rule to a service or domain package. |

## Complexity signals worth checking with tools

- Go `gocognit`: cognitive complexity. Its default limit is 30; aim for 15 to
  20.
- Go `cyclop`: cyclomatic complexity. Default 10.
- Go `funlen`: function length. Defaults are 60 lines and 40 statements.
- Go `nakedret`: naked returns in long functions.
- Go `unparam`: parameters that are always passed the same value or never used.
- Go `goconst`: repeated string literals.
- TS: deeply nested callbacks or subscriptions, more than 3 levels of
  conditional nesting, and templates with complex expressions.

Run an extra Go linter one-off on touched packages, for example
`golangci-lint run --default=none --enable=gocognit ./internal/<pkg>/...`. Do
not add it to the repo config without the user's approval.
