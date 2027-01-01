/** @jsxImportSource @opentui/solid */
import { Plugin, usePlugin } from "@opencode/plugin/tui"
import { PromptLearningBadge } from "./badge.tsx"
import { PromptLearningPage } from "./page.tsx"

type Context = ReturnType<typeof usePlugin>

function onPage(context: Context): boolean {
  const route = context.ui.router.current()
  return route.type === "plugin" && route.name === "prompt-learning"
}

export default Plugin.define({
  id: "prompt-learning.tui",
  setup(context: Context) {
    const unregisterRoute = context.ui.router.register({
      name: "prompt-learning",
      render: () => <PromptLearningPage />,
    })

    context.keymap.layer(() => ({
      mode: "global",
      priority: 20,
      commands: [
        {
          id: "prompt-learning.tui.open",
          title: "Prompt learning: review proposals",
          description: "Review, apply, approve, copy, send, or reject AGENTS.md and skill change proposals",
          group: "Prompt learning",
          palette: true,
          slash: { name: "prompt-learning" },
          enabled: () => !onPage(context),
          run: () => {
            context.ui.router.navigate({ type: "plugin", name: "prompt-learning" })
          },
        },
      ],
    }))

    // Footer badge: "✎ N prompt learning proposals", hidden when nothing is
    // pending. Shown in the home footer status row and in the session prompt
    // footer status row (next to the location label).
    const unregisterHomeBadge = context.ui.slot({
      append: "home.footer.status",
      render: () => <PromptLearningBadge />,
    })
    const unregisterPromptBadge = context.ui.slot({
      append: "prompt.footer.status",
      render: () => <PromptLearningBadge />,
    })

    return () => {
      unregisterRoute()
      unregisterHomeBadge()
      unregisterPromptBadge()
    }
  },
})
