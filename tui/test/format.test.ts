import { test } from "node:test"
import assert from "node:assert/strict"
import {
  STATUS_GLYPHS,
  abbreviateHome,
  classifyDiffLine,
  diffLines,
  diffStats,
  formatDateTime,
  kindIcon,
  kindLabel,
  proposalMeta,
  relativeTime,
  truncate,
} from "../src/format.ts"
import type { Proposal } from "../src/types.ts"

const diff = `diff --git a/AGENTS.md b/AGENTS.md
index e5c5c55..0c2aa38 100644
--- a/AGENTS.md
+++ b/AGENTS.md
@@ -1,2 +1,3 @@
 line one
 line two
+line three
`

test("classifyDiffLine", () => {
  assert.equal(classifyDiffLine("diff --git a/x b/x"), "meta")
  assert.equal(classifyDiffLine("--- a/x"), "meta")
  assert.equal(classifyDiffLine("+++ b/x"), "meta")
  assert.equal(classifyDiffLine("@@ -1,2 +1,3 @@"), "hunk")
  assert.equal(classifyDiffLine("+added"), "add")
  assert.equal(classifyDiffLine("-removed"), "remove")
  assert.equal(classifyDiffLine(" context"), "context")
  assert.equal(classifyDiffLine(""), "context")
})

test("diffLines and diffStats", () => {
  const lines = diffLines(diff)
  assert.equal(lines[0], "diff --git a/AGENTS.md b/AGENTS.md")
  assert.equal(lines.length, 8)
  assert.deepEqual(diffStats(diff), { added: 1, removed: 0 })

  const create = "diff --git b/SKILL.md b/SKILL.md\nnew file mode 100644\n--- /dev/null\n+++ b/SKILL.md\n@@ -0,0 +1,2 @@\n+---\n+name: demo\n"
  assert.deepEqual(diffStats(create), { added: 2, removed: 0 })
})

test("relativeTime", () => {
  const now = Date.parse("2026-12-30T12:00:00Z")
  assert.equal(relativeTime("2026-12-30T11:59:40Z", now), "just now")
  assert.equal(relativeTime("2026-12-30T11:45:00Z", now), "15m ago")
  assert.equal(relativeTime("2026-12-30T06:00:00Z", now), "6h ago")
  assert.equal(relativeTime("2026-12-28T11:00:00Z", now), "2d ago")
  assert.equal(relativeTime(undefined, now), "unknown")
})

test("formatDateTime shape", () => {
  assert.match(formatDateTime("2026-12-28T08:00:00Z"), /^\d{4}-\d{2}-\d{2} \d{2}:\d{2}$/)
  assert.equal(formatDateTime(undefined), "unknown")
  assert.equal(formatDateTime("nope"), "unknown")
})

test("abbreviateHome", () => {
  assert.equal(abbreviateHome("/Users/me/.config/opencode/AGENTS.md", "/Users/me"), "~/.config/opencode/AGENTS.md")
  assert.equal(abbreviateHome("/Users/me", "/Users/me"), "~")
  assert.equal(abbreviateHome("/other/path", "/Users/me"), "/other/path")
  assert.equal(abbreviateHome("/x/y", undefined), "/x/y")
})

test("truncate", () => {
  assert.equal(truncate("hello", 10), "hello")
  assert.equal(truncate("hello world", 8), "hello w…")
  assert.equal(truncate("abc", 0), "")
})

test("kind labels, icons and glyphs", () => {
  assert.equal(kindLabel("agents-md"), "AGENTS.md")
  assert.equal(kindLabel("skill"), "skill")
  assert.equal(kindLabel("weird"), "weird")
  assert.equal(kindIcon("agents-md"), "◈")
  assert.equal(kindIcon("skill"), "✦")
  assert.equal(STATUS_GLYPHS.pending, "●")
  assert.equal(STATUS_GLYPHS.applied, "✔")
  assert.equal(STATUS_GLYPHS.rejected, "✖")
})

test("proposalMeta", () => {
  const now = Date.parse("2026-12-30T12:00:00Z")
  const p: Proposal = {
    id: 3,
    createdAt: "2026-12-30T10:00:00Z",
    updatedAt: "2026-12-30T10:00:00Z",
    status: "pending",
    kind: "agents-md",
    action: "modify",
    title: "Add a testing rule",
    rationale: "",
    target: "/x/AGENTS.md",
    diff: "",
  }
  assert.equal(proposalMeta(p, now), "#3 · AGENTS.md · modify · created 2h ago")
})
