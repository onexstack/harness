package prd

import (
	"os"
	"path/filepath"
	"testing"
)

func TestParseMarkdownPRD(t *testing.T) {
	content := `# PRD: Test Project

## Introduction
A test project for validation.

### US-001: First Story
**Status:** done
**Priority:** 1
**Description:** As a user, I want to login.

**Acceptance Criteria:**
- [x] Login works
- [x] Token is returned

### US-002: Second Story
**Status:** in-progress
**Priority:** 2
**Description:** As a user, I want to logout.

**Acceptance Criteria:**
- [ ] Logout clears session
- [ ] Redirect to home

### US-003: Third Story
**Status:** todo
**Priority:** 3
**Description:** As an admin, I want to view users.

**Acceptance Criteria:**
- [ ] List all users
`

	prd, err := ParseMarkdownPRDFromString(content)
	if err != nil {
		t.Fatalf("ParseMarkdownPRDFromString: %v", err)
	}

	if prd.Project != "Test Project" {
		t.Errorf("Project = %q, want %q", prd.Project, "Test Project")
	}

	if len(prd.UserStories) != 3 {
		t.Fatalf("got %d stories, want 3", len(prd.UserStories))
	}

	// US-001: done
	s1 := prd.UserStories[0]
	if s1.ID != "US-001" {
		t.Errorf("US-001 ID = %q", s1.ID)
	}
	if s1.Title != "First Story" {
		t.Errorf("US-001 Title = %q", s1.Title)
	}
	if !s1.Passes {
		t.Error("US-001 should be done")
	}
	if s1.InProgress {
		t.Error("US-001 should not be in-progress")
	}
	if len(s1.AcceptanceCriteria) != 2 {
		t.Errorf("US-001 AC count = %d, want 2", len(s1.AcceptanceCriteria))
	}

	// US-002: in-progress
	s2 := prd.UserStories[1]
	if s2.ID != "US-002" {
		t.Errorf("US-002 ID = %q", s2.ID)
	}
	if s2.Passes {
		t.Error("US-002 should not be done")
	}
	if !s2.InProgress {
		t.Error("US-002 should be in-progress")
	}

	// US-003: todo
	s3 := prd.UserStories[2]
	if s3.ID != "US-003" {
		t.Errorf("US-003 ID = %q", s3.ID)
	}
	if s3.Passes || s3.InProgress {
		t.Error("US-003 should be todo")
	}
}

func TestNextStory(t *testing.T) {
	content := `# PRD: Priority Test

### US-001: Low Priority
**Status:** todo
**Priority:** 10

### US-002: High Priority
**Status:** todo
**Priority:** 1

### US-003: In Progress
**Status:** in-progress
**Priority:** 5
`

	prd, err := ParseMarkdownPRDFromString(content)
	if err != nil {
		t.Fatalf("ParseMarkdownPRDFromString: %v", err)
	}

	next := prd.NextStory()
	if next == nil {
		t.Fatal("NextStory returned nil")
	}

	// Should return US-003 (in-progress takes priority)
	if next.ID != "US-003" {
		t.Errorf("NextStory = %q, want US-003 (in-progress)", next.ID)
	}

	// After marking US-003 as done, next should be US-002 (highest priority)
	prd.UserStories[2].InProgress = false
	prd.UserStories[2].Passes = true
	next = prd.NextStory()
	if next == nil {
		t.Fatal("NextStory returned nil after US-003 done")
	}
	if next.ID != "US-002" {
		t.Errorf("NextStory = %q, want US-002 (lowest priority number)", next.ID)
	}

	// After all done
	prd.UserStories[0].Passes = true
	prd.UserStories[1].Passes = true
	next = prd.NextStory()
	if next != nil {
		t.Errorf("NextStory should be nil when all done, got %q", next.ID)
	}
}

func TestAllComplete(t *testing.T) {
	content := `# PRD: Complete Test

### US-001: Done Story
**Status:** done

### US-002: Also Done
**Status:** done
`

	prd, err := ParseMarkdownPRDFromString(content)
	if err != nil {
		t.Fatalf("ParseMarkdownPRDFromString: %v", err)
	}

	if !prd.AllComplete() {
		t.Error("AllComplete should be true")
	}

	prd.UserStories[0].Passes = false
	if prd.AllComplete() {
		t.Error("AllComplete should be false after un-marking")
	}
}

