#!/usr/bin/env bash
# Portable mmemo wake wrapper for the `pi` harness.
# Prints the protocol block + current memory briefing on stdout, ready to be
# injected into the agent context at session start.
# Ports the OpenCode plugin's getMemoPrompt()/readWake() behavior.
# Never blocks: any failure exits 0 silently.
set -uo pipefail

command -v mmemo >/dev/null 2>&1 || exit 0

MAX_PARTS=20
HEADING="### Your memory right now"

protocol="$(mmemo prompt --awake 2>/dev/null)" || exit 0
[ -z "$protocol" ] && exit 0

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

memory="$(printf '%s' "$memory" | sed -e 's/[[:space:]]*$//' -e '/./,$!d')"

if [ -z "$memory" ]; then
  printf '%s\n' "$protocol"
  exit 0
fi

printf '%s\n\n%s\n\n%s\n' "$protocol" "$HEADING" "$memory"
exit 0
