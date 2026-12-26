// Package prd provides the `prd run` autonomous execution command and
// supporting MCP tools for PRD-driven development with AI coding assistants.
package prd

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/feizaonet/cobrax"
	"github.com/spf13/cobra"
	"k8s.io/cli-runtime/pkg/genericiooptions"

	cmdutil "code.feizaonet.com/ai/harness/internal/harness/cmd/util"
	"code.feizaonet.com/ai/harness/internal/harness/prd"
	"code.feizaonet.com/ai/harness/internal/harness/prd/display"
	"code.feizaonet.com/ai/harness/internal/harness/review"
	"code.feizaonet.com/ai/harness/internal/harness/tui"
	"github.com/onexstack/onexai/pkg/agentcli"
)

const agentCommand = "claude"

// DefaultRetryConfig is the default retry configuration for agent crashes.
var DefaultRetryConfig = RetryConfig{
	MaxRetries:  3,
	RetryDelays: []time.Duration{0, 5 * time.Second, 15 * time.Second},
	Enabled:     true,
}

// RetryConfig configures automatic retry behavior on agent crashes.
type RetryConfig struct {
	MaxRetries  int
	RetryDelays []time.Duration
	Enabled     bool
}

// usageStats captures token consumption and wall-clock duration for a single
// story iteration, parsed from the stream-json "result" event.
type usageStats struct {
	InputTokens  int // input_tokens + cache_read + cache_creation
	OutputTokens int
	DurationMS   int
}

// RunOptions holds flags for prd run.
type RunOptions struct {
	MaxIter      int
	NoRetry      bool
	Timeout      time.Duration
	MaxFixRounds int

	NoReview         bool   // --no-review: skip the convention review gate entirely
	ReviewTiming     string // --review-timing: at-end (default) | per-story
	MaxPatterns      int    // --max-patterns: max Codebase Patterns to inline (0 = unlimited)
	ConventionSource string // --convention-source: rag (default) | overview
	EnforceAllLevels bool   // --all-levels: 建议/参考 (recommended/reference) violations also block the review gate

	NewSession bool // --new-session: whether each story opens a new session (default true)

	TUI bool // --tui: render the bubbletea dashboard instead of plain stdout

	NoColor bool   // --no-color: strip ANSI even on a terminal
	LogFile string // --log-file: agent transcript path (default: <prd dir>/claude.log)

	raw *tui.LogView // raw subprocess transcript for the dashboard's Ctrl+O view (TUI only)

	genericiooptions.IOStreams
}

// Review timing modes for --review-timing.
const (
	reviewAtEnd        = "at-end"
	reviewPerStory     = "per-story"
	convSourceRAG      = "rag"
	convSourceOverview = "overview"
)

