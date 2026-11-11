package prd

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/feizaonet/cobrax"
	"github.com/spf13/cobra"
	"k8s.io/cli-runtime/pkg/genericiooptions"

	cmdutil "code.feizaonet.com/ai/harness/internal/harness/cmd/util"
	"code.feizaonet.com/ai/harness/internal/harness/prd"
	"code.feizaonet.com/ai/harness/internal/harness/prd/display"
)

const progressLong = `Read or append to the progress.md file associated with a PRD.

This tool serves two modes:

  READ mode (default):
    Returns the complete progress.md content, including all past
    learnings, patterns discovered, and gotchas encountered across
    previous story implementations. The "codebasePatterns" section
    at the top contains the most important reusable knowledge.

  APPEND mode (with --append):
    Appends a new progress entry for the current story. The entry
    should follow the standard format:
      ## YYYY-MM-DD - STORY-ID
      - What was implemented
      - Files changed
      - Learnings / patterns / gotchas
      ---

Additional flags:
  --patterns:   Return only the Codebase Patterns section as a JSON array.
  --pattern:    Append a single pattern line to the Codebase Patterns section.

The progress file is located alongside the PRD (prd.md directory),
and serves as persistent memory across iteration boundaries so
each AI agent run starts with full context from prior runs.

Examples:
  # Read all progress entries
  harness prd progress ./prd.md

  # Return only Codebase Patterns
  harness prd progress ./prd.md --patterns

  # Append a single pattern
  harness prd progress ./prd.md --pattern "Handler funcs: func(c *gin.Context) error"

  # Append a new learning entry
  harness prd progress ./prd.md --append "## 2026-01-15 - US-001
- Implemented user login API
- Use errorsx for error wrapping
---
"
`

// ProgressOptions holds all flags and runtime state for the "progress" command.
type ProgressOptions struct {
	PRDPath      string
	Append       string
	Date         string
	StoryID      string
	PatternsOnly bool
	AddPattern   string

	genericiooptions.IOStreams
}

// NewCmdProgress returns the "ai prd progress" command.
func NewCmdProgress(f cmdutil.Factory, ioStreams genericiooptions.IOStreams) *cobra.Command {
	o := &ProgressOptions{
		IOStreams: ioStreams,
	}

	cmd := &cobra.Command{
		Use:   "progress <prd.md>",
		Short: "Read or append progress.md learnings for a PRD",
		Long:  progressLong,
		Args:  cobra.ExactArgs(1),
		Annotations: map[string]string{
			cobrax.AnnotationTitle:           "PRD Progress Manager",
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

	cmd.Flags().StringVar(&o.Append, "append", "",
		"Text to append as a new progress entry (enables APPEND mode)")
	cmd.Flags().StringVar(&o.Date, "date", "",
		"Date for the progress entry in YYYY-MM-DD format (default: today)")
	cmd.Flags().StringVar(&o.StoryID, "story", "",
		"Story ID for the progress entry (e.g., US-001)")
	cmd.Flags().BoolVar(&o.PatternsOnly, "patterns", false,
		"Return only the Codebase Patterns section")
	cmd.Flags().StringVar(&o.AddPattern, "pattern", "",
		"Append a single pattern line to the Codebase Patterns section (format: 'key: value')")

	return cmd
}

// Complete finalises option defaults.
func (o *ProgressOptions) Complete(_ cmdutil.Factory, _ *cobra.Command, args []string) error {
	o.PRDPath = args[0]
	if o.Date == "" && o.Append != "" {
		o.Date = time.Now().Format("2006-01-02")
	}
	return nil
}

// Validate checks inputs.
func (o *ProgressOptions) Validate(_ *cobra.Command, _ []string) error {
	if o.PRDPath == "" {
		return fmt.Errorf("prd.md path is required")
	}
	if o.Append != "" && o.StoryID == "" {
		return fmt.Errorf("--story is required when --append is used")
	}
	return nil
}

// Run reads or appends to progress.md.
func (o *ProgressOptions) Run(_ []string) error {
	display.SetPlain(!isTTY())
	progressPath := prd.ProgressPath(o.PRDPath)

	// APPEND mode
	if o.Append != "" {
		if err := prd.AppendProgress(progressPath, o.Date, o.StoryID, o.Append); err != nil {
			return fmt.Errorf("append progress: %w", err)
		}
		fmt.Fprint(o.Out, display.FormatProgressAppended(o.StoryID, o.Date))
		return nil
	}

	// PATTERNS-ONLY mode
	if o.PatternsOnly {
		patterns, err := prd.GetPatterns(progressPath)
		if err != nil {
			return fmt.Errorf("get patterns: %w", err)
		}
		if patterns == nil {
			fmt.Fprintln(o.Out, "[]")
			return nil
		}
		data, err := json.MarshalIndent(patterns, "", "  ")
		if err != nil {
			return fmt.Errorf("marshal patterns: %w", err)
		}
		fmt.Fprintln(o.Out, string(data))
		return nil
	}

	// ADD-PATTERN mode
	if o.AddPattern != "" {
		if err := prd.AppendPattern(progressPath, o.AddPattern); err != nil {
			return fmt.Errorf("append pattern: %w", err)
		}
		fmt.Fprint(o.Out, display.FormatPatternAppended(o.AddPattern))
		return nil
	}

	// READ mode
	entries, err := prd.ParseProgress(progressPath)
	if err != nil {
		return fmt.Errorf("parse progress: %w", err)
	}

	if len(entries) == 0 {
		fmt.Fprintln(o.Out, "{}")
		return nil
	}

	data, err := json.MarshalIndent(entries, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal progress: %w", err)
	}

	fmt.Fprintln(o.Out, string(data))
	return nil
}
