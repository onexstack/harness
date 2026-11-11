package shell

import (
	"context"
	"fmt"
	"os"

	"charm.land/bubbletea/v2"
	"github.com/spf13/cobra"
	"golang.org/x/term"
)

// RunInteractiveShell starts the interactive bubbletea shell.
// cmdFactory must produce a fresh *cobra.Command tree on every call
// (same pattern used by the MCP server).
func RunInteractiveShell(cmdFactory func() *cobra.Command) {
	// Check that stdin is a TTY.
	if !term.IsTerminal(int(os.Stdin.Fd())) {
		fmt.Fprintln(os.Stderr, "harness shell requires an interactive terminal")
		os.Exit(1)
	}

	model := NewModel(cmdFactory)

	program := tea.NewProgram(
		model,
		tea.WithContext(context.Background()),
	)

	if _, err := program.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "harness shell error: %v\n", err)
		os.Exit(1)
	}
}
