# mmemo plugins

Integrations that wire the [mmemo](https://github.com/mateusfdl/mmemo) append-only
memory CLI into different agent harnesses. Each keeps the same contract:

1. **At session start** — inject the `mmemo prompt --awake` protocol plus the current
   `mmemo wake` briefing (following any `N@M` continuations) into the agent's context.
2. **During work** — let the agent `note`, answer compressions with `nap`, `recall`,
   `pin`, `track`, and `audit`.
3. **Never** run mmemo from a subagent, and never edit the memory directory.

## Prerequisite

```bash
go install github.com/mateusfdl/mmemo@latest   # -> ~/go/bin/mmemo (put on PATH)
mmemo init                                       # creates ~/.mmemo/memory
```

Storage: `~/.mmemo/memory`, or `$MMEMO_DIR` (point it at a synced/git folder to share
memory across machines).

## Plugins

| Folder | Harness | Mechanism |
|--------|---------|-----------|
| [`mmemo-opencode/`](mmemo-opencode) | [OpenCode](https://opencode.ai) | TS plugin (`@opencode-ai/plugin`): native `mmemo_*` tools + system-prompt injection |
| [`mmemo-claude/`](mmemo-claude) | Claude Code | `SessionStart` hook + skill + `/mmemo:*` slash commands |
| [`mmemo-pi/`](mmemo-pi) | `pi` (custom CLI) | portable shell wake wrapper + protocol block; manifest TODO |

The OpenCode plugin is the reference implementation — it defines the exact command
outputs and the wake/continuation protocol the others mirror.