func TestProgressSummary(t *testing.T) {
	content := `# PRD: Summary Test

### US-001: Done
**Status:** done

### US-002: In Progress
**Status:** in-progress

### US-003: Todo
**Status:** todo

### US-004: Also Done
**Status:** done
`

	prd, err := ParseMarkdownPRDFromString(content)
	if err != nil {
		t.Fatalf("ParseMarkdownPRDFromString: %v", err)
	}

	prog := prd.ProgressSummary()
	if prog.Total != 4 {
		t.Errorf("Total = %d, want 4", prog.Total)
	}
	if prog.Done != 2 {
		t.Errorf("Done = %d, want 2", prog.Done)
	}
	if prog.InProgress != 1 {
		t.Errorf("InProgress = %d, want 1", prog.InProgress)
	}
	if prog.Todo != 1 {
		t.Errorf("Todo = %d, want 1", prog.Todo)
	}
	if prog.Percent != 50.0 {
		t.Errorf("Percent = %f, want 50.0", prog.Percent)
	}
}

func TestSetStoryStatus(t *testing.T) {
	dir := t.TempDir()
	prdPath := filepath.Join(dir, "prd.md")

	original := `# PRD: Status Test

### US-001: Test Story
**Status:** todo
**Priority:** 1
**Description:** Test it.

**Acceptance Criteria:**
- [ ] Do something
- [ ] Do something else
`

	if err := os.WriteFile(prdPath, []byte(original), 0644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	// Mark as done
	if err := SetStoryStatus(prdPath, "US-001", "done"); err != nil {
		t.Fatalf("SetStoryStatus done: %v", err)
	}

	doneData, err := os.ReadFile(prdPath)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	doneStr := string(doneData)

	// Check status updated
	if !stringsContains(doneStr, "**Status:** done") {
		t.Error("Status should be 'done'")
	}

	// Check checkboxes flipped
	if stringsContains(doneStr, "- [ ]") {
		t.Error("All checkboxes should be flipped to [x]")
	}

	// Mark as in-progress
	if err := SetStoryStatus(prdPath, "US-001", "in-progress"); err != nil {
		t.Fatalf("SetStoryStatus in-progress: %v", err)
	}
	progressData, _ := os.ReadFile(prdPath)
	if !stringsContains(string(progressData), "**Status:** in-progress") {
		t.Error("Status should be 'in-progress'")
	}
}

func TestExtractIDPrefix(t *testing.T) {
	content := `# PRD: Prefix Test

### MFR-001: First
**Status:** todo

### MFR-002: Second
**Status:** todo
`
	prd, err := ParseMarkdownPRDFromString(content)
	if err != nil {
		t.Fatalf("ParseMarkdownPRDFromString: %v", err)
	}

	if prefix := prd.ExtractIDPrefix(); prefix != "MFR" {
		t.Errorf("ExtractIDPrefix = %q, want MFR", prefix)
	}
}

func TestParseProgress(t *testing.T) {
	content := `## 2026-01-15 - US-001
- Implemented login
- Used JWT tokens
---

## 2026-01-16 - US-002
- Added user CRUD
- Followed Clean Architecture
---
`

	dir := t.TempDir()
	progressPath := filepath.Join(dir, "progress.md")
	if err := os.WriteFile(progressPath, []byte(content), 0644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	entries, err := ParseProgress(progressPath)
	if err != nil {
		t.Fatalf("ParseProgress: %v", err)
	}

	if len(entries["US-001"]) != 1 {
		t.Errorf("US-001 entries = %d, want 1", len(entries["US-001"]))
	}
	if entries["US-001"][0].Date != "2026-01-15" {
		t.Errorf("US-001 date = %q", entries["US-001"][0].Date)
	}
}

func TestAppendProgress(t *testing.T) {
	dir := t.TempDir()
	progressPath := filepath.Join(dir, "progress.md")

	if err := AppendProgress(progressPath, "2026-01-15", "US-001", "- Did something"); err != nil {
		t.Fatalf("AppendProgress first: %v", err)
	}

	if err := AppendProgress(progressPath, "2026-01-16", "US-002", "- Did more"); err != nil {
		t.Fatalf("AppendProgress second: %v", err)
	}

	data, _ := os.ReadFile(progressPath)
	str := string(data)

	if !stringsContains(str, "2026-01-15 - US-001") {
		t.Error("Missing first entry")
	}
	if !stringsContains(str, "2026-01-16 - US-002") {
		t.Error("Missing second entry")
	}
	if !stringsContains(str, "---") {
		t.Error("Missing section separators")
	}
}

func TestProgressPath(t *testing.T) {
	path := ProgressPath("/project/prd.md")
	expected := "/project/progress.md"
	if path != expected {
		t.Errorf("ProgressPath = %q, want %q", path, expected)
	}
}

func stringsContains(s, substr string) bool {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}
