package tui

import (
	"context"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

// TestDashboardViewDoesNotPanic verifies the dashboard renders without panicking
// in both the unsized (before WindowSizeMsg) and sized states.
func TestDashboardViewDoesNotPanic(t *testing.T) {
	stories := []Story{
		{ID: "US-001", Title: "Login API", Status: "done"},
		{ID: "US-002", Title: "User model", Status: "in-progress"},
		{ID: "US-003", Title: "Auth middleware", Status: "todo"},
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	m := newDashboardModel(stories, nil, ctx, cancel, func(ctx context.Context, send func(DashboardMessage)) error {
		return nil
	})

	if v := m.View().Content; v == "" {
		t.Error("dashboard View returned empty string")
	}

	// Simulate a window resize + a stream event, then re-render.
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	m.apply(DashboardMessage{Kind: "current", StoryID: "US-002", Title: "User model"})
	m.apply(DashboardMessage{Kind: "stream", Line: "some output"})
	if v := m.View().Content; !strings.Contains(v, "harness prd run") {
		t.Errorf("dashboard View missing title: %q", v)
	}
}

// TestDashboardStreamTrimsNewline verifies stream lines are stored without
// their trailing newline so the later strings.Join renders single-spaced.
func TestDashboardStreamTrimsNewline(t *testing.T) {
	stories := []Story{{ID: "US-001", Title: "Foo", Status: "todo"}}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	m := newDashboardModel(stories, nil, ctx, cancel, func(ctx context.Context, send func(DashboardMessage)) error {
		return nil
	})

	m.apply(DashboardMessage{Kind: "stream", Line: "  [tool] foo\n"})
	if len(m.stream) != 1 || m.stream[0] != "  [tool] foo" {
		t.Errorf("expected trailing newline trimmed, got %q", m.stream)
	}
}

// TestDashboardFollowMode verifies that follow mode is enabled by default,
// disabled when the user scrolls up, and the hint text changes accordingly.
func TestDashboardFollowMode(t *testing.T) {
	stories := []Story{{ID: "US-001", Title: "Foo", Status: "todo"}}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	m := newDashboardModel(stories, nil, ctx, cancel, func(ctx context.Context, send func(DashboardMessage)) error {
		return nil
	})
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 40})

	// Initial state: following must be true.
	if !m.following {
		t.Error("expected following=true on init")
	}

	// Add enough lines to make the viewport scrollable.
	for i := 0; i < 50; i++ {
		m.apply(DashboardMessage{Kind: "stream", Line: "line"})
	}

	// Scroll up — following should become false.
	m.Update(tea.KeyPressMsg{Code: tea.KeyUp})
	if m.following {
		t.Error("expected following=false after scrolling up")
	}

	// View should contain the "scrolled" hint, not the default help text.
	v := m.View().Content
	if !strings.Contains(v, "scrolled") {
		t.Errorf("expected 'scrolled' hint in view when not following, got:\n%s", v)
	}

	// Scroll to bottom (G) — following should re-enable.
	m.Update(tea.KeyPressMsg{Code: tea.KeyEnd})
	if !m.following {
		t.Error("expected following=true after pressing End/G")
	}
	v = m.View().Content
	if strings.Contains(v, "scrolled") {
		t.Errorf("expected default hint (not 'scrolled') when following, got:\n%s", v)
	}
}

// TestDashboardStreamContentCache verifies that stream lines are stored in both
// m.stream (raw source) and m.streamContent (wrapped cache), and that resizing
// rebuilds streamContent from m.stream.
func TestDashboardStreamContentCache(t *testing.T) {
	stories := []Story{{ID: "US-001", Title: "Foo", Status: "todo"}}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	m := newDashboardModel(stories, nil, ctx, cancel, func(ctx context.Context, send func(DashboardMessage)) error {
		return nil
	})
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 40})

	m.apply(DashboardMessage{Kind: "stream", Line: "hello world"})
	m.apply(DashboardMessage{Kind: "stream", Line: "second line"})

	if len(m.stream) != 2 {
		t.Errorf("expected 2 raw lines, got %d", len(m.stream))
	}
	if !strings.Contains(m.streamContent, "hello world") {
		t.Errorf("streamContent missing 'hello world': %q", m.streamContent)
	}
	if !strings.Contains(m.streamContent, "second line") {
		t.Errorf("streamContent missing 'second line': %q", m.streamContent)
	}

	// Simulate resize — streamContent should be rebuilt from m.stream.
	m.width = 80
	m.resizeStream()
	if !strings.Contains(m.streamContent, "hello world") || !strings.Contains(m.streamContent, "second line") {
		t.Errorf("streamContent after resize lost content: %q", m.streamContent)
	}
}

// TestDashboardStreamTickReEnablesFollow verifies that streamTickMessage calls
// GotoBottom when following and does not crash.
func TestDashboardStreamTickStopsWhenFinished(t *testing.T) {
	stories := []Story{{ID: "US-001", Title: "Foo", Status: "todo"}}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	m := newDashboardModel(stories, nil, ctx, cancel, func(ctx context.Context, send func(DashboardMessage)) error {
		return nil
	})
	m.finished = true

	_, cmd := m.Update(streamTickMessage{})
	if cmd != nil {
		t.Error("expected nil cmd (no re-arm) after finished")
	}
}

// TestPagerViewDoesNotPanic verifies the pager renders in both states.
func TestPagerViewDoesNotPanic(t *testing.T) {
	m := &pagerModel{title: "t", content: "hello\nworld"}
	if v := m.View().Content; v == "" {
		t.Error("pager View returned empty string")
	}
	m.resize(80, 24)
	if v := m.View().Content; !strings.Contains(v, "hello") {
		t.Errorf("pager View missing content: %q", v)
	}
}
