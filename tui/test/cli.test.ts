import { test } from "node:test"
import assert from "node:assert/strict"
import { chmod, mkdtemp, readFile, writeFile } from "node:fs/promises"
import { tmpdir } from "node:os"
import path from "node:path"
import {
  PromptLearningCliError,
  approveProposal,
  approveWithoutApplying,
  binaryPath,
  listProposals,
  rejectProposal,
  reopenProposal,
  showProposal,
  statusCounts,
} from "../src/cli.ts"

interface Fixture {
  dir: string
  bin: string
  calls: string
}

async function fixture(): Promise<Fixture> {
  const dir = await mkdtemp(path.join(tmpdir(), "prompt-learning-tui-test-"))
  const calls = path.join(dir, "calls.log")
  const script = `#!/bin/sh
echo "$@" >> "${calls}"
case "$1" in
  status) cat "${dir}/status.json" ;;
  list) cat "${dir}/list.json" ;;
  show) cat "${dir}/show.json" ;;
  approve)
    if [ -f "${dir}/approve-fails" ]; then echo '{"success":false,"error":"target changed since proposal #1 was created"}'; exit 1; fi
    case "$*" in
      *--no-apply*) cat "${dir}/approved.json" ;;
      *) cat "${dir}/proposal.json" ;;
    esac
    ;;
  reject|reopen) cat "${dir}/proposal.json" ;;
  *) echo '{"success":false,"error":"unknown command"}'; exit 1 ;;
esac
`
  const bin = path.join(dir, "prompt-learning")
  await writeFile(bin, script)
  await chmod(bin, 0o755)

  const proposal = {
    id: 1,
    createdAt: "2026-12-30T10:00:00Z",
    updatedAt: "2026-12-30T10:00:00Z",
    status: "pending",
    kind: "agents-md",
    action: "modify",
    title: "Add a testing rule",
    rationale: "Repeated correction",
    target: "/x/AGENTS.md",
    diff: "--- a/AGENTS.md\n+++ b/AGENTS.md\n@@ -1 +1 @@\n-a\n+b\n",
  }
  await writeFile(path.join(dir, "status.json"), JSON.stringify({ success: true, pending: 2, approved: 3, applied: 1, rejected: 0, db: "/tmp/db" }))
  await writeFile(path.join(dir, "list.json"), JSON.stringify({ success: true, proposals: [proposal] }))
  await writeFile(path.join(dir, "show.json"), JSON.stringify({ success: true, proposal, events: [{ id: 1, proposalId: 1, at: "2026-12-30T10:00:00Z", kind: "created" }] }))
  await writeFile(path.join(dir, "proposal.json"), JSON.stringify({ success: true, proposal: { ...proposal, status: "applied" } }))
  await writeFile(
    path.join(dir, "approved.json"),
    JSON.stringify({ success: true, proposal: { ...proposal, status: "approved", approvedAt: "2026-12-30T10:05:00Z" } }),
  )
  return { dir, bin, calls }
}

async function withBin<T>(bin: string, fn: () => Promise<T>): Promise<T> {
  const previous = process.env.PROMPT_LEARNING_BIN
  process.env.PROMPT_LEARNING_BIN = bin
  try {
    return await fn()
  } finally {
    if (previous === undefined) delete process.env.PROMPT_LEARNING_BIN
    else process.env.PROMPT_LEARNING_BIN = previous
  }
}

test("statusCounts parses status --json", async () => {
  const fx = await fixture()
  await withBin(fx.bin, async () => {
    const counts = await statusCounts()
    assert.equal(counts.pending, 2)
    assert.equal(counts.approved, 3)
    assert.equal(counts.applied, 1)
    assert.equal(counts.rejected, 0)
  })
})

test("listProposals passes the status flag and parses proposals", async () => {
  const fx = await fixture()
  await withBin(fx.bin, async () => {
    const proposals = await listProposals("pending")
    assert.equal(proposals.length, 1)
    assert.equal(proposals[0]?.title, "Add a testing rule")
    const calls = await readFile(fx.calls, "utf8")
    assert.match(calls, /list --json --status pending/)
  })
})

test("showProposal returns the proposal and events", async () => {
  const fx = await fixture()
  await withBin(fx.bin, async () => {
    const detail = await showProposal(1)
    assert.equal(detail.proposal.id, 1)
    assert.equal(detail.events.length, 1)
  })
})

test("approve/reject/reopen parse the updated proposal", async () => {
  const fx = await fixture()
  await withBin(fx.bin, async () => {
    assert.equal((await approveProposal(1)).status, "applied")
    assert.equal((await rejectProposal(1)).status, "applied")
    assert.equal((await reopenProposal(1)).status, "applied")
    const calls = await readFile(fx.calls, "utf8")
    assert.match(calls, /approve 1 --json/)
    assert.match(calls, /reject 1 --json/)
    assert.match(calls, /reopen 1 --json/)
  })
})

test("approveWithoutApplying passes --no-apply", async () => {
  const fx = await fixture()
  await withBin(fx.bin, async () => {
    const approved = await approveWithoutApplying(1)
    assert.equal(approved.status, "approved")
    const calls = await readFile(fx.calls, "utf8")
    assert.match(calls, /approve 1 --no-apply --json/)
  })
})

test("approve surfaces the CLI error message", async () => {
  const fx = await fixture()
  await writeFile(path.join(fx.dir, "approve-fails"), "")
  await withBin(fx.bin, async () => {
    await assert.rejects(
      () => approveProposal(1),
      (error: unknown) => {
        assert.ok(error instanceof PromptLearningCliError)
        assert.match(error.message, /target changed/)
        return true
      },
    )
  })
})

test("missing binary reports a friendly install hint", async () => {
  const previous = process.env.PROMPT_LEARNING_BIN
  process.env.PROMPT_LEARNING_BIN = "/nonexistent/prompt-learning"
  try {
    await assert.rejects(
      () => statusCounts(),
      (error: unknown) => {
        assert.ok(error instanceof PromptLearningCliError)
        assert.equal(error.kind, "missing-binary")
        assert.match(error.message, /prompt-learning was not found/)
        return true
      },
    )
  } finally {
    if (previous === undefined) delete process.env.PROMPT_LEARNING_BIN
    else process.env.PROMPT_LEARNING_BIN = previous
  }
})

test("binaryPath defaults to PATH lookup and honors PROMPT_LEARNING_BIN", () => {
  const previous = process.env.PROMPT_LEARNING_BIN
  delete process.env.PROMPT_LEARNING_BIN
  assert.equal(binaryPath(), "prompt-learning")
  process.env.PROMPT_LEARNING_BIN = " /custom/bin/prompt-learning "
  assert.equal(binaryPath(), "/custom/bin/prompt-learning")
  if (previous === undefined) delete process.env.PROMPT_LEARNING_BIN
  else process.env.PROMPT_LEARNING_BIN = previous
})
