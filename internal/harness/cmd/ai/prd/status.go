package prd

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"text/tabwriter"

	"github.com/feizaonet/cobrax"
	"github.com/spf13/cobra"
	"gopkg.in/yaml.v3"
	"k8s.io/cli-runtime/pkg/genericiooptions"

	cmdutil "code.feizaonet.com/ai/harness/internal/harness/cmd/util"
	"code.feizaonet.com/ai/harness/internal/harness/prd"
	"code.feizaonet.com/ai/harness/internal/harness/prd/display"
	"code.feizaonet.com/ai/harness/internal/harness/tui"
)

const statusLong = `Parse a PRD Markdown file and return the status of all user stories.

This tool reads a prd.md file and returns a structured summary including
project metadata, each story's status (todo/in-progress/done), priority,
description, acceptance criteria, and overall completion percentage.

Supported output formats (--output/-o flag):
  brief  Default. Story name, status, git commit, and completion time.
  table  Tabular format with all columns.
  json   Machine-readable JSON (original format).
  yaml   Machine-readable YAML.

Examples:
  # Show default brief status
  harness prd status ./prd.md

  # Show table format
  harness prd status ./prd.md --output table

  # Show JSON format
  harness prd status ./prd.md -o json
`

// StatusOptions holds all flags and runtime state for the "status" command.
type StatusOptions struct {
	PRDPath string
	Output  string
	TUI     bool // --tui
	NoColor bool // --no-color

	genericiooptions.IOStreams
}

