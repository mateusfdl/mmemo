# mmemo-opencode

mmemo memory for [OpenCode](https://opencode.ai), as a `@opencode-ai/plugin`.
This is the **reference implementation** — the other plugins mirror its protocol.

## What it does

- `experimental.chat.system.transform` — on the first turn of a session, injects the
  `mmemo prompt --awake` protocol block plus the full `mmemo wake` briefing (walking
  `Not awake yet. Run: mmemo wake N@M` continuations), and a note telling the model to
  prefer the native tools over shelling out.
- Exposes native tools: `mmemo_note`, `mmemo_recall`, `mmemo_nap`, `mmemo_zoom`,
  `mmemo_thread` (track/close), `mmemo_pin` (add/remove), `mmemo_audit`.
- `tool.execute.after` — rewrites the tool title with a human summary of any `mmemo`
  bash run (`noted #42`, `napped 0-15`, `recalled 3 memories`, ...).
- No-ops entirely if `mmemo` is not on PATH.

## Install

Drop `plugin.ts` where OpenCode loads plugins (e.g. `~/.config/opencode/plugin/` or a
project `.opencode/plugin/`), then ensure `mmemo` is installed and initialized:

```bash
go install github.com/mateusfdl/mmemo@latest
mmemo init
```

## Source

Single file: [`plugin.ts`](plugin.ts).
