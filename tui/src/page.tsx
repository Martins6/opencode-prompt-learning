/** @jsxImportSource @opentui/solid */
import { For, Show, createEffect, createMemo, createSignal, onCleanup, onMount } from "solid-js"
import type { Accessor } from "solid-js"
import { homedir } from "node:os"
import { TextAttributes } from "@opentui/core"
import type { RGBA, ScrollBoxRenderable } from "@opentui/core"
import { usePlugin } from "@opencode/plugin/tui"
import { approveProposal, approveWithoutApplying, listProposals, rejectProposal, reopenProposal, showProposal, statusCounts } from "./cli.ts"
import { copyToClipboard } from "./clipboard.ts"
import {
  STATUS_GLYPHS,
  abbreviateHome,
  classifyDiffLine,
  diffLines,
  diffStats,
  formatDateTime,
  kindIcon,
  kindLabel,
  proposalDocument,
  proposalMeta,
  proposalSessionPrompt,
  proposalSessionTitle,
} from "./format.ts"
import type { Proposal, ProposalDetail } from "./types.ts"

type Tab = "pending" | "approved" | "applied" | "rejected"
type View = "list" | "detail"

const TABS: Tab[] = ["pending", "approved", "applied", "rejected"]

function errorText(error: unknown): string {
  return error instanceof Error ? error.message : String(error)
}

