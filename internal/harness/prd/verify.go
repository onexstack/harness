package prd

import (
	"context"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// defaultVerifyTimeout is the timeout for each verification check.
const defaultVerifyTimeout = 120 * time.Second

// CheckResult represents the result of a single verification check.
type CheckResult struct {
	Name   string `json:"name"`
	Pass   bool   `json:"pass"`
	Output string `json:"output,omitempty"`
	Error  string `json:"error,omitempty"`
}

// VerifyResult contains the results of all verification checks.
type VerifyResult struct {
	Pass   bool          `json:"pass"`
	Checks []CheckResult `json:"checks"`
	Story  string        `json:"story,omitempty"`
}

// RunVerification runs standard Go verification checks in the project directory
// (the directory containing prd.md). Returns structured results.
//
// onCheck, when non-nil, is invoked with the check name before each check runs,
// so interactive callers can surface a per-check progress display.
func RunVerification(prdPath string, storyID string, onCheck func(name string)) (*VerifyResult, error) {
	projectDir := filepath.Dir(prdPath)
	result := &VerifyResult{
		Pass:  true,
		Story: storyID,
	}

	checks := []struct {
		name string
		run  func(context.Context) (bool, string, error)
	}{
		{"go build", func(ctx context.Context) (bool, string, error) {
			return runCmd(ctx, projectDir, "go", "build", "./...")
		}},
		{"go vet", func(ctx context.Context) (bool, string, error) {
			return runCmd(ctx, projectDir, "go", "vet", "./...")
		}},
		{"go test", func(ctx context.Context) (bool, string, error) {
			return runCmd(ctx, projectDir, "go", "test", "-short", "./...")
		}},
		{"git status", func(ctx context.Context) (bool, string, error) {
			out, err := execCmd(ctx, projectDir, "git", "diff", "--stat")
			if err != nil {
				return false, "", fmt.Errorf("git diff: %w", err)
			}
			out = strings.TrimSpace(out)
			if out != "" {
				return true, out, nil // informational: there ARE changes
			}
			return true, "clean (no uncommitted changes)", nil
		}},
	}

	for _, chk := range checks {
		if onCheck != nil {
			onCheck(chk.name)
		}
		ctx, cancel := context.WithTimeout(context.Background(), defaultVerifyTimeout)
		pass, output, err := chk.run(ctx)
		cancel()

		cr := CheckResult{
			Name: chk.name,
			Pass: pass,
		}
		if output != "" {
			cr.Output = output
		}
		if err != nil {
			cr.Error = err.Error()
			cr.Pass = false
		}

		if !cr.Pass {
			result.Pass = false
		}
		result.Checks = append(result.Checks, cr)
	}

	return result, nil
}

// runCmd executes a command and returns (pass, output, error).
// pass=false means the command failed (non-zero exit).
func runCmd(ctx context.Context, dir, name string, args ...string) (bool, string, error) {
	out, err := execCmd(ctx, dir, name, args...)
	if err != nil {
		if ctx.Err() == context.DeadlineExceeded {
			return false, out, fmt.Errorf("timed out after %s", defaultVerifyTimeout)
		}
		// Command failed but we still have output
		return false, out, fmt.Errorf("%s", err)
	}
	return true, out, nil
}

// execCmd runs a command and returns combined stdout+stderr.
func execCmd(ctx context.Context, dir, name string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	return string(out), err
}
