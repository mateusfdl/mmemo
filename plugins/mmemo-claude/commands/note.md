---
description: Record a one-line memory to mmemo (max 280 bytes); add "salient" to mark it long-lived
argument-hint: [memory text]
allowed-tools: Bash(mmemo note *), Bash(mmemo nap *)
---

Record a memory that outlives this session: a decision, a fact about the user, a result, a preference. One line, at most 280 bytes. Do not record redundant memories.

Run:

```bash
mmemo note "$ARGUMENTS"
```

Add `-s` before the text (`mmemo note -s "..."`) when the fact will still matter in months.

If the output contains a compression request (a `<lo>-<hi>` block to summarize), STOP and answer it before continuing: write one faithful line merging the two halves shown — copy names, dates, and numbers exactly — and run `mmemo nap <lo>-<hi> "<summary>"`. Otherwise report the recorded id (`Saved as #N`) and stop.
