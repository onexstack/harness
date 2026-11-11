package prd

import (
	"fmt"

	"github.com/feizaonet/cobrax"
	"github.com/spf13/cobra"
	"k8s.io/cli-runtime/pkg/genericiooptions"

	cmdutil "code.feizaonet.com/ai/harness/internal/harness/cmd/util"
	"code.feizaonet.com/ai/harness/internal/harness/prd"
	"code.feizaonet.com/ai/harness/internal/harness/prd/display"
)

const doneLong = `Mark a user story as done in a PRD Markdown file.

This tool performs a surgical update on the prd.md file:
  1. Updates or inserts "**Status:** done" for the specified story
  2. Flips all unchecked checkboxes (- [ ]) to checked (- [x])

This is a targeted edit - only the matching story block is modified;
the rest of the file is untouched.

A story ID is required (--story flag). The story must exist in the PRD.

To mark a story as "in-progress", use the --status flag.

Examples:
  # Mark story US-001 as done
  harness prd done ./prd.md --story US-001

  # Mark story US-001 as in-progress
  harness prd done ./prd.md --story US-001 --status in-progress

  # Mark story US-001 back to todo
  harness prd done ./prd.md --story US-001 --status todo
`

// DoneOptions holds all flags and runtime state for the "done" command.
type DoneOptions struct {
	PRDPath string
	StoryID string
	Status  string

	genericiooptions.IOStreams
}

// NewCmdDone returns the "ai prd done" command.
func NewCmdDone(f cmdutil.Factory, ioStreams genericiooptions.IOStreams) *cobra.Command {
	o := &DoneOptions{
		Status:    "done",
		IOStreams: ioStreams,
	}

	cmd := &cobra.Command{
		Use:   "done <prd.md> --story STORY-ID",
		Short: "Mark a user story as done (or set its status)",
		Long:  doneLong,
		Args:  cobra.ExactArgs(1),
		Annotations: map[string]string{
			cobrax.AnnotationTitle:           "PRD Story Status Setter",
			cobrax.AnnotationReadOnly:        "false",
			cobrax.AnnotationDestructive:     "true",
			cobrax.AnnotationIdempotent:      "true",
			cobrax.AnnotationArgPrefix + "0": "Path to the prd.md file to update.",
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

	cmd.Flags().StringVarP(&o.StoryID, "story", "s", "",
		"Story ID to mark as done (e.g., US-001) (required)")
	cmd.Flags().StringVar(&o.Status, "status", "done",
		"Target status: done, in-progress, or todo")

	return cmd
}

// Complete extracts the PRD path from positional args.
func (o *DoneOptions) Complete(_ cmdutil.Factory, _ *cobra.Command, args []string) error {
	o.PRDPath = args[0]
	return nil
}

// Validate checks that all required inputs are present and valid.
func (o *DoneOptions) Validate(_ *cobra.Command, _ []string) error {
	if o.PRDPath == "" {
		return fmt.Errorf("prd.md path is required")
	}
	if o.StoryID == "" {
		return fmt.Errorf("--story flag is required")
	}
	switch o.Status {
	case "done", "in-progress", "todo":
		// valid
	default:
		return fmt.Errorf("invalid status %q: must be one of: done, in-progress, todo", o.Status)
	}
	return nil
}

// Run updates the story status in the PRD file.
func (o *DoneOptions) Run(_ []string) error {
	if !isTTY() {
		display.SetPlain(true)
	}
	if err := prd.SetStoryStatus(o.PRDPath, o.StoryID, o.Status); err != nil {
		return fmt.Errorf("set story status: %w", err)
	}

	fmt.Fprint(o.Out, display.FormatDone(o.StoryID, o.Status))
	return nil
}
