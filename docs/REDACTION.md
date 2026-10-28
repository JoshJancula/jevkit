# Redaction

Jevkit applies local redaction before sending text to TypeSafe AI's Jev service. The API key is sent as an HTTP credential, outside the text being classified. Jevkit keeps the original tool output locally when it compacts an agent result.

Redaction is **pattern based**. A secret or private detail that matches no rule may still be sent. An invalid configuration or failed verification blocks the API request; agent hooks then pass the original output back to the agent. Check real examples before enabling Jevkit for sensitive work.

- [Check your output](#check-your-output)
- [Add local rules](#add-local-rules)
- [HARD and SOFT rules](#hard-and-soft-rules)
- [Config keys](#config-keys)
- [Tuning workflow](#tuning-workflow)
- [Transparency: audit and review](#transparency-audit-and-review)
- [Security checklist](#security-checklist)

## Check your output

```bash
jevkit redact list                    # built-in and custom rules
jevkit redact test --diff output.txt  # preview what changes; no API call
jevkit redact check                   # validate config and its tests
jevkit redact audit                   # see rule hit counts, not payloads
```

You can also pipe output to `jevkit redact test --diff -`. Add a rule when sensitive text survives, then use `jevkit redact check` to validate it.

## Add local rules

`jevkit redact init` creates a private user config. `jevkit redact init --project` creates `.jevkit/redact.yaml` in the current repository. A project file can only make redaction stricter; it cannot turn off the built-in protections.

```yaml
version: 1
mode: strict
rules:
  - id: project.internal-host
    pattern: 'corp-[a-z0-9-]+\.internal'
never_send:
  - terraform output*
```

`never_send` skips matching command or path output entirely. Use it for data that should not be sent even after redaction. For a one-off question, `jevkit redact last` shows the last redacted payload only if you have enabled review mode; review mode is off by default because it stores that payload locally.

## HARD and SOFT rules

Run `jevkit redact list` to see every rule with its class and state.

| Class | Rules | Can be disabled or allowlisted? |
| --- | --- | --- |
| HARD | `builtin.known-secret`, `builtin.private-key-block`, `builtin.authorization-header`, `builtin.bearer-token`, `builtin.openai-key`, `builtin.aws-access-key`, `builtin.github-token`, `builtin.slack-token`, `builtin.credential-assignment`, plus every custom rule, literal and `env_values` entry | No, by anyone, in any layer |
| SOFT | `builtin.home-path`, `builtin.user-path`, `builtin.email`, `builtin.ipv4`, `builtin.env-dump`, `builtin.high-entropy` | Yes, in the user file only |

HARD rules protect things that are secrets by definition. SOFT rules protect things that are often sensitive but often harmless (a public address, a git sha that looks random), so you can tune them when they misfire.

## Config keys

Every key is optional except `version`. Patterns use Go's RE2 syntax. The examples below are complete files: `jevkit redact check` accepts each of them.

### version

Always `1`.

### rules

Extra regex rules. They are HARD. Each needs a unique `id` (it may not reuse a built-in id) and a `pattern`. Optional `flags` (any of `i`, `m`, `s`) and `replacement` (used verbatim instead of the placeholder). Matching is per line.

```yaml
version: 1
rules:
  - id: custom.internal-host
    pattern: 'corp-[a-z0-9-]+\.internal'
    replacement: '[INTERNAL-HOST]'
  - id: custom.ticket-key
    pattern: 'acme-\d{3,6}'
    flags: i
```

### literals

Exact strings (4 or more characters) that must never leave the machine. They are HARD. Prefer `env_values` when the secret lives in an environment variable, so the value is not written into a config file.

```yaml
version: 1
literals:
  - acme-prod-db-password
```

### env_values

Environment variable names, with `*` and `?` globs, whose current values are redacted. Variables matching `*KEY*`, `*TOKEN*`, `*SECRET*`, `*PASSWORD*` and `*CREDENTIAL*` are always redacted; list any others.

```yaml
version: 1
env_values:
  - STRIPE_*
  - DB_URL
```

### allowlist

User file only. Stops a SOFT rule from redacting text you know is safe, for example after `jevkit redact test` shows a false positive. Each entry has a `regex` or a `literal`, and optionally the `rule` it applies to (default: every SOFT rule). HARD rules cannot be allowlisted, and `builtin.home-path` takes none (use `disable` or `tuning.path_handling`).

```yaml
version: 1
allowlist:
  - rule: builtin.ipv4
    literal: "10.0.0.1"
  - rule: builtin.high-entropy
    regex: '^[0-9a-f]{40}$'
```

### disable

User file only. Turns SOFT rules off entirely.

```yaml
version: 1
disable:
  - builtin.email
```

### tuning

User file only. `entropy_threshold` (bits per character, 2 to 6; lower redacts more), `min_token_length` (16 to 256) and `path_handling` (`rewrite` turns your home directory into `~`; `keep` leaves paths alone). These tune the SOFT `builtin.high-entropy` and path rules.

```yaml
version: 1
tuning:
  entropy_threshold: 4.3
  min_token_length: 40
  path_handling: rewrite
```

### never_send

Commands and paths whose output is never sent at all. `*` matches any run of characters and `?` one character. Built in: `cat .env*`, `*/secrets/*` and `kubectl get secret*`. This check runs before redaction. Allowed in project files.

```yaml
version: 1
never_send:
  - terraform output*
  - "*/id_rsa"
```

### mode

`standard` (default) or `strict`. Strict redacts every SOFT rule and lowers the entropy threshold, so git shas and similar tokens are redacted too. It conflicts with `disable`, `allowlist` and `path_handling: keep`. A project file may set `strict` but never `standard`, which is how a repository asks for the stricter behaviour for everyone.

```yaml
version: 1
mode: strict
```

### placeholder

`label` (default) replaces a match with `[REDACTED:rule-id]`. `stable` uses a salted hash, so the same secret gets the same placeholder every time. That keeps repeated values distinguishable in ranked output without revealing them. The salt is random per install and never leaves your machine. User file only.

```yaml
version: 1
placeholder: stable
```

### tests

Regression cases run by `jevkit redact check`. Each has an `input` and any of `must_not_contain` and `must_contain`, checked against the redacted output. Allowed in project files.

```yaml
version: 1
rules:
  - id: custom.internal-host
    pattern: 'corp-[a-z0-9-]+\.internal'
tests:
  - name: internal host is hidden
    input: "curl https://corp-build.internal/x"
    must_not_contain: ["corp-build"]
```

### review, review_max, review_ttl

User file only, and off by default. See [Transparency](#transparency-audit-and-review).

```yaml
version: 1
review: true
review_max: 20
review_ttl: 24h
```

### A project file

This is what a project file looks like. It only adds and tightens.

```yaml project
version: 1
rules:
  - id: project.internal-host
    pattern: 'corp-[a-z0-9-]+\.internal'
env_values:
  - STRIPE_*
never_send:
  - terraform output*
mode: strict
```

## Tuning workflow

Redaction is local, so tune it without any network use:

1. `jevkit redact list` shows the rules and their state. `jevkit redact explain <rule-id>` shows a rule's pattern and how to tune it.
2. `jevkit redact test [--diff] [file|-]` redacts a file or stdin and prints the result. `--diff` shows what changed. Feed it real output: `some-command 2>&1 | jevkit redact test --diff -`.
3. If something sensitive got through, add a rule, literal or env var (`jevkit redact add --pattern|--literal|--env|--never-send <value>`, with `--project` for the project file). If a harmless value was redacted, add an `allowlist` entry to the user file.
4. Put the case in `tests:` so it stays fixed.
5. `jevkit redact check` validates both files, lints them and runs the embedded tests. Run it after every edit, and in CI for the project file.
6. Once jevkit is in use, `jevkit redact audit` shows which rules fire and how often, and `jevkit redact last` shows exactly what was sent. Rules that fire constantly on harmless text are candidates for an allowlist entry; a rule that never fires may not match your data. `jevkit redact purge` deletes both records when you no longer need them.

## Transparency: audit and review

Every request to Jev, from hooks, MCP tools, SDLC runs and `jevkit ask`, passes through one gate. The gate applies your redaction config one final time, records the send, and only then sends it.

**Audit log.** Every send appends one line to `<state>/jevkit/redaction-audit.jsonl` (mode 0600): timestamp, caller, question set, bytes before and after redaction, and per-rule hit counts. It stores rule ids and counts only, never matched text or the payload. `jevkit redact audit [--since <when>] [--format json]` summarises it; `--since` takes a duration such as `24h`, days such as `7d`, a date, or an RFC 3339 time. The state directory is `$JEVKIT_STATE_DIR`, else `$XDG_STATE_HOME/jevkit`, else `~/.local/state/jevkit`. If the audit line cannot be written, the send is blocked.

The old `confirm` setting and `JEVKIT_REDACT_CONFIRM` environment variable have been removed. Remove `confirm` from existing config files; use review mode to inspect sent payloads.

**Review mode.** Off by default, because a stored payload is itself sensitive text. Turn it on with `review: true` in the user file or `JEVKIT_REDACT_REVIEW=1` (`0` turns it off, overriding the file). It keeps the exact redacted payload of the last `review_max` sends (default 20) for `review_ttl` (default 24h, at most 30 days), in a 0600 file, purging expired entries automatically. `jevkit redact last [n]` prints them. Turning review off deletes what was stored.

**Purging.** `jevkit redact purge` deletes the audit log and the review store. `--audit` or `--review` limits it to one of them, and `--before <when>` keeps everything newer, taking the same forms as `--since`. It asks for confirmation; pass `--yes` in scripts.

```bash
jevkit redact purge --audit --before 90d   # drop audit lines older than 90 days
jevkit redact purge --yes                  # delete both, without asking
```

## Security checklist

For anyone handling regulated data (health, financial, personal, export-controlled):

- [ ] Run `jevkit redact init` and keep the user file at mode 0600.
- [ ] Set `mode: strict` in the user file, and in each project's `.jevkit/redact.yaml`.
- [ ] List every environment variable that holds a secret or identifier under `env_values`.
- [ ] Add `rules` for identifiers the built-ins cannot know: patient, account, case and ticket ids, hostnames, customer names.
- [ ] Add `never_send` entries for anything whose output is regulated in full: database dumps, export commands, secret stores.
- [ ] Write `tests:` for each identifier format, and run `jevkit redact check` in CI.
- [ ] Feed real command output to `jevkit redact test --diff` before you rely on the config.
- [ ] Use `placeholder: stable` only if you accept that a repeated placeholder shows a value repeats.
- [ ] Review `jevkit redact audit` periodically, and purge old records with `jevkit redact purge --before`. Enable `review` only while investigating, and disable it afterwards, since stored payloads are sensitive.
- [ ] Treat a project file from an untrusted repository as untrusted: it cannot loosen redaction, but read it before you run `jevkit redact check` on it.
- [ ] Check whether your regulations allow the redacted text to leave your environment at all. Redaction reduces exposure; it does not certify it. If the answer is no, add `never_send` entries or do not enable jevkit for that data.
