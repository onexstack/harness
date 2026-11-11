package prd

import (
	"encoding/json"
	"fmt"

	"github.com/feizaonet/cobrax"
	"github.com/spf13/cobra"
	"k8s.io/cli-runtime/pkg/genericiooptions"

	cmdutil "code.feizaonet.com/ai/harness/internal/harness/cmd/util"
	"code.feizaonet.com/ai/harness/internal/harness/prd"
	"code.feizaonet.com/ai/harness/internal/harness/prd/display"
)

const stepLong = `Read or update the active story's workflow steps in progress.md.

The workflow lives in progress.md under the "## Active Story: <ID>" section.
This keeps prd.md clean for product managers while giving the AI agent
step-by-step execution tracking.

Two modes:
  READ (default):   Returns current workflow state as JSON
  WRITE (--done N): Checks off step N as [x]

Use --reset to reset all steps to unchecked.

Examples:
  # Read current workflow
  harness prd step ./prd.md

  # Mark step 2 as done
  harness prd step ./prd.md --done 2

  # Reset all steps
  harness prd step ./prd.md --reset
`

// StepOptions holds the flags for prd step.
type StepOptions struct {
	PRDPath string
	DoneNum int
	Reset   bool

	genericiooptions.IOStreams
}

// NewCmdStep returns the "ai prd step" command.
func NewCmdStep(f cmdutil.Factory, ioStreams genericiooptions.IOStreams) *cobra.Command {
	o := &StepOptions{
		IOStreams: ioStreams,
	}

	cmd := &cobra.Command{
		Use:   "step <prd.md>",
		Short: "Read or update workflow steps in progress.md",
		Long:  stepLong,
		Args:  cobra.ExactArgs(1),
		Annotations: map[string]string{
			cobrax.AnnotationTitle:           "PRD Workflow Step Manager",
			cobrax.AnnotationArgPrefix + "0": "Path to the prd.md file (progress.md is in the same directory).",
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

	cmd.Flags().IntVar(&o.DoneNum, "done", 0, "Mark step N as done (WRITE mode)")
	cmd.Flags().BoolVar(&o.Reset, "reset", false, "Reset all workflow steps to unchecked")

	return cmd
}

// Complete extracts the PRD path from positional args.
func (o *StepOptions) Complete(_ cmdutil.Factory, _ *cobra.Command, args []string) error {
	o.PRDPath = args[0]
	return nil
}

// Validate checks inputs.
func (o *StepOptions) Validate(_ *cobra.Command, _ []string) error {
	if o.PRDPath == "" {
		return fmt.Errorf("prd.md path is required")
	}
	return nil
}

// Run reads or updates workflow steps in progress.md.
func (o *StepOptions) Run(_ []string) error {
	display.SetPlain(!isTTY())
	progressPath := prd.ProgressPath(o.PRDPath)

	// WRITE mode: reset all steps
	if o.Reset {
		if err := prd.ResetActiveWorkflow(progressPath); err != nil {
			return fmt.Errorf("reset workflow: %w", err)
		}
		fmt.Fprint(o.Out, display.FormatStepReset())
		return nil
	}

	// WRITE mode: mark specific step done
	if o.DoneNum > 0 {
		if err := prd.MarkWorkflowStep(progressPath, o.DoneNum); err != nil {
			return fmt.Errorf("mark step: %w", err)
		}
		fmt.Fprint(o.Out, display.FormatStepDone(o.DoneNum))
		return nil
	}

	// READ mode: return current workflow state
	awf, err := prd.ReadActiveStoryWorkflow(progressPath)
	if err != nil {
		return fmt.Errorf("read workflow: %w", err)
	}
	if awf == nil {
		fmt.Fprintln(o.Out, `{"exists":false}`)
		return nil
	}

	current := 0
	for _, step := range awf.Steps {
		if !step.Done && current == 0 {
			current = step.Num
		}
	}

	type output struct {
		Exists  bool               `json:"exists"`
		Story   string             `json:"story,omitempty"`
		Steps   []prd.WorkflowStep `json:"steps,omitempty"`
		Current int                `json:"current"`
	}

	out := output{
		Exists:  true,
		Story:   awf.StoryID,
		Steps:   awf.Steps,
		Current: current,
	}

	data, err := json.MarshalIndent(out, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal output: %w", err)
	}

	fmt.Fprintln(o.Out, string(data))
	return nil
}
