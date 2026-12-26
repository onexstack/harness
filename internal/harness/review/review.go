// Package review provides the single onex convention review engine. Every
// review surface — `harness review`, `harness prd review`, and the `prd run`
// review gate — routes through Run so the convention pruning, prompt, agent
// spawn, and result contract never diverge across entry points.
package review

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os/exec"
	"strings"

	"code.feizaonet.com/ai/harness/internal/harness/cmd/convention"
	"github.com/onexstack/onexai/pkg/agentcli"
)

// agentCommand is the Claude Code binary used to spawn reviewer agents.
const agentCommand = "claude"

// reviewMarkerOpen and reviewMarkerClose wrap the JSON emitted by the review
// agent so ParseReviewResult can extract it from surrounding chat text.
const (
	reviewMarkerOpen  = "<harness-review>"
	reviewMarkerClose = "</harness-review>"
)

// ReviewFindingLevel is the convention level a finding violates.
type ReviewFindingLevel string

const (
	// ReviewLevelMandatory marks a 强制 (Mandatory) convention violation.
	ReviewLevelMandatory ReviewFindingLevel = "mandatory"
	// ReviewLevelRecommended marks a 建议 (Recommended) convention violation.
	ReviewLevelRecommended ReviewFindingLevel = "recommended"
	// ReviewLevelReference marks a 参考 (Reference) convention violation.
	ReviewLevelReference ReviewFindingLevel = "reference"
)

// ReviewFinding is a single convention violation discovered during review.
type ReviewFinding struct {
	// Level is the convention level: mandatory / recommended / reference.
	Level string `json:"level"`
	// Convention is the convention subcommand (e.g. "logging", "slog", "rest-api").
	Convention string `json:"convention"`
	// Rule is the specific rule text from the convention document.
	Rule string `json:"rule"`
	// File is the offending file path (relative to the project root).
	File string `json:"file,omitempty"`
	// Line is the 1-based line number, or 0 when file-wide.
	Line int `json:"line,omitempty"`
	// Message describes the violation and how to fix it.
	Message string `json:"message"`
}

// ReviewResult is the structured outcome of a onex convention review.
type ReviewResult struct {
	// Pass is true when no finding blocks completion. A mandatory (强制)
	// finding always blocks; with Options.EnforceAllLevels, recommended (建议)
	// and reference (参考) findings block too.
	Pass bool `json:"pass"`
	// Story is the story ID under review, when applicable.
	Story string `json:"story,omitempty"`
	// Findings lists every convention violation discovered, if any.
	Findings []ReviewFinding `json:"findings"`
}

// Scope selects what the reviewer inspects.
type Scope int

const (
	// ScopeDiff reviews only the files changed by the diff, reading each file's
	// full content rather than the diff hunks.
	ScopeDiff Scope = iota
	// ScopeRepo reviews the entire repository.
	ScopeRepo
)

// Phase identifies a stage of a review run, for progress reporting.
type Phase int

const (
	// PhaseResolving marks the moment the review target is resolved: the
	// changed-file list and pruned convention catalog are known.
	PhaseResolving Phase = iota
	// PhaseReviewing marks an in-flight review agent run.
	PhaseReviewing
	// PhaseFixing marks an in-flight fix agent run.
	PhaseFixing
	// PhaseDone marks the end of a review run.
	PhaseDone
)

// ProgressEvent is a single progress update emitted during a review run.
type ProgressEvent struct {
	// Phase is the stage this event describes.
	Phase Phase
	// Round is the 1-based fix-loop round, or 0 when review-only.
	Round int
	// MaxRounds is the configured MaxFixRounds, or 0 when review-only.
	MaxRounds int
	// Files is the changed-file count (PhaseResolving).
	Files int
	// Conventions is the pruned convention count (PhaseResolving).
	Conventions int
	// Findings is the violation count fed to a fix agent (PhaseFixing).
	Findings int
	// Pass is the final review outcome (PhaseDone).
	Pass bool
}

// ProgressFunc receives progress events as a review run proceeds. It may be
// called from the review goroutine and must be safe for cross-goroutine use
// (e.g. forwarding to a bubbletea Program via Send). A nil ProgressFunc
// disables progress reporting entirely.
type ProgressFunc func(ProgressEvent)

