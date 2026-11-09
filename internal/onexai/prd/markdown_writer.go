package prd

import (
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"time"
)

// SetStoryStatus performs a surgical update of a story's status in a prd.md file.
// It finds the story block by its heading, updates or inserts the **Status:** line,
// and when status is "done", flips all unchecked checkboxes to checked and records
// the latest git commit + completion timestamp.
func SetStoryStatus(path, storyID, status string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("failed to read PRD file: %w", err)
	}

	result, err := setStoryStatusInString(string(data), storyID, status)
	if err != nil {
		return err
	}

	// Write backup before modifying the original file.
	if err := os.WriteFile(path+".bak", data, 0644); err != nil {
		return fmt.Errorf("backup PRD before write: %w", err)
	}

	return os.WriteFile(path, []byte(result), 0644)
}

// setStoryStatusInString performs the status update on a string and returns the modified string.
func setStoryStatusInString(content, storyID, status string) (string, error) {
	lines := strings.Split(content, "\n")

	// Find the story block
	headingPattern := regexp.MustCompile(`^#{3,4}\s+` + regexp.QuoteMeta(storyID) + `:\s+`)
	storyStart := -1
	storyEnd := len(lines) // default to end of file

	for i, line := range lines {
		if storyStart == -1 {
			// Looking for the story heading
			if headingPattern.MatchString(strings.TrimSpace(line)) {
				storyStart = i
			}
		} else {
			// Looking for the end of the story block (next ## or ### heading)
			trimmed := strings.TrimSpace(line)
			if strings.HasPrefix(trimmed, "## ") || strings.HasPrefix(trimmed, "### ") || strings.HasPrefix(trimmed, "#### ") {
				storyEnd = i
				break
			}
		}
	}

	if storyStart == -1 {
		return "", fmt.Errorf("story %s not found in PRD", storyID)
	}

	// Process the story block
	statusLineIdx := -1
	statusLine := fmt.Sprintf("**Status:** %s", status)

	for i := storyStart + 1; i < storyEnd; i++ {
		if statusLineRegex.MatchString(strings.TrimSpace(lines[i])) {
			statusLineIdx = i
			break
		}
	}

	if statusLineIdx >= 0 {
		// Replace existing status line
		lines[statusLineIdx] = statusLine
	} else {
		// Insert status line as first line after heading
		newLines := make([]string, 0, len(lines)+1)
		newLines = append(newLines, lines[:storyStart+1]...)
		newLines = append(newLines, statusLine)
		newLines = append(newLines, lines[storyStart+1:]...)
		lines = newLines
		storyEnd++ // adjust for the inserted line
	}

	// When status is "done", flip all unchecked checkboxes to checked,
	// and record the current git commit + completion timestamp.
	if status == "done" {
		for i := storyStart + 1; i < storyEnd; i++ {
			lines[i] = strings.Replace(lines[i], "- [ ]", "- [x]", 1)
		}

		// Insert **Commit:** and **Completed:** lines after status line
		commit := currentGitCommit()
		completed := time.Now().Format("2006-01-02 15:04")

		insertAfter := statusLineIdx
		if insertAfter < 0 {
			insertAfter = storyStart // insert after heading
		}

		// Collect the prefix, the lines to insert, then the suffix.
		prefix := lines[:insertAfter+1]
		suffix := lines[insertAfter+1:]

		var inserts []string
		// Only add commit if not already present in the story block
		if commit != "" && !hasCommitInBlock(lines, storyStart, storyEnd) {
			inserts = append(inserts, fmt.Sprintf("**Commit:** %s", commit))
		}
		if !hasCompletedInBlock(lines, storyStart, storyEnd) {
			inserts = append(inserts, fmt.Sprintf("**Completed:** %s", completed))
		}

		if len(inserts) > 0 {
			newLines := make([]string, 0, len(prefix)+len(inserts)+len(suffix))
			newLines = append(newLines, prefix...)
			newLines = append(newLines, inserts...)
			newLines = append(newLines, suffix...)
			lines = newLines
		}
	}

	return strings.Join(lines, "\n"), nil
}

// currentGitCommit returns the short hash of HEAD, or "" if unavailable.
func currentGitCommit() string {
	// Best-effort: failures are silent.
	out, err := exec.Command("git", "rev-parse", "--short", "HEAD").Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// hasCommitInBlock checks whether a **Commit:** line already exists inside
// the story block (lines[storyStart:storyEnd]).
func hasCommitInBlock(lines []string, storyStart, storyEnd int) bool {
	re := regexp.MustCompile(`^\*\*Commit:\*\*\s+`)
	for i := storyStart + 1; i < storyEnd; i++ {
		if re.MatchString(strings.TrimSpace(lines[i])) {
			return true
		}
	}
	return false
}

// hasCompletedInBlock checks whether a **Completed:** line already exists
// inside the story block.
func hasCompletedInBlock(lines []string, storyStart, storyEnd int) bool {
	re := regexp.MustCompile(`^\*\*Completed:\*\*\s+`)
	for i := storyStart + 1; i < storyEnd; i++ {
		if re.MatchString(strings.TrimSpace(lines[i])) {
			return true
		}
	}
	return false
}
