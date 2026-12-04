---
name: code-reuse
description: Reuse-first implementation and duplication review. Use before adding any function, type, constant, helper, component, directive, pipe, service, provider, module or file; when similar code exists or is suspected; when consolidating duplicates or minimizing a change; and when reviewing a diff for duplicated, reinvented or unnecessary code. Includes this repo's reuse map of shared code, known duplicates and clone-detection commands.
---

# Code reuse

Every piece of knowledge in the codebase should live in one place that a reader
would look for first, and each change should add the least new code that fully
solves the task. Treat this as a hard rule. Coding agents tend to insert a fresh
copy instead of finding and calling the existing code. Industry data on
AI-assisted code shows duplicated blocks rising and moved (refactored) code
falling. The procedure below exists to counter that.

`reuse-map.md` in this skill folder lists this repository's shared code, where
new shared code belongs, and the duplication checks to run. Read it before
writing new code here. `reference.md` has detection commands, extraction
recipes, and a list of helpers that agents commonly reinvent.

## 1. Reuse ladder (implementing)

Before adding a function, method, type, constant, component, directive, pipe,
service, provider, module, or file, go down this list. Stop at the first step
that works:

1. **Write nothing.** The behaviour may already exist as a feature, flag,
   option, or config value.
2. **Language and standard library.** Go `slices`, `maps`, `strings`, `cmp`,
   `errors`, `iter`, `sync`, `os.Root`; JS built-ins (`Array`, `Map`, `Set`,
   `Object.groupBy`, `structuredClone`, `Intl`, `URL`, `AbortSignal`); the
   Angular framework and CDK; Nest built-in pipes, guards, exceptions, and
   mapped types. The language skill lists these.
3. **This repo's shared code.** Look up the location in `reuse-map.md`.
4. **An existing near match.** Call it. If you change it, follow section 3.
5. **A dependency already in `go.mod` / `package.json`.** Do not add a new
   dependency without the user's approval.
6. **New code.** Put it in the right place (section 4), write the minimum
   (section 5), and make it reusable only as far as current callers need.

## 2. Search before you write (mandatory)

Search for the behaviour, not your planned name. Duplicated logic calls the
same primitives under different names, so the most reliable search keys are the
calls your implementation would make:

- Search for the distinctive calls you are about to write, for example
  `os.Rename(` plus `CreateTemp(` for an atomic write, `filepath.Rel(` for path
  containment, `Intl.NumberFormat` for size formatting, `HttpParams` for query
  building, `setTimeout(` plus `retry` for backoff.
- Then search for the domain nouns and verbs (`truncate`, `ellipsis`,
  `formatBytes`, `statusLabel`, `isLocal`, `retry`, `debounce`).
- Search the shared locations from `reuse-map.md` first, then the whole
  repository, including other modules and test helpers. Do not limit the search
  to the package you are editing.
- List the surface of a candidate package before deciding it lacks something.
  Go: `go doc ./internal/<pkg>`. TS:
  `rg '^export (async )?(function|const|class|interface|type|enum) ' <dir>`.

Put the result in your report, for example: "Reuse check: searched `os.Rename`,
`atomic` and `internal/fsutil`; reused `fsutil.WriteFile`." or "Nothing
suitable: `fsutil.WriteFile` does not create parent dirs and the caller needs
that, so I added `MkdirAll` at the call site." A reviewer can then audit the
check instead of redoing it.

## 3. When to extract and when to leave copies

- **DRY applies to knowledge, not to text that looks alike.** Two blocks that
  look the same but change for different reasons are not duplicates. Two blocks
  that look different but encode the same decision are duplicates: the same
  validation rule, status-to-label map, retry policy, path layout, limit, or
  wire format.
- **Same decision: extract on the second copy.** If two copies of a business
  rule, security or validation check, protocol or contract constant, or
  persisted format diverge, the result is a bug. Do not wait for a third copy.
- **Same shape only: extract on the third copy.** For mechanical similarity,
  note the second copy and extract when a third appears (rule of three).
- **Extract from real callers.** Parameters come from what actually differs
  between the copies, not from guessed future needs.
- **Do not grow the wrong abstraction.** A shared function that takes a mode or
  boolean flag, or keeps adding `if caller is X` branches, is wrong. Do not add
  another flag. Inline it back into its callers, delete the branches each caller
  does not use, then re-extract only what is truly shared.
- **Prefer small, composable pieces** over one configurable function that does
  everything.
- **Changing shared code affects every caller.** Read all callers first (search
  for the symbol), keep their behaviour, and add a test for the new case.

## 4. Where shared code lives

- Put it at the lowest common home of its callers that is a real concept. If
  one package uses it, keep it in that package. Move it to a shared package only
  when a second package needs it.
- Name it for what it provides. Extend an existing shared package from
  `reuse-map.md` before creating a new one. Do not create new `util`, `common`,
  `helpers`, or `misc` packages or files as a grab bag.
- Cross-tier contracts (DTOs, enums, wire types, error codes) are defined once,
  at the boundary that owns them. `reuse-map.md` says where that is for this
  repo.
- Shared test setup belongs in a test-support package or file
  (`reuse-map.md`). Do not copy fixtures and fakes between test files.

## 5. Minimal code

- Write the smallest change that fully solves the task. Do not add speculative
  options, parameters that never vary, interfaces with one implementation and
  no test seam, wrappers that only forward a call, configuration for
  hypothetical cases, or "just in case" exports.
- Delete as you go. In the same change, remove code your change made dead, the
  old path you replaced, and copies you consolidated. Public surfaces (CLI
  flags, routes, exported APIs, persisted formats) are the exception: report
  those instead of deleting them.
- Prefer data over repeated control flow. If the same `switch` or `if` ladder
  maps the same values in several places, replace it with one table.
- Do not widen visibility. Keep a symbol unexported or private unless a real
  caller outside its scope needs it.
- Comments should explain why. Do not add comments that restate the code.

## 6. Existing duplication you find

- If the duplication is in the code you are changing, consolidate it as part of
  the change. Otherwise report it with paths, and do not expand the task.
- To consolidate: list every copy, diff them, pick or write the canonical one,
  make sure tests cover its behaviour, move every caller to it, and delete the
  copies.
- When copies differ, the difference may be a bug in one of them. Report the
  difference. Do not quietly pick a winner.

## 7. Reviewing for reuse

- For every new symbol in the diff, search the repo for an existing equivalent
  as in section 2. A finding cites the existing path.
- Run the clone check from `reuse-map.md` on the touched packages and the diff.
- Check new abstractions for a single caller, flag parameters, and parameters
  that never vary.
- Check that replaced code was actually deleted.
- Severity:
  - Reinvents an existing shared helper, or adds a second copy of a business,
    security, or contract rule: **major**. It is a **blocker** if the copies
    already disagree.
  - Repeated shape within the diff, a speculative abstraction, or replaced code
    left behind: **minor**.
  - A second mechanical copy (watch, do not extract yet): **note**.