// StepLabel returns a human-readable label for the event's phase, suitable for
// a step-list progress display. PhaseDone returns "" — the caller derives the
// final outcome from the returned result instead, so the outcome line never
// races the completion message.
func (e ProgressEvent) StepLabel() string {
	switch e.Phase {
	case PhaseResolving:
		return fmt.Sprintf("Analyzing changes — %d files · %d conventions", e.Files, e.Conventions)
	case PhaseReviewing:
		if e.Round == 0 {
			return "Reviewing code"
		}
		return fmt.Sprintf("Reviewing code (round %d/%d)", e.Round, e.MaxRounds)
	case PhaseFixing:
		return fmt.Sprintf("Fixing %d finding(s) (round %d/%d)", e.Findings, e.Round, e.MaxRounds)
	default:
		return ""
	}
}

// CountMandatory returns the number of mandatory (强制) findings in a result.
func CountMandatory(findings []ReviewFinding) int {
	n := 0
	for _, f := range findings {
		if f.Level == string(ReviewLevelMandatory) {
			n++
		}
	}
	return n
}

// emit delivers evt to p, ignoring a nil receiver.
func emit(p ProgressFunc, evt ProgressEvent) {
	if p != nil {
		p(evt)
	}
}

// Options configures a review run.
type Options struct {
	// StoryID labels the review target; empty means "whole target".
	StoryID string
	// StoryRef is the display label used in the fix prompt (e.g. "US-001 — Title").
	// Empty falls back to StoryID; both empty omits the Story section.
	StoryRef string
	// Scope selects the reviewer's target (ScopeDiff by default).
	Scope Scope
	// Diff is the raw git diff; used only in ScopeDiff to derive the changed-file
	// list. Ignored in ScopeRepo. RunAndFix ignores it and recomputes the diff
	// from BaseRef before each round.
	Diff string
	// Paths restricts the review to these directories (positional args). Empty
	// means the whole target. In ScopeDiff, changed files are filtered to those
	// under any of these paths; in ScopeRepo, only files under these paths are
	// reviewed.
	Paths []string
	// BaseRef is the git ref the diff is computed against when RunAndFix needs to
	// recompute the diff after a fix round. Empty means HEAD.
	BaseRef string
	// MaxFixRounds is the maximum number of auto-fix rounds RunAndFix performs
	// (0 = review only, no fix). A review still failing after MaxFixRounds rounds
	// is returned as an error.
	MaxFixRounds int
	// AllLevels, when true, makes the reviewer report findings at every
	// convention level (mandatory, recommended, reference). When false (the
	// default), only mandatory (强制) findings are reported so the review stays
	// focused on blocking violations.
	AllLevels bool
	// EnforceAllLevels, when true, treats recommended (建议) and reference (参考)
	// findings as blocking alongside mandatory (强制). It implies AllLevels
	// reporting (BuildPrompt derives reportAll = AllLevels || EnforceAllLevels).
	EnforceAllLevels bool
	// Progress, when non-nil, receives phase events as the run proceeds so
	// interactive callers can surface a step/spinner display. Non-interactive
	// callers leave it nil and get no progress reporting.
	Progress ProgressFunc
	// Raw, when non-nil, receives each agent's raw stdout (CombinedOutput)
	// verbatim so interactive callers can surface the transcript (e.g. a Ctrl+O
	// log view). A nil Raw is a no-op.
	Raw io.Writer
}

