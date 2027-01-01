---
name: prompt-learning
description: Review, create, and apply prompt learning proposals — evidence-backed changes to AGENTS.md files and skills. Use when the user wants to improve agent instructions from session evidence, review pending AGENTS.md or skill change proposals, or schedule the weekly prompt learning job with opencode-jobs.
---

# Prompt learning

Prompt learning turns session evidence into reviewable proposals. A proposal is
a titled unified diff against one file — an `AGENTS.md` or a `SKILL.md` — stored
in a SQLite database with a `pending` → `applied` / `approved` / `rejected`
lifecycle. A human reviews proposals in the OpenCode TUI (`/prompt-learning`)
and applies, approves (without applying), or rejects them. Agents never edit
AGENTS.md or skills directly for learning.

## The CLI

```bash
prompt-learning version
```

Install from source:

```bash
go install github.com/Martins6/opencode-prompt-learning/cmd/prompt-learning@latest
```

Database: `~/.config/opencode-prompt-learning/learning.db` (override with
`PROMPT_LEARNING_DB`). Every command supports `--json`.

```bash
prompt-learning status [--json]
prompt-learning list [--status pending|approved|applied|rejected|all] [--kind agents-md|skill] [--json]
prompt-learning show <id> [--json]
prompt-learning diff <id>
prompt-learning approve <id> [--no-apply] [--json]
prompt-learning reject <id> [--reason TEXT] [--json]
prompt-learning reopen <id> [--json]
prompt-learning add --title T --kind agents-md|skill --target PATH --diff-file FILE|- \
  --rationale TEXT [--location DIR] [--source TEXT] [--json]
```

- `add` verifies the diff with `git apply --check` before storing it. The diff
  must touch exactly the target file, with plain file names (`a/AGENTS.md`,
  `b/AGENTS.md`).
- `approve` applies the diff to the target and fails cleanly without changing
  anything if the target was modified since the proposal was created.
- `approve --no-apply` records the decision without touching the target: the
  proposal becomes `approved`. Use it when the change is implemented another
  way (for example the user asks to "approve but don't apply" and edits the file
  in the session). An `approved` proposal can still be applied, rejected, or
  reopened.
- `reject` keeps the proposal in the database; `reopen` moves a rejected (or
  approved) proposal back to pending.

## Writing a proposal

Produce the diff in a temp directory with `git diff --no-index --no-prefix`.
`git diff --no-index` exits 1 when the files differ — that is normal.

```bash
TMP=$(mktemp -d); mkdir -p "$TMP/a" "$TMP/b"

# Modify an existing file
cp /path/AGENTS.md "$TMP/a/AGENTS.md"
cp /path/AGENTS.md "$TMP/b/AGENTS.md"
# ... edit "$TMP/b/AGENTS.md" ...
(cd "$TMP" && git diff --no-index --no-prefix -- a/AGENTS.md b/AGENTS.md > change.diff; true)

# Create a new file (for example a new skill)
# ... write "$TMP/b/SKILL.md" ...
(cd "$TMP" && git diff --no-index --no-prefix -- /dev/null b/SKILL.md > change.diff; true)

prompt-learning add --title "Add a testing rule" --kind agents-md \
  --target /path/AGENTS.md --diff-file "$TMP/change.diff" \
  --rationale "Why, with evidence" --source "session:<id>" --json
```

Guidelines:

- One focused change per proposal; small diffs are easy to review.
- Cite evidence in the rationale (sessions, dates, repeated corrections).
- `--location` is the workspace directory the proposal belongs to (defaults to
  the current directory).
- Run `prompt-learning list --json` first and skip duplicates.
- Never edit the target file yourself to "apply" a learning — the human applies
  proposals from `/prompt-learning` (or with `prompt-learning approve`).

## Reviewing a proposal in a session

The TUI's `s` key starts a new session with the whole proposal as the first
message and asks you to read it and wait; `c` puts the same text on the
clipboard. Do not edit any file until the user tells you what to do.

When the user approves a proposal without wanting the stored diff applied —
for example because the change is implemented in the session by editing the
target — record the decision with `prompt-learning approve <id> --no-apply`
(the proposal becomes `approved`, the target stays untouched).

## Scheduling the weekly learning run (opencode-jobs skill)

The weekly learning pass **depends on opencode-jobs being installed first** —
it is an `opencode-jobs` job (see the `opencode-jobs` skill). The CLI and TUI
plugin work without it; only this scheduled loop needs it. Check and install it
before continuing:

```bash
opencode-jobs version    # if this fails, install it first:
# brew tap Martins6/tap && brew install opencode-jobs
# npx skills add Martins6/opencode-jobs --skill opencode-jobs -g -a opencode -y
```

Fetch the prompt once, then schedule it:

```bash
mkdir -p ~/.config/opencode-prompt-learning
curl -fsSL https://raw.githubusercontent.com/Martins6/opencode-prompt-learning/main/prompts/weekly-prompt-learning.md \
  -o ~/.config/opencode-prompt-learning/weekly-prompt-learning.md

opencode-jobs add --name "Weekly prompt learning" --cron "0 9 * * 5" \
  --workdir "<workspace dir>" --agent local-assistant --timeout 45m \
  --prompt "$(cat ~/.config/opencode-prompt-learning/weekly-prompt-learning.md)"
```

Test the new job once with `opencode-jobs run <id> --wait` and read its log with
`opencode-jobs logs <id> -n 200`.