export function PromptLearningPage() {
  const context = usePlugin()
  const theme = () => context.theme
  const home = homedir()

  const [tab, setTab] = createSignal<Tab>("pending")
  const [view, setView] = createSignal<View>("list")
  const [proposals, setProposals] = createSignal<Proposal[]>([])
  const [counts, setCounts] = createSignal({ pending: 0, approved: 0, applied: 0, rejected: 0 })
  const [loading, setLoading] = createSignal(true)
  const [error, setError] = createSignal<string | undefined>()
  const [selected, setSelected] = createSignal(0)
  const [detail, setDetail] = createSignal<ProposalDetail | undefined>()
  const [detailLoading, setDetailLoading] = createSignal(false)
  const [busy, setBusy] = createSignal(false)
  const [now, setNow] = createSignal(Date.now())
  const [updatedAt, setUpdatedAt] = createSignal<Date | undefined>()
  const [, updateShared] = context.storage.memory<{ pending: number }>("counts", { initial: { pending: 0 } })

  let listScroll: ScrollBoxRenderable | undefined
  let detailScroll: ScrollBoxRenderable | undefined
  let loadSeq = 0

  const safeSelected = createMemo(() => Math.min(selected(), Math.max(0, proposals().length - 1)))
  const selectedProposal = createMemo(() => proposals()[safeSelected()])

  async function refresh() {
    const seq = ++loadSeq
    try {
      const [status, list] = await Promise.all([statusCounts(), listProposals(tab())])
      if (seq !== loadSeq) return
      setCounts({ pending: status.pending, approved: status.approved, applied: status.applied, rejected: status.rejected })
      setProposals(list)
      setError(undefined)
      setUpdatedAt(new Date())
      setNow(Date.now())
      updateShared((draft) => {
        draft.pending = status.pending
      })
    } catch (err) {
      if (seq !== loadSeq) return
      setError(errorText(err))
    } finally {
      if (seq === loadSeq) setLoading(false)
    }
  }

  onMount(() => {
    void refresh()
    const timer = setInterval(() => {
      if (view() === "list" && !busy()) void refresh()
    }, 15000)
    onCleanup(() => clearInterval(timer))
  })

  function revealSelection() {
    const scroll = listScroll
    if (!scroll) return
    const target = scroll.getChildren()[safeSelected()]
    if (!target) return
    const y = target.y - scroll.y
    if (y >= scroll.height) scroll.scrollBy(y - scroll.height + 1)
    if (y < 0) scroll.scrollBy(y)
  }

  createEffect(() => {
    safeSelected()
    proposals()
    setTimeout(revealSelection, 0)
  })

  function move(delta: number) {
    const count = proposals().length
    if (count === 0) return
    setSelected(Math.max(0, Math.min(count - 1, safeSelected() + delta)))
    setNow(Date.now())
  }

  function scrollDetail(delta: number) {
    detailScroll?.scrollBy(delta)
  }

  function cycleTab() {
    const index = TABS.indexOf(tab())
    const next = TABS[(index + 1) % TABS.length] ?? "pending"
    setTab(next)
    setSelected(0)
    setProposals([])
    setLoading(true)
    void refresh()
  }

  function goHome() {
    context.ui.router.navigate({ type: "home" })
  }

  async function openDetail() {
    const proposal = selectedProposal()
    if (!proposal) return
    setView("detail")
    setDetail(undefined)
    setDetailLoading(true)
    try {
      setDetail(await showProposal(proposal.id))
    } catch (err) {
      setView("list")
      await context.ui.dialog.alert({ title: "prompt-learning", message: errorText(err) })
    } finally {
      setDetailLoading(false)
    }
  }

  function backToList() {
    setView("list")
    setDetail(undefined)
    setDetailLoading(false)
  }

  function currentProposal(): Proposal | undefined {
    return view() === "detail" ? (detail()?.proposal ?? selectedProposal()) : selectedProposal()
  }

  async function approve() {
    if (busy()) return
    const proposal = currentProposal()
    if (!proposal || (proposal.status !== "pending" && proposal.status !== "approved")) return
    const confirmed = await context.ui.dialog.confirm({
      title: `Apply proposal #${proposal.id}?`,
      message: `Writes the diff to ${abbreviateHome(proposal.target, home)}.`,
      label: { confirm: "Apply", cancel: "Cancel" },
    })
    if (!confirmed) return
    setBusy(true)
    try {
      await approveProposal(proposal.id)
      context.ui.toast.show({
        title: "Prompt learning",
        message: `Applied #${proposal.id} → ${abbreviateHome(proposal.target, home)}`,
        variant: "success",
      })
      setView("list")
      setDetail(undefined)
      await refresh()
    } catch (err) {
      await context.ui.dialog.alert({ title: "prompt-learning", message: errorText(err) })
    } finally {
      setBusy(false)
    }
  }

  async function approveOnly() {
    if (busy()) return
    const proposal = currentProposal()
    if (!proposal || proposal.status !== "pending") return
    const confirmed = await context.ui.dialog.confirm({
      title: `Approve proposal #${proposal.id} without applying?`,
      message: `Marks it approved and leaves ${abbreviateHome(proposal.target, home)} untouched — for a change implemented elsewhere, such as in a session.`,
      label: { confirm: "Approve", cancel: "Cancel" },
    })
    if (!confirmed) return
    setBusy(true)
    try {
      await approveWithoutApplying(proposal.id)
      context.ui.toast.show({
        title: "Prompt learning",
        message: `Approved #${proposal.id} (not applied)`,
        variant: "success",
      })
      setView("list")
      setDetail(undefined)
      await refresh()
    } catch (err) {
      await context.ui.dialog.alert({ title: "prompt-learning", message: errorText(err) })
    } finally {
      setBusy(false)
    }
  }

  async function copy() {
    if (busy()) return
    const proposal = currentProposal()
    if (!proposal) return
    setBusy(true)
    try {
      const copied = await copyToClipboard(proposalDocument(proposal))
      if (copied) {
        context.ui.toast.show({
          title: "Prompt learning",
          message: `Copied proposal #${proposal.id} — paste it into a session`,
          variant: "success",
        })
      } else {
        await context.ui.dialog.alert({ title: "Copy failed — copy manually", message: proposalDocument(proposal) })
      }
    } finally {
      setBusy(false)
    }
  }

  async function sendToSession() {
    if (busy()) return
    const proposal = currentProposal()
    if (!proposal) return
    const directory =
      proposal.location?.trim() || context.location?.directory || context.data.location.default().directory
    const confirmed = await context.ui.dialog.confirm({
      title: `Send proposal #${proposal.id} to a new session?`,
      message: `Starts a session in ${abbreviateHome(directory, home)} with the proposal as its first message. The agent is asked to read it and wait for your instructions — nothing is applied.`,
      label: { confirm: "Send", cancel: "Cancel" },
    })
    if (!confirmed) return
    setBusy(true)
    try {
      const selection = context.ui.model.current()
      const created = await context.client.session.create({
        title: proposalSessionTitle(proposal),
        location: { directory },
        ...(selection
          ? { model: { providerID: selection.providerID, id: selection.modelID, variant: selection.variant } }
          : {}),
      })
      await context.client.session.prompt({ sessionID: created.id, text: proposalSessionPrompt(proposal) })
      await context.data.session.sync(created.id).catch(() => undefined)
      context.ui.router.navigate({ type: "session", sessionID: created.id })
    } catch (err) {
      await context.ui.dialog.alert({ title: "prompt-learning", message: errorText(err) })
    } finally {
      setBusy(false)
    }
  }

  async function reject() {
    if (busy()) return
    const proposal = currentProposal()
    if (!proposal || (proposal.status !== "pending" && proposal.status !== "approved")) return
    const confirmed = await context.ui.dialog.confirm({
      title: `Reject proposal #${proposal.id}?`,
      message: "It stays in the Rejected tab and can be reopened later.",
      label: { confirm: "Reject", cancel: "Cancel" },
    })
    if (!confirmed) return
    setBusy(true)
    try {
      await rejectProposal(proposal.id)
      context.ui.toast.show({ title: "Prompt learning", message: `Rejected #${proposal.id}`, variant: "info" })
      setView("list")
      setDetail(undefined)
      await refresh()
    } catch (err) {
      await context.ui.dialog.alert({ title: "prompt-learning", message: errorText(err) })
    } finally {
      setBusy(false)
    }
  }

  async function reopen() {
    if (busy()) return
    const proposal = currentProposal()
    if (!proposal || (proposal.status !== "rejected" && proposal.status !== "approved")) return
    setBusy(true)
    try {
      await reopenProposal(proposal.id)
      context.ui.toast.show({ title: "Prompt learning", message: `Reopened #${proposal.id}`, variant: "success" })
      await refresh()
    } catch (err) {
      await context.ui.dialog.alert({ title: "prompt-learning", message: errorText(err) })
    } finally {
      setBusy(false)
    }
  }

  async function refreshNow() {
    await refresh()
    if (view() === "detail") {
      const proposal = detail()?.proposal
      if (proposal) {
        try {
          setDetail(await showProposal(proposal.id))
        } catch (err) {
          await context.ui.dialog.alert({ title: "prompt-learning", message: errorText(err) })
        }
      }
    }
  }

  const enabled = () => !busy()
  const inList = () => view() === "list" && !busy()
  const currentStatus = () => currentProposal()?.status
  const canApply = () => !busy() && (currentStatus() === "pending" || currentStatus() === "approved")
  const canApproveOnly = () => !busy() && currentStatus() === "pending"
  const canReject = () => !busy() && (currentStatus() === "pending" || currentStatus() === "approved")
  const canReopen = () => !busy() && (currentStatus() === "rejected" || currentStatus() === "approved")
  const hasProposal = () => !busy() && Boolean(currentProposal())

  context.keymap.layer(() => ({
    commands: [
      { bind: "up", run: () => (view() === "list" ? move(-1) : scrollDetail(-1)), enabled: enabled },
      { bind: "k", run: () => (view() === "list" ? move(-1) : scrollDetail(-1)), enabled: enabled },
      { bind: "down", run: () => (view() === "list" ? move(1) : scrollDetail(1)), enabled: enabled },
      { bind: "j", run: () => (view() === "list" ? move(1) : scrollDetail(1)), enabled: enabled },
      {
        bind: "pagedown",
        run: () => {
          if (view() === "detail") scrollDetail(10)
        },
        enabled: enabled,
      },
      {
        bind: "pageup",
        run: () => {
          if (view() === "detail") scrollDetail(-10)
        },
        enabled: enabled,
      },
      { bind: "return", run: () => void openDetail(), enabled: inList },
      { bind: "tab", run: cycleTab, enabled: inList },
      { bind: "a", run: () => void approve(), enabled: canApply },
      { bind: "shift+a", run: () => void approveOnly(), enabled: canApproveOnly },
      { bind: "c", run: () => void copy(), enabled: hasProposal },
      { bind: "s", run: () => void sendToSession(), enabled: hasProposal },
      { bind: "x", run: () => void reject(), enabled: canReject },
      { bind: "u", run: () => void reopen(), enabled: canReopen },
      { bind: "r", run: () => void refreshNow(), enabled: enabled },
      {
        bind: "escape",
        run: () => {
          if (view() === "detail") backToList()
          else goHome()
        },
        enabled: enabled,
      },
      { bind: "q", run: goHome, enabled: enabled },
    ],
  }))

  function glyphColor(status: string): RGBA {
    if (status === "applied") return theme().text.feedback.success.base
    if (status === "approved") return theme().text.feedback.info.base
    if (status === "rejected") return theme().text.muted
    return theme().text.feedback.warning.base
  }

  function field(label: string, value: string) {
    return (
      <text fg={theme().text.base} wrapMode="word">
        <span style={{ fg: theme().text.muted }}>{label.padEnd(10)}</span>
        {value}
      </text>
    )
  }

  function tabLabel(name: Tab): string {
    const count = counts()[name]
    const label = name.charAt(0).toUpperCase() + name.slice(1)
    return `${name === tab() ? "▸ " : "  "}${label} (${count})`
  }

  function emptyState(): string {
    if (tab() === "pending") return "No pending proposals."
    if (tab() === "approved") return "No approved proposals."
    if (tab() === "applied") return "No applied proposals yet."
    return "No rejected proposals."
  }

  return (
    <box flexDirection="column" flexGrow={1} paddingLeft={2} paddingRight={2} paddingTop={1} paddingBottom={1}>
      <Show
        when={view() === "list"}
        fallback={
          <box flexDirection="column" flexGrow={1}>
            <text fg={theme().text.base} attributes={TextAttributes.BOLD}>
              ← {detail()?.proposal.title ?? selectedProposal()?.title ?? "Proposal"}
            </text>
            <Show when={detailLoading() && !detail()}>
              <text fg={theme().text.muted}>Loading proposal…</text>
            </Show>
            <Show when={detail()}>
              {(info: Accessor<ProposalDetail>) => {
                const p = () => info().proposal
                const stats = () => diffStats(p().diff)
                const lines = () => diffLines(p().diff)
                const lineColor = (line: string): RGBA => {
                  switch (classifyDiffLine(line)) {
                    case "add":
                      return theme().diff.text.added
                    case "remove":
                      return theme().diff.text.removed
                    case "hunk":
                      return theme().diff.text.hunkHeader
                    case "meta":
                      return theme().text.muted
                    default:
                      return theme().text.base
                  }
                }
                return (
                  <scrollbox
                    flexGrow={1}
                    scrollbarOptions={{ visible: false }}
                    ref={(r: ScrollBoxRenderable) => {
                      detailScroll = r
                    }}
                  >
                    <box flexDirection="column" paddingTop={1}>
                      <text fg={theme().text.muted} wrapMode="word">
                        {`#${p().id} · ${kindLabel(p().kind)} ${p().action} · ${p().status} · created ${formatDateTime(p().createdAt)}`}
                      </text>
                      <text> </text>
                      {field("Target", abbreviateHome(p().target, home))}
                      <Show when={p().location}>
                        {(location: Accessor<string>) => field("Location", abbreviateHome(location(), home))}
                      </Show>
                      <Show when={p().source}>{(source: Accessor<string>) => field("Source", source())}</Show>
                      <Show when={p().approvedAt}>
                        {(at: Accessor<string>) => field("Approved", formatDateTime(at()))}
                      </Show>
                      <Show when={p().appliedAt}>
                        {(at: Accessor<string>) => field("Applied", formatDateTime(at()))}
                      </Show>
                      <Show when={p().rejectedAt}>
                        {(at: Accessor<string>) =>
                          field("Rejected", formatDateTime(at()) + (p().rejectReason ? ` — ${p().rejectReason}` : ""))
                        }
                      </Show>
                      <Show when={p().rationale}>
                        <text> </text>
                        <text fg={theme().text.base} attributes={TextAttributes.BOLD}>
                          Rationale
                        </text>
                        <text fg={theme().text.base} wrapMode="word">
                          {p().rationale}
                        </text>
                      </Show>
                      <text> </text>
                      <text fg={theme().text.base} attributes={TextAttributes.BOLD}>
                        {`Diff · +${stats().added} −${stats().removed}`}
                      </text>
                      <box
                        border={["left"]}
                        borderColor={theme().border.base}
                        paddingLeft={1}
                        marginTop={1}
                        flexDirection="column"
                      >
                        <For each={lines()}>
                          {(line) => (
                            <text fg={lineColor(line)} wrapMode="word">
                              {line.length > 0 ? line : " "}
                            </text>
                          )}
                        </For>
                      </box>
                    </box>
                  </scrollbox>
                )
              }}
            </Show>
          </box>
        }
      >
        <box flexDirection="row" justifyContent="space-between">
          <text fg={theme().text.base} attributes={TextAttributes.BOLD}>
            Prompt learning
          </text>
          <text fg={theme().text.muted}>
            {updatedAt() ? `updated ${formatDateTime(updatedAt()!.toISOString()).slice(11)}` : ""}
          </text>
        </box>

        <box flexDirection="row" gap={2} paddingTop={1}>
          <For each={TABS}>
            {(name) => (
              <text
                fg={name === tab() ? theme().text.base : theme().text.muted}
                attributes={name === tab() ? TextAttributes.BOLD : undefined}
              >
                {tabLabel(name)}
              </text>
            )}
          </For>
        </box>

        <text fg={theme().border.base}>{"─".repeat(Math.max(10, context.renderer.width - 4))}</text>

        <Show when={error()}>
          {(message: Accessor<string>) => (
            <box flexDirection="column" paddingTop={1}>
              <text fg={theme().text.feedback.error.base} wrapMode="word">
                {message()}
              </text>
              <text fg={theme().text.muted}>r retry · esc back</text>
            </box>
          )}
        </Show>

        <Show when={!error()}>
          <Show when={!loading()} fallback={<text fg={theme().text.muted}>Loading proposals…</text>}>
            <Show
              when={proposals().length > 0}
              fallback={
                <box flexDirection="column" paddingTop={1}>
                  <text fg={theme().text.muted}>{emptyState()}</text>
                  <Show when={tab() === "pending"}>
                    <text fg={theme().text.muted} wrapMode="word">
                      New proposals come from the weekly prompt learning job (opencode-jobs) or “prompt-learning add”.
                    </text>
                  </Show>
                </box>
              }
            >
              <scrollbox
                flexGrow={1}
                scrollbarOptions={{ visible: false }}
                ref={(r: ScrollBoxRenderable) => {
                  listScroll = r
                }}
              >
                <For each={proposals()}>
                  {(proposal, index) => (
                    <box
                      flexDirection="column"
                      backgroundColor={index() === safeSelected() ? theme().background.raised.high : undefined}
                      paddingLeft={1}
                      paddingRight={1}
                    >
                      <box flexDirection="row">
                        <text fg={glyphColor(proposal.status)}>{`${STATUS_GLYPHS[proposal.status] ?? "●"} `}</text>
                        <text
                          fg={theme().text.base}
                          attributes={index() === safeSelected() ? TextAttributes.BOLD : undefined}
                          wrapMode="none"
                        >
                          {`${kindIcon(proposal.kind)} ${proposal.title}`}
                        </text>
                      </box>
                      <box flexDirection="row">
                        <text fg={theme().text.muted} wrapMode="none">
                          {`   ${proposalMeta(proposal, now())} · ${abbreviateHome(proposal.target, home)}`}
                        </text>
                      </box>
                    </box>
                  )}
                </For>
              </scrollbox>
            </Show>
          </Show>
        </Show>

        <text fg={theme().border.base}>{"─".repeat(Math.max(10, context.renderer.width - 4))}</text>
        <text fg={theme().text.muted} wrapMode="word">
          ↑↓ move · ⏎ diff · tab status · a apply · shift+a approve · c copy · s send · x reject · u reopen · r refresh · esc back
        </text>
      </Show>

      <Show when={view() === "detail"}>
        <text fg={theme().text.muted} wrapMode="word">
          ↑↓ scroll · a apply · shift+a approve · c copy · s send · x reject · u reopen · r refresh · esc back
        </text>
      </Show>
    </box>
  )
}
