---
name: quality-review
description: Systematic code-quality review for Go, TypeScript, Angular and NestJS - duplication and reinvention, code smells, unnecessary code, complexity, language and framework standards, and tests - with severity and evidence rules and a report format. Use when reviewing a diff, branch or module, and as an implementer's self-review before handoff.
---

# Quality review

This skill is a procedure for reviewing code quality: duplication and
reinvention, code smells, unnecessary code, complexity, and language and
framework standards. Reviewers use it on a diff, branch, or module.
Implementers run it on their own diff before handing off.

Correctness, security, and product invariants still come first. The agent
definition and the domain skills set those priorities. This skill makes sure
the quality pass is systematic and backed by evidence, not a list of opinions.

## Procedure

1. **Understand the intent.** Read the task, plan, or PR description. A
   finding is measured against what the change is trying to do.
2. **Read the whole change in context.** Read the full diff, the full functions
   it touches, their callers, and the tests. Load the language skill for each
   touched stack (`go-standards`, `typescript-standards`, `angular-standards`,
   `nestjs-standards`) and `code-reuse`.
3. **Run the cheap tools on the touched scope.**
   - Build and type-check.
   - Run the narrowest relevant tests.
   - Run the repo linters.
   - Run the clone check and unused-code check from `code-reuse/reuse-map.md`.
   Tool output is a lead, not a finding, until you have confirmed it.
4. **Go through the checklist below in order.** Earlier passes are more
   severe. Stop adding findings of a kind once its pattern is clear: one
   finding listing several locations beats five copies of the same finding.
5. **Verify every finding.** You need a file and line, the concrete cost (bug,
   divergence risk, dead weight, or a reader confused about X), and a concrete
   fix. For reuse findings, cite the existing code to use instead. Drop
   anything you cannot support.
6. **Report** in the format your agent definition specifies. If it specifies
   none, use the format below.

## Checklist (in priority order)

1. **Correctness.** Wrong results, unhandled errors, races, leaks (goroutines,
   subscriptions, timers, file handles), broken cancellation, and changed
   behaviour at public surfaces.
2. **Reuse and duplication.**
   - A new symbol that reimplements existing shared code.
   - A second copy of a rule, constant, mapping, or contract.
   - Copy and paste within the diff.
   - Types redeclared instead of imported or derived.
   - A new dependency that the stdlib or an existing dependency already covers.
   (`code-reuse` section 7.)
3. **Unnecessary code.** Things that can be deleted with no change in
   behaviour:
   - Dead branches, unused params, results, or exports.
   - Old paths that were replaced but not removed.
   - Wrappers that only forward a call.
   - Interfaces or abstract classes with one implementation and no test seam.
   - Options nobody sets.
   - Defensive checks for states the types already rule out (inside a trust
     boundary).
   - Comments that restate the code.
   - Commented-out code.
4. **Design and smells.** See `reference.md` for signals and fixes.
   - Long function or class.
   - Long parameter list or data clump.
   - Flag parameter.
   - Primitive obsession.
   - Feature envy.
   - Shotgun surgery (one concept edited in many files).
   - Divergent change.
   - Message chains or deep property paths.
   - Speculative generality.
   - Middle man.
   - Wrong layer (logic in a controller, component, or command handler).
5. **Language and framework standards.** Use the review checklist in the
   language skill.
6. **Tests.**
   - New behaviour and each bug fix have a test that would fail without the
     change.
   - Tests assert outcomes, not call counts or private details.
   - Test helpers are reused, not copied.
   - No sleeps where a clock or a sync primitive is available.
7. **Naming and docs.**
   - Names say what the thing provides.
   - No stutter (`user.UserName`, `pkg.PkgThing`).
   - No `Get` prefix in Go.
   - Exported Go identifiers have doc comments.

## Severity

| Level | Meaning |
|-------|---------|
| blocker | Wrong behaviour, a data or security risk, or divergent duplicate rules. Must fix before merge. |
| major | Fix before merge. Reinvents shared code, a second copy of knowledge, a leak, missing tests for new behaviour, or a clear framework misuse with consequences. |
| minor | Worth fixing in this change. Local duplication, a speculative abstraction, a smell with a clear refactor, or replaced code left behind. |
| note | Optional or a follow-up. Pre-existing issues near the diff, or something to watch (for example a second mechanical copy). |

If the agent definition uses a two-level scale: blocker and major map to
Blocking; minor and note map to Advisory.

## Not findings

- Anything the formatter or an enforced linter would already change.
- Personal preference with no cost you can name.
- Performance worries without a hot path or a measurement.
- Pre-existing issues outside the diff. Mention them once, briefly, as notes.
  Do not make them blockers.
- Requests to generalise code that only has one caller.

## Report format

```text
Summary: <one or two sentences: what changed, overall quality verdict>
Reuse check: <what you searched and ran; tools and their result>

[blocker] path/to/file.go:123 - <what is wrong>
  Why: <consequence>
  Fix: <concrete change; for reuse, "use <existing path/symbol>">
[major] ...
[minor] ...
[note] ...

Verified: <commands run and results>  Not verified: <what and why>
```

No emoji. Do not offer to commit. Do not edit the code under review unless the
user asked for fixes.

## Self-review mode (implementers)

Before handing off, run steps 2-5 on your own diff:

- Fix every blocker, major, and minor finding that falls within your task.
- List the reuse check (`code-reuse` section 2) in your report.
- Say plainly which checks you did not run and why.
