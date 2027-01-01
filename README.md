# opencode-prompt-learning

Reviewable proposals for your OpenCode agent instructions. A proposal is a
unified diff against one `AGENTS.md` or skill file, stored in a SQLite database,
reviewed in a git-style diff viewer inside the OpenCode TUI, then applied,
approved without applying, or rejected.

A weekly [opencode-jobs](https://github.com/Martins6/opencode-jobs) job reads
recent sessions and writes proposals with your evidence; you review them
whenever you like from `/prompt-learning` — or just glance at the footer badge
that says how many proposals are waiting.

## Requirements

| Part | Depends on |
| --- | --- |
| `prompt-learning` CLI | Go 1.26+ to build (or the installed binary); `git` on `PATH` — diffs are validated and applied with `git apply` |
| TUI plugin | OpenCode V2 (built against 2.7.0) and the `prompt-learning` CLI |
| Weekly learning job | **[opencode-jobs](https://github.com/Martins6/opencode-jobs) — install it first**; it is the scheduler |

The CLI and the TUI plugin work without opencode-jobs. The weekly learning job
depends on it: install opencode-jobs (and its skill, which teaches agents how to
create and test jobs) before scheduling:

```bash
brew tap Martins6/tap && brew install opencode-jobs
npx skills add Martins6/opencode-jobs --skill opencode-jobs -g -a opencode -y
opencode-jobs version    # must work before step 4
```

## How it works

```text
opencode-jobs weekly job ──▶ prompt-learning add (CLI + SQLite) ──▶ pending proposals
                                                                         │
                                   OpenCode TUI  /prompt-learning  ◀──────┘
                                   │  diff view · a apply · shift+a approve
                                   │  c copy · s send · x reject
                                   ▼
                  git apply → target file written, status applied
                  approve only → target untouched, status approved
```

- **Database** — `~/.config/opencode-prompt-learning/learning.db` (SQLite):
  proposals with kind (`agents-md` / `skill`), action (`create` / `modify`),
  target path, unified diff, base sha256, source, and an events audit trail.
- **CLI** — `prompt-learning`: `add`, `list`, `show`, `diff`, `approve`
  (`--no-apply`), `reject`, `reopen`, `status`. Every command supports `--json`.
  Statuses: `pending` → `applied` (diff applied) or `approved` (approved without
  applying — the target is untouched, for changes implemented in a session) or
  `rejected`. `approved` can still be applied, rejected, or reopened to
  `pending`; `rejected` can be reopened.
- **TUI plugin** — `opencode-prompt-learning-tui` (`tui/`): the `/prompt-learning`
  page and the `✎ N prompt learning proposals` footer badge (home footer and
  the session prompt footer).
- **Weekly learning job** — an opencode-jobs prompt
  ([prompts/weekly-prompt-learning.md](prompts/weekly-prompt-learning.md)) that
  proposes edits from session evidence; schedule it via the `opencode-jobs`
  skill.
- **Skill** — [skills/prompt-learning/SKILL.md](skills/prompt-learning/SKILL.md):
  teaches any OpenCode agent the CLI, how to write diffs, and how to schedule
  the weekly run.

## Install

### 1. The CLI

```bash
go install github.com/Martins6/opencode-prompt-learning/cmd/prompt-learning@latest
# or from a clone:
go build -o prompt-learning ./cmd/prompt-learning
```

### 2. The TUI plugin

Link the plugin directory into OpenCode's plugins directory:

```bash
git clone https://github.com/Martins6/opencode-prompt-learning
ln -s "$PWD/opencode-prompt-learning/tui" ~/.config/opencode/plugins/opencode-prompt-learning-tui
```

Reload OpenCode, then run `/prompt-learning` (or pick **Prompt learning: review
proposals** in the command palette). When proposals are pending, the home footer
and the session prompt footer (next to the project path) show a badge:
`✎ 2 prompt learning proposals`.

The plugin shells out to `prompt-learning`; set `PROMPT_LEARNING_BIN` if the
binary is not on the `PATH` of the process running the TUI.

### 3. The skill (optional)

```bash
npx skills add Martins6/opencode-prompt-learning --skill prompt-learning -g -a opencode -y
```

### 4. The weekly learning job (requires opencode-jobs)

This step depends on `opencode-jobs` being installed first (see
[Requirements](#requirements)) — check with `opencode-jobs version`. The
learning prompt is scheduled as an opencode-jobs job:

```bash
mkdir -p ~/.config/opencode-prompt-learning
curl -fsSL https://raw.githubusercontent.com/Martins6/opencode-prompt-learning/main/prompts/weekly-prompt-learning.md \
  -o ~/.config/opencode-prompt-learning/weekly-prompt-learning.md

opencode-jobs add --name "Weekly prompt learning" --cron "0 9 * * 5" \
  --workdir "<workspace dir>" --agent local-assistant --timeout 45m \
  --prompt "$(cat ~/.config/opencode-prompt-learning/weekly-prompt-learning.md)"

opencode-jobs run <id> --wait     # test it once
opencode-jobs logs <id> -n 200
```

## CLI quick start

```bash
# What is waiting?
prompt-learning status
prompt-learning list                      # pending, oldest first
prompt-learning show 3                    # detail + diff + history
prompt-learning approve 3                 # apply the diff to its target
prompt-learning approve 3 --no-apply      # mark approved, target untouched
prompt-learning reject 3 --reason "not useful"
prompt-learning reopen 3
```

Writing a proposal by hand (or from an agent):

```bash
TMP=$(mktemp -d); mkdir -p "$TMP/a" "$TMP/b"
cp ~/.config/opencode/AGENTS.md "$TMP/a/AGENTS.md"
cp ~/.config/opencode/AGENTS.md "$TMP/b/AGENTS.md"
# ... edit "$TMP/b/AGENTS.md" ...
(cd "$TMP" && git diff --no-index --no-prefix -- a/AGENTS.md b/AGENTS.md > change.diff; true)

prompt-learning add --title "Add a testing rule" --kind agents-md \
  --target ~/.config/opencode/AGENTS.md --diff-file "$TMP/change.diff" \
  --rationale "Repeated correction in 3 sessions" --json
```

`add` verifies the diff with `git apply --check` before storing it; the diff
must touch exactly the target file and use the plain file name. `approve`
re-validates the stored diff against the current file: when the target changed
since the proposal was created, it applies only if the diff still applies
cleanly, otherwise it fails without touching anything.

`approve --no-apply` records the decision without touching the target: the
proposal becomes `approved`. Use it when the change is implemented another way
(for example a session rewrote it by hand) and the stored diff should not be
applied. An `approved` proposal can still be applied later, rejected, or
reopened.

## TUI keys

`/prompt-learning` opens the review page (`prompt-learning` route).

| Key | Action |
| --- | --- |
| `↑` `↓` / `j` `k` | Move selection (scroll in the detail view) |
| `⏎` | Open the proposal: rationale, metadata, colored diff |
| `tab` | Switch Pending / Approved / Applied / Rejected |
| `a` | Apply the selected pending or approved proposal (confirm dialog) |
| `shift+a` | Approve the selected pending proposal without applying it — target untouched |
| `c` | Copy the whole proposal (metadata, rationale, diff) to the clipboard |
| `s` | Send the proposal to a new session and tell the agent to wait for instructions |
| `x` | Reject the selected pending or approved proposal |
| `u` | Reopen a rejected or approved proposal (back to pending) |
| `r` | Refresh |
| `esc` | Back (detail → list → home) |
| `q` | Home |

`s` starts a new session in the proposal's workspace with the whole proposal
as its first message and asks the agent to read it and wait — nothing is
applied and the agent makes no changes until you say so. `c` copies the same
text for pasting into a session yourself. `shift+a` is the record-only
counterpart: the proposal becomes `approved` while its target file is left
untouched, for changes you implement in the session (or elsewhere).

The footer badge (`✎ N prompt learning proposals`) is rendered in both the home
footer and the session prompt footer, shown only when pending proposals exist,
refreshes on its own, and updates immediately after a decision on the page.

## Layout

```text
cmd/prompt-learning/       Entry point
internal/cli/              Command parsing and output
internal/store/            SQLite schema, proposals, events, transitions
internal/patch/            Unified diff validation and git apply
prompts/                   Weekly learning job prompt (opencode-jobs)
skills/prompt-learning/    Installable skill
tui/                       OpenCode TUI plugin (opencode-prompt-learning-tui)
```

## Environment

| Variable | Purpose |
| --- | --- |
| `PROMPT_LEARNING_DB` | Override the database path (`~/.config/opencode-prompt-learning/learning.db`) |
| `PROMPT_LEARNING_BIN` | TUI plugin: path to the `prompt-learning` binary |

## Development

Requirements: Go 1.26 or newer for the CLI; Node 22.18+ for the TUI plugin tests;
`git` on `PATH` (proposal diffs are validated and applied with `git apply`).

```bash
gofmt -w .
go vet ./...
go test ./...
go build -o prompt-learning ./cmd/prompt-learning

cd tui
npm ci
npm run typecheck
npm test
```

## License

MIT. See [LICENSE](LICENSE).
