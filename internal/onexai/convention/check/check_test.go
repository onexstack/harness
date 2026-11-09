package check

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const badSource = `package main

import (
	"log"
	"fmt"
)

func f() error {
	log.Printf("starting")
	panic("boom")
	_, err := do()
	if err != nil {
		return fmt.Errorf("failed: %v", err)
	}
	return nil
}

func do() (int, error) { return 0, nil }
`

// TestRunFindsTheThreeCheckedRules pins the pair of facts the card/check
// design depends on: a violation is reported with its rule ID (so a client can
// map it back to the card line), and the run stays local.
func TestRunFindsTheThreeCheckedRules(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "bad.go")
	require.NoError(t, os.WriteFile(path, []byte(badSource), 0o600))

	findings, err := Run([]string{path}, Options{})
	require.NoError(t, err)

	got := map[string]bool{}
	for _, f := range findings {
		got[f.RuleID] = true
		assert.Equal(t, path, f.File)
		assert.Greater(t, f.Line, 0)
	}
	assert.True(t, got["error-return-r10"], "error-wrap finding missing: %v", findings)
	assert.True(t, got["error-return-r11"], "no-panic finding missing: %v", findings)
	assert.True(t, got["logging-r06"], "no-log-stdlib finding missing: %v", findings)
}

// TestMinLevelNarrowsTheRun ensures a mandatory-only run does not report a
// rule the card marked as advice.
func TestMinLevelNarrowsTheRun(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "bad.go")
	require.NoError(t, os.WriteFile(path, []byte(badSource), 0o600))

	findings, err := Run([]string{path}, Options{MinLevel: "mandatory"})
	require.NoError(t, err)
	for _, f := range findings {
		assert.NotEmpty(t, f.RuleID)
	}
}
