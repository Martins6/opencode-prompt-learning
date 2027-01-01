# Repository guide

`opencode-prompt-learning` stores reviewable proposals for AGENTS.md and skill
changes in one SQLite database, exposes them through the `prompt-learning` CLI,
and renders them in an OpenCode TUI plugin. The weekly learning pass runs as an
[opencode-jobs](https://github.com/Martins6/opencode-jobs) job whose prompt lives
in `prompts/`.

## Dependencies

- The CLI and the TUI plugin do not depend on opencode-jobs.
- The weekly learning job (`prompts/weekly-prompt-learning.md`) **requires
  opencode-jobs to be installed** — it is scheduled with `opencode-jobs add`.
  Keep the README "Requirements" section and the skill's scheduling section
  stating this explicitly.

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

## Conventions

- Go 1.26+, Go stdlib plus `modernc.org/sqlite` (pure Go SQLite). Avoid adding
  other dependencies unless there is a strong reason.
- All user-facing commands support `--json`; keep the shape stable.
  Errors in JSON mode print `{"success": false, "error": "..."}` on stdout.
- A proposal is a single-file unified diff whose paths are plain file names
  (`a/AGENTS.md`, `b/AGENTS.md`); it is always applied with `git apply` from the
  target file's directory. `add` checks it with `git apply --check`; `approve`
  re-validates it against the current file (base sha256 is recorded, and drift is
  allowed only when the diff still applies cleanly).
- Statuses: `pending` → `applied` | `approved` | `rejected`; `approved` →
  `applied` | `rejected` | `pending` (reopen); `rejected` → `pending` via
  reopen. `approved` means the proposal was accepted without applying its diff
  (the target is untouched). Transitions are validated in `internal/store`.
- The TUI plugin consumes the CLI's `--json` output only; never open the
  database from `tui/`. Keep `@opencode/plugin` and `@opencode/theme` pinned to
  the OpenCode release the plugin targets.
- Keep the README and `skills/prompt-learning/SKILL.md` in sync with the flags.

## Development

```bash
gofmt -w .
go vet ./...
go test ./...
go build -o prompt-learning ./cmd/prompt-learning
```

TUI plugin (`tui/`, Node 22.18+):

```bash
cd tui
npm ci
npm run typecheck
npm test
```

For a manual end-to-end check, use a temporary database:

```bash
export PROMPT_LEARNING_DB="$(mktemp -d)/learning.db"
prompt-learning status
```
