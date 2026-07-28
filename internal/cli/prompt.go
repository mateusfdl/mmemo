package cli

const promptHead = `## Memory (mmemo)

You have long-term memory through the ` + "`mmemo`" + ` command. It outlives every
session, compaction, model and vendor change.

`

const wakeFirstRule = `- START of every session, before any other tool call: run mmemo wake, and do
  what it prints to the end. If it says "Run: mmemo wake 2@N", run that too,
  until one part says you are awake.
`

const alreadyAwakeRule = `- Your memory for this session is already in context below. Do not run
  mmemo wake yourself: the harness ran it for you.
`

const promptRules = `- WHEN something lasting happens (a decision, a fact about the user, a result,
  a preference), run: mmemo note "one plain line, at most 280 bytes".
  Add -s when it will still matter in months.
- Do not record redundant memories.
- IF a command asks for a compression, answer it before your next action:
  mmemo nap <lo>-<hi> "one line that merges the two halves you were shown".
  Copy names, dates and numbers exactly from that text. Invent nothing:
  the tool checks every figure against the text and will reject inventions.
- BEFORE asking the user something you may already know, run:
  mmemo recall <keywords>. Open any summary in full with: mmemo zoom <lo>-<hi>.
- COMMITMENTS you make that outlive this session: mmemo track "...".
  When it is delivered, note the outcome, then mmemo close <T0000>.
- CORE FACTS that must never fade: mmemo pin "...". Keep pins few.
  PINNED and OPEN THREADS in the wake output are always current; the MEMORY
  section fades with age.
- ONCE IN A WHILE run mmemo audit and follow it, and run mmemo verify.
- Never edit anything inside the memory directory. The tool manages it.
- Subagents must NEVER run mmemo. Only the top level agent touches memory.
  When you spawn one, tell it: you are a subagent, do not run mmemo.
`

const PromptBlock = promptHead + wakeFirstRule + promptRules

const AwakePromptBlock = promptHead + alreadyAwakeRule + promptRules

const usageText = `usage: mmemo <command> [arguments]

  init                       create this memory and print the agent prompt
  prompt [--awake]           print the agent prompt alone, for tooling
  wake [<part>@<total>]      read the memory: the first command of a session
  note [-s] "<text>"         record one memory: one line, at most 280 bytes
  nap [<lo>-<hi> "<line>" [--force]]
                             answer the compression that came due
  recall [-n <k>] [--since <date>] [--until <date>] <terms...>
                             search every memory, best matches first
  recall --regex <pattern>   search every memory, word for word
  reindex                    rebuild the search index from the log
  track "<text>"             open a commitment that stays in context
  close <T0000>              close a commitment
  pin "<text>"               keep a fact in context forever
  unpin <P0000>              drop a pinned fact
  zoom <lo>-<hi>             open a block into its two halves
  audit [-n <count>]         review summaries against their source memories
  audit ok <lo>-<hi>         keep a summary you reviewed
  forget <lo>-<hi>           drop a bad summary; the next nap rebuilds it
  verify [--from <id>]       recompute the hash chain and report any damage
  stats                      what this memory holds
`
