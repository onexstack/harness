package shell

import (
	"bufio"
	"os"
	"os/exec"
	"strings"

	"github.com/spf13/cobra"
)

// CompletionItem represents a single completion result.
type CompletionItem struct {
	Choice      string
	Description string
}

// getCompletions returns completions for the given input (without "/" prefix).
//
// The input is split by whitespace and passed as separate arguments to cobra's
// __complete subcommand, which handles prefix matching, subcommand resolution,
// flag name/value completion, ValidArgs/ValidArgsFunction, TraverseChildren,
// and all other cobra completion features identically to
// "harness completion bash".
//
// A trailing space is preserved as an explicit empty-string argument. This
// tells cobra that the user has finished typing a token and wants to see
// all possible completions at the next level (subcommands + flags).
//
// Cobra only shows flag completions when toComplete starts with "-". When
// the user has typed a full command path (trailing space) and cobra returns
// no subcommands, we retry with "-" appended to surface all flags.
func getCompletions(_ func() *cobra.Command, input string) []CompletionItem {
	args := completionArgsFromInput(input)
	items := subprocessCompletions(args)

	// When input ends with space, cobra may return empty because toComplete=""
	// skips the flag-name completion branch. Retry with "-" to trigger flag
	// completion for commands that have no subcommands.
	if len(items) == 0 && strings.HasSuffix(input, " ") {
		args = append(args, "-")
		items = subprocessCompletions(args)
	}

	return items
}

// completionArgsFromInput converts a user input string into the argument slice
// expected by cobra's __complete command. Exported for testability.
func completionArgsFromInput(input string) []string {
	fields := strings.Fields(input)
	if len(fields) == 0 {
		// Input is empty or whitespace-only → show root-level completions.
		return []string{""}
	}
	if strings.HasSuffix(input, " ") {
		// Trailing space → append empty string so cobra knows to show
		// subcommands and flags for the resolved command.
		fields = append(fields, "")
	}
	return fields
}

// subprocessCompletions calls `harness __complete <args...>` and parses the output.
func subprocessCompletions(args []string) []CompletionItem {
	exe, err := os.Executable()
	if err != nil {
		return nil
	}

	cmdArgs := append([]string{cobraShellCompRequestCmd}, args...)
	cmd := exec.Command(exe, cmdArgs...)
	cmd.Stdin = nil

	out, err := cmd.Output()
	if err != nil {
		out, _ = cmd.CombinedOutput()
	}

	return parseCompletionOutput(string(out))
}

const cobraShellCompRequestCmd = "__complete"

func parseCompletionOutput(output string) []CompletionItem {
	var items []CompletionItem
	scanner := bufio.NewScanner(strings.NewReader(output))
	for scanner.Scan() {
		line := scanner.Text()
		if line == "" || strings.HasPrefix(line, ":") {
			continue
		}
		parts := strings.SplitN(line, "\t", 2)
		item := CompletionItem{
			Choice: strings.TrimSpace(parts[0]),
		}
		if len(parts) > 1 {
			item.Description = strings.TrimSpace(parts[1])
		}
		if item.Choice != "" {
			items = append(items, item)
		}
	}
	return items
}
