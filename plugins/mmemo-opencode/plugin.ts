import { tool, type Plugin } from "@opencode-ai/plugin"
import { execFileSync, spawnSync } from "node:child_process"
import { statSync } from "node:fs"
import { join } from "node:path"

const MAX_PARTS = 20
const CONTINUATION = /^Not awake yet\. Run: mmemo wake (\d+@\d+)$/
const MEMORY_HEADING = "### Your memory right now"

export type MemoRunner = (args: string[]) => string

export type MemoPromptResult =
  | { kind: "ready"; prompt: string }
  | { kind: "unavailable" }

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === "object" && value !== null && !Array.isArray(value)
}

function runMmemo(args: string[]): string {
  try {
    return execFileSync("mmemo", args, {
      encoding: "utf8",
      stdio: ["ignore", "pipe", "ignore"],
    })
  } catch (error) {
    const stdout = (error as { stdout?: unknown }).stdout
    if (typeof stdout === "string") return stdout
    throw error
  }
}

function continuationOf(lines: string[]): string | undefined {
  for (const line of lines) {
    const match = CONTINUATION.exec(line)
    if (match !== null) return match[1]
  }
  return undefined
}

function readWake(runner: MemoRunner): string {
  const collected: string[] = []
  let args = ["wake"]

  for (let part = 0; part < MAX_PARTS; part++) {
    const lines = runner(args).split("\n")
    for (const line of lines) {
      if (CONTINUATION.test(line)) continue
      collected.push(line)
    }
    const next = continuationOf(lines)
    if (next === undefined) break
    args = ["wake", next]
  }
  return collected.join("\n").trim()
}

export function getMemoPrompt(runner: MemoRunner = runMmemo): MemoPromptResult {
  let protocol: string
  let memory: string
  try {
    protocol = runner(["prompt", "--awake"]).trim()
    memory = readWake(runner)
  } catch {
    return { kind: "unavailable" }
  }

  if (protocol.length === 0 || memory.length === 0) return { kind: "unavailable" }
  return { kind: "ready", prompt: `${protocol}\n\n${MEMORY_HEADING}\n\n${memory}` }
}

function count(value: number, one: string, many: string): string {
  return `${value} ${value === 1 ? one : many}`
}

