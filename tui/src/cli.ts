// Thin wrapper around the `prompt-learning` CLI. The CLI's --json output is the
// single source of truth; this plugin never opens the database directly.

import { execFile } from "node:child_process"
import type { Counts, Proposal, ProposalDetail } from "./types.ts"

export type CliErrorKind = "missing-binary" | "cli"

export class PromptLearningCliError extends Error {
  readonly kind: CliErrorKind

  constructor(message: string, kind: CliErrorKind = "cli") {
    super(message)
    this.name = "PromptLearningCliError"
    this.kind = kind
  }
}

const TIMEOUT_MS = 10_000
const MAX_BUFFER = 16 * 1024 * 1024

/** Resolve the CLI binary: PROMPT_LEARNING_BIN overrides PATH lookup. */
export function binaryPath(): string {
  return process.env.PROMPT_LEARNING_BIN?.trim() || "prompt-learning"
}

function missingBinaryMessage(): string {
  return (
    `prompt-learning was not found (${binaryPath()}). ` +
    "Install it from github.com/Martins6/opencode-prompt-learning (go install ./cmd/prompt-learning) or set PROMPT_LEARNING_BIN."
  )
}

function cliError(stdout: string): string | undefined {
  try {
    const parsed = JSON.parse(stdout) as { success?: boolean; error?: unknown }
    if (parsed && parsed.success === false && typeof parsed.error === "string") return parsed.error
  } catch {
    // not JSON; fall through to stderr
  }
  return undefined
}

function exec(args: string[]): Promise<string> {
  return new Promise((resolve, reject) => {
    execFile(binaryPath(), args, { timeout: TIMEOUT_MS, maxBuffer: MAX_BUFFER, windowsHide: true }, (error, stdout, stderr) => {
      if (!error) return resolve(String(stdout))
      const code = (error as NodeJS.ErrnoException).code
      if (code === "ENOENT") {
        return reject(new PromptLearningCliError(missingBinaryMessage(), "missing-binary"))
      }
      const message = cliError(String(stdout)) ?? (String(stderr).trim() || error.message)
      reject(new PromptLearningCliError(message, "cli"))
    })
  })
}

function parseJson<T>(stdout: string, context: string): T {
  try {
    return JSON.parse(stdout) as T
  } catch {
    throw new PromptLearningCliError(`Unexpected output from prompt-learning ${context}`)
  }
}

/** Counts by status, used by the footer badge and the page tabs. */
export async function statusCounts(): Promise<Counts> {
  const parsed = parseJson<Counts & { success?: boolean }>(await exec(["status", "--json"]), "status")
  return {
    pending: Number(parsed.pending) || 0,
    approved: Number(parsed.approved) || 0,
    applied: Number(parsed.applied) || 0,
    rejected: Number(parsed.rejected) || 0,
    db: parsed.db,
  }
}

/** List proposals for one status tab ("pending" | "applied" | "rejected" | "all"). */
export async function listProposals(status: string): Promise<Proposal[]> {
  const parsed = parseJson<{ proposals?: Proposal[] }>(await exec(["list", "--json", "--status", status]), "list")
  return parsed.proposals ?? []
}

/** Fetch one proposal with its audit events. */
export async function showProposal(id: number): Promise<ProposalDetail> {
  const parsed = parseJson<{ proposal?: Proposal; events?: ProposalDetail["events"] }>(
    await exec(["show", String(id), "--json"]),
    "show",
  )
  if (!parsed.proposal) throw new PromptLearningCliError(`prompt-learning show ${id} returned no proposal`)
  return { proposal: parsed.proposal, events: parsed.events ?? [] }
}

function parseProposal(stdout: string, command: string): Proposal {
  const parsed = parseJson<{ proposal?: Proposal }>(stdout, command)
  if (!parsed.proposal) throw new PromptLearningCliError(`prompt-learning ${command} returned no proposal`)
  return parsed.proposal
}

/** Apply a pending (or approved) proposal to its target file. */
export async function approveProposal(id: number): Promise<Proposal> {
  return parseProposal(await exec(["approve", String(id), "--json"]), "approve")
}

/** Mark a pending proposal approved without applying its diff. */
export async function approveWithoutApplying(id: number): Promise<Proposal> {
  return parseProposal(await exec(["approve", String(id), "--no-apply", "--json"]), "approve --no-apply")
}

/** Reject a pending proposal. */
export async function rejectProposal(id: number): Promise<Proposal> {
  return parseProposal(await exec(["reject", String(id), "--json"]), "reject")
}

/** Move a rejected proposal back to pending. */
export async function reopenProposal(id: number): Promise<Proposal> {
  return parseProposal(await exec(["reopen", String(id), "--json"]), "reopen")
}
