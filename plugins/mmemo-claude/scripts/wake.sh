#!/usr/bin/env bash
# SessionStart hook: inject the mmemo protocol + current memory briefing into context.
# Ports the OpenCode plugin's getMemoPrompt()/readWake() behavior:
#   - protocol block from `mmemo prompt --awake`
#   - full briefing from `mmemo wake`, following `N@M` continuations
# Never blocks session start: any failure exits 0 silently.
set -uo pipefail

command -v mmemo >/dev/null 2>&1 || exit 0

MAX_PARTS=20
HEADING="### Your memory right now"

protocol="$(mmemo prompt --awake 2>/dev/null)" || exit 0
[ -z "$protocol" ] && exit 0

# Walk wake continuations, dropping the "Not awake yet. Run: mmemo wake N@M" markers.
memory=""
args=(wake)
for ((i = 0; i < MAX_PARTS; i++)); do
  out="$(mmemo "${args[@]}" 2>/dev/null)" || break
  next=""
  while IFS= read -r line; do
    if [[ "$line" =~ ^Not\ awake\ yet\.\ Run:\ mmemo\ wake\ ([0-9]+@[0-9]+)$ ]]; then
      next="${BASH_REMATCH[1]}"
      continue
    fi
    memory+="$line"$'\n'
  done <<< "$out"
  [ -z "$next" ] && break
  args=(wake "$next")
done

# Trim trailing whitespace/newlines from the collected memory.
memory="$(printf '%s' "$memory" | sed -e 's/[[:space:]]*$//' -e '/./,$!d')"

if [ -z "$memory" ]; then
  printf '%s\n' "$protocol"
  exit 0
fi

printf '%s\n\n%s\n\n%s\n' "$protocol" "$HEADING" "$memory"
printf '\nPrefer the /mmemo:* commands (note, recall, nap, zoom, pin, track, audit) for memory in this session.\n'
exit 0