// Run executes the convention review described by opts and returns the
// structured verdict. It owns the single source of truth for scope handling,
// convention pruning, prompt building, agent spawning, and result parsing.
func Run(ctx context.Context, workDir string, opts Options) (*ReviewResult, error) {
	changed, conventions := resolveTarget(opts)

	// ScopeDiff with nothing changed short-circuits without spawning an agent.
	if opts.Scope == ScopeDiff && len(changed) == 0 {
		emit(opts.Progress, ProgressEvent{Phase: PhaseResolving, Files: 0, Conventions: len(conventions)})
		emit(opts.Progress, ProgressEvent{Phase: PhaseDone, Pass: true})
		return &ReviewResult{Pass: true, Story: opts.StoryID}, nil
	}

	emit(opts.Progress, ProgressEvent{Phase: PhaseResolving, Files: len(changed), Conventions: len(conventions)})
	emit(opts.Progress, ProgressEvent{Phase: PhaseReviewing})

	prompt := BuildPrompt(opts, changed, conventions)
	output, err := runAgent(ctx, workDir, prompt, opts.Raw)
	if err != nil {
		return nil, fmt.Errorf("review agent: %w", err)
	}

	result, err := ParseReviewResult(output, opts.EnforceAllLevels)
	if err != nil {
		return nil, err
	}
	result.Story = opts.StoryID
	emit(opts.Progress, ProgressEvent{Phase: PhaseDone, Pass: result.Pass})
	return result, nil
}

// DefaultFixRounds is the number of auto-fix rounds `harness review --fix`
// performs before giving up, matching `prd run --max-fix-rounds` default.
const DefaultFixRounds = 3

// FixRoundFunc is invoked before each fix round so callers can surface progress.
type FixRoundFunc func(round, max int, findings []ReviewFinding)

// RunAndFix reviews the target and, when it fails and MaxFixRounds > 0, feeds the
// findings back to a fix agent and re-reviews, up to MaxFixRounds times. It owns
// the whole review-and-fix loop so every fixing surface (`harness review --fix`,
// the `prd run` gate) fixes code with the exact same rules.
//
// For ScopeDiff the diff is (re)computed from BaseRef (empty = HEAD) before each
// round, so fixes made by a previous round are included in the next review. On
// success it returns the final passing result; when the review still fails after
// the allowed rounds it returns the last failing result plus an error.
func RunAndFix(ctx context.Context, workDir string, opts Options, onRound FixRoundFunc) (*ReviewResult, error) {
	// Capture the progress hook, then nil it on the Options handed to Run so the
	// nested Run calls do not emit their own per-round events — RunAndFix owns
	// the round/phase emission for the whole loop.
	progress := opts.Progress
	opts.Progress = nil

	for round := 0; ; round++ {
		if opts.Scope == ScopeDiff {
			diff, err := diffFor(workDir, opts.BaseRef, opts.Paths...)
			if err != nil {
				return nil, err
			}
			opts.Diff = diff
		}

		emit(progress, ProgressEvent{Phase: PhaseReviewing, Round: round + 1, MaxRounds: opts.MaxFixRounds})

		result, err := Run(ctx, workDir, opts)
		if err != nil {
			return nil, err
		}
		if result.Pass {
			emit(progress, ProgressEvent{Phase: PhaseDone, Pass: true, Round: round + 1, MaxRounds: opts.MaxFixRounds})
			return result, nil
		}

		// Review failed; if out of fix rounds, surface the remaining findings.
		if round >= opts.MaxFixRounds {
			emit(progress, ProgressEvent{Phase: PhaseDone, Pass: false, Round: round + 1, MaxRounds: opts.MaxFixRounds})
			return result, fmt.Errorf("review still failing after %d fix round(s): %d finding(s)", round, len(result.Findings))
		}

		if onRound != nil {
			onRound(round+1, opts.MaxFixRounds, result.Findings)
		}
		emit(progress, ProgressEvent{Phase: PhaseFixing, Round: round + 1, MaxRounds: opts.MaxFixRounds, Findings: len(result.Findings)})

		ref := opts.StoryRef
		if ref == "" {
			ref = opts.StoryID
		}
		if _, err := runAgent(ctx, workDir, BuildFixPrompt(ref, result.Findings), opts.Raw); err != nil {
			return nil, fmt.Errorf("fix agent: %w", err)
		}
	}
}

// diffFor returns the working-tree diff against baseRef (empty = HEAD),
// optionally restricted to paths (git resolves them relative to workDir).
func diffFor(workDir, baseRef string, paths ...string) (string, error) {
	if baseRef == "" {
		return Diff(workDir, paths...)
	}
	return DiffFrom(workDir, baseRef, paths...)
}

