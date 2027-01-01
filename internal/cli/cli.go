// Package cli implements the prompt-learning command line interface.
package cli

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/Martins6/opencode-prompt-learning/internal/store"
	"github.com/Martins6/opencode-prompt-learning/internal/version"
)

// App holds command dependencies.
type App struct {
	Out   io.Writer
	Err   io.Writer
	Stdin io.Reader
	Store *store.Store
	JSON  bool
}

// ExitError carries a specific process exit code.
type ExitError struct {
	Code int
	Err  error
}

func (e *ExitError) Error() string { return e.Err.Error() }
func (e *ExitError) Unwrap() error { return e.Err }

// Run executes a CLI invocation and returns a process exit code.
func Run(args []string, stdout, stderr io.Writer) int {
	if stdout == nil {
		stdout = os.Stdout
	}
	if stderr == nil {
		stderr = os.Stderr
	}

	jsonMode := false
	for _, arg := range args {
		if arg == "--json" {
			jsonMode = true
		}
	}

	index := 0
	for index < len(args) {
		switch args[index] {
		case "--json":
			jsonMode = true
			index++
		case "--version", "-v":
			fmt.Fprintln(stdout, version.Line())
			return 0
		case "--help", "-h":
			printUsage(stdout)
			return 0
		default:
			goto dispatch
		}
	}
dispatch:
	args = args[index:]
	if len(args) == 0 {
		printUsage(stdout)
		return 0
	}
	command := args[0]
	rest := args[1:]

	switch command {
	case "version":
		return printVersion(stdout, jsonMode)
	case "help":
		printUsage(stdout)
		return 0
	}

	openStore, err := store.Open("")
	if err != nil {
		fmt.Fprintf(stderr, "prompt-learning: %v\n", err)
		return 1
	}
	defer openStore.Close()
	app := &App{Out: stdout, Err: stderr, Stdin: os.Stdin, Store: openStore, JSON: jsonMode}

	switch command {
	case "add", "create":
		err = app.add(rest)
	case "list", "ls":
		err = app.list(rest)
	case "show":
		err = app.show(rest)
	case "approve", "apply":
		err = app.approve(rest)
	case "reject":
		err = app.reject(rest)
	case "reopen":
		err = app.reopen(rest)
	case "status":
		err = app.status(rest)
	case "diff":
		err = app.diff(rest)
	default:
		err = fmt.Errorf("unknown command %q (run 'prompt-learning help')", command)
	}

	if err != nil {
		var exitErr *ExitError
		if errors.As(err, &exitErr) {
			app.printError(exitErr.Err)
			return exitErr.Code
		}
		app.printError(err)
		return 1
	}
	return 0
}

func printVersion(out io.Writer, jsonMode bool) int {
	if jsonMode {
		_ = json.NewEncoder(out).Encode(map[string]string{
			"version": version.Version,
			"commit":  version.Commit,
			"date":    version.Date,
		})
		return 0
	}
	fmt.Fprintln(out, version.Line())
	return 0
}

func (a *App) printError(err error) {
	if a.JSON {
		_ = json.NewEncoder(a.Out).Encode(map[string]any{
			"success": false,
			"error":   err.Error(),
		})
		return
	}
	fmt.Fprintf(a.Err, "error: %v\n", err)
}

func (a *App) writeJSON(value any) error {
	encoder := json.NewEncoder(a.Out)
	encoder.SetIndent("", "  ")
	return encoder.Encode(value)
}

func printUsage(out io.Writer) {
	fmt.Fprint(out, `prompt-learning - reviewable proposals for AGENTS.md and skill changes

Usage:
  prompt-learning <command> [options]

Commands:
  add        Create a proposal from a unified diff
  list       List proposals (default: pending)
  show       Show one proposal, its diff, and its history
  diff       Print a proposal's unified diff
  approve    Apply a proposal to its target file (--no-apply: approve only)
  reject     Reject a pending or approved proposal
  reopen     Move a rejected or approved proposal back to pending
  status     Print proposal counts
  version    Print version information

Examples:
  prompt-learning list --json
  prompt-learning show 3
  prompt-learning approve 3
  prompt-learning approve 3 --no-apply
  prompt-learning add --title "Add a testing rule" --kind agents-md \
    --target ~/.config/opencode/AGENTS.md --diff-file change.diff \
    --rationale "Repeated correction in 3 sessions"

The database lives at ~/.config/opencode-prompt-learning/learning.db
(override with PROMPT_LEARNING_DB).
`)
}

func newFlagSet(name string) *flag.FlagSet {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	return fs
}

func parseFlags(fs *flag.FlagSet, args []string) (bool, error) {
	reordered := reorderFlags(fs, args)
	if err := fs.Parse(reordered); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return true, nil
		}
		return false, err
	}
	return false, nil
}

// reorderFlags moves flags before positional arguments. The standard flag
// package stops at the first positional, but `approve 3 --json` is natural.
func reorderFlags(fs *flag.FlagSet, args []string) []string {
	var flags []string
	var positional []string
	for index := 0; index < len(args); index++ {
		arg := args[index]
		if arg == "--" {
			positional = append(positional, args[index:]...)
			break
		}
		if !strings.HasPrefix(arg, "-") || arg == "-" {
			positional = append(positional, arg)
			continue
		}
		flags = append(flags, arg)
		name, _, hasValue := strings.Cut(strings.TrimLeft(arg, "-"), "=")
		definition := fs.Lookup(name)
		if definition != nil && !hasValue && !isBoolFlag(definition.Value) && index+1 < len(args) {
			flags = append(flags, args[index+1])
			index++
		}
	}
	return append(flags, positional...)
}

type boolFlag interface {
	IsBoolFlag() bool
}

func isBoolFlag(value flag.Value) bool {
	boolean, ok := value.(boolFlag)
	return ok && boolean.IsBoolFlag()
}
