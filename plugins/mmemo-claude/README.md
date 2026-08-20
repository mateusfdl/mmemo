# mmemo — Claude Code plugin

Wraps the [mmemo](https://github.com/mateusfdl/mmemo) append-only memory CLI as a Claude Code plugin.

## What it gives you

- **Auto briefing at session start** — a `SessionStart` hook runs `mmemo wake` and injects the memory briefing into context.
- **A skill** — teaches the agent when to `note`, answer compression (`nap`), `recall`, and `pin` during work.
- **Slash commands** — `/mmemo:note`, `/mmemo:recall`, `/mmemo:nap`, `/mmemo:pin`, `/mmemo:track`.

## Prerequisites

Install the CLI and make sure it is on PATH:

```bash
go install github.com/mateusfdl/mmemo@latest   # needs ~/go/bin on PATH
mmemo init                                       # one-time storage setup
```

Storage defaults to `~/.mmemo/memory`; override with `$MMEMO_DIR` (point it at a synced/git folder to share across machines).

## Try it locally

```bash
claude --plugin-dir /Users/traive/Workspace/plugins/mmemo-claude
```

Then `/reload-plugins` to pick up edits. Validate the manifest:

```bash
claude plugin validate /Users/traive/Workspace/plugins/mmemo-claude
```

## Install for everyday use

Move it under your Claude config and reload:

```bash
mv /Users/traive/Workspace/plugins/mmemo-claude ~/.claude/plugins/mmemo
/reload-plugins
```

## Layout

```
mmemo-claude/
├── .claude-plugin/plugin.json
├── hooks/hooks.json            # SessionStart -> scripts/wake.sh
├── scripts/wake.sh             # runs `mmemo wake`, never blocks startup
├── commands/                   # note, recall, nap, pin, track
├── skills/mmemo/SKILL.md       # when/how to use mmemo during work
└── README.md
```
