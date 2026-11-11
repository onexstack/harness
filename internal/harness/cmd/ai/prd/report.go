package prd

import (
	"fmt"

	"github.com/feizaonet/cobrax"
	"github.com/spf13/cobra"
	"k8s.io/cli-runtime/pkg/genericiooptions"

	cmdutil "code.feizaonet.com/ai/harness/internal/harness/cmd/util"
	"code.feizaonet.com/ai/harness/internal/harness/prd"
	"code.feizaonet.com/ai/harness/internal/harness/prd/display"
	"code.feizaonet.com/ai/harness/internal/harness/tui"
)

const reportLong = `Generate a comprehensive final report for a completed (or in-progress) PRD.

This tool synthesizes data from:
  - prd.md: story status and completion state
  - progress.md: codebase patterns from previous work
  - retries.md: retry history and attempt counts

The output is JSON formatted for easy consumption by AI coding assistants.

Examples:
  # Generate a final report
  harness prd report ./prd.md
`

// ReportOptions holds the flags for prd report.
type ReportOptions struct {
	PRDPath string
	TUI     bool // --tui
	NoColor bool // --no-color

	genericiooptions.IOStreams
}

// NewCmdReport returns the "ai prd report" command.
func NewCmdReport(f cmdutil.Factory, ioStreams genericiooptions.IOStreams) *cobra.Command {
	o := &ReportOptions{
		IOStreams: ioStreams,
	}

	cmd := &cobra.Command{
		Use:   "report <prd.md>",
		Short: "Generate a comprehensive final report",
		Long:  reportLong,
		Args:  cobra.ExactArgs(1),
		Annotations: map[string]string{
			cobrax.AnnotationTitle:           "PRD Final Report Generator",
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

	cmd.Flags().Bool(flagTUI, false, flagTUIHelp)
	cmd.Flags().Bool(flagNoColor, false, flagNoColorHelp)

	return cmd
}

// Complete extracts the PRD path from positional args.
func (o *ReportOptions) Complete(_ cmdutil.Factory, cmd *cobra.Command, args []string) error {
	o.PRDPath = args[0]
	o.TUI, _ = cmd.Flags().GetBool(flagTUI)
	o.NoColor, _ = cmd.Flags().GetBool(flagNoColor)
	return nil
}

// Validate checks inputs.
func (o *ReportOptions) Validate(_ *cobra.Command, _ []string) error {
	if o.PRDPath == "" {
		return fmt.Errorf("prd.md path is required")
	}
	return nil
}

// Run generates the report.
func (o *ReportOptions) Run(_ []string) error {
	report, err := prd.GenerateReport(o.PRDPath)
	if err != nil {
		return fmt.Errorf("generate report: %w", err)
	}

	if o.TUI {
		return tui.RunPager("harness prd report", display.FormatFinalReport(report))
	}
	// Human on a terminal (no --tui): plain, scrollable report to stdout.
	if isTTY() {
		display.SetPlain(o.NoColor)
		fmt.Fprint(o.Out, display.FormatFinalReport(report))
		return nil
	}
	return printJSON(o.Out, report)
}