// NewCmdStatus returns the "ai prd status" command.
func NewCmdStatus(f cmdutil.Factory, ioStreams genericiooptions.IOStreams) *cobra.Command {
	o := &StatusOptions{
		Output:    "brief",
		IOStreams: ioStreams,
	}

	cmd := &cobra.Command{
		Use:   "status <prd.md>",
		Short: "Parse a PRD file and return story status summary",
		Long:  statusLong,
		Args:  cobra.ExactArgs(1),
		Annotations: map[string]string{
			cobrax.AnnotationTitle:           "PRD Status Reader",
			cobrax.AnnotationReadOnly:        "true",
			cobrax.AnnotationIdempotent:      "true",
			cobrax.AnnotationArgPrefix + "0": "Path to the prd.md file to parse and summarize.",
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

	cmd.Flags().StringVarP(&o.Output, "output", "o", o.Output,
		"Output format: brief, table, json, yaml")
	cmd.Flags().Bool(flagTUI, false, flagTUIHelp)
	cmd.Flags().Bool(flagNoColor, false, flagNoColorHelp)

	return cmd
}

// Complete extracts the PRD path from positional args.
func (o *StatusOptions) Complete(_ cmdutil.Factory, cmd *cobra.Command, args []string) error {
	o.PRDPath = args[0]
	o.TUI, _ = cmd.Flags().GetBool(flagTUI)
	o.NoColor, _ = cmd.Flags().GetBool(flagNoColor)
	return nil
}

// Validate checks that the PRD path is valid.
func (o *StatusOptions) Validate(_ *cobra.Command, _ []string) error {
	if o.PRDPath == "" {
		return fmt.Errorf("prd.md path is required")
	}
	switch o.Output {
	case "brief", "table", "json", "yaml":
		// valid
	default:
		return fmt.Errorf("invalid output format %q: must be one of: brief, table, json, yaml", o.Output)
	}
	return nil
}

// Run parses the PRD and outputs a structured status summary.
func (o *StatusOptions) Run(_ []string) error {
	doc, err := prd.ParseMarkdownPRD(o.PRDPath)
	if err != nil {
		return fmt.Errorf("parse PRD: %w", err)
	}

	switch o.Output {
	case "json":
		return o.outputJSON(doc)
	case "yaml":
		return o.outputYAML(doc)
	case "table":
		return o.outputHuman(doc, o.outputTable)
	default:
		return o.outputHuman(doc, o.outputBrief)
	}
}

// outputHuman renders a human-readable format, showing a scrollable pager on an
// interactive terminal (via --tui) and plain text otherwise.
func (o *StatusOptions) outputHuman(doc *prd.PRD, render func(*prd.PRD) error) error {
	if o.TUI {
		var buf bytes.Buffer
		old := o.Out
		o.Out = &buf
		err := render(doc)
		o.Out = old
		if err != nil {
			return err
		}
		return tui.RunPager("harness prd status", buf.String())
	}

	display.SetPlain(o.NoColor || !isTTY())
	return render(doc)
}

// --------------- helpers ---------------

type storyRow struct {
	ID        string
	Title     string
	Status    string
	Commit    string
	Completed string
	Priority  float64
}

func buildRows(doc *prd.PRD) []storyRow {
	rows := make([]storyRow, len(doc.UserStories))
	for i, s := range doc.UserStories {
		status := "todo"
		switch {
		case s.Passes:
			status = "done"
		case s.InProgress:
			status = "in-progress"
		}
		rows[i] = storyRow{
			ID:        s.ID,
			Title:     s.Title,
			Status:    status,
			Commit:    s.Commit,
			Completed: s.Completed,
			Priority:  s.Priority,
		}
	}
	return rows
}

// --------------- brief format ---------------

func (o *StatusOptions) outputBrief(doc *prd.PRD) error {
	rows := buildRows(doc)

	// Header
	fmt.Fprintln(o.Out)
	fmt.Fprintf(o.Out, "  %s  %s\n",
		display.Render(display.BoldStyle, "Project:"), doc.Project)
	fmt.Fprintf(o.Out, "  %s %d/%d complete (%.0f%%)\n",
		display.Render(display.MutedStyle, "Progress:"),
		doc.ProgressSummary().Done,
		doc.ProgressSummary().Total,
		doc.ProgressSummary().Percent,
	)

	// Column header
	fmt.Fprintln(o.Out)
	header := fmt.Sprintf("  %-8s  %-30s  %-12s  %-9s  %-16s",
		"STORY", "TITLE", "STATUS", "COMMIT", "COMPLETED",
	)
	fmt.Fprintln(o.Out, display.Render(display.MutedStyle, header))

	// Separator
	sepLen := 8 + 30 + 12 + 9 + 16 + 12
	fmt.Fprintln(o.Out, display.Render(display.MutedStyle, strings.Repeat("─", sepLen+2)))

	for _, r := range rows {
		icon, _ := storyBriefStyle(r.Status)
		fmt.Fprintf(o.Out, "  %-8s  %-30s  %s  %-9s  %-16s\n",
			r.ID,
			display.Render(display.MutedStyle, truncateForBrief(r.Title, 30)),
			fmt.Sprintf("%-12s", icon+" "+r.Status),
			display.Render(display.MutedStyle, shortOrDash(r.Commit)),
			display.Render(display.MutedStyle, shortOrDash(r.Completed)),
		)
	}
	fmt.Fprintln(o.Out)
	return nil
}

func storyBriefStyle(status string) (string, string) {
	switch status {
	case "done":
		return display.Render(display.SuccessStyle, "✓"), "done"
	case "in-progress":
		return display.Render(display.StoryProgressStyle, "▶"), "in-progress"
	default:
		return display.Render(display.MutedStyle, "○"), "todo"
	}
}

// --------------- table format ---------------

func (o *StatusOptions) outputTable(doc *prd.PRD) error {
	rows := buildRows(doc)
	prog := doc.ProgressSummary()

	// Project header
	fmt.Fprintln(o.Out)
	fmt.Fprintf(o.Out, "  %s  %s\n",
		display.Render(display.BoldStyle, "Project:"), doc.Project)
	fmt.Fprintf(o.Out, "  %s %d/%d complete · %.0f%%   %s %d · %s %d · %s %d\n",
		display.Render(display.MutedStyle, "Progress:"),
		prog.Done, prog.Total, prog.Percent,
		display.Render(display.SuccessStyle, "done:"),
		prog.Done,
		display.Render(display.StoryProgressStyle, "in-progress:"),
		prog.InProgress,
		display.Render(display.StoryTodoStyle, "todo:"),
		prog.Todo,
	)
	fmt.Fprintln(o.Out)

	// Tabular body
	var buf strings.Builder
	w := tabwriter.NewWriter(&buf, 0, 0, 2, ' ', 0)

	// Header
	fmt.Fprintf(w, "  %s\t%s\t%s\t%s\t%s\t%s\n",
		display.Render(display.MutedStyle, "ID"),
		display.Render(display.MutedStyle, "TITLE"),
		display.Render(display.MutedStyle, "STATUS"),
		display.Render(display.MutedStyle, "PRIORITY"),
		display.Render(display.MutedStyle, "COMMIT"),
		display.Render(display.MutedStyle, "COMPLETED"),
	)
	fmt.Fprintf(w, "  %s\t%s\t%s\t%s\t%s\t%s\n",
		display.Render(display.MutedStyle, "──"),
		display.Render(display.MutedStyle, "─────"),
		display.Render(display.MutedStyle, "──────"),
		display.Render(display.MutedStyle, "────────"),
		display.Render(display.MutedStyle, "──────"),
		display.Render(display.MutedStyle, "─────────"),
	)

	for _, r := range rows {
		icon, _ := storyBriefStyle(r.Status)
		fmt.Fprintf(w, "  %s\t%s\t%s\t%s\t%s\t%s\n",
			r.ID,
			r.Title,
			icon+" "+r.Status,
			fmt.Sprintf("%.0f", r.Priority),
			shortOrDash(r.Commit),
			shortOrDash(r.Completed),
		)
	}
	w.Flush()
	fmt.Fprint(o.Out, buf.String())
	fmt.Fprintln(o.Out)
	return nil
}

// --------------- JSON format ---------------

func (o *StatusOptions) outputJSON(doc *prd.PRD) error {
	type storyStatus struct {
		ID                 string   `json:"id"`
		Title              string   `json:"title"`
		Description        string   `json:"description"`
		Status             string   `json:"status"`
		Priority           float64  `json:"priority"`
		AcceptanceCriteria []string `json:"acceptanceCriteria"`
		Commit             string   `json:"commit,omitempty"`
		Completed          string   `json:"completed,omitempty"`
	}

	type output struct {
		Project     string        `json:"project"`
		Description string        `json:"description"`
		Stories     []storyStatus `json:"stories"`
		Progress    prd.Progress  `json:"progress"`
	}

	out := output{
		Project:     doc.Project,
		Description: doc.Description,
		Progress:    doc.ProgressSummary(),
	}
	for _, s := range doc.UserStories {
		status := "todo"
		switch {
		case s.Passes:
			status = "done"
		case s.InProgress:
			status = "in-progress"
		}
		out.Stories = append(out.Stories, storyStatus{
			ID:                 s.ID,
			Title:              s.Title,
			Description:        s.Description,
			Status:             status,
			Priority:           s.Priority,
			AcceptanceCriteria: s.AcceptanceCriteria,
			Commit:             s.Commit,
			Completed:          s.Completed,
		})
	}

	data, err := json.MarshalIndent(out, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal output: %w", err)
	}

	fmt.Fprintln(o.Out, string(data))
	return nil
}

// --------------- YAML format ---------------

func (o *StatusOptions) outputYAML(doc *prd.PRD) error {
	type storyYAML struct {
		ID                 string   `yaml:"id"`
		Title              string   `yaml:"title"`
		Description        string   `yaml:"description"`
		Status             string   `yaml:"status"`
		Priority           float64  `yaml:"priority"`
		AcceptanceCriteria []string `yaml:"acceptanceCriteria"`
		Commit             string   `yaml:"commit,omitempty"`
		Completed          string   `yaml:"completed,omitempty"`
	}

	type output struct {
		Project     string       `yaml:"project"`
		Description string       `yaml:"description"`
		Stories     []storyYAML  `yaml:"stories"`
		Progress    prd.Progress `yaml:"progress"`
	}

	out := output{
		Project:     doc.Project,
		Description: doc.Description,
		Progress:    doc.ProgressSummary(),
	}
	for _, s := range doc.UserStories {
		status := "todo"
		switch {
		case s.Passes:
			status = "done"
		case s.InProgress:
			status = "in-progress"
		}
		out.Stories = append(out.Stories, storyYAML{
			ID:                 s.ID,
			Title:              s.Title,
			Description:        s.Description,
			Status:             status,
			Priority:           s.Priority,
			AcceptanceCriteria: s.AcceptanceCriteria,
			Commit:             s.Commit,
			Completed:          s.Completed,
		})
	}

	data, err := yaml.Marshal(out)
	if err != nil {
		return fmt.Errorf("marshal yaml: %w", err)
	}

	fmt.Fprint(o.Out, string(data))
	return nil
}

// --------------- tiny helpers ---------------

func shortOrDash(s string) string {
	if s == "" {
		return "─"
	}
	return s
}

func truncateForBrief(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return s[:max-1] + "…"
}