// NewCmdRun returns the "ai prd run" command.
func NewCmdRun(f cmdutil.Factory, ioStreams genericiooptions.IOStreams) *cobra.Command {
	o := &RunOptions{
		Timeout:          30 * time.Minute,
		MaxFixRounds:     3,
		ReviewTiming:     reviewAtEnd,
		MaxPatterns:      10,
		ConventionSource: convSourceRAG,
		NewSession:       true,
		IOStreams:        ioStreams,
	}

	cmd := &cobra.Command{
		Use:   "run <prd.md>",
		Short: "Run autonomous PRD execution loop",
		Long: `Run the autonomous PRD execution loop (Ralph Loop).

This command reads prd.md and spawns a Claude Code agent for each incomplete
user story. Execution workflow is tracked in progress.md — prd.md stays clean
as a product manager's document.

The loop includes:
  - Automatic story selection (priority order)
  - Per-iteration prompt building with story context + patterns
  - Streamed agent output, decoded by the shared local-agent runtime
  - Completion on the agent's own done signal
  - Crash retry with backoff (3 retries, 0s/5s/15s delays)
  - Per-iteration timeout (--timeout; 0 removes the bound)
  - Breakpoint resume via progress.md "## Active Story" workflow

Examples:
  # Run PRD to completion
  harness prd run ./prd.md

  # Run with max 10 iterations
  harness prd run ./prd.md --max-iter 10

  # Enforce all convention levels (recommended/reference violations also block)
  harness prd run ./prd.md --all-levels
`,
		Args: cobra.ExactArgs(1),
		Annotations: map[string]string{
			// Excluded from MCP: a long-running orchestrator that spawns its own
			// Claude Code agents and runs to completion — invoked from a tool call
			// it would block the client and nest agents. It is meant to be run by
			// a human from the CLI instead.
			cobrax.AnnotationMCPTool:         "false",
			cobrax.AnnotationTitle:           "PRD Autonomous Execution Loop",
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

	cmd.Flags().IntVarP(&o.MaxIter, "max-iter", "n", 0, "Max iterations (0 = auto based on story count)")
	cmd.Flags().BoolVar(&o.NoRetry, "no-retry", false, "Disable retry on agent crash")
	cmd.Flags().DurationVar(&o.Timeout, "timeout", 30*time.Minute, "Per-iteration timeout")
	cmd.Flags().IntVar(&o.MaxFixRounds, "max-fix-rounds", o.MaxFixRounds, "Max convention-review fix rounds per story (0 = disable auto-fix)")
	cmd.Flags().BoolVar(&o.NoReview, "no-review", false, "Skip the convention review gate (commit directly)")
	cmd.Flags().StringVar(&o.ReviewTiming, "review-timing", o.ReviewTiming, "When to run the convention review: at-end | per-story")
	cmd.Flags().IntVar(&o.MaxPatterns, "max-patterns", o.MaxPatterns, "Max Codebase Patterns to inline per prompt (0 = unlimited)")
	cmd.Flags().StringVar(&o.ConventionSource, "convention-source", o.ConventionSource, "How the implement agent loads conventions: rag | overview")
	cmd.Flags().BoolVar(&o.EnforceAllLevels, "all-levels", false, "Enforce all convention levels: recommended/reference violations also block the review gate")
	cmd.Flags().BoolVar(&o.NewSession, "new-session", true, "Start a fresh session (new context) for each story (default true; set --new-session=false to reuse the previous story's context)")
	cmd.Flags().StringVar(&o.LogFile, "log-file", "", "Path to the agent transcript log; relative paths resolve against the PRD directory (default: <prd dir>/claude.log)")
	cmd.Flags().Bool(flagTUI, false, flagTUIHelp)
	cmd.Flags().Bool(flagNoColor, false, flagNoColorHelp)

	return cmd
}

// Complete extracts args.
func (o *RunOptions) Complete(_ cmdutil.Factory, cmd *cobra.Command, _ []string) error {
	o.TUI, _ = cmd.Flags().GetBool(flagTUI)
	o.NoColor, _ = cmd.Flags().GetBool(flagNoColor)
	return nil
}

// Validate checks inputs.
func (o *RunOptions) Validate(_ *cobra.Command, _ []string) error {
	if o.ReviewTiming != reviewAtEnd && o.ReviewTiming != reviewPerStory {
		return fmt.Errorf("--review-timing must be one of: %s | %s", reviewAtEnd, reviewPerStory)
	}
	if o.ConventionSource != convSourceRAG && o.ConventionSource != convSourceOverview {
		return fmt.Errorf("--convention-source must be one of: %s | %s", convSourceRAG, convSourceOverview)
	}
	if o.MaxPatterns < 0 {
		return fmt.Errorf("--max-patterns must be >= 0")
	}
	return nil
}

// runSink is the output target for the Ralph Loop. The plain sink writes to the
// IOStreams; the TUI sink forwards to the dashboard model.
type runSink struct {
	out       func(line string)
	err       func(line string)
	current   func(storyID, title string)
	storyDone func(storyID string)
}

// tuiRunSink adapts the dashboard's send func to a runSink.
func tuiRunSink(send func(tui.DashboardMessage)) runSink {
	return runSink{
		out:       func(line string) { send(tui.DashboardMessage{Kind: "stream", Line: line}) },
		err:       func(line string) { send(tui.DashboardMessage{Kind: "stream", Line: line}) },
		current:   func(id, title string) { send(tui.DashboardMessage{Kind: "current", StoryID: id, Title: title}) },
		storyDone: func(id string) { send(tui.DashboardMessage{Kind: "storyDone", StoryID: id}) },
	}
}

// storyStatus returns the display status for a story.
func storyStatus(s prd.UserStory) string {
	switch {
	case s.Passes:
		return "done"
	case s.InProgress:
		return "in-progress"
	default:
		return "todo"
	}
}

// Run executes the Ralph Loop.
func (o *RunOptions) Run(args []string) error {
	prdPath := args[0]

	// Parse once up front so the dashboard can render an initial story board.
	doc, err := prd.ParseMarkdownPRD(prdPath)
	if err != nil {
		return fmt.Errorf("parse PRD: %w", err)
	}
	stories := make([]tui.Story, 0, len(doc.UserStories))
	for _, s := range doc.UserStories {
		stories = append(stories, tui.Story{ID: s.ID, Title: s.Title, Status: storyStatus(s)})
	}

	if o.TUI {
		o.raw = tui.NewLogView(5000)
		return tui.RunDashboard(stories, o.raw, func(ctx context.Context, send func(tui.DashboardMessage)) error {
			return o.runLoop(ctx, prdPath, tuiRunSink(send))
		})
	}

	// Plain scrollable stdout. On a terminal keep colour and soft-wrap long
	// lines to the terminal width (unless --no-color); piped output stays clean
	// (no ANSI, no wrap).
	if o.NoColor || !isTTY() {
		display.SetPlain(true)
	} else {
		display.SetPlain(false)
		display.SetWrapWidth(display.TerminalWidth())
	}
	return o.runPlain(prdPath)
}

// runPlain runs the loop with the signal handler installed and output written
// directly to the IOStreams (the pre-TUI behavior).
func (o *RunOptions) runPlain(prdPath string) error {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		<-sigCh
		fmt.Fprint(o.ErrOut, display.FormatStopping())
		cancel()
	}()

	sink := runSink{
		out:       func(line string) { fmt.Fprint(o.Out, line) },
		err:       func(line string) { fmt.Fprint(o.ErrOut, line) },
		current:   func(string, string) {},
		storyDone: func(string) {},
	}
	return o.runLoop(ctx, prdPath, sink)
}

// runLoop drives the autonomous Ralph Loop, writing all output through sink.
func (o *RunOptions) runLoop(ctx context.Context, prdPath string, sink runSink) error {
	progressPath := prd.ProgressPath(prdPath)

	// Determine max iterations
	maxIter := o.MaxIter
	if maxIter <= 0 {
		doc, err := prd.ParseMarkdownPRD(prdPath)
		if err != nil {
			return fmt.Errorf("parse PRD: %w", err)
		}
		remaining := 0
		for _, s := range doc.UserStories {
			if !s.Passes {
				remaining++
			}
		}
		maxIter = remaining + 5
		if maxIter < 5 {
			maxIter = 5
		}
	}

	retryCfg := DefaultRetryConfig
	if o.NoRetry {
		retryCfg.Enabled = false
	}

	// Open log file
	prdDir := filepath.Dir(prdPath)
	logPath := o.LogFile
	if logPath == "" {
		logPath = filepath.Join(prdDir, agentCommand+".log")
	} else if !filepath.IsAbs(logPath) {
		logPath = filepath.Join(prdDir, logPath)
	}
	logFile, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err == nil {
		// Tighten a log created by an older version; the transcript contains
		// prompt-derived content.
		_ = os.Chmod(logPath, 0o600)
	}
	if err != nil {
		return fmt.Errorf("open log file: %w", err)
	}
	defer logFile.Close()

	// Record the starting commit so at-end review can review the full run's
	// cumulative diff. Best-effort: an empty commit skips the at-end gate.
	var startCommit string
	if !o.NoReview && o.ReviewTiming == reviewAtEnd {
		startCommit, _ = review.HeadCommit(prdDir)
	}

	// sessionID records the Claude Code session reused within this run; it is
	// reused across stories only when --new-session=false (empty on the first
	// story → a fresh session, whose sid is captured for later rounds' --resume).
	var sessionID string

	for iteration := 1; iteration <= maxIter; iteration++ {
		select {
		case <-ctx.Done():
			sink.out(display.FormatStopped())
			sink.out(display.FormatTranscriptPath(logPath))
			return nil
		default:
		}

		doc, err := prd.ParseMarkdownPRD(prdPath)
		if err != nil {
			return fmt.Errorf("iteration %d: parse PRD: %w", iteration, err)
		}

		story := doc.NextStory()
		if story == nil {
			// All stories complete: run the at-end convention review gate once
			// over the full run's cumulative diff (when enabled).
			if !o.NoReview && o.ReviewTiming == reviewAtEnd && startCommit != "" {
				if err := o.reviewPRDAtEnd(ctx, prdDir, prdPath, startCommit, sink); err != nil {
					return err
				}
			}
			sink.out(display.FormatAllStoriesComplete(iteration - 1))
			if report, err := prd.GenerateReport(prdPath); err == nil {
				sink.out(display.FormatFinalReport(report))
			}
			sink.out(display.FormatTranscriptPath(logPath))
			return nil
		}

		// Mark in-progress
		if err := prd.SetStoryStatus(prdPath, story.ID, "in-progress"); err != nil {
			return fmt.Errorf("set in-progress: %w", err)
		}

		// Initialize workflow in progress.md for this story
		if err := prd.SetActiveStoryWorkflow(progressPath, story.ID, prd.WorkflowStepsForMode(o.ReviewTiming)); err != nil {
			return fmt.Errorf("set active story: %w", err)
		}

		// Build prompt with workflow from progress.md
		prompt := buildLoopPrompt(prdPath, story, o.ConventionSource, o.MaxPatterns, o.ReviewTiming)

		sink.out(display.FormatIterHeader(iteration, maxIter, story.ID, story.Title))
		sink.current(story.ID, story.Title)

		resumeFrom := ""
		if !o.NewSession && sessionID != "" {
			resumeFrom = sessionID
		}
		sid, usage, err := o.runIterationWithRetry(ctx, prdDir, prompt, retryCfg, logFile, resumeFrom, sink)
		if err != nil {
			if err == context.Canceled {
				sink.out(display.FormatStopResumeHint())
				return nil
			}
			sink.err(display.FormatError(fmt.Sprintf("Iteration %d failed: %v", iteration, err)))
			continue
		}
		if !o.NewSession && sid != "" {
			sessionID = sid
		}

		// Mandatory-convention (强制) review gate: commit + mark done are allowed
		// only after it passes. On failure the findings are fed back to the fixing
		// agent until it passes (see reviewDiffWithFix). With per-story timing the
		// review runs here immediately; with at-end timing it is deferred until all
		// stories are done and then reviewed together.
		if !o.NoReview && o.ReviewTiming == reviewPerStory {
			if err := o.reviewStoryWithFix(ctx, prdDir, prdPath, story, sink); err != nil {
				sink.err(display.FormatError(fmt.Sprintf("Story %s convention review failed: %v", story.ID, err)))
				continue
			}
		}

		// After the review passes, the main loop commits uniformly (guaranteeing
		// "commit only after review passes", i.e. 「review 通过才 commit」).
		if err := commitStory(prdDir, story); err != nil {
			return fmt.Errorf("commit story %s: %w", story.ID, err)
		}

		// Mark story done
		if err := prd.SetStoryStatus(prdPath, story.ID, "done"); err != nil {
			return fmt.Errorf("mark done: %w", err)
		}

		// Append progress entry
		progressContent := fmt.Sprintf("- Implemented %s\n- Story: %s - %s\n", story.ID, story.ID, story.Title)
		prd.AppendProgress(progressPath, time.Now().Format("2006-01-02"), story.ID, progressContent)

		sink.out(display.FormatStoryComplete(story.ID))
		sink.storyDone(story.ID)
		sink.out(display.FormatStoryStats(time.Duration(usage.DurationMS)*time.Millisecond, usage.InputTokens, usage.OutputTokens))
	}

	sink.out(display.FormatMaxIterReached(maxIter))
	sink.out(display.FormatTranscriptPath(logPath))
	return nil
}

// runIterationWithRetry wraps a single iteration with retry logic.
func (o *RunOptions) runIterationWithRetry(ctx context.Context, workDir, prompt string, retryCfg RetryConfig, logFile *os.File, resumeFrom string, sink runSink) (string, usageStats, error) {
	var lastErr error
	for attempt := 0; attempt <= retryCfg.MaxRetries; attempt++ {
		if attempt > 0 {
			if !retryCfg.Enabled {
				return "", usageStats{}, lastErr
			}
			delayIdx := attempt - 1
			if delayIdx >= len(retryCfg.RetryDelays) {
				delayIdx = len(retryCfg.RetryDelays) - 1
			}
			delay := retryCfg.RetryDelays[delayIdx]
			sink.out(display.FormatRetry(attempt, retryCfg.MaxRetries, delay.String()))
			select {
			case <-time.After(delay):
			case <-ctx.Done():
				return "", usageStats{}, ctx.Err()
			}
		}

		sid, usage, err := o.runIteration(ctx, workDir, prompt, logFile, resumeFrom, sink)
		if err == nil {
			return sid, usage, nil
		}
		if ctx.Err() != nil {
			return "", usageStats{}, ctx.Err()
		}
		lastErr = err
	}
	return "", usageStats{}, fmt.Errorf("max retries (%d) exceeded: %w", retryCfg.MaxRetries, lastErr)
}

// runIteration spawns the agent and processes output. It returns the captured
// session_id (from the stream-json init event) so callers can resume it later,
// plus the token/duration usage reported in the stream-json result event.
//
// The process, the stream and its parsing belong to pkg/agentcli; what
// stays here is what is specific to this pipeline: the transcript, the rendered
// event stream, and the completion contract with the agent.
func (o *RunOptions) runIteration(ctx context.Context, workDir, prompt string, logFile *os.File, resumeFrom string, sink runSink) (string, usageStats, error) {
	transcript := func(line string) {
		logFile.WriteString(line + "\n")
		if o.raw != nil {
			o.raw.Append(line)
		}
	}

	// --timeout 0 means no bound, the way it does for --max-iter, and the runtime
	// spells "no bound" as a negative timeout.
	timeout := o.Timeout
	if timeout == 0 {
		timeout = -1
	}

	runner, err := agentcli.New(agentcli.Options{
		WorkDir: workDir,
		Resume:  resumeFrom,
		// Stated rather than inherited: this pipeline is unattended, with nobody
		// to answer a permission prompt, and the shared runtime's default is the
		// interactive one.
		PermissionMode: agentcli.PermissionSkip,
		Timeout:        timeout,
		OnLine:         transcript,
		// stderr reaches the transcript the way it always has — one "[stderr] ..."
		// line at a time, as it is produced — rather than arriving in a lump at
		// the end.
		Stderr: &lineWriter{emit: func(line string) {
			transcript("[stderr] " + line)
			// The stderr text is also what the tail of a failure message is made
			// of, so it goes into the raw pane the same way stdout does.
			if o.raw != nil {
				o.raw.Append("[stderr] " + line)
			}
		}},
	})
	if err != nil {
		return "", usageStats{}, err
	}
	defer runner.Close()

	events := make(chan agentcli.Event, 64)
	drained := make(chan struct{})

	// The events are drained in a goroutine because the runner blocks until the
	// process ends and the caller owns the channel. The completion claim is
	// recorded here, from the assistant's own text, rather than by searching the
	// raw JSON: the prompt itself contains the marker, so a substring match over
	// every line also fires on a tool result that echoed it back.
	var (
		mu      sync.Mutex
		claimed bool
	)
	go func() {
		defer close(drained)
		for ev := range events {
			if claimsCompletion(ev) {
				mu.Lock()
				claimed = true
				mu.Unlock()
			}
			// The completion marker is a signal, not prose: it is dropped rather
			// than shown.
			if line := display.RenderEvent(ev, completionMarker); line != "" {
				sink.out(line)
			}
		}
	}()

	res, runErr := runner.Run(ctx, prompt, events)
	<-drained

	mu.Lock()
	done := claimed
	mu.Unlock()

	usage := usageStats{
		InputTokens:  res.Usage.Input(),
		OutputTokens: res.Usage.OutputTokens,
		DurationMS:   res.DurationMS,
	}

	if ctx.Err() != nil {
		return "", usageStats{}, ctx.Err()
	}
	if !done {
		if runErr != nil {
			return "", usageStats{}, fmt.Errorf("agent exited with error: %w", runErr)
		}
		return "", usageStats{}, fmt.Errorf("agent completed without %s marker", completionMarker)
	}
	// The claim is what decides success, so a non-zero exit after it — the agent
	// exiting as its own last tool ran, say — is not a failed story.
	return res.SessionID, usage, nil
}

// completionMarker is the agent's own claim that the story is done. It is a
// contract with the agent, stated in the prompt (see buildLoopPrompt), not a
// stream format: the structured "result" event says the turn ended, and only
// the agent can say the work finished.
const completionMarker = "<harness-done/>"

// claimsCompletion reports whether the agent said the story is done: the marker
// in its own text, or in the final answer the runtime reconstructed from it.
func claimsCompletion(ev agentcli.Event) bool {
	if strings.Contains(ev.Result, completionMarker) {
		return true
	}
	for _, b := range ev.Blocks() {
		if b.Type == "text" && strings.Contains(b.Text, completionMarker) {
			return true
		}
	}
	return false
}

// lineWriter turns a byte stream into whole lines for the transcript, so stderr
// reaches it the way it always has: one line at a time, as it is produced.
type lineWriter struct {
	emit func(string)

	mu   sync.Mutex
	part []byte
}

func (w *lineWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()

	w.part = append(w.part, p...)
	for {
		i := bytes.IndexByte(w.part, '\n')
		if i < 0 {
			break
		}
		w.emit(strings.TrimSuffix(string(w.part[:i]), "\r"))
		w.part = append(w.part[:0], w.part[i+1:]...)
	}
	return len(p), nil
}

// buildLoopPrompt builds the agent prompt for a single story iteration.
func buildLoopPrompt(prdPath string, story *prd.UserStory, conventionSource string, maxPatterns int, reviewTiming string) string {
	var b strings.Builder

	// Serialize only the story fields an implement agent needs — omit the
	// machine-state fields (passes/inProgress/commit/completed) to trim tokens.
	storyJSON, _ := json.MarshalIndent(struct {
		ID                 string   `json:"id"`
		Title              string   `json:"title"`
		Description        string   `json:"description"`
		AcceptanceCriteria []string `json:"acceptanceCriteria"`
		Priority           float64  `json:"priority"`
	}{
		ID:                 story.ID,
		Title:              story.Title,
		Description:        story.Description,
		AcceptanceCriteria: story.AcceptanceCriteria,
		Priority:           story.Priority,
	}, "", "  ")

	progressPath := prd.ProgressPath(prdPath)
	patterns, _ := prd.GetPatterns(progressPath)
	patterns = headStrings(patterns, maxPatterns)

	b.WriteString(fmt.Sprintf(`## Your Task: Implement a User Story

### IMPORTANT: When the story is COMPLETE and all checks pass, output "<harness-done/>" on a line by itself.

### Current Story
%s
`, string(storyJSON)))

	// Include workflow state from progress.md
	if awf, err := prd.ReadActiveStoryWorkflow(progressPath); err == nil && awf != nil {
		b.WriteString("\n### Workflow Progress\n")
		currentStep := 0
		for _, step := range awf.Steps {
			mark := "[ ]"
			if step.Done {
				mark = "[x]"
			} else if currentStep == 0 {
				currentStep = step.Num
			}
			b.WriteString(fmt.Sprintf("%s %d. %s\n", mark, step.Num, step.Desc))
		}
		if currentStep > 0 {
			b.WriteString(fmt.Sprintf("\n**Next step: %d** — Use `harness prd step <prd.md> --done %d` to mark progress\n", currentStep, currentStep))
		}
	}

	if len(patterns) > 0 {
		b.WriteString("\n### Codebase Patterns (from previous work)\n")
		for _, p := range patterns {
			b.WriteString(fmt.Sprintf("- %s\n", p))
		}
	}

	b.WriteString(buildConventionsBlock(conventionSource))

	var step1 string
	if conventionSource == convSourceOverview {
		step1 = "Call `harness convention overview` → read all applicable 强制 conventions"
	} else {
		step1 = "Call `harness rag \"<query describing this task>\"` → follow the retrieved 强制 conventions"
	}

	var instruction7 string
	if reviewTiming == reviewAtEnd {
		instruction7 = `DO NOT commit, DO NOT run "harness prd review", and DO NOT mark the story done.
   Mode: --review-timing=at-end — the orchestrator will run a single convention
   review across ALL stories after the PRD is complete. Self-check your code
   against the onex conventions now to avoid that final review rejection.`
	} else {
		instruction7 = `DO NOT commit, DO NOT run "harness prd review", and DO NOT mark the story done.
   A separate convention-review gate runs after you finish; the orchestrator
   commits only after that review passes. Self-check your code against the onex
   conventions now to avoid review rejection.`
	}

	b.WriteString(fmt.Sprintf(`
### Instructions
1. %s
2. Mark reading done: `+"`harness prd step %s --done 1`"+`
3. Implement the story — ONE STORY PER ITERATION
4. Mark progress as you go:
   - Step 2: `+"`harness prd step %s --done 2`"+`
   - Step 3: `+"`harness prd step %s --done 3`"+`
   - Step 4: `+"`harness prd step %s --done 4`"+`
5. Run quality checks:
   - go build ./...
   - go vet ./...
   - go test ./...
6. When ALL checks pass AND acceptance criteria are met, output "<harness-done/>".
7. %s
8. NEVER output <harness-done/> unless ALL criteria are met

### PROGRESS.md
Located at: %s
After completion, progress will be recorded automatically.
`, step1, prdPath, prdPath, prdPath, prdPath, instruction7, progressPath))

	return b.String()
}

// buildConventionsBlock returns the "OneX Conventions" preamble for the
// implement agent. rag mode instructs targeted retrieval; overview mode keeps
// the original "read overview then every 强制 (mandatory) convention" flow.
func buildConventionsBlock(conventionSource string) string {
	if conventionSource == convSourceOverview {
		return `### OneX Conventions (MUST READ FIRST)

Before writing any code, you MUST understand the OneX development
conventions. The single entry point is:

    harness convention overview

This returns ALL conventions with their levels:
  强制 (Mandatory) — must be followed
  建议 (Recommended) — follow with rare exceptions
  参考 (Reference)   — adopt as appropriate

Use the overview to identify and read every 强制 convention that
applies to this task before you begin implementing.

`
	}

	return `### OneX Conventions (MUST READ FIRST)

Retrieve the OneX conventions that apply to this task with semantic search:

    harness rag "<query describing this task's relevant domain>"

Follow the 强制 (Mandatory) rules in the returned snippets. If a snippet is
too short or you need the full rule text, fetch it with ` + "`harness convention <name>`" + `.

`
}

// reviewStoryWithFix runs the per-story convention-review gate for a completed
// story (review-timing=per-story). It reviews the working-tree diff relative to
// HEAD and, on failure, feeds findings back to a fix agent, up to MaxFixRounds
// times. It returns nil only when the review passes.
func (o *RunOptions) reviewStoryWithFix(ctx context.Context, workDir, prdPath string, story *prd.UserStory, sink runSink) error {
	return o.reviewDiffWithFix(ctx, workDir, prdPath, story.ID, story.ID+" — "+story.Title, "HEAD", sink)
}

// reviewPRDAtEnd runs the at-end convention-review gate over the full run's
// cumulative diff (startCommit..working-tree), then commits any fix-generated
// changes. It returns an error when the review still fails after MaxFixRounds.
func (o *RunOptions) reviewPRDAtEnd(ctx context.Context, workDir, prdPath, startCommit string, sink runSink) error {
	if err := o.reviewDiffWithFix(ctx, workDir, prdPath, "ALL", "ALL", startCommit, sink); err != nil {
		return err
	}
	// Commit any fix-generated changes left in the working tree.
	return commitAll(workDir, "chore: address PRD convention review findings")
}

// reviewDiffWithFix runs the shared review-and-fix loop from the review engine,
// preserving the empty-diff short-circuit and review.md persistence. storyID is
// used for the review result and review.md persistence; storyRef is the display
// label in the fix prompt; baseRef is the git ref the diff is computed against.
func (o *RunOptions) reviewDiffWithFix(ctx context.Context, workDir, prdPath, storyID, storyRef, baseRef string, sink runSink) error {
	// Preserve the original behavior: a clean working tree skips the review gate
	// entirely (no review.md entry, no agent spawn).
	if diff, err := review.DiffFrom(workDir, baseRef); err != nil {
		return fmt.Errorf("read git diff: %w", err)
	} else if strings.TrimSpace(diff) == "" { // harness:ignore code-quality-r04: whitespace-only diff is empty
		return nil
	}

	result, err := review.RunAndFix(ctx, workDir, review.Options{
		StoryID:          storyID,
		StoryRef:         storyRef,
		Scope:            review.ScopeDiff,
		BaseRef:          baseRef,
		MaxFixRounds:     o.MaxFixRounds,
		AllLevels:        true,               // report all three levels
		EnforceAllLevels: o.EnforceAllLevels, // --all-levels: 建议/参考 (recommended/reference) violations also block
		Raw:              o.raw,
	}, func(round, max int, findings []review.ReviewFinding) {
		sink.out(fmt.Sprintf("  Review found %d violation(s); feeding back to fix agent (round %d/%d)\n", len(findings), round, max))
	})
	if err != nil {
		return err
	}
	return prd.SaveReviewResult(prdPath, storyID, result)
}

// commitStory stages and commits the completed story's changes.
func commitStory(workDir string, story *prd.UserStory) error {
	return commitAll(workDir, fmt.Sprintf("feat: %s - %s", story.ID, story.Title))
}

// commitAll stages all changes and commits them with the given message. It is a
// no-op when the working tree has no staged changes.
func commitAll(workDir, message string) error {
	add := exec.Command("git", "add", "-A")
	add.Dir = workDir
	if out, err := add.CombinedOutput(); err != nil {
		return fmt.Errorf("git add: %w: %s", err, out)
	}

	// Skip the commit when nothing is staged.
	check := exec.Command("git", "diff", "--cached", "--quiet")
	check.Dir = workDir
	if err := check.Run(); err == nil {
		return nil
	}

	commit := exec.Command("git", "commit", "-m", message)
	commit.Dir = workDir
	if out, err := commit.CombinedOutput(); err != nil {
		return fmt.Errorf("git commit: %w: %s", err, out)
	}
	return nil
}

// headStrings returns the first n elements of s (n <= 0 returns s unchanged).
// AppendPattern inserts new patterns at the head of the section, so the first
// n entries are the most recent ones.
func headStrings(s []string, n int) []string {
	if n <= 0 || len(s) <= n {
		return s
	}
	return s[:n]
}
