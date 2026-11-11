package prd

import (
	"fmt"
	"os"

	"github.com/feizaonet/cobrax"
	"github.com/spf13/cobra"
	"k8s.io/cli-runtime/pkg/genericiooptions"

	cmdutil "code.feizaonet.com/ai/harness/internal/harness/cmd/util"
)

const newLong = `Generate a standard PRD template in Markdown format.

This tool outputs a clean PRD template for product managers to fill in.
The template follows the OneX PRD format convention — no implementation
details, just user stories and acceptance criteria.

Examples:
  # Print template to stdout
  harness prd new

  # Write template to a file
  harness prd new --output ./prd.md

  # Write with a project name
  harness prd new --name "My Blog API" --output ./prd.md
`

// template is the standard PRD template (product manager focused, no workflow).
const template = `# PRD: [Project Name]

## Introduction
[Brief overview of what this project does and why. Describe the core
problem it solves and who the target users are.]

### US-001: [Story Title]
**Status:** todo
**Priority:** 1
**Description:** As a [role], I want [feature] so that [benefit].

**Acceptance Criteria:**
- [ ] Criterion 1
`

// NewOptions holds all flags and runtime state for the "new" command.
type NewOptions struct {
	Output string
	Name   string

	genericiooptions.IOStreams
}

// NewCmdNew returns the "ai prd new" command.
func NewCmdNew(f cmdutil.Factory, ioStreams genericiooptions.IOStreams) *cobra.Command {
	o := &NewOptions{
		IOStreams: ioStreams,
	}

	cmd := &cobra.Command{
		Use:   "new",
		Short: "Generate a standard PRD template",
		Long:  newLong,
		Args:  cobra.NoArgs,
		Annotations: map[string]string{
			cobrax.AnnotationTitle:      "PRD Template Generator",
			cobrax.AnnotationReadOnly:   "true",
			cobrax.AnnotationIdempotent: "true",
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

	cmd.Flags().StringVarP(&o.Output, "output", "o", "",
		"Write template to file instead of stdout")
	cmd.Flags().StringVar(&o.Name, "name", "",
		"Project name to fill into the template header")

	return cmd
}

// Complete finalises option defaults.
func (o *NewOptions) Complete(_ cmdutil.Factory, _ *cobra.Command, _ []string) error {
	return nil
}

// Validate checks inputs.
func (o *NewOptions) Validate(_ *cobra.Command, _ []string) error {
	return nil
}

// Run generates and outputs the PRD template.
func (o *NewOptions) Run(_ []string) error {
	content := template
	if o.Name != "" {
		content = fmt.Sprintf("# PRD: %s\n\n## Introduction\n[Brief overview of what this project does and why. Describe the core\nproblem it solves and who the target users are.]\n\n### US-001: [Story Title]\n**Status:** todo\n**Priority:** 1\n**Description:** As a [role], I want [feature] so that [benefit].\n\n**Acceptance Criteria:**\n- [ ] Criterion 1\n", o.Name)
	}

	if o.Output != "" {
		if err := os.WriteFile(o.Output, []byte(content), 0644); err != nil {
			return fmt.Errorf("write template: %w", err)
		}
		fmt.Fprintf(o.Out, "PRD template written to %s\n", o.Output)
		return nil
	}

	fmt.Fprint(o.Out, content)
	return nil
}
