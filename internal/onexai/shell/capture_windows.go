//go:build windows

package shell

import (
	"strings"

	"github.com/spf13/cobra"
)

// runCaptured executes root and captures stdout/stderr via cobra's SetOut/SetErr.
// Windows has no dup/dup2, so fd-level redirection is unavailable; this captures all
// normal cobra output.
func runCaptured(root *cobra.Command) (string, error) {
	var stdout, stderr strings.Builder
	root.SetOut(&stdout)
	root.SetErr(&stderr)

	execErr := root.Execute()

	var sb strings.Builder
	if stdout.Len() > 0 {
		sb.WriteString(stdout.String())
	}
	if stderr.Len() > 0 {
		if sb.Len() > 0 {
			sb.WriteString("\n")
		}
		sb.WriteString(stderr.String())
	}
	return sb.String(), execErr
}
