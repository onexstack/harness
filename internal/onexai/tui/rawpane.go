package tui

import (
	"fmt"
	"strings"

	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"
)

// rawPane renders the raw subprocess transcript overlay toggled with Ctrl+O.
// It owns the filter state and viewport so the dashboard and steps models share
// identical behaviour. A nil raw pane never shows the overlay.
type rawPane struct {
	raw       *LogView
	showRaw   bool
	following bool // auto-scroll to latest; false when user scrolls up
	filter    string
	filtering bool
	vp        viewport.Model
	width     int
	height    int
}

func newRawPane(raw *LogView) *rawPane {
	return &rawPane{raw: raw}
}

// toggle flips the overlay, refreshing the viewport on open. Opening always
// starts in follow mode so the latest output is visible immediately.
func (p *rawPane) toggle() {
	p.showRaw = !p.showRaw
	p.filtering = false
	if p.showRaw {
		p.following = true
		p.refresh()
	}
}

// handleKey processes a key while the overlay is shown. It returns true when
// the overlay should be dismissed (Esc / q while not filtering).
func (p *rawPane) handleKey(msg tea.KeyPressMsg) bool {
	if p.filtering {
		p.capture(msg)
		p.refresh()
		return false
	}
	if msg.Key().Text == "/" {
		p.filtering = true
		p.filter = ""
		p.refresh()
		return false
	}
	if closeOverlay(msg) {
		return true
	}
	if scrollViewport(&p.vp, msg) {
		p.following = p.vp.AtBottom()
	}
	return false
}

// capture accumulates the filter query until Enter (apply) or Esc (clear).
func (p *rawPane) capture(msg tea.KeyPressMsg) {
	if applyFilterInput(&p.filter, msg) {
		p.filtering = false
	}
}

// applyFilterInput mutates filter from a keypress while capturing a filter
// query. It returns true when capture should end (Enter applies, Esc clears).
func applyFilterInput(filter *string, msg tea.KeyPressMsg) bool {
	k := msg.Key()
	switch {
	case k.Code == tea.KeyEnter:
		return true
	case k.Code == tea.KeyEsc:
		*filter = ""
		return true
	case msg.String() == "backspace":
		*filter = trimLastRune(*filter)
	default:
		if k.Text != "" {
			*filter += k.Text
		}
	}
	return false
}

// refresh updates the viewport content from the (filtered) transcript,
// soft-wrapping long lines to the viewport width. The scroll position is
// preserved unless following is true, in which case the view is pinned to
// the bottom so new output is always visible.
func (p *rawPane) refresh() {
	w := p.width
	if w <= 0 {
		w = 80
	}
	h := p.height - 2
	if h < 3 {
		h = 3
	}
	// Update viewport dimensions without creating a new Model — this preserves
	// the current yOffset so user-initiated scrolling is not lost on each tick.
	p.vp.SetWidth(w)
	p.vp.SetHeight(h)
	p.vp.SetContent(wrapTranscript(buildRawContent(p.raw, p.filter), w))
	if p.following {
		p.vp.GotoBottom()
	}
}

// view renders the overlay, showing the active filter in the header.
func (p *rawPane) view(title string) tea.View {
	hdr := title
	if hdr == "" {
		hdr = "claude output (raw)"
	} else {
		hdr += " — raw output"
	}
	if p.filter != "" {
		hdr += "  [" + p.filter + "]"
	}

	var b strings.Builder
	fmt.Fprintf(&b, "%s\n", titleStyle.Render(hdr))
	b.WriteString(p.vp.View())
	b.WriteString("\n" + hintLine("esc/q back", "↑↓ pgup pgdn g G scroll", "/ filter") + "\n")
	v := tea.NewView(b.String())
	v.AltScreen = true
	return v
}

// buildRawContent returns the transcript rendered to readable, full text and
// filtered by filter (a case-insensitive substring). Unlike a raw NDJSON dump,
// it expands each stream-json event to its complete text/tool input/tool result,
// matching the full-transcript view Claude Code shows on Ctrl+O.
func buildRawContent(raw *LogView, filter string) string {
	if raw == nil {
		return ""
	}
	return renderTranscript(raw.Lines(), filter)
}

// trimLastRune removes the last rune of s (CJK-safe).
func trimLastRune(s string) string {
	r := []rune(s)
	if len(r) == 0 {
		return ""
	}
	return string(r[:len(r)-1])
}
