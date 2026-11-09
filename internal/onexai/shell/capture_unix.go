//go:build unix

package shell

import (
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/spf13/cobra"
	"golang.org/x/sys/unix"
)

// runCaptured executes root and captures its stdout/stderr using fd-level
// redirection, so that code which captured os.Stdout/os.Stderr at init time (the
// ioStreams pattern) still writes into the capture buffers.
func runCaptured(root *cobra.Command) (string, error) {
	// Create pipes for capturing stdout and stderr.
	stdoutR, stdoutW, err := os.Pipe()
	if err != nil {
		return "", fmt.Errorf("failed to create stdout pipe: %w", err)
	}
	stderrR, stderrW, err := os.Pipe()
	if err != nil {
		stdoutR.Close()
		stdoutW.Close()
		return "", fmt.Errorf("failed to create stderr pipe: %w", err)
	}

	// Save the original fds.
	origStdout, err := unix.Dup(unix.Stdout)
	if err != nil {
		return "", fmt.Errorf("failed to dup stdout: %w", err)
	}
	origStderr, err := unix.Dup(unix.Stderr)
	if err != nil {
		unix.Close(origStdout)
		return "", fmt.Errorf("failed to dup stderr: %w", err)
	}

	// Replace fd 1 and 2 with the pipe write ends (fd-level redirection).
	if err := unix.Dup2(int(stdoutW.Fd()), unix.Stdout); err != nil {
		restoreFds(origStdout, origStderr)
		return "", fmt.Errorf("failed to dup2 stdout: %w", err)
	}
	if err := unix.Dup2(int(stderrW.Fd()), unix.Stderr); err != nil {
		restoreFds(origStdout, origStderr)
		return "", fmt.Errorf("failed to dup2 stderr: %w", err)
	}

	// Close the write ends in this goroutine so the read goroutine sees EOF.
	stdoutW.Close()
	stderrW.Close()

	// Read captured output in a goroutine.
	type readResult struct {
		stdout string
		stderr string
	}
	ch := make(chan readResult, 1)
	go func() {
		var r readResult
		outData, _ := io.ReadAll(stdoutR)
		errData, _ := io.ReadAll(stderrR)
		r.stdout = string(outData)
		r.stderr = string(errData)
		ch <- r
	}()

	execErr := root.Execute()

	// Restore original fds before reading results.
	restoreFds(origStdout, origStderr)

	output := <-ch

	var sb strings.Builder
	if output.stdout != "" {
		sb.WriteString(output.stdout)
	}
	if output.stderr != "" {
		if sb.Len() > 0 {
			sb.WriteString("\n")
		}
		sb.WriteString(output.stderr)
	}
	return sb.String(), execErr
}

// restoreFds restores the original stdout and stderr file descriptors.
func restoreFds(origStdout, origStderr int) {
	_ = unix.Dup2(origStdout, unix.Stdout)
	_ = unix.Dup2(origStderr, unix.Stderr)
	unix.Close(origStdout)
	unix.Close(origStderr)
}
