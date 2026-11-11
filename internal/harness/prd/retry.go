package prd

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// RetryEntry represents a single retry record for a story.
type RetryEntry struct {
	StoryID   string `json:"storyId"`
	Attempt   int    `json:"attempt"`
	Timestamp string `json:"timestamp"`
	Reason    string `json:"reason"`
}

// RetryLog contains all retry entries.
type RetryLog struct {
	Entries []RetryEntry `json:"entries"`
}

// RetriesPath returns the retries.md path for a given prd.md path.
func RetriesPath(prdPath string) string {
	return filepath.Join(filepath.Dir(prdPath), "retries.md")
}

// ReadRetries reads and parses retries.md.
// Returns nil if the file does not exist.
func ReadRetries(prdPath string) (*RetryLog, error) {
	path := RetriesPath(prdPath)
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}

	log := &RetryLog{}
	lines := strings.Split(string(data), "\n")

	var current *RetryEntry
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || trimmed == "---" {
			continue
		}

		// Parse header: "## 2026-08-03 14:30 - US-001 (Attempt 2) - reason"
		if strings.HasPrefix(trimmed, "## ") {
			if current != nil {
				log.Entries = append(log.Entries, *current)
			}
			current = parseRetryHeader(trimmed[3:])
			continue
		}

		// Accumulate body lines
		if current != nil && trimmed != "" {
			if current.Reason == "" {
				current.Reason = trimmed
			} else {
				current.Reason += "\n" + trimmed
			}
		}
	}

	if current != nil {
		log.Entries = append(log.Entries, *current)
	}

	return log, nil
}

// RecordRetry appends a retry entry and returns the total attempt count for this story.
func RecordRetry(prdPath, storyID, reason string) (int, error) {
	if reason == "" {
		reason = "verification failed"
	}

	existing, _ := ReadRetries(prdPath)
	attempt := 1
	if existing != nil {
		for _, e := range existing.Entries {
			if e.StoryID == storyID && e.Attempt >= attempt {
				attempt = e.Attempt + 1
			}
		}
	}

	entry := RetryEntry{
		StoryID:   storyID,
		Attempt:   attempt,
		Timestamp: time.Now().Format("2006-01-02 15:04"),
		Reason:    reason,
	}

	// Append to retries.md
	var builder strings.Builder
	if data, err := os.ReadFile(RetriesPath(prdPath)); err == nil && len(data) > 0 {
		builder.WriteString(strings.TrimRight(string(data), "\n"))
		builder.WriteString("\n\n")
	}

	builder.WriteString("## ")
	builder.WriteString(entry.Timestamp)
	builder.WriteString(" - ")
	builder.WriteString(storyID)
	builder.WriteString(" (Attempt ")
	builder.WriteString(strconv.Itoa(attempt))
	builder.WriteString(")")
	if reason != "" {
		builder.WriteString(" - ")
		builder.WriteString(reason)
	}
	builder.WriteString("\n---\n")

	return attempt, os.WriteFile(RetriesPath(prdPath), []byte(builder.String()), 0644)
}

// parseRetryHeader parses a retry entry header line.
func parseRetryHeader(line string) *RetryEntry {
	// Format: "2026-08-03 14:30 - US-001 (Attempt 2) - reason"
	entry := &RetryEntry{}

	// Extract date
	if len(line) >= 16 {
		entry.Timestamp = line[:16]
		line = line[16:]
	}

	// Extract story ID (after " - ")
	if idx := strings.Index(line, " - "); idx >= 0 {
		rest := line[idx+3:]
		// Story ID is before " (Attempt" or end
		if aidx := strings.Index(rest, " (Attempt"); aidx >= 0 {
			entry.StoryID = rest[:aidx]
			rest = rest[aidx:]
			// Parse attempt number
			if closeIdx := strings.Index(rest, ")"); closeIdx >= 0 {
				if n := parseAttemptNum(rest[9:closeIdx]); n > 0 {
					entry.Attempt = n
				}
				rest = rest[closeIdx+1:]
			}
		} else {
			entry.StoryID = rest
			rest = ""
		}

		// Remaining is the reason
		if strings.HasPrefix(rest, " - ") {
			entry.Reason = rest[3:]
		}
	}

	return entry
}

func parseAttemptNum(s string) int {
	var n int
	for _, c := range s {
		if c >= '0' && c <= '9' {
			n = n*10 + int(c-'0')
		}
	}
	return n
}
