package prd

import (
	"bufio"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// WorkflowStep represents a single step in the active story's workflow.
type WorkflowStep struct {
	Num  int    `json:"num"`
	Desc string `json:"desc"`
	Done bool   `json:"done"`
}

// workflowCheckboxRegex matches "- [ ] N. desc" or "- [x] N. desc"
var workflowCheckboxRegex = regexp.MustCompile(`^-\s+\[([ xX])\]\s+(\d+)\.\s+(.+)$`)

// ActiveStoryWorkflow represents the active story and its workflow state from progress.md.
type ActiveStoryWorkflow struct {
	StoryID string         `json:"storyId"`
	Steps   []WorkflowStep `json:"steps"`
}

// ProgressEntry represents progress notes for a single story from a single session.
type ProgressEntry struct {
	StoryID string `json:"storyId"`
	Date    string `json:"date"`
	Content string `json:"content"` // raw markdown body (bullet lines)
}

// ProgressPath returns the progress.md path for a given prd.md path.
func ProgressPath(prdPath string) string {
	return filepath.Join(filepath.Dir(prdPath), "progress.md")
}

var progressHeaderRegex = regexp.MustCompile(`^## (\d{4}-\d{2}-\d{2}) - (.+)$`)

// ParseProgress reads and parses a progress.md file.
// Returns a map of story ID -> list of progress entries (one per session/date).
func ParseProgress(path string) (map[string][]ProgressEntry, error) {
	f, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	defer f.Close()

	result := make(map[string][]ProgressEntry)
	var current *ProgressEntry
	var lines []string

	flush := func() {
		if current != nil && len(lines) > 0 {
			current.Content = strings.Join(lines, "\n")
			result[current.StoryID] = append(result[current.StoryID], *current)
		}
		current = nil
		lines = nil
	}

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := scanner.Text()

		// Check for "Active Story:" heading — skip it
		if strings.HasPrefix(strings.TrimSpace(line), "## Active Story:") {
			continue
		}

		// Check for section separator
		if strings.TrimSpace(line) == "---" {
			flush()
			continue
		}

		// Check for story header
		if matches := progressHeaderRegex.FindStringSubmatch(line); matches != nil {
			flush()
			current = &ProgressEntry{
				Date:    matches[1],
				StoryID: matches[2],
			}
			continue
		}

		// Collect lines within a story section
		if current != nil {
			lines = append(lines, line)
		}
	}

	// Flush the last entry
	flush()

	if err := scanner.Err(); err != nil {
		return result, err
	}
	return result, nil
}

// AppendProgress appends a new progress entry to progress.md.
// If the file does not exist, it is created.
func AppendProgress(path, date, storyID, content string) error {
	var builder strings.Builder

	if data, err := os.ReadFile(path); err == nil {
		existing := strings.TrimRight(string(data), "\n")
		builder.WriteString(existing)
		if len(existing) > 0 {
			builder.WriteString("\n\n")
		}
	} else if !os.IsNotExist(err) {
		return err
	}

	// Write the new entry
	builder.WriteString("## ")
	builder.WriteString(date)
	builder.WriteString(" - ")
	builder.WriteString(storyID)
	builder.WriteString("\n")
	builder.WriteString(content)
	builder.WriteString("\n---\n")

	return os.WriteFile(path, []byte(builder.String()), 0644)
}

// CodebasePatternsSection is the heading for the reusable patterns section in progress.md.
const CodebasePatternsSection = "## Codebase Patterns"

// activeStorySection is the heading for the active story workflow section.
const activeStorySection = "## Active Story"

// DefaultWorkflowSteps returns the default 6-step workflow.
func DefaultWorkflowSteps() []WorkflowStep {
	return []WorkflowStep{
		{Num: 1, Desc: "Read conventions & context", Done: false},
		{Num: 2, Desc: "Implement code", Done: false},
		{Num: 3, Desc: "Write tests", Done: false},
		{Num: 4, Desc: "Run verification", Done: false},
		{Num: 5, Desc: "Run onex convention review", Done: false},
		{Num: 6, Desc: "Final commit", Done: false},
	}
}

// WorkflowStepsForMode returns workflow steps appropriate for the given review
// timing mode. When at-end, steps 5 (convention review) and 6 (commit) are
// excluded because the orchestrator handles them after all stories complete.
// Showing those steps to the agent when it must not run them causes the agent
// to execute them anyway, overriding the prose instruction in the prompt.
func WorkflowStepsForMode(reviewTiming string) []WorkflowStep {
	if reviewTiming == "per-story" {
		return DefaultWorkflowSteps()
	}
	// at-end: review and commit are orchestrator responsibilities.
	return []WorkflowStep{
		{Num: 1, Desc: "Read conventions & context", Done: false},
		{Num: 2, Desc: "Implement code", Done: false},
		{Num: 3, Desc: "Write tests", Done: false},
		{Num: 4, Desc: "Run verification", Done: false},
	}
}

