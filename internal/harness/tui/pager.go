package tui

import (
	"fmt"
	"os"
	"strings"

	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"
)

// RunPager renders content in a full-screen, scrollable viewport on stderr.
// It is the whole human-facing output for read-only commands (status brief/table,
// report, progress read); the machine payload stays on stdout via the caller's
// non-TTY branch. Returns immediately when the user quits with q/Esc/Ctrl-C.
func RunPager(title, content string) error {
	m := &pagerModel{title: title, content: content}
	p := tea.NewProgram(m, tea.WithOutput(os.Stderr), tea.WithInput(os.Stdin))
	_, err := p.Run()
	return err
}

type pagerModel struct {
	title   string
	content string
	vp      viewport.Model
	ready   bool

	width     int
	height    int
	filter    string
	filtering bool
}

func (m *pagerModel) Init() tea.Cmd { return nil }

func (m *pagerModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.resize(msg.Width, msg.Height)

	case tea.KeyPressMsg:
		if m.filtering {
			if applyFilterInput(&m.filter, msg) {
				m.filtering = false
			}
			m.rebuild()
			return m, nil
		}
		k := msg.Key()
		if isQuitKey(msg) {
			return m, tea.Quit
		}
		switch {
		case k.Code == tea.KeyEsc, k.Text == "q":
			return m, tea.Quit
		case k.Text == "/":
			m.filtering = true
			m.filter = ""
			m.rebuild()
		case k.Code == tea.KeyUp, k.Text == "k":
			m.vp.ScrollUp(1)
		case k.Code == tea.KeyDown, k.Text == "j":
			m.vp.ScrollDown(1)
		case k.Code == tea.KeyPgUp:
			m.vp.PageUp()
		case k.Code == tea.KeyPgDown:
			m.vp.PageDown()
		case k.Code == tea.KeyHome, k.Text == "g":
			m.vp.GotoTop()
		case k.Code == tea.KeyEnd, k.Text == "G":
			m.vp.GotoBottom()
		}
	}
	return m, nil
}

func (m *pagerModel) resize(w, h int) {
	if h < 4 {
		h = 4
	}
	if w < 1 {
		w = 80
	}
	m.width = w
	m.height = h
	m.vp = viewport.New()
	m.vp.SetWidth(w)
	m.vp.SetHeight(h - 2)
	m.vp.SetContent(filterContent(m.content, m.filter))
	m.ready = true
}

// rebuild refreshes the viewport content after a filter change, keeping the
// current size.
func (m *pagerModel) rebuild() {
	m.vp.SetContent(filterContent(m.content, m.filter))
	m.vp.GotoTop()
}

func (m *pagerModel) View() tea.View {
	var b strings.Builder
	title := m.title
	if m.filter != "" {
		title += "  [" + m.filter + "]"
	}
	fmt.Fprintf(&b, "%s\n", titleStyle.Render(title))
	if m.ready {
		b.WriteString(m.vp.View())
	} else {
		b.WriteString(filterContent(m.content, m.filter))
	}
	b.WriteString("\n" + hintLine("↑↓ pgup pgdn g G scroll", "/ filter", "q quit") + "\n")
	v := tea.NewView(b.String())
	v.AltScreen = true
	return v
}

// filterContent returns only the lines of content containing filter (a
// case-insensitive substring), or content unchanged when filter is empty.
func filterContent(content, filter string) string {
	if filter == "" {
		return content
	}
	f := strings.ToLower(filter)
	var lines []string
	for _, l := range strings.Split(content, "\n") {
		if strings.Contains(strings.ToLower(l), f) {
			lines = append(lines, l)
		}
	}
	return strings.Join(lines, "\n")
}
