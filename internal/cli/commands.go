package cli

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"text/tabwriter"

	"github.com/Martins6/opencode-prompt-learning/internal/patch"
	"github.com/Martins6/opencode-prompt-learning/internal/store"
)

const timeLayout = "2006-01-02 15:04"

func expandHome(value string) (string, error) {
	value = strings.TrimSpace(value)
	if value == "~" || strings.HasPrefix(value, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		if value == "~" {
			return home, nil
		}
		return filepath.Join(home, value[2:]), nil
	}
	return value, nil
}

func absDir(value string) (string, error) {
	if strings.TrimSpace(value) == "" {
		cwd, err := os.Getwd()
		if err != nil {
			return "", err
		}
		value = cwd
	}
	expanded, err := expandHome(value)
	if err != nil {
		return "", err
	}
	abs, err := filepath.Abs(expanded)
	if err != nil {
		return "", err
	}
	abs = filepath.Clean(abs)
	if resolved, err := filepath.EvalSymlinks(abs); err == nil {
		abs = resolved
	}
	return abs, nil
}

func normalizeDiff(text string) string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	if text != "" && !strings.HasSuffix(text, "\n") {
		text += "\n"
	}
	return text
}

func parseID(raw string) (int64, error) {
	raw = strings.TrimPrefix(strings.TrimSpace(raw), "#")
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id <= 0 {
		return 0, fmt.Errorf("invalid proposal id %q", raw)
	}
	return id, nil
}

func (a *App) add(args []string) error {
	fs := newFlagSet("add")
	title := fs.String("title", "", "short proposal title (required)")
	kind := fs.String("kind", "", "proposal kind: agents-md or skill (required)")
	target := fs.String("target", "", "path of the file to create or modify (required)")
	diffFile := fs.String("diff-file", "", "path to a unified diff file, or - for stdin (required)")
	rationale := fs.String("rationale", "", "why this change is proposed (evidence)")
	location := fs.String("location", "", "workspace directory the proposal belongs to (default: current directory)")
	source := fs.String("source", "", "who produced it, e.g. job:weekly-prompt-learning")
	jsonOut := fs.Bool("json", false, "output JSON")
	help, err := parseFlags(fs, args)
	if err != nil {
		return err
	}
	if help {
		fmt.Fprint(a.Out, `Usage: prompt-learning add --title TEXT --kind agents-md|skill --target PATH --diff-file PATH|-

Creates a pending proposal from a unified diff that touches exactly the target
file. The diff is verified with 'git apply --check' before it is stored.
`)
		return nil
	}
	if fs.NArg() != 0 {
		return fmt.Errorf("unexpected arguments: %s", strings.Join(fs.Args(), " "))
	}
	if strings.TrimSpace(*title) == "" {
		return errors.New("--title is required")
	}
	kindValue := strings.TrimSpace(*kind)
	if kindValue != store.KindAgentsMD && kindValue != store.KindSkill {
		return fmt.Errorf("--kind must be %q or %q", store.KindAgentsMD, store.KindSkill)
	}
	if strings.TrimSpace(*target) == "" {
		return errors.New("--target is required")
	}
	if strings.TrimSpace(*diffFile) == "" {
		return errors.New("--diff-file is required")
	}

	loc, err := absDir(*location)
	if err != nil {
		return err
	}
	expandedTarget, err := expandHome(*target)
	if err != nil {
		return err
	}
	if !filepath.IsAbs(expandedTarget) {
		expandedTarget = filepath.Join(loc, expandedTarget)
	}
	targetPath, err := filepath.Abs(expandedTarget)
	if err != nil {
		return err
	}
	targetPath = filepath.Clean(targetPath)
	if resolved, err := filepath.EvalSymlinks(targetPath); err == nil {
		targetPath = resolved
	}

	var diffBytes []byte
	if *diffFile == "-" {
		diffBytes, err = io.ReadAll(a.Stdin)
	} else {
		diffBytes, err = os.ReadFile(*diffFile)
	}
	if err != nil {
		return fmt.Errorf("read diff: %w", err)
	}
	diff := normalizeDiff(string(diffBytes))
	if err := patch.Validate(diff); err != nil {
		return err
	}
	files := patch.FilePaths(diff)
	if len(files) != 1 {
		return fmt.Errorf("the diff must touch exactly one file, got %d (%s)", len(files), strings.Join(files, ", "))
	}
	base := filepath.Base(targetPath)
	if files[0] != base {
		return fmt.Errorf("the diff names %q but the target file is %q; run git diff with --no-prefix and plain file names (a/%s, b/%s)", files[0], base, base, base)
	}

	action := store.ActionCreate
	if info, statErr := os.Stat(targetPath); statErr == nil && !info.IsDir() {
		action = store.ActionModify
	}
	baseSHA, err := patch.SHA256File(targetPath)
	if err != nil {
		return err
	}
	dir := filepath.Dir(targetPath)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	if err := patch.Apply(diff, dir, true); err != nil {
		return fmt.Errorf("the diff does not apply to the current target: %w", err)
	}

	proposal := &store.Proposal{
		Kind:       kindValue,
		Action:     action,
		Title:      strings.TrimSpace(*title),
		Rationale:  strings.TrimSpace(*rationale),
		Location:   loc,
		Target:     targetPath,
		Diff:       diff,
		BaseSHA256: baseSHA,
		Source:     strings.TrimSpace(*source),
	}
	if err := a.Store.Create(proposal); err != nil {
		return err
	}
	if a.JSON || *jsonOut {
		return a.writeJSON(map[string]any{"success": true, "proposal": proposal})
	}
	fmt.Fprintf(a.Out, "Created proposal #%d (%s %s): %s\n", proposal.ID, proposal.Kind, proposal.Action, proposal.Title)
	fmt.Fprintf(a.Out, "  target: %s\n", proposal.Target)
	fmt.Fprintf(a.Out, "  review: prompt-learning show %d\n", proposal.ID)
	return nil
}

