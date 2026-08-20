---
description: Pin a fact so it stays in every briefing
argument-hint: [fact text]
allowed-tools: Bash(mmemo pin *)
---

Pin a durable fact that should survive compression and appear in every future briefing.

Run:

```bash
mmemo pin "$ARGUMENTS"
```

Use this only for stable, high-value facts (conventions, hard constraints, identities) — not routine progress notes, which belong in `mmemo note`.
