---
description: Open a tracked commitment in mmemo
argument-hint: [commitment text]
allowed-tools: Bash(mmemo track *), Bash(mmemo close *)
---

Open a commitment to follow across sessions.

Run:

```bash
mmemo track "$ARGUMENTS"
```

mmemo returns a `T####` id. Close it later with `mmemo close T####` once the commitment is done.
