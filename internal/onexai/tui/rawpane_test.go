package tui

import (
	"strings"
	"testing"
)

func TestLogViewLinesAndBound(t *testing.T) {
	v := NewLogView(3)
	for _, l := range []string{"a", "b", "c", "d"} {
		v.Append(l)
	}
	if got := v.Lines(); len(got) != 3 || got[0] != "b" || got[2] != "d" {
		t.Fatalf("expected bounded [b c d], got %v", got)
	}
	if s := v.String(); s != "b\nc\nd" {
		t.Errorf("String() = %q", s)
	}
}

func TestBuildRawContentFilterAndDim(t *testing.T) {
	v := NewLogView(0)
	v.Append(`{"type":"assistant","message":{}}`)
	v.Append(`{"type":"user","message":{"content":[{"type":"tool_result","content":"huge"}]}}`)

	got := buildRawContent(v, "tool_result")
	if !strings.Contains(got, "huge") {
		t.Errorf("filtered content missing match: %q", got)
	}
	if strings.Contains(got, `"type":"assistant"`) {
		t.Errorf("filtered content should exclude non-matching lines: %q", got)
	}
	// The matched tool_result line is dimmed, so it carries ANSI styling.
	if !strings.Contains(got, "\x1b") {
		t.Errorf("tool_result lines should be styled (dimmed): %q", got)
	}
}

func TestBuildRawContentNoFilterKeepsAll(t *testing.T) {
	v := NewLogView(0)
	v.Append("line-one")
	v.Append("line-two")
	if got := buildRawContent(v, ""); !strings.Contains(got, "line-one") || !strings.Contains(got, "line-two") {
		t.Errorf("unfiltered content should keep all lines: %q", got)
	}
}

func TestFilterContent(t *testing.T) {
	c := "alpha\nbeta\nALPHA2"
	if got := filterContent(c, "alpha"); got != "alpha\nALPHA2" {
		t.Errorf("filterContent = %q", got)
	}
	if got := filterContent(c, ""); got != c {
		t.Errorf("empty filter should return content unchanged: %q", got)
	}
}

// TestRawPaneFollowMode verifies that:
// - rawPane starts with following=false
// - toggle() sets following=true and shows the overlay
// - Toggling again hides the overlay
func TestRawPaneFollowMode(t *testing.T) {
	raw := NewLogView(100)
	raw.Append("line one")
	raw.Append("line two")

	p := newRawPane(raw)
	p.width = 80
	p.height = 24

	if p.following {
		t.Error("expected following=false before first toggle")
	}

	// Open the overlay — should enable follow mode and refresh.
	p.toggle()
	if !p.showRaw {
		t.Error("expected showRaw=true after toggle")
	}
	if !p.following {
		t.Error("expected following=true after opening overlay")
	}

	// Close the overlay.
	p.toggle()
	if p.showRaw {
		t.Error("expected showRaw=false after second toggle")
	}
}

// TestRawPaneRefreshPreservesScrollPosition verifies that refresh() does NOT
// reset the viewport to the bottom when following=false.
func TestRawPaneRefreshPreservesScrollPosition(t *testing.T) {
	raw := NewLogView(100)
	for i := 0; i < 50; i++ {
		raw.Append("line content here")
	}

	p := newRawPane(raw)
	p.width = 80
	p.height = 24
	p.toggle() // open with following=true

	// Simulate user scrolling up by disabling follow mode.
	p.following = false
	savedOffset := p.vp.YOffset()

	// refresh() should NOT reset scroll to bottom since following=false.
	p.refresh()
	if p.vp.YOffset() != savedOffset {
		t.Errorf("refresh() moved yOffset from %d to %d; expected no change when not following",
			savedOffset, p.vp.YOffset())
	}
}

func TestTrimLastRune(t *testing.T) {
	cases := []struct{ in, want string }{
		{"ab", "a"},
		{"中", ""},
		{"", ""},
		{"a中", "a"},
	}
	for _, c := range cases {
		if got := trimLastRune(c.in); got != c.want {
			t.Errorf("trimLastRune(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}
