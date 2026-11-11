package prd

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"code.feizaonet.com/ai/harness/internal/harness/review"
)

func TestSaveReviewResult(t *testing.T) {
	dir := t.TempDir()
	prdPath := filepath.Join(dir, "prd.md")

	res := &review.ReviewResult{
		Pass:  false,
		Story: "US-001",
		Findings: []review.ReviewFinding{
			{Level: "mandatory", Convention: "logging", Rule: "English only", File: "a.go", Line: 7, Message: "Chinese log"},
		},
	}
	if err := SaveReviewResult(prdPath, "US-001", res); err != nil {
		t.Fatalf("SaveReviewResult: %v", err)
	}

	data, err := os.ReadFile(ReviewPath(prdPath))
	if err != nil {
		t.Fatalf("read review.md: %v", err)
	}
	s := string(data)
	if !strings.Contains(s, "- pass: false") {
		t.Errorf("review.md missing pass line:\n%s", s)
	}
	if !strings.Contains(s, "[mandatory][logging] a.go:7") {
		t.Errorf("review.md missing finding line:\n%s", s)
	}
}
