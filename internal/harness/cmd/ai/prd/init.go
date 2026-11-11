package prd

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/feizaonet/cobrax"
	"github.com/spf13/cobra"
	"k8s.io/cli-runtime/pkg/genericiooptions"

	cmdutil "code.feizaonet.com/ai/harness/internal/harness/cmd/util"
	"code.feizaonet.com/ai/harness/internal/harness/prd"
	"code.feizaonet.com/ai/harness/internal/harness/prd/display"
)

const initLong = `Create a complete PRD workspace directory with all necessary files.

This command creates:
  - prd.md: PRD template with Workflow section
  - progress.md: Empty progress log with Codebase Patterns header

Use "harness prd new" if you only need the PRD template (without creating
a directory or progress.md).

Examples:
  # Create a PRD workspace
  harness prd init ./my-project

  # Create with a project name
  harness prd init ./my-project --name "Blog API"
`

// InitOptions holds the flags for prd init.
type InitOptions struct {
	Output string
	Name   string

	genericiooptions.IOStreams
}

// NewCmdInit returns the "ai prd init" command.
func NewCmdInit(f cmdutil.Factory, ioStreams genericiooptions.IOStreams) *cobra.Command {
	o := &InitOptions{
		IOStreams: ioStreams,
	}

	cmd := &cobra.Command{
		Use:   "init <output-dir>",
		Short: "Create a complete PRD workspace directory",
		Long:  initLong,
		Args:  cobra.ExactArgs(1),
		Annotations: map[string]string{
			cobrax.AnnotationTitle:           "PRD Workspace Initializer",
			cobrax.AnnotationArgPrefix + "0": "Target directory for the PRD workspace.",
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

	cmd.Flags().StringVar(&o.Name, "name", "", "Project name to fill into the template header")

	return cmd
}

// Complete extracts args.
func (o *InitOptions) Complete(_ cmdutil.Factory, _ *cobra.Command, args []string) error {
	o.Output = args[0]
	return nil
}

// Validate checks inputs.
func (o *InitOptions) Validate(_ *cobra.Command, _ []string) error {
	if o.Output == "" {
		return fmt.Errorf("output directory is required")
	}
	return nil
}

// Run creates the workspace.
func (o *InitOptions) Run(_ []string) error {
	if !isTTY() {
		display.SetPlain(true)
	}
	// Create directory
	if err := os.MkdirAll(o.Output, 0755); err != nil {
		return fmt.Errorf("create directory: %w", err)
	}

	name := o.Name
	if name == "" {
		name = filepath.Base(o.Output)
	}

	// Write prd.md template
	prdPath := filepath.Join(o.Output, "prd.md")
	prdContent := workspaceTemplate(name)
	if _, err := os.Stat(prdPath); os.IsNotExist(err) {
		if err := os.WriteFile(prdPath, []byte(prdContent), 0644); err != nil {
			return fmt.Errorf("write prd.md: %w", err)
		}
		fmt.Fprint(o.Out, display.FormatInitCreated(prdPath))
	} else {
		fmt.Fprint(o.Out, display.FormatInitSkipped(prdPath))
	}

	// Write progress.md template
	progressPath := prd.ProgressPath(prdPath)
	if _, err := os.Stat(progressPath); os.IsNotExist(err) {
		progressContent := prd.CodebasePatternsSection + "\n\n---\n"
		if err := os.WriteFile(progressPath, []byte(progressContent), 0644); err != nil {
			return fmt.Errorf("write progress.md: %w", err)
		}
		fmt.Fprint(o.Out, display.FormatInitCreated(progressPath))
	} else {
		fmt.Fprint(o.Out, display.FormatInitSkipped(progressPath))
	}

	fmt.Fprint(o.Out, display.FormatInitReady(o.Output, prdPath))

	return nil
}

// workspaceTemplate returns the PRD template (product manager focused, no workflow).
func workspaceTemplate(name string) string {
	return fmt.Sprintf(`# PRD: %s

## Introduction
[Brief overview of what this project does and why. Describe the core
problem it solves, who the target users are, and the technology stack.]

### US-001: [Story Title]
**Status:** todo
**Priority:** 1
**Description:** As a [role], I want [feature] so that [benefit].

**Acceptance Criteria:**
- [ ] Criterion 1
- [ ] Criterion 2
`, name)
}