// ReadActiveStoryWorkflow reads the active story and workflow state from progress.md.
// Returns nil, nil if no active story section exists.
func ReadActiveStoryWorkflow(progressPath string) (*ActiveStoryWorkflow, error) {
	data, err := os.ReadFile(progressPath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}

	content := string(data)
	fullHeading := activeStorySection + ":"
	idx := strings.Index(content, fullHeading)
	if idx == -1 {
		return nil, nil
	}

	// Extract from "## Active Story:" to the next "## " heading or "---"
	rest := content[idx+len(fullHeading):]
	result := &ActiveStoryWorkflow{}

	// First line after ": " is the story ID
	firstLine := true
	for _, line := range strings.Split(rest, "\n") {
		trimmed := strings.TrimSpace(line)

		// First non-empty line is the story ID
		if firstLine {
			firstLine = false
			if trimmed != "" {
				result.StoryID = trimmed
			}
			continue
		}

		if trimmed == "" {
			continue
		}
		// Stop at next section boundary
		if strings.HasPrefix(trimmed, "## ") || trimmed == "---" {
			break
		}

		// Parse workflow checkbox: "- [ ] 1. Read conventions & context"
		if m := workflowCheckboxRegex.FindStringSubmatch(trimmed); m != nil {
			checked := m[1] == "x" || m[1] == "X"
			num, err := strconv.Atoi(m[2])
			if err != nil {
				continue
			}
			result.Steps = append(result.Steps, WorkflowStep{
				Num:  num,
				Desc: strings.TrimSpace(m[3]),
				Done: checked,
			})
		}
	}

	return result, nil
}

// SetActiveStoryWorkflow writes the active story workflow section to progress.md.
// This creates or replaces the "## Active Story" section.
func SetActiveStoryWorkflow(progressPath string, storyID string, steps []WorkflowStep) error {
	data, err := os.ReadFile(progressPath)
	if os.IsNotExist(err) {
		return writeNewProgressFile(progressPath, storyID, steps)
	}
	if err != nil {
		return err
	}

	content := string(data)
	fullHeading := activeStorySection + ":"
	idx := strings.Index(content, fullHeading)

	var newSection strings.Builder
	newSection.WriteString(activeStorySection)
	newSection.WriteString(": ")
	newSection.WriteString(storyID)
	newSection.WriteString("\n**Workflow:**\n")
	for _, step := range steps {
		mark := "[ ]"
		if step.Done {
			mark = "[x]"
		}
		newSection.WriteString("- ")
		newSection.WriteString(mark)
		newSection.WriteString(" ")
		newSection.WriteString(strconv.Itoa(step.Num))
		newSection.WriteString(". ")
		newSection.WriteString(step.Desc)
		newSection.WriteString("\n")
	}

	if idx >= 0 {
		// Replace existing active story section
		rest := content[idx:]
		// Find end of section (next "## " or "---")
		lines := strings.Split(rest, "\n")
		endLineIdx := len(lines)
		for i := 1; i < len(lines); i++ { // skip first line (the "## Active Story: ID" line)
			trimmed := strings.TrimSpace(lines[i])
			if strings.HasPrefix(trimmed, "## ") || trimmed == "---" {
				endLineIdx = i
				break
			}
		}
		result := content[:idx] + newSection.String()
		if endLineIdx < len(lines) {
			result += "\n" + strings.Join(lines[endLineIdx:], "\n")
		}
		return os.WriteFile(progressPath, []byte(result), 0644)
	}

	// No active story section — insert after Codebase Patterns or at top
	cpsIdx := strings.Index(content, CodebasePatternsSection)
	if cpsIdx >= 0 {
		afterCPS := content[cpsIdx:]
		endIdx := 0
		for i, line := range strings.Split(afterCPS, "\n") {
			if i == 0 {
				continue
			}
			trimmed := strings.TrimSpace(line)
			if trimmed == "---" || strings.HasPrefix(trimmed, "## ") {
				endIdx = i
				break
			}
		}
		if endIdx > 0 {
			result := content[:cpsIdx] + afterCPS[:endIdx] + "\n\n" + newSection.String() + "\n" + afterCPS[endIdx:]
			return os.WriteFile(progressPath, []byte(result), 0644)
		}
	}

	// Fallback: prepend
	result := newSection.String() + "\n\n" + content
	return os.WriteFile(progressPath, []byte(result), 0644)
}