// BuildFixPrompt builds the agent prompt that asks for fixes to specific review
// findings, before the review gate is re-run. storyRef labels the target for the
// fix agent; empty omits the Story section.
func BuildFixPrompt(storyRef string, findings []ReviewFinding) string {
	var b strings.Builder
	b.WriteString("## Your Task: Fix onex convention review findings\n\n")
	b.WriteString("The convention review found the following violations. Fix every finding,\n")
	b.WriteString("then output \"<harness-done/>\" on a line by itself.\n\n")

	if storyRef != "" {
		fmt.Fprintf(&b, "### Story\n%s\n\n", storyRef)
	}

	b.WriteString("### Findings to fix\n\n")
	for i, f := range findings {
		fmt.Fprintf(&b, "%d. [%s][%s] %s", i+1, f.Level, f.Convention, f.Rule)
		if f.File != "" {
			fmt.Fprintf(&b, " (%s", f.File)
			if f.Line > 0 {
				fmt.Fprintf(&b, ":%d", f.Line)
			}
			b.WriteString(")")
		}
		fmt.Fprintf(&b, ": %s\n", f.Message)
	}
	b.WriteString("\nRe-read the relevant `harness convention <name>` documents, fix the code, run go build/vet/test, and output \"<harness-done/>\" when done. Do NOT commit.\n")
	return b.String()
}

// resolveTarget derives the changed-file list and convention catalog for the
// requested scope. ScopeRepo ignores the diff and returns the full catalog with
// no changed-file list. For ScopeDiff the diff has already been restricted to
// the requested paths by the git pathspec upstream, so the changed-file list is
// used verbatim.
func resolveTarget(opts Options) (changed []string, conventions []convention.Convention) {
	if opts.Scope == ScopeRepo {
		return nil, convention.Catalog()
	}
	changed = ChangedFilesFromDiff(opts.Diff)
	return changed, FilterConventions(convention.Catalog(), changed)
}

// RunAgent runs a single Claude Code agent and returns its stdout.
func RunAgent(ctx context.Context, workDir, prompt string) (string, error) {
	cmd := exec.CommandContext(
		ctx, agentCommand,
		"--dangerously-skip-permissions",
		"-p",
	)
	// -p with no positional prompt reads stdin; keeping the prompt out of argv
	// stops convention text and file content from appearing in ps/proc cmdline.
	cmd.Stdin = strings.NewReader(prompt)
	cmd.Dir = workDir
	out, err := cmd.CombinedOutput()
	if err != nil {
		return string(out), fmt.Errorf("agent exited with error: %w", err)
	}
	return string(out), nil
}

// runAgent runs a single Claude Code agent. When raw is non-nil it uses
// RunAgentStream so the full stream-json transcript is streamed into raw for a
// Ctrl+O log view; otherwise it uses the plain text-mode RunAgent. Either path
// returns the same final answer text.
func runAgent(ctx context.Context, workDir, prompt string, raw io.Writer) (string, error) {
	if raw == nil {
		return RunAgent(ctx, workDir, prompt)
	}
	return RunAgentStream(ctx, workDir, prompt, func(line string) {
		io.WriteString(raw, line+"\n")
	})
}

// RunAgentStream runs a single Claude Code agent through the shared
// pkg/agentcli runtime, so this repository parses stream-json in one
// place. Every stdout transcript line is passed to onLine (may be nil) for
// side-channel capture — before it is decoded, so the transcript holds the lines
// the runtime has no use for as well as the ones it understands.
//
// The answer is the runtime's final text, which is the same text the plain
// text-mode RunAgent returns.
func RunAgentStream(ctx context.Context, workDir, prompt string, onLine func(string)) (string, error) {
	runner, err := agentcli.New(agentcli.Options{
		WorkDir: workDir,
		// Stated rather than inherited: this is an unattended command with no one
		// to answer a permission prompt, and the shared runtime's default is the
		// interactive one.
		PermissionMode: agentcli.PermissionSkip,
		// No bound of its own: the caller's context already decides how long a
		// review may take, and a second, invisible deadline would be a surprise.
		Timeout: -1,
		OnLine:  onLine,
	})
	if err != nil {
		return "", err
	}
	defer runner.Close()

	// The runner blocks until the process ends, and the caller owns the channel,
	// so the events are drained alongside it.
	events := make(chan agentcli.Event, 64)
	drained := make(chan struct{})
	go func() {
		defer close(drained)
		for range events {
		}
	}()

	res, runErr := runner.Run(ctx, prompt, events)
	<-drained
	// The answer is returned alongside the error: a run that died mid-turn still
	// said something, and the caller parses the review markers out of it.
	if runErr != nil {
		return res.Answer, fmt.Errorf("agent exited with error: %w", runErr)
	}
	return res.Answer, nil
}