export function describeBriefing(prompt: string): string {
  if (prompt.includes("Cannot wake:")) return "waking, compressions due first"
  const memories = prompt.split("\n").filter((line) => /^#\d/.test(line)).length
  const pinned = prompt.split("\n").filter((line) => /^P\d+ /.test(line)).length
  const threads = prompt.split("\n").filter((line) => /^T\d+ /.test(line)).length

  const parts = [`awake on ${count(memories, "memory", "memories")}`]
  if (pinned > 0) parts.push(count(pinned, "pin", "pins"))
  if (threads > 0) parts.push(count(threads, "open thread", "open threads"))
  return parts.join(", ")
}

function subcommandOf(command: string): string | undefined {
  const match = /(?:^|[\s;&|(])mmemo\s+([\s\S]*)$/.exec(command)
  if (match === null) return undefined
  for (const token of match[1].split(/\s+/)) {
    if (token.length === 0 || token.startsWith("-")) continue
    return token
  }
  return undefined
}

function firstMatch(output: string, pattern: RegExp): RegExpExecArray | null {
  return pattern.exec(output)
}

function describeNote(output: string): string | undefined {
  const saved = firstMatch(output, /^Saved as #(\d+) on \d{4}-\d{2}-\d{2}( \(salient\))?\./m)
  if (saved === null) return undefined
  return saved[2] === undefined ? `noted #${saved[1]}` : `noted #${saved[1]}, salient`
}

function describeNap(output: string): string | undefined {
  const refused = firstMatch(output, /^mmemo: (.+?) does not appear in what you were shown/m)
  if (refused !== null) return `nap refused, ${refused[1]} is not in the source`

  const saved = firstMatch(output, /^(\d+-\d+) saved\./m)
  if (saved !== null) {
    const warned = firstMatch(output, /^Warning: (.+?) does not appear/m)
    return warned === null ? `napped ${saved[1]}` : `napped ${saved[1]}, flagged ${warned[1]}`
  }
  if (output.includes("is already settled.")) return "nap already settled"
  if (output.includes("Nothing left to compress.")) return "nothing left to compress"
  return undefined
}

function describeRecall(output: string): string | undefined {
  if (output.includes("No match.")) return "recalled nothing"

  const ranked = firstMatch(output, /^(\d+) match(?:es)?, best first\./m)
  if (ranked !== null) return `recalled ${count(Number(ranked[1]), "memory", "memories")}`

  const capped = firstMatch(output, /^Top (\d+), best first\./m)
  if (capped !== null) return `recalled the top ${capped[1]}`

  const newest = firstMatch(output, /^Newest (\d+) of (\d+) match(?:es)?\./m)
  if (newest !== null) return `recalled ${newest[1]} of ${newest[2]} matches`

  const plain = firstMatch(output, /^(\d+) match(?:es)?\./m)
  if (plain !== null) return `recalled ${count(Number(plain[1]), "memory", "memories")}`
  return undefined
}

function describeWake(output: string): string | undefined {
  if (output.includes("Cannot wake:")) return "waking, compressions due first"
  if (output.includes("You are awake.")) return "awake"
  return undefined
}

function describeAudit(output: string): string | undefined {
  const confirmed = firstMatch(output, /^(\d+-\d+) confirmed\./m)
  if (confirmed !== null) return `kept the summary of ${confirmed[1]}`

  const checking = firstMatch(output, /^Check (\d+) summar(?:y|ies)/m)
  if (checking !== null) return `auditing ${count(Number(checking[1]), "summary", "summaries")}`

  if (output.includes("Every summary has been reviewed.")) return "every summary reviewed"
  return undefined
}

function describeSimple(output: string, pattern: RegExp, verb: string): string | undefined {
  const match = firstMatch(output, pattern)
  if (match === null) return undefined
  return `${verb} ${match[1]}`
}

export function describeMemoRun(command: string, output: string): string | undefined {
  const verb = subcommandOf(command)
  if (verb === undefined) return undefined

  switch (verb) {
    case "note":
      return describeNote(output)
    case "nap":
      return describeNap(output)
    case "recall":
      return describeRecall(output)
    case "wake":
      return describeWake(output)
    case "audit":
      return describeAudit(output)
    case "zoom":
      return describeSimple(output, /^#(\d+-\d+)/m, "zoomed")
    case "track":
      return describeSimple(output, /^Tracking (T\d+):/m, "tracking")
    case "close":
      return describeSimple(output, /^Closed (T\d+):/m, "closed")
    case "pin":
      return describeSimple(output, /^Pinned (P\d+):/m, "pinned")
    case "unpin":
      return describeSimple(output, /^Unpinned (P\d+):/m, "unpinned")
    case "forget":
      return describeSimple(output, /^Forgot (\d+ summar(?:y|ies)), from/m, "forgot")
    case "verify":
      if (output.includes("The chain is intact.")) return "chain intact"
      if (output.includes("chain hash mismatch")) return "chain damaged"
      return undefined
    default:
      return undefined
  }
}

export class MemoCommandError extends Error {
  constructor(message: string) {
    super(message)
    this.name = "MemoCommandError"
  }
}

export function quoteArgument(token: string): string {
  if (token.length === 0) return '""'
  if (!/[\s"'\\$`]/.test(token)) return token
  return `"${token.replace(/(["\\$`])/g, "\\$1")}"`
}

export function commandText(argv: string[]): string {
  return ["mmemo", ...argv.map(quoteArgument)].join(" ")
}

export function noteArgs(params: { text: string; salient?: boolean }): string[] {
  const argv = ["note"]
  if (params.salient === true) argv.push("-s")
  argv.push(params.text)
  return argv
}

export function recallArgs(params: {
  terms?: string[]
  regex?: string
  limit?: number
  since?: string
  until?: string
}): string[] {
  const hasTerms = params.terms !== undefined && params.terms.length > 0
  if (hasTerms === (params.regex !== undefined)) {
    throw new MemoCommandError("recall takes either terms or a regex, not both and not neither")
  }

  const argv = ["recall"]
  if (params.limit !== undefined) argv.push("-n", String(params.limit))
  if (params.since !== undefined) argv.push("--since", params.since)
  if (params.until !== undefined) argv.push("--until", params.until)
  if (params.regex !== undefined) {
    argv.push("--regex", params.regex)
    return argv
  }
  return argv.concat(params.terms ?? [])
}

export function napArgs(params: { block: string; line: string; force?: boolean }): string[] {
  const argv = ["nap", params.block, params.line]
  if (params.force === true) argv.push("--force")
  return argv
}

export function zoomArgs(params: { block: string }): string[] {
  return ["zoom", params.block]
}

export function threadArgs(params: { action: "open" | "close"; text?: string; thread?: string }): string[] {
  if (params.action === "open") {
    if (params.text === undefined) throw new MemoCommandError("opening a thread needs its text")
    return ["track", params.text]
  }
  if (params.thread === undefined) throw new MemoCommandError("closing a thread needs its reference, like T0001")
  return ["close", params.thread]
}

export function pinArgs(params: { action: "add" | "remove"; text?: string; pin?: string }): string[] {
  if (params.action === "add") {
    if (params.text === undefined) throw new MemoCommandError("pinning needs the fact to pin")
    return ["pin", params.text]
  }
  if (params.pin === undefined) throw new MemoCommandError("unpinning needs its reference, like P0001")
  return ["unpin", params.pin]
}

export function auditArgs(params: { action?: "review" | "keep"; block?: string; limit?: number }): string[] {
  if (params.action === "keep") {
    if (params.block === undefined) throw new MemoCommandError("keeping a summary needs its block, like 0-15")
    return ["audit", "ok", params.block]
  }
  const argv = ["audit"]
  if (params.limit !== undefined) argv.push("-n", String(params.limit))
  return argv
}

function runMmemoCommand(argv: string[], cwd: string): string {
  const run = spawnSync("mmemo", argv, { cwd, encoding: "utf8" })
  if (run.error !== undefined) throw new MemoCommandError(`could not run mmemo: ${run.error.message}`)

  const text = `${run.stdout ?? ""}${run.stderr ?? ""}`.trimEnd()
  if (run.status !== 0) throw new MemoCommandError(text.length > 0 ? text : `mmemo exited ${run.status}`)
  return text
}


const z = tool.schema

function memoTool<Args extends Parameters<typeof tool>[0]["args"]>(
  description: string,
  args: Args,
  build: (params: never) => string[],
) {
  return tool({
    description,
    args,
    async execute(params, context) {
      const argv = build(params as never)
      context.metadata({ title: commandText(argv) })
      return runMmemoCommand(argv, context.directory)
    },
  })
}

const memoTools = {
  mmemo_note: memoTool(
    "Record one memory that outlives this session: a decision, a fact about the user, a result, a preference. One line, at most 280 bytes. Do not record redundant memories.",
    {
      text: z.string().describe("One plain line, at most 280 bytes"),
      salient: z.boolean().optional().describe("Mark it salient when it will still matter in months"),
    },
    noteArgs,
  ),
  mmemo_recall: memoTool(
    "Search every memory ever recorded, including ones already compressed into summaries. Use this before asking the user something you may already know.",
    {
      terms: z.array(z.string()).optional().describe("Words to search for, ranked best first"),
      regex: z.string().optional().describe("Search word for word instead of by relevance"),
      limit: z.number().optional().describe("How many memories to return (default 20)"),
      since: z.string().optional().describe("Earliest date to search, YYYY-MM-DD"),
      until: z.string().optional().describe("Latest date to search, YYYY-MM-DD"),
    },
    recallArgs,
  ),
  mmemo_nap: memoTool(
    "Answer a compression that mmemo asked for. Copy names, dates and numbers exactly from the text you were shown; invented figures are rejected.",
    {
      block: z.string().describe("The block to compress, exactly as mmemo asked, like 0-15"),
      line: z.string().describe("One line merging the two halves you were shown, at most 280 bytes"),
      force: z.boolean().optional().describe("Accept a figure that is not in the source text"),
    },
    napArgs,
  ),
  mmemo_zoom: memoTool(
    "Open a summary block into its two halves, down to the original memories.",
    { block: z.string().describe("The block to open, like 0-15") },
    zoomArgs,
  ),
  mmemo_thread: memoTool(
    "Open a commitment that stays in context until it is delivered, or close one once it is. Record the outcome as a memory before closing.",
    {
      action: z.enum(["open", "close"]).describe("Open or close a commitment"),
      text: z.string().optional().describe("What you committed to, when opening"),
      thread: z.string().optional().describe("The reference to close, like T0001"),
    },
    threadArgs,
  ),
  mmemo_pin: memoTool(
    "Pin a core fact so it never fades from the briefing, or drop one that no longer holds. Keep pins few.",
    {
      action: z.enum(["add", "remove"]).describe("Pin or unpin a core fact"),
      text: z.string().optional().describe("The fact to pin, when adding"),
      pin: z.string().optional().describe("The reference to drop, like P0001"),
    },
    pinArgs,
  ),
  mmemo_audit: memoTool(
    "Review summaries against the memories they were built from, or keep one you have checked.",
    {
      action: z.enum(["review", "keep"]).optional().describe("Review summaries, or keep one you checked"),
      block: z.string().optional().describe("The summary to keep, like 0-15"),
      limit: z.number().optional().describe("How many summaries to review (default 3)"),
    },
    auditArgs,
  ),
}

export const memoToolNames = Object.keys(memoTools)

export function toolPreferenceNote(names: string[]): string {
  return `Use the ${names.join(", ")} tools for memory in this session rather than running mmemo in a shell.`
}

export function mmemoOnPath(): boolean {
  const pathValue = process.env.PATH
  if (pathValue === undefined) return false
  for (const segment of pathValue.split(":")) {
    try {
      if (statSync(join(segment, "mmemo")).isFile()) return true
    } catch {
      continue
    }
  }
  return false
}

export const MmemoMemory: Plugin = async ({ client }) => {
  if (!mmemoOnPath()) return {}
  const briefings = new Map<string, MemoPromptResult>()

  return {
    tool: memoTools,
    "experimental.chat.system.transform": async (input, output) => {
      const key = input.sessionID ?? ""
      let briefing = briefings.get(key)
      if (briefing === undefined) {
        briefing = getMemoPrompt()
        briefings.set(key, briefing)
        if (briefing.kind === "ready") {
          await client.tui.showToast({
            body: { title: "mmemo", message: describeBriefing(briefing.prompt), variant: "info" },
          })
        }
      }
      if (briefing.kind === "unavailable") return
      output.system.push(briefing.prompt)
      output.system.push(toolPreferenceNote(memoToolNames))
    },
    "tool.execute.after": async (input, output) => {
      if (input.tool !== "bash") return
      if (!isRecord(input.args)) return
      const command = input.args["command"]
      if (typeof command !== "string") return

      const activity = describeMemoRun(command, output.output)
      if (activity === undefined) return
      output.title = `mmemo ${activity}`
    },
  }
}