// MarkWorkflowStep marks a specific step as done in the active story workflow.
func MarkWorkflowStep(progressPath string, stepNum int) error {
	awf, err := ReadActiveStoryWorkflow(progressPath)
	if err != nil {
		return err
	}
	if awf == nil {
		return &os.PathError{Op: "read", Path: progressPath, Err: os.ErrNotExist}
	}

	for i := range awf.Steps {
		if awf.Steps[i].Num == stepNum {
			awf.Steps[i].Done = true
		}
	}

	return SetActiveStoryWorkflow(progressPath, awf.StoryID, awf.Steps)
}

// ResetActiveWorkflow resets all workflow steps to unchecked for the active story.
func ResetActiveWorkflow(progressPath string) error {
	awf, err := ReadActiveStoryWorkflow(progressPath)
	if err != nil {
		return err
	}
	if awf == nil {
		return nil
	}

	for i := range awf.Steps {
		awf.Steps[i].Done = false
	}

	return SetActiveStoryWorkflow(progressPath, awf.StoryID, awf.Steps)
}

// writeNewProgressFile creates a new progress.md with active story workflow.
func writeNewProgressFile(path, storyID string, steps []WorkflowStep) error {
	var b strings.Builder
	b.WriteString(activeStorySection)
	b.WriteString(": ")
	b.WriteString(storyID)
	b.WriteString("\n**Workflow:**\n")
	for _, step := range steps {
		mark := "[ ]"
		if step.Done {
			mark = "[x]"
		}
		b.WriteString("- ")
		b.WriteString(mark)
		b.WriteString(" ")
		b.WriteString(strconv.Itoa(step.Num))
		b.WriteString(". ")
		b.WriteString(step.Desc)
		b.WriteString("\n")
	}
	b.WriteString("\n")
	return os.WriteFile(path, []byte(b.String()), 0644)
}

// GetPatterns reads progress.md and returns only the Codebase Patterns section
// as a list of pattern strings. Returns nil if the file doesn't exist or has no patterns.
func GetPatterns(progressPath string) ([]string, error) {
	data, err := os.ReadFile(progressPath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}

	content := string(data)
	// Find the Codebase Patterns section
	idx := strings.Index(content, CodebasePatternsSection)
	if idx == -1 {
		return nil, nil
	}

	// Extract lines from the heading to the next ## heading or --- or end of file
	rest := content[idx+len(CodebasePatternsSection):]
	var patterns []string
	for _, line := range strings.Split(rest, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || trimmed == "---" {
			continue
		}
		if strings.HasPrefix(trimmed, "## ") {
			break
		}
		if strings.HasPrefix(trimmed, "- ") {
			patterns = append(patterns, trimmed[2:])
		}
	}

	return patterns, nil
}

// AppendPattern adds a single pattern line to the Codebase Patterns section.
// If the section doesn't exist yet, it is created at the top of the file.
func AppendPattern(progressPath, pattern string) error {
	data, err := os.ReadFile(progressPath)
	if os.IsNotExist(err) {
		// Create new file with patterns section
		content := CodebasePatternsSection + "\n- " + pattern + "\n---\n"
		return os.WriteFile(progressPath, []byte(content), 0644)
	}
	if err != nil {
		return err
	}

	content := string(data)
	idx := strings.Index(content, CodebasePatternsSection)
	patternLine := "- " + pattern

	if idx >= 0 {
		// Insert after the Codebase Patterns heading, before the next section
		afterHeading := content[idx+len(CodebasePatternsSection):]
		insertPoint := idx + len(CodebasePatternsSection)
		// Find the next heading or separator
		nextBreak := strings.Index(afterHeading, "\n## ")
		if nextBreak == -1 {
			nextBreak = strings.Index(afterHeading, "\n---")
		}
		if nextBreak >= 0 {
			result := content[:insertPoint] + "\n" + patternLine + afterHeading[:nextBreak] + afterHeading[nextBreak:]
			return os.WriteFile(progressPath, []byte(result), 0644)
		}
		// No next break - just append after heading
		result := content[:insertPoint] + "\n" + patternLine + afterHeading
		return os.WriteFile(progressPath, []byte(result), 0644)
	}

	// No patterns section: create one at the top
	result := CodebasePatternsSection + "\n" + patternLine + "\n\n" + content
	return os.WriteFile(progressPath, []byte(result), 0644)
}