// ParseReviewResult extracts and parses a ReviewResult from an agent's raw
// output. The JSON must be wrapped in <harness-review>…</harness-review> markers.
//
// Pass is re-derived from the findings (never trusted from the agent): with
// enforceAll false it is true only when there are no mandatory findings; with
// enforceAll true it is true only when there are no findings at any level. A
// payload claiming pass while listing a blocking violation is corrected.
func ParseReviewResult(text string, enforceAll bool) (*ReviewResult, error) {
	start := strings.Index(text, reviewMarkerOpen)
	end := strings.Index(text, reviewMarkerClose)
	if start < 0 || end < 0 || end <= start {
		return nil, fmt.Errorf("review result markers not found in output")
	}

	jsonText := strings.TrimSpace(text[start+len(reviewMarkerOpen) : end])
	if jsonText == "" {
		return nil, fmt.Errorf("review result is empty")
	}

	var res ReviewResult
	if err := json.Unmarshal([]byte(jsonText), &res); err != nil {
		return nil, fmt.Errorf("parse review result JSON: %w", err)
	}
	res.Pass = !hasBlockingFinding(res.Findings, enforceAll)
	return &res, nil
}

// hasBlockingFinding reports whether any finding blocks completion. A mandatory
// (强制) finding always blocks; when enforceAll is set, recommended (建议) and
// reference (参考) findings block too.
func hasBlockingFinding(findings []ReviewFinding, enforceAll bool) bool {
	for _, f := range findings {
		switch f.Level {
		case string(ReviewLevelMandatory):
			return true
		case string(ReviewLevelRecommended), string(ReviewLevelReference):
			if enforceAll {
				return true
			}
		}
	}
	return false
}

// Diff returns the working-tree diff (staged + unstaged) relative to HEAD.
// paths restricts the diff to those git pathspecs (resolved relative to
// workDir); empty means the whole repository.
func Diff(workDir string, paths ...string) (string, error) {
	return gitDiff(workDir, "HEAD", paths)
}

// HeadCommit returns the current HEAD commit hash, or an error when the repo
// has no commit yet.
func HeadCommit(workDir string) (string, error) {
	cmd := exec.Command("git", "rev-parse", "HEAD")
	cmd.Dir = workDir
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("git rev-parse HEAD: %w", err)
	}
	return strings.TrimSpace(string(out)), nil
}

// DiffFrom returns the diff between baseRef and the working tree (staged +
// unstaged), optionally restricted to paths.
func DiffFrom(workDir, baseRef string, paths ...string) (string, error) {
	return gitDiff(workDir, baseRef, paths)
}

// gitDiff runs `git diff <ref> [-- <paths...>]` in workDir and returns its
// output. When paths is empty the trailing `--` is omitted so the whole
// repository diff is returned (matching the historical behavior).
func gitDiff(workDir, ref string, paths []string) (string, error) {
	args := []string{"diff", ref}
	if len(paths) > 0 {
		args = append(args, "--")
		args = append(args, paths...)
	}
	cmd := exec.Command("git", args...)
	cmd.Dir = workDir
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("git diff %s: %w", ref, err)
	}
	return string(out), nil
}

// ChangedFilesFromDiff extracts changed file paths from a unified diff by
// scanning its "+++ b/<path>" headers.
func ChangedFilesFromDiff(diff string) []string {
	var files []string
	seen := make(map[string]bool)
	for _, line := range strings.Split(diff, "\n") {
		if !strings.HasPrefix(line, "+++ b/") {
			continue
		}
		name := strings.TrimPrefix(line, "+++ b/")
		if name == "/dev/null" { // file deletion
			continue
		}
		if !seen[name] {
			seen[name] = true
			files = append(files, name)
		}
	}
	return files
}

