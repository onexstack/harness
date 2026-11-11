package prd

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"code.feizaonet.com/ai/harness/internal/harness/prd"
	"github.com/onexstack/onexai/pkg/agentcli"
)

func TestBuildLoopPrompt_RAGSource(t *testing.T) {
	dir := t.TempDir()
	prdPath := filepath.Join(dir, "prd.md")
	story := &prd.UserStory{
		ID:                 "US-001",
		Title:              "Foo",
		Description:        "desc",
		AcceptanceCriteria: []string{"a", "b"},
		Priority:           1,
	}

	p := buildLoopPrompt(prdPath, story, "rag", 10, reviewAtEnd)
	if !strings.Contains(p, "harness rag") {
		t.Error("rag source should instruct `harness rag`")
	}
	if strings.Contains(p, "harness convention overview") {
		t.Error("rag source should not instruct `harness convention overview`")
	}
}

func TestBuildLoopPrompt_OverviewSource(t *testing.T) {
	dir := t.TempDir()
	prdPath := filepath.Join(dir, "prd.md")
	story := &prd.UserStory{ID: "US-001", Title: "Foo", AcceptanceCriteria: []string{"a"}}

	p := buildLoopPrompt(prdPath, story, "overview", 10, reviewAtEnd)
	if !strings.Contains(p, "harness convention overview") {
		t.Error("overview source should instruct `harness convention overview`")
	}
}

func TestBuildLoopPrompt_OmitsMachineStateFields(t *testing.T) {
	dir := t.TempDir()
	prdPath := filepath.Join(dir, "prd.md")
	story := &prd.UserStory{
		ID:          "US-001",
		Title:       "Foo",
		Description: "desc",
		Priority:    1,
		Passes:      true,
		InProgress:  false,
		Commit:      "abc123",
		Completed:   "2026-08-22 10:00",
	}

	p := buildLoopPrompt(prdPath, story, "rag", 10, reviewAtEnd)
	for _, field := range []string{`"passes"`, `"inProgress"`, `"commit"`, `"completed"`} {
		if strings.Contains(p, field) {
			t.Errorf("prompt should omit machine-state field %s", field)
		}
	}
	if !strings.Contains(p, `"acceptanceCriteria"`) {
		t.Error("prompt should still include acceptanceCriteria")
	}
}

func TestBuildLoopPrompt_PatternsTruncation(t *testing.T) {
	dir := t.TempDir()
	prdPath := filepath.Join(dir, "prd.md")
	progressPath := filepath.Join(dir, "progress.md")

	// AppendPattern inserts newest first, so list newest->oldest.
	content := "## Codebase Patterns\n- p5\n- p4\n- p3\n- p2\n- p1\n---\n"
	if err := os.WriteFile(progressPath, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}

	story := &prd.UserStory{ID: "US-001", Title: "Foo"}
	p := buildLoopPrompt(prdPath, story, "rag", 3, reviewAtEnd)

	for _, keep := range []string{"p5", "p4", "p3"} {
		if !strings.Contains(p, "- "+keep+"\n") {
			t.Errorf("prompt should keep most recent pattern %s", keep)
		}
	}
	for _, drop := range []string{"p2", "p1"} {
		if strings.Contains(p, "- "+drop+"\n") {
			t.Errorf("prompt should drop older pattern %s", drop)
		}
	}
}

func TestHeadStrings(t *testing.T) {
	s := []string{"a", "b", "c", "d", "e"}

	if got := headStrings(s, 2); len(got) != 2 || got[0] != "a" || got[1] != "b" {
		t.Errorf("headStrings(2) = %v, want [a b]", got)
	}
	if got := headStrings(s, 0); len(got) != 5 {
		t.Errorf("headStrings(0) should be unlimited, got %v", got)
	}
	if got := headStrings(s, 10); len(got) != 5 {
		t.Errorf("headStrings(10) should not pad, got %v", got)
	}
}

// The stream-json parsing tests that used to live here now cover the shared
// runtime: see pkg/agentcli/codec_test.go. What remains in this package
// is the pipeline's own logic, which is what these two cover.

func TestClaimsCompletion(t *testing.T) {
	tests := []struct {
		name string
		line string
		want bool
	}{
		{
			name: "assistant text carries the marker",
			line: `{"type":"assistant","message":{"content":[{"type":"text","text":"all checks pass <harness-done/>"}]}}`,
			want: true,
		},
		{
			name: "the final answer carries the marker",
			line: `{"type":"result","subtype":"success","result":"<harness-done/>"}`,
			want: true,
		},
		{
			// The prompt tells the agent to emit the marker, so a tool result that
			// reads the prompt — or greps for the marker — contains it without the
			// agent having claimed anything. A substring search over raw lines
			// cannot tell those apart; reading the agent's own text can.
			name: "a tool result echoing the prompt is not a claim",
			line: `{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"t1",` +
				`"content":"output \"<harness-done/>\" on a line by itself"}]}}`,
			want: false,
		},
		{
			name: "assistant text without the marker",
			line: `{"type":"assistant","message":{"content":[{"type":"text","text":"still working"}]}}`,
			want: false,
		},
		{
			name: "an event that says nothing about completion",
			line: `{"type":"system","subtype":"init","session_id":"s1"}`,
			want: false,
		},
		{
			name: "a tool call is not a claim",
			line: `{"type":"assistant","message":{"content":[{"type":"tool_use","name":"Bash",` +
				`"input":{"command":"echo <harness-done/>"}}]}}`,
			want: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ev, ok := agentcli.Decode(tt.line)
			if !ok {
				t.Fatalf("the fixture does not decode: %s", tt.line)
			}
			if got := claimsCompletion(ev); got != tt.want {
				t.Errorf("claimsCompletion() = %v, want %v", got, tt.want)
			}
		})
	}
}
