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

const nextLong = `Return the next user story to implement from a PRD.

This tool analyzes the PRD to find the next story that should be worked on
using the following priority rules:

  1. If any story is marked "in-progress" (interrupted), return it first
  2. Otherwise, return the lowest-priority story that is not yet done

The story is returned as formatted JSON with all acceptance criteria,
ready to be inlined into an AI agent's prompt.

With --with-context, also returns codebase patterns from progress.md
and previous learnings for the current story.

Returns a completion signal if all stories are complete.

Examples:
  # Get the next story to implement
  harness prd next ./prd.md

  # Get next story with full context (patterns + learnings)
  harness prd next ./prd.md --with-context
`

// NextOptions holds all flags and runtime state for the "next" command.
type NextOptions struct {
	PRDPath     string
	WithContext bool

	genericiooptions.IOStreams
}

// NewCmdNext returns the "ai prd next" command.
func NewCmdNext(f cmdutil.Factory, ioStreams genericiooptions.IOStreams) *cobra.Command {
	o := &NextOptions{
		IOStreams: ioStreams,
	}

	cmd := &cobra.Command{
		Use:   "next <prd.md>",
		Short: "Return the next story to implement",
		Long:  nextLong,
		Args:  cobra.ExactArgs(1),
		Annotations: map[string]string{
			cobrax.AnnotationTitle:           "PRD Next Story",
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

	cmd.Flags().BoolVar(&o.WithContext, "with-context", false,
		"Include codebase patterns and previous learnings")

	return cmd
}

// Complete extracts the PRD path from positional args.
func (o *NextOptions) Complete(_ cmdutil.Factory, _ *cobra.Command, args []string) error {
	o.PRDPath = args[0]
	return nil
}

// Validate checks that the PRD path is valid.
func (o *NextOptions) Validate(_ *cobra.Command, _ []string) error {
	if o.PRDPath == "" {
		return fmt.Errorf("prd.md path is required")
	}
	return nil
}

// Run parses the PRD and returns the next story as JSON.
func (o *NextOptions) Run(_ []string) error {
	if o.WithContext {
		return o.runWithContext()
	}
	return o.runBasic()
}

func (o *NextOptions) runBasic() error {
	doc, err := prd.ParseMarkdownPRD(o.PRDPath)
	if err != nil {
		return fmt.Errorf("parse PRD: %w", err)
	}

	story := doc.NextStory()
	if story == nil {
		// All stories complete
		complete := map[string]interface{}{
			"complete": true,
			"project":  doc.Project,
			"progress": doc.ProgressSummary(),
		}
		data, _ := json.MarshalIndent(complete, "", "  ")
		fmt.Fprintln(o.Out, string(data))
		return nil
	}

	jsonCtx := doc.NextStoryJSON()
	if jsonCtx == nil {
		fmt.Fprintln(o.Out, "null")
		return nil
	}

	fmt.Fprintln(o.Out, *jsonCtx)
	return nil
}

func (o *NextOptions) runWithContext() error {
	doc, err := prd.ParseMarkdownPRD(o.PRDPath)
	if err != nil {
		return fmt.Errorf("parse PRD: %w", err)
	}

	story := doc.NextStory()
	if story == nil {
		complete := map[string]interface{}{
			"complete":    true,
			"project":     doc.Project,
			"progress":    doc.ProgressSummary(),
			"allComplete": true,
		}
		data, _ := json.MarshalIndent(complete, "", "  ")
		fmt.Fprintln(o.Out, string(data))
		return nil
	}

	// Build enriched context
	ctx := prd.StoryContext{
		Story:       *story,
		AllComplete: false,
	}

	// Load workflow from progress.md (best-effort)
	progressPath := prd.ProgressPath(o.PRDPath)
	if awf, err := prd.ReadActiveStoryWorkflow(progressPath); err == nil && awf != nil {
		ctx.Workflow = awf.Steps
		for _, step := range awf.Steps {
			if !step.Done && ctx.CurrentStep == 0 {
				ctx.CurrentStep = step.Num
			}
		}
	}

	// Load patterns (best-effort)
	if patterns, err := prd.GetPatterns(progressPath); err == nil && patterns != nil {
		ctx.Patterns = patterns
	}

	// Load previous learnings for this story (best-effort)
	if entries, err := prd.ParseProgress(progressPath); err == nil && entries != nil {
		ctx.Learnings = entries[story.ID]
	}

	data, err := json.MarshalIndent(ctx, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal output: %w", err)
	}

	fmt.Fprintln(o.Out, string(data))
	return nil
}