func (a *App) list(args []string) error {
	fs := newFlagSet("list")
	status := fs.String("status", store.StatusPending, "pending, approved, applied, rejected, or all")
	kind := fs.String("kind", "", "filter by kind: agents-md or skill")
	location := fs.String("location", "", "filter by workspace location")
	jsonOut := fs.Bool("json", false, "output JSON")
	help, err := parseFlags(fs, args)
	if err != nil {
		return err
	}
	if help {
		fmt.Fprint(a.Out, `Usage: prompt-learning list [--status pending|approved|applied|rejected|all] [--kind KIND] [--location DIR] [--json]

Lists proposals, oldest first. The default status filter is pending.
`)
		return nil
	}
	if fs.NArg() != 0 {
		return fmt.Errorf("unexpected arguments: %s", strings.Join(fs.Args(), " "))
	}
	switch *status {
	case store.StatusPending, store.StatusApproved, store.StatusApplied, store.StatusRejected, "all":
	default:
		return fmt.Errorf("--status must be pending, approved, applied, rejected, or all")
	}
	proposals, err := a.Store.List(store.ListFilter{Status: *status, Kind: strings.TrimSpace(*kind), Location: strings.TrimSpace(*location)})
	if err != nil {
		return err
	}
	if a.JSON || *jsonOut {
		return a.writeJSON(map[string]any{"success": true, "proposals": proposals})
	}
	if len(proposals) == 0 {
		fmt.Fprintln(a.Out, "No proposals.")
		return nil
	}
	writer := tabwriter.NewWriter(a.Out, 0, 4, 2, ' ', 0)
	fmt.Fprintln(writer, "ID\tKIND\tACTION\tSTATUS\tCREATED\tTITLE\tTARGET")
	for _, p := range proposals {
		fmt.Fprintf(writer, "#%d\t%s\t%s\t%s\t%s\t%s\t%s\n",
			p.ID, p.Kind, p.Action, p.Status, p.CreatedAt.Local().Format(timeLayout), p.Title, p.Target)
	}
	return writer.Flush()
}