// excludedReview lists conventions that never apply to a code diff — they are
// about process/versioning/scaffolding rather than the code under review.
var excludedReview = map[string]bool{
	"commit":          true,
	"semver":          true,
	"version":         true,
	"scaffold":        true,
	"dev-system":      true,
	"prd":             true,
	"troubleshooting": true,
}

// conditionalReview maps a convention to filename substrings that indicate the
// diff actually touches that domain. A conditional convention is reviewed only
// when at least one changed file matches one of its triggers; otherwise it is
// pruned to save tokens.
var conditionalReview = map[string][]string{
	"database":      {".sql", "migration", "/store/"},
	"grpc":          {".proto", "grpc"},
	"rest-api":      {"/handler/", "router", "/api/"},
	"viper":         {"config", ".yaml", ".yml"},
	"cobra":         {"/cmd/"},
	"cli":           {"/cmd/"},
	"klog":          {"klog", "k8s"},
	"observability": {"otel", "metrics", "trace"},
	"benchmark":     {"Benchmark"},
	"testify":       {"_test.go"},
	"testing":       {"_test.go"},
	"ci":            {".github", "makefile", "docker"},
	"webserver": {
		"/internal/", "cmd/", "configs/", ".proto",
		"/handler/", "/biz/", "/store/", "/model/", "/pkg/api/",
		"/errno/", "/validation/", "/conversion/", "asyncstore",
	},
}

// FilterConventions prunes the convention catalog to the subset relevant to the
// changed files. Conventions are kept unless explicitly excluded or
// conditionally pruned when no changed file matches. A nil/empty changedFiles
// list returns the full catalog (fail-open: never under-review).
func FilterConventions(all []convention.Convention, changedFiles []string) []convention.Convention {
	if len(changedFiles) == 0 {
		return all
	}

	var kept []convention.Convention
	for _, c := range all {
		if excludedReview[c.Use] {
			continue
		}
		if triggers, ok := conditionalReview[c.Use]; ok {
			if !anyFileMatches(changedFiles, triggers) {
				continue
			}
		}
		kept = append(kept, c)
	}
	return kept
}

// anyFileMatches reports whether any changed file contains any trigger string.
func anyFileMatches(changedFiles, triggers []string) bool {
	for _, f := range changedFiles {
		for _, t := range triggers {
			if strings.Contains(f, t) {
				return true
			}
		}
	}
	return false
}

