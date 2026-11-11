package prd

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"code.feizaonet.com/ai/harness/internal/harness/review"
)

// ReviewPath returns the review.md path for a given prd.md path.
func ReviewPath(prdPath string) string {
	return filepath.Join(filepath.Dir(prdPath), "review.md")
}

// SaveReviewResult appends a review outcome to review.md (alongside prd.md).
// The file is created if it does not exist; entries accumulate across stories.
func SaveReviewResult(prdPath, storyID string, res *review.ReviewResult) error {
	var b strings.Builder
	if data, err := os.ReadFile(ReviewPath(prdPath)); err == nil && len(data) > 0 {
		b.WriteString(strings.TrimRight(string(data), "\n"))
		b.WriteString("\n\n")
	}

	b.WriteString("## ")
	b.WriteString(time.Now().Format("2006-01-02 15:04"))
	b.WriteString(" - ")
	b.WriteString(storyID)
	b.WriteString("\n")
	b.WriteString("- pass: ")
	if res.Pass {
		b.WriteString("true")
	} else {
		b.WriteString("false")
	}
	b.WriteString("\n")
	for _, f := range res.Findings {
		b.WriteString("- [")
		b.WriteString(f.Level)
		b.WriteString("][")
		b.WriteString(f.Convention)
		b.WriteString("]")
		if f.File != "" {
			b.WriteString(" ")
			b.WriteString(f.File)
			if f.Line > 0 {
				b.WriteString(fmt.Sprintf(":%d", f.Line))
			}
		}
		b.WriteString(" - ")
		b.WriteString(f.Message)
		b.WriteString("\n")
	}
	b.WriteString("---\n")

	return os.WriteFile(ReviewPath(prdPath), []byte(b.String()), 0644)
}
