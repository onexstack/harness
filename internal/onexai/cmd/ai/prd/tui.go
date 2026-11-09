package prd

import (
	"encoding/json"
	"fmt"
	"io"
	"os"

	"golang.org/x/term"
)

// isTTY reports whether stdin is an interactive terminal. It is the single
// switch for "human vs machine" output: MCP tools run as subprocesses with a
// piped stdin, so this is false there and the plain (LLM-readable) path is
// taken.
func isTTY() bool {
	return term.IsTerminal(int(os.Stdin.Fd()))
}

// printJSON marshals v with indentation and writes it to w followed by a
// newline. It is the shared tail for the machine-readable prd commands.
func printJSON(w io.Writer, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal output: %w", err)
	}
	fmt.Fprintln(w, string(data))
	return nil
}