// BuildPrompt builds the self-contained review prompt for the given scope. It
// lists the convention catalog and asks the agent to read each convention (via
// the "harness convention <name>" command, since harness is on PATH) and check
// the target against every rule at every level.
//
// ScopeDiff lists the changed files and instructs the agent to read each file's
// full content. ScopeRepo instructs a whole-repository review. Neither inlines
// the diff text.
func BuildPrompt(opts Options, changedFiles []string, conventions []convention.Convention) string {
	var b strings.Builder

	reportAll := opts.AllLevels || opts.EnforceAllLevels

	b.WriteString("## Your Task: Review code against the onex development conventions\n\n")
	if reportAll {
		b.WriteString("You are a strict code reviewer. Check the code against the onex\n")
		b.WriteString("development conventions and report every violation, tagged with its level\n")
		b.WriteString("(强制 / 建议 / 参考). ")
		if opts.EnforceAllLevels {
			b.WriteString("Mandatory (强制), Recommended (建议), and Reference (参考)\n")
			b.WriteString("violations ALL block completion.\n\n")
		} else {
			b.WriteString("Mandatory (强制) violations block completion;\n")
			b.WriteString("Recommended (建议) and Reference (参考) findings are reported but do not block.\n\n")
		}
	} else {
		b.WriteString("You are a strict code reviewer. Check the code against the onex\n")
		b.WriteString("development conventions and report only Mandatory (强制) violations — the\n")
		b.WriteString("ones that block completion. Do NOT report Recommended (建议) or Reference\n")
		b.WriteString("(参考) findings.\n\n")
	}

	b.WriteString("### Steps\n")
	b.WriteString("1. Run `harness convention overview` to see the convention index.\n")
	b.WriteString("2. For each convention listed below, run `harness convention <name>` to read its full text.\n")

	if opts.Scope == ScopeRepo {
		if len(opts.Paths) > 0 {
			b.WriteString("3. Review all code under the directories listed in Scope below against\n")
			b.WriteString("   every applicable rule.\n")
		} else {
			b.WriteString("3. Review the entire repository against every applicable rule.\n")
		}
	} else {
		b.WriteString("3. Use the Read tool to read the FULL content of each changed file listed\n")
		b.WriteString("   below, then compare each file against every applicable rule. Do not rely\n")
		b.WriteString("   on a diff hunk alone — read the whole file for full context.\n")
	}
	b.WriteString("4. Output your verdict as a single JSON object wrapped in markers (see below).\n\n")

	b.WriteString("### Story\n")
	if opts.StoryID != "" {
		fmt.Fprintf(&b, "%s\n\n", opts.StoryID)
	} else {
		b.WriteString("(no specific story — review the whole target)\n\n")
	}

	b.WriteString("### Convention Catalog\n\n")
	for _, c := range conventions {
		fmt.Fprintf(&b, "- `%s` — %s\n", c.Use, c.Title)
	}
	b.WriteString("\n")

	if opts.Scope == ScopeDiff {
		b.WriteString("### Changed Files (read each in full)\n\n")
		for _, f := range changedFiles {
			fmt.Fprintf(&b, "- %s\n", f)
		}
		b.WriteString("\n")
	} else {
		b.WriteString("### Scope\n\n")
		if len(opts.Paths) > 0 {
			b.WriteString("Review all code under these directories:\n\n")
			for _, p := range opts.Paths {
				fmt.Fprintf(&b, "- %s\n", p)
			}
			b.WriteString("\n")
		} else {
			b.WriteString("Review the entire repository (all files).\n\n")
		}
	}

	b.WriteString("### Output Format\n\n")
	b.WriteString("Respond with a single JSON object wrapped in these exact markers:\n\n")
	b.WriteString(reviewMarkerOpen + "\n")
	b.WriteString("{\n")
	b.WriteString("  \"pass\": true,\n")
	b.WriteString("  \"findings\": [\n")
	b.WriteString("    {\n")
	b.WriteString("      \"level\": \"mandatory\",\n")
	b.WriteString("      \"convention\": \"logging\",\n")
	b.WriteString("      \"rule\": \"Log messages must be in English\",\n")
	b.WriteString("      \"file\": \"internal/foo/bar.go\",\n")
	b.WriteString("      \"line\": 42,\n")
	b.WriteString("      \"message\": \"The log message uses Chinese; onex requires English log messages\"\n")
	b.WriteString("    }\n")
	b.WriteString("  ]\n")
	b.WriteString("}\n")
	b.WriteString(reviewMarkerClose + "\n\n")
	b.WriteString("Rules:\n")
	if reportAll {
		b.WriteString("- Report violations at ALL three levels: \"mandatory\", \"recommended\", \"reference\".\n")
	} else {
		b.WriteString("- Report ONLY \"mandatory\" violations. Do NOT report \"recommended\" or \"reference\" findings.\n")
	}
	if opts.EnforceAllLevels {
		b.WriteString("- \"pass\" MUST be true only when there are no findings at ANY level (mandatory, recommended, or reference).\n")
	} else {
		b.WriteString("- \"pass\" MUST be true only when there are no \"mandatory\" findings.\n")
	}
	if reportAll && !opts.EnforceAllLevels {
		b.WriteString("  Recommended/reference findings may be present even when \"pass\" is true.\n")
	}
	b.WriteString("- \"level\" MUST be one of \"mandatory\", \"recommended\", \"reference\".\n")
	b.WriteString("- \"convention\" MUST be the convention subcommand name (e.g. \"logging\").\n")
	b.WriteString("- \"file\" and \"line\" are optional; use them when the violation is located.\n")
	b.WriteString("- If the target is fully compliant, output \"pass\": true with an empty \"findings\" array.\n")
	b.WriteString("- Do NOT output anything outside the markers except the JSON.\n")

	return b.String()
}
