// Package prd provides types and utilities for working with Product
// Requirements Documents (PRDs). It includes parsing, saving, and
// progress tracking for PRD-driven AI development workflows.
//
// PRDs are structured as Markdown files (prd.md) with user stories,
// acceptance criteria, and status tracking. Progress is accumulated
// across iterations in progress.md files in the same directory.
//
// These types are exposed as MCP tools via the "harness ai prd"
// command group, enabling AI coding assistants to drive structured
// development workflows.
package prd

import (
	"encoding/json"
	"fmt"
	"strings"
)

// UserStory represents a single user story in a PRD.
type UserStory struct {
	ID                 string   `json:"id"`
	Title              string   `json:"title"`
	Description        string   `json:"description"`
	AcceptanceCriteria []string `json:"acceptanceCriteria"`
	Priority           float64  `json:"priority"`
	Passes             bool     `json:"passes"`
	InProgress         bool     `json:"inProgress,omitempty"`
	Commit             string   `json:"commit,omitempty"`
	Completed          string   `json:"completed,omitempty"`
}

// PRD represents a Product Requirements Document.
type PRD struct {
	Project     string      `json:"project"`
	Description string      `json:"description"`
	UserStories []UserStory `json:"userStories"`
}

// ExtractIDPrefix returns the ID prefix used by the stories in this PRD.
// For example, "US" from "US-001", "MFR" from "MFR-001", "T" from "T-001".
// Returns "US" as the default when the PRD has no stories or IDs lack a hyphen.
func (p *PRD) ExtractIDPrefix() string {
	for _, story := range p.UserStories {
		if idx := strings.LastIndex(story.ID, "-"); idx > 0 {
			return story.ID[:idx]
		}
	}
	return "US"
}

// AllComplete returns true when all stories have passes: true.
func (p *PRD) AllComplete() bool {
	if len(p.UserStories) == 0 {
		return true
	}
	for _, story := range p.UserStories {
		if !story.Passes {
			return false
		}
	}
	return true
}

// NextStory returns the next story to work on.
// It returns:
//   - First story with inProgress: true (interrupted story), or
//   - Lowest priority story with passes: false, or
//   - nil if all stories are complete
func (p *PRD) NextStory() *UserStory {
	// First, check for any in-progress story (interrupted)
	for i := range p.UserStories {
		if p.UserStories[i].InProgress {
			return &p.UserStories[i]
		}
	}

	// Find the lowest priority story that hasn't passed
	var next *UserStory
	for i := range p.UserStories {
		story := &p.UserStories[i]
		if !story.Passes {
			if next == nil || story.Priority < next.Priority {
				next = story
			}
		}
	}
	return next
}

// NextStoryJSON returns the next story as formatted JSON, suitable for
// inlining into an AI agent prompt. Returns nil when all stories are complete.
func (p *PRD) NextStoryJSON() *string {
	story := p.NextStory()
	if story == nil {
		return nil
	}

	data, err := json.MarshalIndent(story, "", "  ")
	if err != nil {
		// Fallback to a simple text format
		var b strings.Builder
		fmt.Fprintf(&b, "ID: %s\nTitle: %s\nDescription: %s\n", story.ID, story.Title, story.Description)
		fmt.Fprintf(&b, "Acceptance Criteria:\n")
		for _, ac := range story.AcceptanceCriteria {
			fmt.Fprintf(&b, "- %s\n", ac)
		}
		result := b.String()
		return &result
	}

	result := string(data)
	return &result
}

// StoryByID returns the story with the given ID, or nil if not found.
func (p *PRD) StoryByID(id string) *UserStory {
	for i := range p.UserStories {
		if p.UserStories[i].ID == id {
			return &p.UserStories[i]
		}
	}
	return nil
}

// Progress returns a summary of story completion status.
type Progress struct {
	Total      int     `json:"total"`
	Done       int     `json:"done"`
	InProgress int     `json:"inProgress"`
	Todo       int     `json:"todo"`
	Percent    float64 `json:"percent"`
}

// ProgressSummary returns a summary of PRD completion status.
func (p *PRD) ProgressSummary() Progress {
	prog := Progress{Total: len(p.UserStories)}
	for _, s := range p.UserStories {
		switch {
		case s.Passes:
			prog.Done++
		case s.InProgress:
			prog.InProgress++
		default:
			prog.Todo++
		}
	}
	if prog.Total > 0 {
		prog.Percent = float64(prog.Done) / float64(prog.Total) * 100
	}
	return prog
}

// StoryContext combines a user story with surrounding project context for
// inlining into an AI agent prompt.
type StoryContext struct {
	Story       UserStory       `json:"story"`
	Patterns    []string        `json:"codebasePatterns,omitempty"`
	Learnings   []ProgressEntry `json:"previousLearnings,omitempty"`
	Workflow    []WorkflowStep  `json:"workflow,omitempty"`
	CurrentStep int             `json:"currentStep"`
	AllComplete bool            `json:"allComplete"`
}