func (a *App) show(args []string) error {
	fs := newFlagSet("show")
	jsonOut := fs.Bool("json", false, "output JSON")
	help, err := parseFlags(fs, args)
	if err != nil {
		return err
	}
	if help {
		fmt.Fprint(a.Out, `Usage: prompt-learning show <id> [--json]

Shows the proposal, its unified diff, and its audit history.
`)
		return nil
	}
	if fs.NArg() != 1 {
		return errors.New("usage: prompt-learning show <id> [--json]")
	}
	id, err := parseID(fs.Arg(0))
	if err != nil {
		return err
	}
	proposal, err := a.Store.Get(id)
	if err != nil {
		return err
	}
	events, err := a.Store.Events(id)
	if err != nil {
		return err
	}
	if a.JSON || *jsonOut {
		return a.writeJSON(map[string]any{"success": true, "proposal": proposal, "events": events})
	}
	fmt.Fprintf(a.Out, "Proposal #%d · %s\n", proposal.ID, proposal.Status)
	fmt.Fprintf(a.Out, "Title:     %s\n", proposal.Title)
	fmt.Fprintf(a.Out, "Kind:      %s (%s)\n", proposal.Kind, proposal.Action)
	fmt.Fprintf(a.Out, "Target:    %s\n", proposal.Target)
	if proposal.Location != "" {
		fmt.Fprintf(a.Out, "Location:  %s\n", proposal.Location)
	}
	fmt.Fprintf(a.Out, "Created:   %s\n", proposal.CreatedAt.Local().Format(timeLayout))
	if proposal.Source != "" {
		fmt.Fprintf(a.Out, "Source:    %s\n", proposal.Source)
	}
	if proposal.ApprovedAt != nil {
		fmt.Fprintf(a.Out, "Approved:  %s\n", proposal.ApprovedAt.Local().Format(timeLayout))
	}
	if proposal.AppliedAt != nil {
		fmt.Fprintf(a.Out, "Applied:   %s\n", proposal.AppliedAt.Local().Format(timeLayout))
	}
	if proposal.RejectedAt != nil {
		fmt.Fprintf(a.Out, "Rejected:  %s\n", proposal.RejectedAt.Local().Format(timeLayout))
		if proposal.RejectReason != "" {
			fmt.Fprintf(a.Out, "Reason:    %s\n", proposal.RejectReason)
		}
	}
	if proposal.Rationale != "" {
		fmt.Fprintln(a.Out, "Rationale:")
		for _, line := range strings.Split(proposal.Rationale, "\n") {
			fmt.Fprintf(a.Out, "  %s\n", line)
		}
	}
	fmt.Fprintln(a.Out, "Diff:")
	for _, line := range strings.Split(strings.TrimRight(proposal.Diff, "\n"), "\n") {
		fmt.Fprintf(a.Out, "  %s\n", line)
	}
	if len(events) > 0 {
		fmt.Fprintln(a.Out, "History:")
		for _, event := range events {
			detail := ""
			if event.Detail != "" {
				detail = " — " + event.Detail
			}
			fmt.Fprintf(a.Out, "  %s  %s%s\n", event.At.Local().Format(timeLayout), event.Kind, detail)
		}
	}
	return nil
}

func (a *App) approve(args []string) error {
	fs := newFlagSet("approve")
	noApply := fs.Bool("no-apply", false, "mark the proposal approved without applying its diff")
	jsonOut := fs.Bool("json", false, "output JSON")
	help, err := parseFlags(fs, args)
	if err != nil {
		return err
	}
	if help {
		fmt.Fprint(a.Out, `Usage: prompt-learning approve <id> [--no-apply] [--json]

Applies the proposal's diff to its target file. Fails without changing
anything if the target changed since the proposal was created.

--no-apply records the proposal as approved and leaves the target file
untouched — for a change implemented elsewhere, such as in a session.
`)
		return nil
	}
	if fs.NArg() != 1 {
		return errors.New("usage: prompt-learning approve <id> [--no-apply] [--json]")
	}
	id, err := parseID(fs.Arg(0))
	if err != nil {
		return err
	}
	if *noApply {
		updated, err := a.Store.MarkApproved(id, "approved without applying")
		if err != nil {
			return err
		}
		if a.JSON || *jsonOut {
			return a.writeJSON(map[string]any{"success": true, "proposal": updated})
		}
		fmt.Fprintf(a.Out, "Approved proposal #%d (not applied)\n", updated.ID)
		return nil
	}
	proposal, err := a.Store.Get(id)
	if err != nil {
		return err
	}
	if proposal.Status != store.StatusPending && proposal.Status != store.StatusApproved {
		return fmt.Errorf("proposal #%d is %s; only pending or approved proposals can be applied", proposal.ID, proposal.Status)
	}
	current, err := patch.SHA256File(proposal.Target)
	if err != nil {
		return err
	}
	dir := filepath.Dir(proposal.Target)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	if err := patch.Apply(proposal.Diff, dir, true); err != nil {
		if current != proposal.BaseSHA256 {
			return fmt.Errorf("proposal #%d was created against an older %s and its diff no longer applies; reject it and create a new proposal", proposal.ID, filepath.Base(proposal.Target))
		}
		return fmt.Errorf("diff does not apply: %w", err)
	}
	if err := patch.Apply(proposal.Diff, dir, false); err != nil {
		return err
	}
	detail := "applied by prompt-learning approve"
	if current != proposal.BaseSHA256 {
		detail += " (target changed since creation; diff still applied cleanly)"
	}
	updated, err := a.Store.MarkApplied(id, detail)
	if err != nil {
		return err
	}
	if a.JSON || *jsonOut {
		return a.writeJSON(map[string]any{"success": true, "proposal": updated})
	}
	fmt.Fprintf(a.Out, "Applied proposal #%d → %s\n", updated.ID, updated.Target)
	return nil
}

