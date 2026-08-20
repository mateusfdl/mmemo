---
name: mmemo
description: Use the mmemo append-only memory CLI to remember and recall facts across sessions. Trigger when the user asks you to remember/note/recall something, when a durable fact or decision worth persisting appears, when mmemo prints a compression request in the output of `note`, or when you need context you may already have recorded.
allowed-tools: Bash(mmemo *)
---

# mmemo — agent memory

`mmemo` is an append-only memory system. It keeps a constant-size briefing where recent memories stay detailed and older ones fade into B-tree summaries. Storage lives in `$MMEMO_DIR` (default `~/.mmemo/memory`). No background process runs — compression requests arrive inline in the output of `note`, and you must answer them.

Confirm it is installed before using: `command -v mmemo`. If missing, tell the user to run `go install github.com/mateusfdl/mmemo@latest` and ensure `~/go/bin` is on PATH.

## When to act

- **Session start** — the plugin's SessionStart hook already injects the `mmemo prompt --awake` protocol and the full `mmemo wake` briefing (following any `N@M` continuations). Read it; don't re-run `wake` unless the briefing is absent.
- **Recording** — when a durable fact, decision, convention, result, or preference appears, write it: `mmemo note "<one line, <=280 bytes>"`. One atomic fact per note; no redundant notes. Add `-s` for a salient fact that will still matter in months.
- **Compression** — if `note` output contains a `<lo>-<hi>` block to summarize, STOP and answer before anything else: merge the two halves shown into one line, copying names/dates/numbers **exactly** from the source (invented figures are rejected), then `mmemo nap <lo>-<hi> "<summary>"`. Use `--force` only for a correct figure genuinely absent from the source text.
- **Recall** — before asking the user something you may already know: `mmemo recall <terms>` (`-n <k>`, `--since <date>`, `--until <date>`, or `--regex <pattern>`).
- **Threads** — commitments that must persist until delivered: `mmemo track "<text>"` → `T####`; `mmemo close T####` once done (record the outcome as a note first).
- **Pins** — a few core facts that must never fade: `mmemo pin "<text>"` → `P####`; `mmemo unpin P####`.
- **Audit** — review summaries vs their sources: `mmemo audit [-n k]`, inspect with `mmemo zoom <lo>-<hi>`, confirm with `mmemo audit ok <lo>-<hi>`.

## Command reference

| Command | Syntax | Purpose |
|---------|--------|---------|
| wake | `mmemo wake [<part>@<total>]` | print the briefing; may paginate as `N@M` |
| prompt | `mmemo prompt [--awake]` | instruction block (`--awake` = mid-session protocol) |
| note | `mmemo note [-s] "<text>"` | record one memory (<=280 bytes); `-s` = salient |
| nap | `mmemo nap <lo>-<hi> "<line>" [--force]` | answer a compression request |
| recall | `mmemo recall [-n k] [--since d] [--until d] <terms>` | ranked search |
| recall | `mmemo recall --regex <pattern>` | literal pattern search |
| zoom | `mmemo zoom <lo>-<hi>` | expand a summary into its two halves |
| track / close | `mmemo track "<text>"` / `mmemo close T####` | open / close a commitment |
| pin / unpin | `mmemo pin "<text>"` / `mmemo unpin P####` | keep / drop a core fact |
| audit | `mmemo audit [-n k]` / `mmemo audit ok <lo>-<hi>` | review / confirm summaries |
| forget | `mmemo forget ...` | drop summaries (destructive — confirm with user first) |
| verify | `mmemo verify [--from id]` | check hash-chain integrity |

## Discipline

- One fact per `note`. Progress/observations → `note`. Stable constraints/identities → `pin`. Keep pins and threads few.
- Never leave a compression request unanswered — nothing runs in the background, so it is on you to `nap` when you see it.
- Prefer `recall` over guessing about past sessions.
- `forget` is destructive; confirm with the user before running it.
- Only the top-level agent touches memory. Subagents must NEVER run mmemo — when you spawn one, tell it so.
- Never edit anything inside the memory directory; mmemo manages it.
