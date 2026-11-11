package shell

import (
	"context"
	"os"
	"os/exec"
	"strings"

	"github.com/spf13/cobra"
)

// ExecResult holds the result of a command execution.
type ExecResult struct {
	Output string // combined stdout + stderr
	Err    error  // non-nil if the command failed
}

// executor executes harness commands and system commands.
type executor struct {
	cmdFactory func() *cobra.Command // produces a fresh cobra tree per invocation
}

// newExecutor creates a new executor.
func newExecutor(cmdFactory func() *cobra.Command) *executor {
	return &executor{cmdFactory: cmdFactory}
}

// execute parses the input and dispatches to the appropriate execution path.
func (e *executor) execute(ctx context.Context, input string) ExecResult {
	trimmed := strings.TrimSpace(input)
	if trimmed == "" {
		return ExecResult{}
	}

	// ! prefix → system command.
	if strings.HasPrefix(trimmed, "!") {
		cmd := strings.TrimSpace(strings.TrimPrefix(trimmed, "!"))
		if cmd == "" {
			return ExecResult{}
		}
		return e.executeSystem(ctx, cmd)
	}

	// "/" prefix → harness command.
	trimmed = strings.TrimPrefix(trimmed, "/")
	if trimmed == "" {
		return ExecResult{}
	}

	return e.executeHarness(ctx, trimmed)
}

// executeHarness runs a harness command in-process, capturing stdout/stderr.
//
// On Unix it borrows the pipe+dup technique from cobrax/server.go:runInProcess to
// ensure that code which captured os.Stdout/os.Stderr at init time (the ioStreams
// pattern) still writes into the capture buffers. On Windows it falls back to
// cobra's SetOut/SetErr. See capture_unix.go / capture_windows.go.
func (e *executor) executeHarness(ctx context.Context, cmdLine string) ExecResult {
	args := strings.Fields(cmdLine)
	if len(args) == 0 {
		return ExecResult{}
	}

	root := e.cmdFactory()
	root.SetArgs(args)

	output, err := runCaptured(root)
	return ExecResult{Output: output, Err: err}
}

// executeSystem runs a system shell command.
func (e *executor) executeSystem(ctx context.Context, cmdLine string) ExecResult {
	// Try to use bash if available, otherwise fall back to sh.
	shell := "/bin/bash"
	if _, err := os.Stat(shell); err != nil {
		shell = "/bin/sh"
	}

	cmd := exec.CommandContext(ctx, shell, "-c", cmdLine)
	cmd.Stdin = os.Stdin

	output, err := cmd.CombinedOutput()
	result := ExecResult{
		Output: string(output),
		Err:    err,
	}
	return result
}
