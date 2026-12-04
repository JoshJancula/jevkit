#!/usr/bin/env bash
# Generate runtime skill and agent copies from canonical agents/ sources.
set -euo pipefail
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
CHECK=0
[[ "${1:-}" == "--check" ]] && CHECK=1
if [[ $# -gt $((CHECK)) ]]; then echo "Usage: $0 [--check]" >&2; exit 2; fi
runtimes=(codex claude cursor opencode)
issues=0
sync_file() {
  local src="$1" dst="$2" rendered="$3"
  if (( CHECK )); then
    if [[ ! -f "$dst" ]] || ! cmp -s "$rendered" "$dst"; then echo "stale or missing: ${dst#$ROOT/}"; issues=1; fi
  else mkdir -p "$(dirname "$dst")"; cp "$rendered" "$dst"; fi
}
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
# Copy each skill file (SKILL.md, reference.md, …) verbatim into every runtime.
for src in "$ROOT"/agents/skills/*/*; do
  [[ -f "$src" ]] || continue
  skill="$(basename "$(dirname "$src")")"
  base="$(basename "$src")"
  for runtime in "${runtimes[@]}" agents; do
    dst="$ROOT/.$runtime/skills/$skill/$base"
    sync_file "$src" "$dst" "$src"
  done
done
# Canonical agents use a per-runtime `models` map. Emit each runtime's own
# model field so incompatible provider IDs never leak across runtimes.
for src in "$ROOT"/agents/agents/*.md; do
  [[ -e "$src" ]] || continue
  name="$(basename "$src" .md)"
  # Flatten folded/literal or single-line description into one Codex-safe string.
  description="$(awk '
    /^description:[[:space:]]*>(-)?[[:space:]]*$/ {grab=1; next}
    /^description:[[:space:]]*\|(-)?[[:space:]]*$/ {grab=1; next}
    /^description:[[:space:]]+/ {
      sub(/^description:[[:space:]]*/, "")
      if ($0 == ">" || $0 == ">-" || $0 == "|" || $0 == "|-") { grab=1; next }
      print
      done=1
      exit
    }
    grab && /^[[:space:]]+/ {
      sub(/^[[:space:]]+/, "")
      if (out != "") out = out " "
      out = out $0
      next
    }
    grab {
      print out
      done=1
      exit
    }
    END { if (grab && !done && out != "") print out }
  ' "$src")"
  body="$(awk 'BEGIN{fm=0} /^---$/{fm++; next} fm>=2{print}' "$src")"
  for runtime in "${runtimes[@]}"; do
    model="$(awk -v runtime="$runtime" '$0 == "  " runtime ":" {in_runtime=1; next} in_runtime && /^    model:/ {print $2; exit} in_runtime && !/^    / {exit}' "$src")"
    effort="$(awk -v runtime="$runtime" '$0 == "  " runtime ":" {in_runtime=1; next} in_runtime && /^    model_reasoning_effort:/ {print $2; exit} in_runtime && !/^    / {exit}' "$src")"
    [[ -n "$model" ]] || continue
    if [[ "$runtime" == codex ]]; then
      rendered="$tmp/$name.toml"
      # Escape description for TOML double-quoted string.
      desc_esc="${description//\\/\\\\}"
      desc_esc="${desc_esc//\"/\\\"}"
      printf 'name = "%s"\ndescription = "%s"\nmodel = "%s"\n' "$name" "$desc_esc" "$model" > "$rendered"
      [[ -z "$effort" ]] || printf 'model_reasoning_effort = "%s"\n' "$effort" >> "$rendered"
      printf 'developer_instructions = """\n%s\n"""\n' "$body" >> "$rendered"
      sync_file "$src" "$ROOT/.codex/agents/$name.toml" "$rendered"
    else
      rendered="$tmp/$name-$runtime.md"
      awk -v runtime="$runtime" -v model="$model" 'BEGIN{fm=0; done=0} /^---$/{if (fm==1 && !done) {print "model: " model; done=1} fm++; skip=0; print; next} fm==1 && $0=="models:" {skip=1; next} fm==1 && skip && /^  / {if ($0 ~ "^  " runtime ":$") {in_runtime=1; next} if(in_runtime && /^    /) next; in_runtime=0; next} fm==1 && skip && !/^  / {skip=0} !skip {print}' "$src" > "$rendered"
      sync_file "$src" "$ROOT/.$runtime/agents/$name.md" "$rendered"
    fi
  done
done
(( CHECK == 0 )) || exit "$issues"
