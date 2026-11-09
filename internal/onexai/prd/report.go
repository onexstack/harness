package prd

import (
	"fmt"
)

// StoryReport contains the report data for a single story.
type StoryReport struct {
	ID                 string   `json:"id"`
	Title              string   `json:"title"`
	Status             string   `json:"status"`
	Priority           float64  `json:"priority"`
	AcceptanceCriteria []string `json:"acceptanceCriteria"`
	Retries            int      `json:"retries"`
}

// Report is the final comprehensive report for a completed PRD.
type Report struct {
	Project      string        `json:"project"`
	TotalStories int           `json:"totalStories"`
	Completed    int           `json:"completed"`
	PercentDone  float64       `json:"percentDone"`
	Stories      []StoryReport `json:"stories"`
	TotalRetries int           `json:"totalRetries"`
	Patterns     []string      `json:"codebasePatterns,omitempty"`
}

// GenerateReport reads prd.md, progress.md, and retries.md to produce a
// comprehensive final report.
func GenerateReport(prdPath string) (*Report, error) {
	doc, err := ParseMarkdownPRD(prdPath)
	if err != nil {
		return nil, fmt.Errorf("parse PRD: %w", err)
	}

	prog := doc.ProgressSummary()

	// Load retry stats (best-effort)
	retryCounts := make(map[string]int)
	if log, err := ReadRetries(prdPath); err == nil && log != nil {
		for _, e := range log.Entries {
			retryCounts[e.StoryID]++
		}
	}

	// Load patterns (best-effort)
	patterns, _ := GetPatterns(ProgressPath(prdPath))

	report := &Report{
		Project:      doc.Project,
		TotalStories: prog.Total,
		Completed:    prog.Done,
		PercentDone:  prog.Percent,
		Patterns:     patterns,
	}

	for _, s := range doc.UserStories {
		status := "todo"
		switch {
		case s.Passes:
			status = "done"
		case s.InProgress:
			status = "in-progress"
		}

		retries := retryCounts[s.ID]
		report.TotalRetries += retries

		report.Stories = append(report.Stories, StoryReport{
			ID:                 s.ID,
			Title:              s.Title,
			Status:             status,
			Priority:           s.Priority,
			AcceptanceCriteria: s.AcceptanceCriteria,
			Retries:            retries,
		})
	}

	return report, nil
}
