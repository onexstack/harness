package prd

import (
	"context"
	"fmt"
	"path/filepath"

	"github.com/feizaonet/cobrax"
	"github.com/spf13/cobra"
	"k8s.io/cli-runtime/pkg/genericiooptions"

	cmdutil "code.feizaonet.com/ai/harness/internal/harness/cmd/util"
	"code.feizaonet.com/ai/harness/internal/harness/prd"
	"code.feizaonet.com/ai/harness/internal/harness/review"
	"code.feizaonet.com/ai/harness/internal/harness/tui"
)

const reviewLong = `Review story changes against the onex development conventions.

This tool runs the shared review engine: it diffs the working tree, prunes the
convention list to the changed files, spawns a reviewer agent that reads each
changed file in full, and checks it against every convention level
(强制 / 建议 / 参考). It returns a structured verdict: "pass" (no mandatory
violation) plus a list of findings when violations are detected.

When run directly, the diff is taken from "git diff HEAD". In "prd run" this
same review is enforced automatically before each story is committed.

Examples:
  # Review the current working-tree changes
  harness prd review ./prd.md

  # Review and record the outcome for a specific story
  harness prd review ./prd.md --story US-001
`

// ReviewOptions holds the flags for prd review.
type ReviewOptions struct {
	PRDPath string
	StoryID string
	TUI     bool // inherited --tui

	genericiooptions.IOStreams
}

// NewCmdReview returns the "ai prd review" command.
func NewCmdReview(f cmdutil.Factory, ioStreams genericiooptions.IOStreams) *cobra.Command {
	o := &ReviewOptions{
		IOStreams: ioStreams,
	}

	cmd := &cobra.Command{
		Use:   "review <prd.md>",
		Short: "Review story changes against onex development conventions",
		Long:  reviewLong,
		Args:  cobra.ExactArgs(1),
		Annotations: map[string]string{
			cobrax.AnnotationTitle:           "OneX Convention Review",
			cobrax.AnnotationReadOnly:        "false",
			cobrax.AnnotationArgPrefix + "0": "Path to the prd.md file.",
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

	cmd.Flags().StringVarP(&o.StoryID, "story", "s", "", "Story ID (optional, e.g., US-001)")
	cmd.Flags().Bool(flagTUI, false, flagTUIHelp)

	return cmd
}

// Complete extracts the PRD path from positional args.
func (o *ReviewOptions) Complete(_ cmdutil.Factory, cmd *cobra.Command, args []string) error {
	o.PRDPath = args[0]
	o.TUI, _ = cmd.Flags().GetBool(flagTUI)
	return nil
}

// Validate checks inputs.
func (o *ReviewOptions) Validate(_ *cobra.Command, _ []string) error {
	if o.PRDPath == "" {
		return fmt.Errorf("prd.md path is required")
	}
	return nil
}

// Run executes the convention review for the working-tree diff.
func (o *ReviewOptions) Run(_ []string) error {
	workDir := filepath.Dir(o.PRDPath)

	diff, err := review.Diff(workDir)
	if err != nil {
		return fmt.Errorf("read git diff: %w", err)
	}

	var result *review.ReviewResult

	if !o.TUI {
		result, err = review.Run(context.Background(), workDir, review.Options{
			StoryID:   o.StoryID,
			Scope:     review.ScopeDiff,
			Diff:      diff,
			AllLevels: true,
		})
		if err != nil {
			return fmt.Errorf("run convention review: %w", err)
		}
		if err := o.save(result); err != nil {
			return err
		}
		return printJSON(o.Out, result)
	}

	// Interactive: surface the review engine's phase events as steps on stderr,
	// then print the JSON verdict to stdout. Ctrl+O shows the raw agent output.
	raw := tui.NewLogView(5000)
	err = tui.RunStepsWithRaw("harness prd review", raw, func(ctx context.Context, step func(string)) (string, error) {
		var runErr error
		result, runErr = review.Run(ctx, workDir, review.Options{
			StoryID:   o.StoryID,
			Scope:     review.ScopeDiff,
			Diff:      diff,
			AllLevels: true,
			Progress:  reviewProgress(step),
			Raw:       raw,
		})
		if runErr != nil {
			return "", runErr
		}
		if result.Pass {
			return "Done — compliant", nil
		}
		return fmt.Sprintf("Done — %d mandatory finding(s)", countMandatoryFindings(result.Findings)), nil
	})
	if err != nil {
		return err
	}
	if err := o.save(result); err != nil {
		return err
	}
	return printJSON(o.Out, result)
}

// save persists the review result when a story was targeted.
func (o *ReviewOptions) save(result *review.ReviewResult) error {
	if o.StoryID != "" {
		if err := prd.SaveReviewResult(o.PRDPath, o.StoryID, result); err != nil {
			return fmt.Errorf("save review result: %w", err)
		}
	}
	return nil
}

// reviewProgress maps the review engine's phase events to step-list labels.
func reviewProgress(step func(string)) review.ProgressFunc {
	return func(evt review.ProgressEvent) {
		switch evt.Phase {
		case review.PhaseResolving:
			step(fmt.Sprintf("Analyzing changes — %d files · %d conventions", evt.Files, evt.Conventions))
		case review.PhaseReviewing:
			step("Reviewing code")
		case review.PhaseFixing:
			step(fmt.Sprintf("Fixing %d finding(s)", evt.Findings))
		}
	}
}

// countMandatoryFindings counts mandatory (强制) findings in a result.
func countMandatoryFindings(findings []review.ReviewFinding) int {
	n := 0
	for _, f := range findings {
		if f.Level == string(review.ReviewLevelMandatory) {
			n++
		}
	}
	return n
}
