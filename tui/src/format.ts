// Pure formatting helpers for the prompt learning page. No plugin/TUI imports
// so this module is unit-testable under plain Node.

import type { Proposal } from "./types.ts"

function pad(value: number): string {
  return String(value).padStart(2, "0")
}

/** Local YYYY-MM-DD HH:mm. */
export function formatDateTime(iso: string | undefined): string {
  if (!iso) return "unknown"
  const date = new Date(iso)
  if (Number.isNaN(date.getTime())) return "unknown"
  return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())} ${pad(date.getHours())}:${pad(date.getMinutes())}`
}

/** Compact relative time such as "just now", "12m ago", "2d ago". */
export function relativeTime(iso: string | undefined, now: number): string {
  if (!iso) return "unknown"
  const time = Date.parse(iso)
  if (Number.isNaN(time)) return "unknown"
  const seconds = Math.floor((now - time) / 1000)
  if (seconds < 45) return "just now"
  const minutes = Math.max(1, Math.round(seconds / 60))
  if (minutes < 60) return `${minutes}m ago`
  const hours = Math.round(minutes / 60)
  if (hours < 24) return `${hours}h ago`
  const days = Math.round(hours / 24)
  if (days < 14) return `${days}d ago`
  const date = new Date(time)
  return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())}`
}

/** Replace a home-directory prefix with ~. */
export function abbreviateHome(path: string, home: string | undefined): string {
  if (!home) return path
  const prefix = home.endsWith("/") ? home : home + "/"
  if (path === home) return "~"
  return path.startsWith(prefix) ? "~/" + path.slice(prefix.length) : path
}

export function truncate(text: string, width: number): string {
  if (width <= 0) return ""
  if (text.length <= width) return text
  if (width === 1) return "…"
  return text.slice(0, width - 1) + "…"
}

export type DiffLineKind = "add" | "remove" | "hunk" | "meta" | "context"

/** Classify one line of a unified diff for rendering. */
export function classifyDiffLine(line: string): DiffLineKind {
  if (line.startsWith("@@")) return "hunk"
  if (
    line.startsWith("diff --git") ||
    line.startsWith("index ") ||
    line.startsWith("new file mode") ||
    line.startsWith("deleted file mode") ||
    line.startsWith("old mode") ||
    line.startsWith("new mode") ||
    line.startsWith("similarity index") ||
    line.startsWith("rename ") ||
    line.startsWith("--- ") ||
    line.startsWith("+++ ") ||
    line.startsWith("\\ No newline")
  ) {
    return "meta"
  }
  if (line.startsWith("+")) return "add"
  if (line.startsWith("-")) return "remove"
  return "context"
}

/** Split a diff into display lines (drops the trailing empty line). */
export function diffLines(diff: string): string[] {
  const normalized = diff.replace(/\r\n/g, "\n")
  const lines = normalized.split("\n")
  if (lines.length > 0 && lines[lines.length - 1] === "") lines.pop()
  return lines
}

export interface DiffStats {
  added: number
  removed: number
}

/** Count added and removed lines for a diff summary. */
export function diffStats(diff: string): DiffStats {
  let added = 0
  let removed = 0
  for (const line of diffLines(diff)) {
    const kind = classifyDiffLine(line)
    if (kind === "add") added++
    else if (kind === "remove") removed++
  }
  return { added, removed }
}

/** Human label for a proposal kind. */
export function kindLabel(kind: string): string {
  if (kind === "agents-md") return "AGENTS.md"
  if (kind === "skill") return "skill"
  return kind || "change"
}

/** Glyph for a proposal kind. */
export function kindIcon(kind: string): string {
  if (kind === "agents-md") return "◈"
  if (kind === "skill") return "✦"
  return "•"
}

export const STATUS_GLYPHS: Record<string, string> = {
  pending: "●",
  applied: "✔",
  rejected: "✖",
}

/** One-line meta describing a proposal. */
export function proposalMeta(proposal: Proposal, now: number): string {
  const parts = [
    `#${proposal.id}`,
    kindLabel(proposal.kind),
    proposal.action,
    `created ${relativeTime(proposal.createdAt, now)}`,
  ]
  return parts.join(" · ")
}

/** One-line target hint: home-abbreviated path. */
export function targetLabel(proposal: Proposal, home: string | undefined): string {
  return abbreviateHome(proposal.target, home)
}
