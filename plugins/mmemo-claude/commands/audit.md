---
description: Review mmemo summaries against their source memories, or keep one
argument-hint: [ok lo-hi | -n k]
allowed-tools: Bash(mmemo audit *), Bash(mmemo zoom *)
---

Review summaries against the memories they were built from.

Run `mmemo audit` (add `-n <k>` for how many, default 3) to see summaries needing review. For each, compare against its source with `mmemo zoom <lo>-<hi>`. When a summary faithfully covers its block, confirm it:

```bash
mmemo audit ok $ARGUMENTS
```

with `$ARGUMENTS` = `ok <lo>-<hi>`. Stop when mmemo reports every summary reviewed.
