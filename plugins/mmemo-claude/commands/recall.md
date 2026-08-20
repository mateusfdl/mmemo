---
description: Search mmemo memories by ranked relevance
argument-hint: [search terms]
allowed-tools: Bash(mmemo recall *)
---

Search recorded memories and summarize what is relevant to the current task.

Run:

```bash
mmemo recall $ARGUMENTS
```

Add `-n <k>` to widen results, or `--since <date>` / `--until <date>` to scope by time. Report the matches concisely; do not dump raw output unless asked.
