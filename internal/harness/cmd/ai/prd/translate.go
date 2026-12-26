package prd

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/feizaonet/cobrax"
	"github.com/spf13/cobra"
	"k8s.io/cli-runtime/pkg/genericiooptions"

	cmdutil "code.feizaonet.com/ai/harness/internal/harness/cmd/util"
	"code.feizaonet.com/ai/harness/internal/harness/review"
	"code.feizaonet.com/ai/harness/internal/harness/tui"
)

const translateLong = `Translate a natural-language description into a PRD markdown file.

This tool uses a Claude Code agent to convert a plain-text product request
(e.g. "请帮我删除 slog 包的调用") into a prd.md file that conforms to the OneX
PRD Story format: a project heading, an introduction, and one or more user
stories (US-XXX) with status, priority, description, and acceptance criteria.

Input may be supplied either as a positional argument (the description text)
or via --input pointing at a text file — but not both.

Examples:
  # Translate an inline description to stdout
  harness prd translate "请帮我删除 slog 包的调用"

  # Translate a text file and write to a prd.md (creating parent dirs)
  harness prd translate -i ./requirements.txt -o ./prd.md

  # Translate and print to stdout
  harness prd translate -i ./requirements.txt
`

// TranslateOptions holds all flags and runtime state for the "translate" command.
type TranslateOptions struct {
	Input  string // -i/--input: natural-language text file
	Output string // -o/--output: destination prd.md (empty = stdout)
	TUI    bool   // inherited --tui

	text string // resolved natural-language text (positional arg or file content)

	genericiooptions.IOStreams
}

// NewCmdTranslate returns the "ai prd translate" command.
func NewCmdTranslate(f cmdutil.Factory, ioStreams genericiooptions.IOStreams) *cobra.Command {
	o := &TranslateOptions{
		IOStreams: ioStreams,
	}

	cmd := &cobra.Command{
		Use:   "translate [DESCRIPTION]",
		Short: "Translate a natural-language description into a PRD md",
		Long:  translateLong,
		Args:  cobra.MaximumNArgs(1),
		Annotations: map[string]string{
			cobrax.AnnotationTitle:           "PRD From Natural Language",
			cobrax.AnnotationArgPrefix + "0": "Natural-language description of the feature(s) to build.",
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

	cmd.Flags().StringVarP(&o.Input, "input", "i", "",
		"Read the natural-language description from this text file")
	cmd.Flags().StringVarP(&o.Output, "output", "o", "",
		"Write the generated prd.md to this path (parent dirs are created). Empty prints to stdout.")
	cmd.Flags().Bool(flagTUI, false, flagTUIHelp)

	return cmd
}

// Complete resolves the natural-language text from the positional arg or file.
func (o *TranslateOptions) Complete(_ cmdutil.Factory, cmd *cobra.Command, args []string) error {
	if len(args) == 1 {
		o.text = strings.TrimSpace(args[0])
	}
	o.TUI, _ = cmd.Flags().GetBool(flagTUI)
	return nil
}

// Validate enforces that the positional description and --input are mutually
// exclusive, and that at least one is provided.
func (o *TranslateOptions) Validate(_ *cobra.Command, args []string) error {
	// harness:ignore code-quality-r04: a blank positional argument counts as absent
	hasArg := len(args) == 1 && strings.TrimSpace(args[0]) != ""
	hasInput := o.Input != ""

	if hasArg && hasInput {
		return fmt.Errorf("provide either the DESCRIPTION argument or --input, not both")
	}
	if !hasArg && !hasInput {
		return fmt.Errorf("provide a DESCRIPTION argument or --input file")
	}
	return nil
}

// Run translates the natural-language description into a PRD markdown via a
// Claude Code agent, then writes the result to --output (or stdout).
func (o *TranslateOptions) Run(_ []string) error {
	// Read from the file when --input was given.
	if o.Input != "" {
		data, err := os.ReadFile(o.Input)
		if err != nil {
			return fmt.Errorf("read input file: %w", err)
		}
		o.text = strings.TrimSpace(string(data))
	}
	if o.text == "" {
		return fmt.Errorf("description is empty")
	}

	// Resolve the output directory up front and ensure it exists. This gives the
	// agent a valid working directory (its cmd.Dir must exist) and makes relative
	// --output paths land where the user expects. Empty --output prints to stdout.
	workDir := "."
	if o.Output != "" {
		dir := filepath.Dir(o.Output)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("create output directory: %w", err)
		}
		workDir = dir
	}

	md, err := o.translate(workDir)
	if err != nil {
		return fmt.Errorf("translate: %w", err)
	}

	if o.Output == "" {
		fmt.Fprint(o.Out, md)
		return nil
	}

	// os.WriteFile truncates and overwrites any existing file at --output.
	if err := os.WriteFile(o.Output, []byte(md), 0o644); err != nil {
		return fmt.Errorf("write prd file: %w", err)
	}
	fmt.Fprintf(o.Out, "PRD written to %s\n", o.Output)
	return nil
}

// translate runs the agent, showing a spinner on interactive terminals and
// running silently otherwise.
func (o *TranslateOptions) translate(workDir string) (string, error) {
	if !o.TUI {
		return translateToPRD(context.Background(), workDir, o.text, nil)
	}

	raw := tui.NewLogView(5000)
	var md string
	err := tui.RunStepsWithRaw("harness prd translate", raw, func(ctx context.Context, step func(string)) (string, error) {
		step("Translating description → PRD")
		var runErr error
		md, runErr = translateToPRD(ctx, workDir, o.text, raw)
		if runErr != nil {
			return "", runErr
		}
		return "Done — PRD generated", nil
	})
	return md, err
}

// translateToPRD runs a Claude Code agent that converts the description into a
// OneX PRD markdown document and returns the final text. When raw is non-nil,
// the agent runs in stream-json mode and its full transcript is appended to the
// LogView for the Ctrl+O overlay.
func translateToPRD(ctx context.Context, workDir, description string, raw *tui.LogView) (string, error) {
	prompt := buildTranslatePrompt(description)

	if raw == nil {
		out, err := review.RunAgent(ctx, workDir, prompt)
		if err != nil {
			return "", err
		}
		return strings.TrimSpace(out), nil
	}

	out, err := review.RunAgentStream(ctx, workDir, prompt, func(line string) {
		raw.Append(line)
	})
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(out), nil
}

// buildTranslatePrompt builds the self-contained prompt that instructs the agent
// to emit a PRD markdown document conforming to the OneX PRD Story format.
func buildTranslatePrompt(description string) string {
	var b strings.Builder
	b.WriteString(`## Your Task: Translate a description into a PRD

You are a product requirements specialist. Convert the natural-language
description below into a PRD markdown document that strictly follows the OneX
PRD Story format.

### Required Format

# PRD: <Project Name>

## Introduction
<A short overview of the project and the problem it solves.>

### US-001: <Story Title>
**Status:** todo
**Priority:** <n>
**Description:** As a <role>, I want <feature> so that <benefit>.

**Acceptance Criteria:**
- [ ] Criterion 1
- [ ] Criterion 2

### Rules
1. Output ONLY the PRD markdown — no preamble, no code fences, no commentary.
2. Use zero-padded story IDs (US-001, US-002, ...).
3. Split the request into multiple stories when it has distinct concerns.
4. Every story must have at least one acceptance criterion.
5. Priority is an integer; lower numbers mean higher priority (1 = highest).
6. Write **Status:** todo for every story.

### Natural-Language Description
`)
	b.WriteString(description)
	b.WriteString("\n")
	return b.String()
}
