package prd

import (
	"context"
	"fmt"

	"github.com/feizaonet/cobrax"
	"github.com/spf13/cobra"
	"k8s.io/cli-runtime/pkg/genericiooptions"

	cmdutil "code.feizaonet.com/ai/harness/internal/harness/cmd/util"
	"code.feizaonet.com/ai/harness/internal/harness/prd"
	"code.feizaonet.com/ai/harness/internal/harness/tui"
)

const verifyLong = `Run automated verification checks for a completed user story.

This tool runs standard Go quality checks in the project directory:

  1. go build ./...   — compilation check
  2. go vet ./...     — static analysis
  3. go test -short ./... — unit tests
  4. git diff --stat  — check for uncommitted changes

Each check is run independently. Results include pass/fail status
and output for each check.

Examples:
  # Run all verification checks
  harness prd verify ./prd.md

  # Run with story context
  harness prd verify ./prd.md --story US-001
`

// VerifyOptions holds the flags for prd verify.
type VerifyOptions struct {
	PRDPath string
	StoryID string
	TUI     bool // inherited --tui

	genericiooptions.IOStreams
}

// NewCmdVerify returns the "ai prd verify" command.
func NewCmdVerify(f cmdutil.Factory, ioStreams genericiooptions.IOStreams) *cobra.Command {
	o := &VerifyOptions{
		IOStreams: ioStreams,
	}

	cmd := &cobra.Command{
		Use:   "verify <prd.md>",
		Short: "Run verification checks for a user story",
		Long:  verifyLong,
		Args:  cobra.ExactArgs(1),
		Annotations: map[string]string{
			cobrax.AnnotationTitle:           "PRD Verification Runner",
			cobrax.AnnotationReadOnly:        "true",
			cobrax.AnnotationIdempotent:      "true",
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
func (o *VerifyOptions) Complete(_ cmdutil.Factory, cmd *cobra.Command, args []string) error {
	o.PRDPath = args[0]
	o.TUI, _ = cmd.Flags().GetBool(flagTUI)
	return nil
}

// Validate checks inputs.
func (o *VerifyOptions) Validate(_ *cobra.Command, _ []string) error {
	if o.PRDPath == "" {
		return fmt.Errorf("prd.md path is required")
	}
	return nil
}

// Run executes verification checks.
func (o *VerifyOptions) Run(_ []string) error {
	// If story ID is given, verify it exists in the PRD
	if o.StoryID != "" {
		doc, err := prd.ParseMarkdownPRD(o.PRDPath)
		if err != nil {
			return fmt.Errorf("parse PRD: %w", err)
		}
		if doc.StoryByID(o.StoryID) == nil {
			return fmt.Errorf("story %s not found in PRD", o.StoryID)
		}
	}

	var result *prd.VerifyResult
	if !o.TUI {
		var err error
		result, err = prd.RunVerification(o.PRDPath, o.StoryID, nil)
		if err != nil {
			return fmt.Errorf("run verification: %w", err)
		}
		return printJSON(o.Out, result)
	}

	// Interactive: show a per-check spinner/step list on stderr, then the JSON.
	err := tui.RunSteps("harness prd verify", func(ctx context.Context, step func(string)) (string, error) {
		var runErr error
		result, runErr = prd.RunVerification(o.PRDPath, o.StoryID, func(name string) {
			step("Running " + name)
		})
		if runErr != nil {
			return "", runErr
		}
		if result.Pass {
			return fmt.Sprintf("Done — %d checks passed", len(result.Checks)), nil
		}
		return fmt.Sprintf("Failed — %d of %d checks failed", countFailedChecks(result), len(result.Checks)), nil
	})
	if err != nil {
		return err
	}
	return printJSON(o.Out, result)
}

// countFailedChecks counts the checks that did not pass.
func countFailedChecks(result *prd.VerifyResult) int {
	n := 0
	for _, c := range result.Checks {
		if !c.Pass {
			n++
		}
	}
	return n
}
