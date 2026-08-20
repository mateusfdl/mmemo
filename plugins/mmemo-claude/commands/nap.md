---
description: Answer a pending mmemo compression request
argument-hint: [lo-hi "summary line"]
allowed-tools: Bash(mmemo nap *)
---

Answer a compression mmemo asked for. Merge the two halves you were shown into one line (max 280 bytes). Copy names, dates, and numbers exactly from the source — invented figures are rejected.

Run:

```bash
mmemo nap $ARGUMENTS
```

Form: `<lo>-<hi> "<one line>"`. If mmemo says a figure `does not appear in what you were shown`, fix the line rather than inventing; append `--force` only to accept a figure that is genuinely correct but absent from the source text.
