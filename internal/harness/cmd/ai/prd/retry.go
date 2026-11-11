package prd

import (
	"encoding/json"
	"fmt"

	"github.com/feizaonet/cobrax"
	"github.com/spf13/cobra"
	"k8s.io/cli-runtime/pkg/genericiooptions"

	cmdutil "code.feizaonet.com/ai/harness/internal/harness/cmd/util"
	"code.feizaonet.com/ai/harness/internal/harness/prd"
)

const retryLong = `Reset a user story for retry after a failed verification or implementation.

This tool:
  1. Resets all workflow steps in progress.md to unchecked
  2. Preserves Acceptance Criteria checkbox state in prd.md
  3. Resets the story status to "todo"
  4. Records the retry attempt in retries.md

The Workflow lives in progress.md under "## Active Story: <ID>".
prd.md stays clean — no implementation details for product managers.

Examples:
  # Retry a story that failed verification
  harness prd retry ./prd.md --story US-001 --reason "go test failed"
`

// RetryOptions holds the flags for prd retry.
type RetryOptions struct {
	PRDPath string
	StoryID string
	Reason  string

	genericiooptions.IOStreams
}

// NewCmdRetry returns the "ai prd retry" command.
func NewCmdRetry(f cmdutil.Factory, ioStreams genericiooptions.IOStreams) *cobra.Command {
	o := &RetryOptions{
		IOStreams: ioStreams,
	}

	cmd := &cobra.Command{
		Use:   "retry <prd.md> --story STORY-ID",
		Short: "Reset a story for retry with logging",
		Long:  retryLong,
		Args:  cobra.ExactArgs(1),
		Annotations: map[string]string{
			cobrax.AnnotationTitle:           "PRD Story Retry Logger",
			cobrax.AnnotationDestructive:     "true",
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

	cmd.Flags().StringVarP(&o.StoryID, "story", "s", "", "Story ID (e.g., US-001) (required)")
	cmd.Flags().StringVarP(&o.Reason, "reason", "r", "verification failed", "Reason for retry")

	return cmd
}

// Complete extracts the PRD path from positional args.
func (o *RetryOptions) Complete(_ cmdutil.Factory, _ *cobra.Command, args []string) error {
	o.PRDPath = args[0]
	return nil
}

// Validate checks inputs.
func (o *RetryOptions) Validate(_ *cobra.Command, _ []string) error {
	if o.PRDPath == "" {
		return fmt.Errorf("prd.md path is required")
	}
	if o.StoryID == "" {
		return fmt.Errorf("--story flag is required")
	}
	return nil
}

// Run performs the retry reset and logging.
func (o *RetryOptions) Run(_ []string) error {
	// Verify the story exists
	doc, err := prd.ParseMarkdownPRD(o.PRDPath)
	if err != nil {
		return fmt.Errorf("parse PRD: %w", err)
	}
	story := doc.StoryByID(o.StoryID)
	if story == nil {
		return fmt.Errorf("story %s not found in PRD", o.StoryID)
	}

	// Record retry
	attempt, err := prd.RecordRetry(o.PRDPath, o.StoryID, o.Reason)
	if err != nil {
		return fmt.Errorf("record retry: %w", err)
	}

	// Reset workflow steps in progress.md
	progressPath := prd.ProgressPath(o.PRDPath)
	if err := prd.ResetActiveWorkflow(progressPath); err != nil {
		return fmt.Errorf("reset workflow: %w", err)
	}

	// Set the active story in progress.md
	if err := prd.SetActiveStoryWorkflow(progressPath, o.StoryID, prd.DefaultWorkflowSteps()); err != nil {
		return fmt.Errorf("set active story: %w", err)
	}

	// Reset story status to todo in prd.md
	if err := prd.SetStoryStatus(o.PRDPath, o.StoryID, "todo"); err != nil {
		return fmt.Errorf("reset story status: %w", err)
	}

	type output struct {
		Story   string `json:"story"`
		Attempt int    `json:"attempt"`
		Reason  string `json:"reason"`
	}

	out := output{
		Story:   o.StoryID,
		Attempt: attempt,
		Reason:  o.Reason,
	}

	data, err := json.MarshalIndent(out, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal output: %w", err)
	}

	fmt.Fprintln(o.Out, string(data))
	return nil
}
