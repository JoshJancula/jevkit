# Jevkit agents and skills

Canonical sources for the coding agents that work on Jevkit itself, for
Cursor, Claude Code, OpenCode, and Codex. `scripts/sync-agent-assets.sh`
places them.

This tree is not the same as the plugin packages Jevkit ships to users. Those
are generated from `plugins/templates/` by `make plugins`.

## Edit, sync, use

1. Edit only under `agents/agents/` and `agents/skills/`.
2. Run `make sync-agent-assets`.
3. The runtimes refresh their copies under the gitignored
   `.{cursor,claude,opencode,codex,agents}/` directories.

Do **not** hand-edit runtime copies. Check for drift with
`make sync-agent-assets-check`.

## Agents

| Agent | Role |
|-------|------|
| `jevkit-implementer` | Bounded Go implementation with reuse-first discipline |
| `jevkit-reviewer` | Independent, severity-ordered correctness and quality review |

Canonical agent frontmatter uses a per-runtime `models` map, and the sync
writes each runtime's own model field. The runtime discovers repository skills
on its own; agent definitions do not preload or list them. Codex discovers
project skills under `.agents/skills/`.

## Skills

Each skill is `agents/skills/<name>/SKILL.md`, plus an optional
`reference.md`.

| Skill | Focus |
|-------|-------|
| `code-reuse` | Reuse-first workflow, duplication rules, and this repo's `reuse-map.md` |
| `quality-review` | Review procedure, smell catalog, severity, report format |
| `go-standards` | Idiomatic Go 1.26 for implementation and review |

`code-reuse`, `quality-review`, and `go-standards` have the same text in
noppler, quarantini, mota, and jevkit. Only `code-reuse/reuse-map.md` is
specific to this repo. To improve the shared text, change it in all four
repositories.

## Authoring rules

- Agents define a role and posture. Skills are domain playbooks with
  descriptions full of trigger words.
- Keep `SKILL.md` concise. Put dense maps and checklists in `reference.md`.
- Prefer concrete package paths over vague advice.
- No emoji in agent or skill text.
