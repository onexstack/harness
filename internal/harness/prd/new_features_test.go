package prd

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestActiveStoryWorkflow(t *testing.T) {
	dir := t.TempDir()
	progressPath := filepath.Join(dir, "progress.md")

	// Write active story workflow
	steps := DefaultWorkflowSteps()
	if err := SetActiveStoryWorkflow(progressPath, "US-001", steps); err != nil {
		t.Fatalf("SetActiveStoryWorkflow: %v", err)
	}

	// Read it back
	awf, err := ReadActiveStoryWorkflow(progressPath)
	if err != nil {
		t.Fatalf("ReadActiveStoryWorkflow: %v", err)
	}
	if awf == nil {
		t.Fatal("awf should not be nil")
	}
	if awf.StoryID != "US-001" {
		t.Errorf("StoryID = %q, want US-001", awf.StoryID)
	}
	if len(awf.Steps) != 6 {
		t.Fatalf("got %d steps, want 6", len(awf.Steps))
	}

	// All should be unchecked
	for _, step := range awf.Steps {
		if step.Done {
			t.Errorf("step %d should be unchecked", step.Num)
		}
	}

	// Mark step 2 done
	if err := MarkWorkflowStep(progressPath, 2); err != nil {
		t.Fatalf("MarkWorkflowStep: %v", err)
	}

	awf2, _ := ReadActiveStoryWorkflow(progressPath)
	if awf2.Steps[0].Done {
		t.Error("step 1 should still be unchecked")
	}
	if !awf2.Steps[1].Done {
		t.Error("step 2 should be done")
	}

	// Reset all
	if err := ResetActiveWorkflow(progressPath); err != nil {
		t.Fatalf("ResetActiveWorkflow: %v", err)
	}

	awf3, _ := ReadActiveStoryWorkflow(progressPath)
	for _, step := range awf3.Steps {
		if step.Done {
			t.Errorf("step %d should be unchecked after reset", step.Num)
		}
	}
}

func TestWorkflowWithProgress(t *testing.T) {
	dir := t.TempDir()
	progressPath := filepath.Join(dir, "progress.md")

	// Create a progress.md with patterns, workflow, and history
	content := `## Codebase Patterns
- Handler funcs: func(c *gin.Context) error

## Active Story: US-001
**Workflow:**
- [x] 1. Read conventions & context
- [ ] 2. Implement code
- [ ] 3. Write tests
- [ ] 4. Run verification
- [ ] 5. Run onex convention review
- [ ] 6. Final commit

## 2026-01-15 - US-001
- Implemented login
---
`
	if err := os.WriteFile(progressPath, []byte(content), 0644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	// Read active story workflow
	awf, err := ReadActiveStoryWorkflow(progressPath)
	if err != nil {
		t.Fatalf("ReadActiveStoryWorkflow: %v", err)
	}
	if awf == nil {
		t.Fatal("awf should not be nil")
	}
	if awf.StoryID != "US-001" {
		t.Errorf("StoryID = %q", awf.StoryID)
	}
	if len(awf.Steps) != 6 {
		t.Fatalf("got %d steps, want 6", len(awf.Steps))
	}
	if !awf.Steps[0].Done {
		t.Error("step 1 should be done")
	}
	if awf.Steps[1].Done {
		t.Error("step 2 should be unchecked")
	}

	// Patterns should be readable
	patterns, err := GetPatterns(progressPath)
	if err != nil {
		t.Fatalf("GetPatterns: %v", err)
	}
	if len(patterns) != 1 {
		t.Fatalf("got %d patterns, want 1", len(patterns))
	}

	// Progress entries should be parsable (active story section should be skipped)
	entries, err := ParseProgress(progressPath)
	if err != nil {
		t.Fatalf("ParseProgress: %v", err)
	}
	if entries == nil {
		t.Fatal("entries should not be nil")
	}
	usEntries := entries["US-001"]
	if len(usEntries) != 1 {
		t.Fatalf("got %d US-001 entries, want 1", len(usEntries))
	}
	if usEntries[0].Date != "2026-01-15" {
		t.Errorf("Date = %q", usEntries[0].Date)
	}
}

func TestGetPatterns(t *testing.T) {
	dir := t.TempDir()
	progressPath := filepath.Join(dir, "progress.md")

	// Test empty file
	patterns, err := GetPatterns(progressPath)
	if err != nil {
		t.Fatalf("GetPatterns with no file: %v", err)
	}
	if patterns != nil {
		t.Errorf("patterns should be nil for non-existent file")
	}

	// Write patterns and test reading
	if err := AppendPattern(progressPath, "Handler funcs: func(c *gin.Context) error"); err != nil {
		t.Fatalf("AppendPattern first: %v", err)
	}
	if err := AppendPattern(progressPath, "Business logic in biz/"); err != nil {
		t.Fatalf("AppendPattern second: %v", err)
	}

	patterns, err = GetPatterns(progressPath)
	if err != nil {
		t.Fatalf("GetPatterns: %v", err)
	}
	if len(patterns) != 2 {
		t.Fatalf("got %d patterns, want 2", len(patterns))
	}
}

func TestGenerateReport(t *testing.T) {
	dir := t.TempDir()
	prdPath := filepath.Join(dir, "prd.md")

	content := `# PRD: Report Test

### US-001: First
**Status:** done
**Priority:** 1
**Description:** First story.

**Acceptance Criteria:**
- [x] Done criterion

### US-002: Second
**Status:** in-progress
**Priority:** 2
**Description:** Second story.
`
	if err := os.WriteFile(prdPath, []byte(content), 0644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	report, err := GenerateReport(prdPath)
	if err != nil {
		t.Fatalf("GenerateReport: %v", err)
	}

	if report.Project != "Report Test" {
		t.Errorf("Project = %q", report.Project)
	}
	if report.TotalStories != 2 {
		t.Errorf("TotalStories = %d", report.TotalStories)
	}
	if report.Completed != 1 {
		t.Errorf("Completed = %d", report.Completed)
	}
}

func TestNextStoryJSONIsClean(t *testing.T) {
	// Verify NextStoryJSON doesn't include workflow data
	content := `# PRD: Clean Test

### US-001: First Story
**Status:** todo
**Priority:** 1
**Description:** A story.
`

	doc, _ := ParseMarkdownPRDFromString(content)
	jsonStr := doc.NextStoryJSON()
	var parsed map[string]interface{}
	json.Unmarshal([]byte(*jsonStr), &parsed)

	// Should only have public fields, no workflow
	if _, ok := parsed["workflow"]; ok {
		t.Error("NextStoryJSON should not contain workflow field")
	}
	if _, ok := parsed["workflowSteps"]; ok {
		t.Error("NextStoryJSON should not contain workflowSteps field")
	}
}
