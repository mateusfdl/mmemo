# mmemo-pi

mmemo memory for the `pi` CLI (custom harness).

> **Status: portable scaffold.** The harness-agnostic pieces are ready
> (`wake.sh` + the protocol). Wiring them into `pi`'s plugin system needs `pi`'s
> plugin/manifest spec — see [To finish](#to-finish).

## Contract (same as the other plugins)

1. **Session start** — run [`wake.sh`](wake.sh) and inject its stdout into the agent
   context. It prints the `mmemo prompt --awake` protocol plus the current `mmemo wake`
   briefing, following `N@M` continuations. It never blocks: if `mmemo` is missing it
   prints nothing and exits 0.
2. **During work** — the agent runs `mmemo note` / `nap` / `recall` / `zoom` /
   `track` / `close` / `pin` / `unpin` / `audit`. See the protocol text `wake.sh`
   prints, or `mmemo prompt` for the canonical block.
3. **Never** from a subagent; **never** edit `~/.mmemo/memory`.

## Prerequisite

```bash
go install github.com/mateusfdl/mmemo@latest
mmemo init
```

## Quick test (no pi needed)

```bash
bash wake.sh
```

Should print the protocol block and `### Your memory right now`.

## To finish

Map the contract onto `pi`'s plugin format. Provide the manifest shape and the two
hook points below and this becomes a real plugin:

- **`<session-start-hook>`** → run `wake.sh`, feed stdout into the model's context.
- **command allow-list / tools** → expose `mmemo *` (or native tool wrappers, like the
  OpenCode plugin's `mmemo_*` tools) so the agent can record and recall.

Drop the `pi` manifest here (e.g. `plugin.json` / `pi.toml`) and point its start hook
at `${PLUGIN_ROOT}/wake.sh`.
