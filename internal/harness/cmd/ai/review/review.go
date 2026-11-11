// Package review provides the "review" command: a standalone convention review
// entry point that reviews the current working tree (or the entire repository)
// through the shared review engine.
package review

import (
	"context"
	"encoding/json"
	"fmt"
	"os"

	"github.com/feizaonet/cobrax"
	"github.com/spf13/cobra"
	"golang.org/x/term"
	"k8s.io/cli-runtime/pkg/genericiooptions"

	cmdutil "code.feizaonet.com/ai/harness/internal/harness/cmd/util"
	reviewpkg "code.feizaonet.com/ai/harness/internal/harness/review"
	"code.feizaonet.com/ai/harness/internal/harness/tui"
)

const reviewLong = `Review code against the onex development conventions.

This tool runs the shared review engine (the same one used by "harness prd
review" and the "prd run" review gate). By default it reviews the files changed
by the current working-tree diff, reading each changed file in full, and reports
only Mandatory (强制) violations; with --all-levels it also reports Recommended
(建议) and Reference (参考) findings.

Optionally pass one or more directory paths to restrict the scope:

  --diff=true (default): review only the files under the given paths that
  are changed by the diff (reading each in full). With no paths, review every
  changed file in the repository.

  --diff=false: review all code under the given paths. With no paths,
  review the entire repository.

The verdict is a JSON object: "pass" (true when there are no mandatory
violations) plus a list of findings tagged with their level (强制 / 建议 / 参考).

With --fix, violations are fed back to a fix agent and re-reviewed, up to 3
rounds, before the final verdict is printed.

Examples:
  # Review the files changed by the current diff (reading each in full)
  harness review

  # Review only the changed files under ./aaa and ./bbb
  harness review ./aaa ./bbb

  # Review the entire repository
  harness review --diff=false

  # Review all code under ./aaa
  harness review --diff=false ./aaa

  # Review the changed files, reporting recommended/reference findings too
  harness review --all-levels

  # Review the changed files and auto-fix any violations
  harness review --fix
`

// ReviewOptions holds the flags for the review command.
type ReviewOptions struct {
	Diff      bool
	AllLevels bool
	Fix       bool

	genericiooptions.IOStreams
}

// NewCmdReview returns the "review" command.
func NewCmdReview(f cmdutil.Factory, ioStreams genericiooptions.IOStreams) *cobra.Command {
	o := &ReviewOptions{
		Diff:      true,
		IOStreams: ioStreams,
	}

	cmd := &cobra.Command{
		Use:   "review [path ...]",
		Short: "Review code against onex conventions (diff scope by default)",
		Long:  reviewLong,
		Args:  cobra.ArbitraryArgs,
		Annotations: map[string]string{
			cobrax.AnnotationTitle:    "OneX Convention Review",
			cobrax.AnnotationReadOnly: "false",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := o.Complete(f, cmd, args); err != nil {
				return err
			}
			if err := o.Validate(cmd, args); err != nil {
				return err
			}
			return o.Run(args)
		},
	}

	cmd.Flags().BoolVar(&o.Diff, "diff", o.Diff,
		"Review only the files changed by the current diff, reading each in full (default true). When false, review the given paths (or the entire repository).")
	cmd.Flags().BoolVarP(&o.AllLevels, "all-levels", "a", o.AllLevels,
		"Also report recommended (建议) and reference (参考) findings in addition to mandatory (强制). By default only mandatory violations are reported.")
	cmd.Flags().BoolVar(&o.Fix, "fix", o.Fix,
		"Automatically fix convention violations by spawning a fix agent and re-reviewing, up to 3 rounds (default false).")

	return cmd
}

// Complete resolves command inputs.
func (o *ReviewOptions) Complete(_ cmdutil.Factory, _ *cobra.Command, _ []string) error {
	return nil
}

// Validate checks inputs.
func (o *ReviewOptions) Validate(_ *cobra.Command, _ []string) error {
	return nil
}

// Run executes the review through the shared engine. When stdin is an
// interactive terminal it shows a bubbletea step/spinner display on stderr;
// otherwise (MCP, scripts, CI) it runs silently and prints only the JSON
// verdict to stdout.
func (o *ReviewOptions) Run(args []string) error {
	if term.IsTerminal(int(os.Stdin.Fd())) {
		return o.runWithProgress(args)
	}
	return o.runPlain(args)
}

// run executes the review (and optional fix loop), returning the verdict. A
// non-nil progress receives phase events; when progress is nil, the fix loop
// prints a plain-text round notice to stderr instead.
func (o *ReviewOptions) run(ctx context.Context, args []string, progress reviewpkg.ProgressFunc) (*reviewpkg.ReviewResult, error) {
	opts := reviewpkg.Options{Scope: reviewpkg.ScopeRepo, Paths: args, Progress: progress, AllLevels: o.AllLevels}
	if o.Diff {
		opts.Scope = reviewpkg.ScopeDiff
		if !o.Fix {
			diff, err := reviewpkg.Diff(".", args...)
			if err != nil {
				return nil, fmt.Errorf("read git diff: %w", err)
			}
			opts.Diff = diff
		}
	}

	if o.Fix {
		opts.MaxFixRounds = reviewpkg.DefaultFixRounds
		var onRound reviewpkg.FixRoundFunc
		if progress == nil {
			onRound = func(round, max int, findings []reviewpkg.ReviewFinding) {
				fmt.Fprintf(o.ErrOut, "review: %d violation(s); fixing (round %d/%d)\n", len(findings), round, max)
			}
		}
		return reviewpkg.RunAndFix(ctx, ".", opts, onRound)
	}
	return reviewpkg.Run(ctx, ".", opts)
}

// runPlain runs the review without any interactive display, then prints the
// JSON verdict to stdout — the behavior for non-TTY invocations.
func (o *ReviewOptions) runPlain(args []string) error {
	result, err := o.run(context.Background(), args, nil)
	if result != nil {
		data, merr := json.MarshalIndent(result, "", "  ")
		if merr != nil {
			return fmt.Errorf("marshal output: %w", merr)
		}
		fmt.Fprintln(o.Out, string(data))
	}
	if err != nil {
		return fmt.Errorf("run convention review: %w", err)
	}
	return nil
}

// runWithProgress runs the review under a bubbletea step/spinner display on
// stderr, then prints the JSON verdict to stdout — the behavior for interactive
// terminal invocations. The step list is rendered by the shared tui package.
func (o *ReviewOptions) runWithProgress(args []string) error {
	var result *reviewpkg.ReviewResult

	err := tui.RunSteps("harness review", func(ctx context.Context, step func(string)) (string, error) {
		var runErr error
		result, runErr = o.run(ctx, args, func(evt reviewpkg.ProgressEvent) {
			if label := evt.StepLabel(); label != "" {
				step(label)
			}
		})
		if runErr != nil {
			return "", runErr
		}
		if result.Pass {
			return "Done — compliant", nil
		}
		return fmt.Sprintf("Done — %d mandatory finding(s)", reviewpkg.CountMandatory(result.Findings)), nil
	})
	if err == context.Canceled {
		fmt.Fprintln(o.ErrOut, "review cancelled")
		return context.Canceled
	}
	if err != nil {
		return fmt.Errorf("run convention review: %w", err)
	}

	if result != nil {
		data, merr := json.MarshalIndent(result, "", "  ")
		if merr != nil {
			return fmt.Errorf("marshal output: %w", merr)
		}
		fmt.Fprintln(o.Out, string(data))
	}
	return nil
}