func (a *App) reject(args []string) error {
	fs := newFlagSet("reject")
	reason := fs.String("reason", "", "optional reason")
	jsonOut := fs.Bool("json", false, "output JSON")
	help, err := parseFlags(fs, args)
	if err != nil {
		return err
	}
	if help {
		fmt.Fprint(a.Out, `Usage: prompt-learning reject <id> [--reason TEXT] [--json]

Rejects a pending proposal. It stays in the database and can be reopened.
`)
		return nil
	}
	if fs.NArg() != 1 {
		return errors.New("usage: prompt-learning reject <id> [--reason TEXT] [--json]")
	}
	id, err := parseID(fs.Arg(0))
	if err != nil {
		return err
	}
	updated, err := a.Store.MarkRejected(id, strings.TrimSpace(*reason))
	if err != nil {
		return err
	}
	if a.JSON || *jsonOut {
		return a.writeJSON(map[string]any{"success": true, "proposal": updated})
	}
	fmt.Fprintf(a.Out, "Rejected proposal #%d\n", updated.ID)
	return nil
}

func (a *App) reopen(args []string) error {
	fs := newFlagSet("reopen")
	jsonOut := fs.Bool("json", false, "output JSON")
	help, err := parseFlags(fs, args)
	if err != nil {
		return err
	}
	if help {
		fmt.Fprint(a.Out, `Usage: prompt-learning reopen <id> [--json]

Moves a rejected proposal back to pending.
`)
		return nil
	}
	if fs.NArg() != 1 {
		return errors.New("usage: prompt-learning reopen <id> [--json]")
	}
	id, err := parseID(fs.Arg(0))
	if err != nil {
		return err
	}
	updated, err := a.Store.Reopen(id)
	if err != nil {
		return err
	}
	if a.JSON || *jsonOut {
		return a.writeJSON(map[string]any{"success": true, "proposal": updated})
	}
	fmt.Fprintf(a.Out, "Reopened proposal #%d\n", updated.ID)
	return nil
}

func (a *App) status(args []string) error {
	fs := newFlagSet("status")
	jsonOut := fs.Bool("json", false, "output JSON")
	help, err := parseFlags(fs, args)
	if err != nil {
		return err
	}
	if help {
		fmt.Fprint(a.Out, `Usage: prompt-learning status [--json]

Prints proposal counts by status and the database path.
`)
		return nil
	}
	if fs.NArg() != 0 {
		return fmt.Errorf("unexpected arguments: %s", strings.Join(fs.Args(), " "))
	}
	counts, err := a.Store.Counts()
	if err != nil {
		return err
	}
	if a.JSON || *jsonOut {
		return a.writeJSON(map[string]any{
			"success":  true,
			"pending":  counts.Pending,
			"approved": counts.Approved,
			"applied":  counts.Applied,
			"rejected": counts.Rejected,
			"db":       a.Store.Path(),
		})
	}
	fmt.Fprintf(a.Out, "Pending:  %d\n", counts.Pending)
	fmt.Fprintf(a.Out, "Approved: %d\n", counts.Approved)
	fmt.Fprintf(a.Out, "Applied:  %d\n", counts.Applied)
	fmt.Fprintf(a.Out, "Rejected: %d\n", counts.Rejected)
	fmt.Fprintf(a.Out, "Database: %s\n", a.Store.Path())
	return nil
}

func (a *App) diff(args []string) error {
	fs := newFlagSet("diff")
	jsonOut := fs.Bool("json", false, "output JSON")
	help, err := parseFlags(fs, args)
	if err != nil {
		return err
	}
	if help {
		fmt.Fprint(a.Out, `Usage: prompt-learning diff <id> [--json]

Prints the proposal's unified diff.
`)
		return nil
	}
	if fs.NArg() != 1 {
		return errors.New("usage: prompt-learning diff <id> [--json]")
	}
	id, err := parseID(fs.Arg(0))
	if err != nil {
		return err
	}
	proposal, err := a.Store.Get(id)
	if err != nil {
		return err
	}
	if a.JSON || *jsonOut {
		return a.writeJSON(map[string]any{"success": true, "diff": proposal.Diff})
	}
	fmt.Fprint(a.Out, proposal.Diff)
	return nil
}
