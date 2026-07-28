# mmemo

mmemo is an append-only log of one-line memories, compressed by the agent itself into a
b tree of summaries, so every session starts with a constant-size briefing where
detail fades with age.

Three things make that briefing worth trusting: ranked search over everything ever
recorded, mechanical verification of what the agent writes into a summary, and memories
that can outlive their own age.

```
$ mmemo wake --lines 5
#0-15 the ledger was built, an outage led to tracing
#16 2026-07-29 the webhook queue is backed by redis
#17 2026-07-29 a slow customer now only blocks itself
#18 2026-07-29 the api reference is generated from the code
You are awake.
```

Recent memories come back exactly as they were written. Older ones arrive as the single
line the agent compressed them into, and those summaries merge again as they age. The
briefing stays within its line budget whether the log holds twenty memories or twenty
thousand.

## Install

```sh
go install github.com/mateusfdl/mmemo@latest

mmemo init
```

`init` prints a block to paste at the top of your agent instructions (`AGENTS.md` or
`CLAUDE.md`). That block is the whole integration.

Memories live in `~/.mmemo/memory`, or in `$MMEMO_DIR` if it is set. Point it at a
synced folder or a git repository to carry the memory between machines.

## Commands

| | |
|---|---|
| `mmemo wake [<part>@<total>]` | read the memory, the first command of every session |
| `mmemo note [-s] "<text>"` | record one memory: one line, at most 280 bytes |
| `mmemo nap [<lo>-<hi> "<line>" [--force]]` | answer the compression that came due |
| `mmemo recall [-n <k>] [--since <date>] [--until <date>] <terms...>` | search, best matches first |
| `mmemo recall --regex <pattern>` | search word for word |
| `mmemo zoom <lo>-<hi>` | open a block into its two halves |
| `mmemo track "<text>"` / `mmemo close <T0000>` | open and close a commitment |
| `mmemo pin "<text>"` / `mmemo unpin <P0000>` | keep a fact in context forever |
| `mmemo audit [-n <k>]` / `mmemo audit ok <lo>-<hi>` | review summaries against their sources |
| `mmemo forget <lo>-<hi>` | drop a bad summary; the next nap rebuilds it |
| `mmemo verify [--from <id>]` | recompute the hash chain and report any damage |
| `mmemo reindex` | rebuild the search index from the log |
| `mmemo stats` | what this memory holds |
| `mmemo prompt` | print the agent instruction block alone, for tooling |

Nothing runs in the background. Compressions arrive one at a time in the output of
`note`, and the agent answers them before its next action.

## How it works

**The log.** `LOG` holds one memory per line, fixed width at 321 bytes, append only,
never edited. Position is identity: memory `i` starts at byte `i*321`, so every lookup
is one seek and no index has to be kept in sync.

**The tree.** Consecutive blocks of 16 memories are compressed by the agent into one
line, pairs of those into one line again, and so on. `TREE/<size>` holds each level as a
dense prefix, so the pending work is derived from file sizes alone, one stat per level.
The tree is a cache: delete it and the naps rebuild it from the log.

**The briefing.** `wake` prints a logarithmic cover of the log: recent memories verbatim,
older ones as progressively coarser summaries, always within a fixed line budget. The
cover is chosen by binary-searching the decay rate that just fits the budget, and any
budget left over is spent on the present, where detail is worth most.

**The index.** Every 8192 memories become an immutable index segment holding an inverted
index with postings and document lengths. Anything past the last full segment is read
live from the log at query time, so the index is never stale and writers are never
blocked by it. Ranking is BM25 computed entirely in fixed-point integers, so scores are
deterministic across machines.


**Threads and pins.** A commitment opened with `track` stays in the briefing until it is
closed. A fact pinned with `pin` never fades. Both are hard capped (32 threads, 24 pins),
which is what lets `wake` give them their own section without letting them crowd out the
memory cover.

## What it guarantees

**Nothing is ever lost.** The log is append only. `forget` drops a summary, never a
memory. Compressions are the only lossy step, and the memories they were built from stay
readable underneath them.


**Corruption is detected.** Each record carries a hash over its own fields and the hash
before it. Matching the hash at record `k` certifies the entire prefix up to `k`, so
`verify --from <id>` can check a recent tail in milliseconds instead of rehashing
everything. This detects damage, not tampering: anyone who can rewrite the log can
recompute the chain.

**Summaries cannot invent numbers.** When the agent submits a compression, mmemo checks
every number and every name in the summary against the exact text the agent was shown. A
number that does not appear there is rejected. A name that does not appear there is
accepted with a warning and flagged for review. `audit` then walks the flagged summaries
first, shows each one next to the memories it was built from, and asks the agent to keep
or rewrite it. `stats` reports how many summaries are still unreviewed.

**Crashes are survivable.** Every write is fsynced under an exclusive lock, and a partial
record left by a crash is truncated by the next write. Parallel sessions on one machine
can all record memories at once.

## Measured performance

1kk entries (321 MB log) warm page cache:

| | |
|---|---|
| `note` | 0.7 ms |
| `wake` | 3.1 ms (1.6 ms at ten thousand memories) |
| `recall <term>` | 6.4 ms |
| `recall --regex` | 2329 ms |
| `verify` | 2.4 s |
| `verify --from` (last thousand) | 2.8 ms |

Ranked recall is 361 times faster than scanning the log, and the gap widens with size.
Run them with `go test -bench . ./internal/bench`. The first run generates the corpus in
your temp directory and takes a couple of minutes; later runs reuse it.

## limits

- Recall is lexical. Ranking finds partial term overlap that a regular expression would
  miss, but a query that shares no words with a memory will not find it. Embeddings would
  solve that and are deliberately not here: they would mean a model dependency, a second
  store, and non-deterministic results.
- The hash chain detects corruption, not a deliberate rewrite.
- File locking is Unix only.
- A memory holds at most 280 bytes on one line. That is the point: it forces the agent to
  decide what actually matters.
