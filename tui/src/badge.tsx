/** @jsxImportSource @opentui/solid */
import { Show, onCleanup, onMount } from "solid-js"
import { usePlugin } from "@opencode/plugin/tui"
import { statusCounts } from "./cli.ts"

/**
 * Footer badge: shows how many prompt learning proposals are waiting for
 * review. Rendered into the home footer status slot; hidden when there are
 * none. The "counts" memory store is shared with the review page so the badge
 * updates the moment a proposal is applied or rejected.
 */
export function PromptLearningBadge() {
  const context = usePlugin()
  const [shared, updateShared] = context.storage.memory<{ pending: number }>("counts", {
    initial: { pending: 0 },
  })

  const refresh = async () => {
    try {
      const counts = await statusCounts()
      updateShared((draft) => {
        draft.pending = counts.pending
      })
    } catch {
      // CLI missing or failing: keep the last known count (hidden at 0).
    }
  }

  onMount(() => {
    void refresh()
    const timer = setInterval(() => void refresh(), 8000)
    onCleanup(() => clearInterval(timer))
  })

  return (
    <Show when={shared.pending > 0}>
      <text fg={context.theme.text.feedback.warning.base}>
        {`✎ ${shared.pending} prompt learning proposal${shared.pending === 1 ? "" : "s"}`}
      </text>
    </Show>
  )
}
