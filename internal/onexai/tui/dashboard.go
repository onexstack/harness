package tui

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"charm.land/bubbles/v2/spinner"
	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	ansi "github.com/charmbracelet/x/ansi"
)

// Story is a single entry in the dashboard story board.
type Story struct {
	ID     string
	Title  string
	Status string // "todo", "in-progress", "done"
}

// DashboardMessage is an event driven into the run dashboard from the orchestrator.
type DashboardMessage struct {
	Kind    string // "stream", "current", "storyDone"
	Line    string // formatted output line (Kind == "stream")
	StoryID string // Kind == "current" | "storyDone"
	Title   string // Kind == "current"
}

// RunDashboard renders a live full-screen dashboard on stderr while fn runs the
// PRD loop in a goroutine. fn drives the UI through send; Ctrl-C cancels ctx and
// returns context.Canceled. raw, when non-nil, is surfaced as a full-screen
// overlay toggled with Ctrl+O. On completion the final frame stays visible until
// the user quits. It returns fn's error.
func RunDashboard(stories []Story, raw *LogView, fn func(ctx context.Context, send func(DashboardMessage)) error) error {
	ctx, cancel := context.WithCancel(context.Background())
	m := newDashboardModel(stories, raw, ctx, cancel, fn)

	p := tea.NewProgram(m, tea.WithOutput(os.Stderr), tea.WithInput(os.Stdin))
	m.prog = p
	if _, err := p.Run(); err != nil {
		return err
	}
	if m.err == context.Canceled {
		return context.Canceled
	}
	return m.err
}

type runFinishedMessage struct{ err error }
type streamTickMessage struct{}

type dashboardModel struct {
	stories      []Story
	currentID    string
	currentTitle string
	doneCount    int

	stream        []string
	streamContent string // pre-wrapped, incrementally-built viewport content
	vp            viewport.Model
	following     bool // auto-scroll to latest; set false when user scrolls up
	spinner       spinner.Model
	started       time.Time

	pane   *rawPane // nil disables the Ctrl+O raw overlay
	width  int
	height int

	finished bool // true once the run loop has returned
	err      error
	prog     *tea.Program
	ctx      context.Context
	cancel   context.CancelFunc
	run      func(ctx context.Context, send func(DashboardMessage)) error
}

func newDashboardModel(stories []Story, raw *LogView, ctx context.Context, cancel context.CancelFunc, fn func(ctx context.Context, send func(DashboardMessage)) error) *dashboardModel {
	m := &dashboardModel{
		stories:   stories,
		following: true,
		pane:      newRawPane(raw),
		spinner:   spinner.New(spinner.WithSpinner(spinner.MiniDot), spinner.WithStyle(activeStyle)),
		started:   time.Now(),
		ctx:       ctx,
		cancel:    cancel,
		run:       fn,
		vp:        viewport.New(),
	}
	for _, s := range stories {
		if s.Status == "done" {
			m.doneCount++
		}
	}
	return m
}

func (m *dashboardModel) Init() tea.Cmd {
	cmds := []tea.Cmd{m.spinner.Tick, m.runLoop, m.streamTick()}
	if m.pane.raw != nil {
		cmds = append(cmds, m.rawTick())
	}
	return tea.Batch(cmds...)
}

// streamTick re-arms the periodic scroll-to-bottom while the run is active and
// the user is in follow mode. It ensures the viewport tracks new content even
// when no DashboardMessage arrives (e.g. between spinner ticks).
func (m *dashboardModel) streamTick() tea.Cmd {
	return tea.Tick(200*time.Millisecond, func(time.Time) tea.Msg { return streamTickMessage{} })
}

func (m *dashboardModel) runLoop() tea.Msg {
	err := m.run(m.ctx, m.send)
	return runFinishedMessage{err: err}
}

func (m *dashboardModel) send(msg DashboardMessage) {
	if m.prog != nil {
		m.prog.Send(msg)
	}
}

// rawTick re-arms the periodic repaint of the raw overlay while it is visible.
func (m *dashboardModel) rawTick() tea.Cmd {
	return tea.Tick(250*time.Millisecond, func(time.Time) tea.Msg { return rawTickMessage{} })
}

func (m *dashboardModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.pane.width = msg.Width
		m.pane.height = msg.Height
		m.resizeStream()

	case spinner.TickMsg:
		if m.finished {
			return m, nil // stop the spinner once the run has finished
		}
		var cmd tea.Cmd
		m.spinner, cmd = m.spinner.Update(msg)
		return m, cmd

	case DashboardMessage:
		m.apply(msg)

	case streamTickMessage:
		if m.following && !m.pane.showRaw {
			m.vp.GotoBottom()
		}
		if m.finished {
			return m, nil // stop ticking once the run is done
		}
		return m, m.streamTick()

	case rawTickMessage:
		if m.pane.showRaw {
			m.pane.refresh()
		}
		if m.pane.raw == nil || m.finished && !m.pane.showRaw {
			return m, nil // stop ticking when it can no longer be shown
		}
		return m, m.rawTick()

	case runFinishedMessage:
		m.err = msg.err
		m.finished = true
		return m, nil // stay alive so the final frame is reviewable

	case tea.KeyPressMsg:
		if isQuitKey(msg) {
			m.cancel()
			m.err = context.Canceled
			return m, tea.Quit
		}
		if m.pane.raw != nil && isCtrlO(msg) {
			m.pane.toggle()
			return m, nil
		}
		if m.pane.showRaw {
			if m.pane.handleKey(msg) {
				m.pane.showRaw = false
			}
			return m, nil
		}
		// Forward scroll keys to the main stream viewport.
		if scrollViewport(&m.vp, msg) {
			m.following = m.vp.AtBottom()
			return m, nil
		}
		if m.finished && (msg.Key().Text == "q" || msg.Key().Code == tea.KeyEnter) {
			return m, tea.Quit
		}
	}
	return m, nil
}

func (m *dashboardModel) apply(msg DashboardMessage) {
	switch msg.Kind {
	case "current":
		m.currentID = msg.StoryID
		m.currentTitle = msg.Title
		m.setStoryStatus(msg.StoryID, "in-progress")
	case "storyDone":
		if m.setStoryStatus(msg.StoryID, "done") {
			m.doneCount++
		}
	case "stream":
		// Store the raw (unwrapped) line so resizeStream can rebuild when the
		// terminal width changes.
		line := strings.TrimRight(msg.Line, "\n")
		m.stream = append(m.stream, line)
		// Wrap the new line to the current viewport width and append to the
		// content cache so SetContent is O(1) per message instead of O(n).
		m.streamContent += wrapLine(line, m.width) + "\n"
		m.vp.SetContent(m.streamContent)
		if m.following {
			m.vp.GotoBottom()
		}
	}
}

// setStoryStatus updates a story's status, reporting whether it changed.
func (m *dashboardModel) setStoryStatus(id, status string) bool {
	for i := range m.stories {
		if m.stories[i].ID == id {
			if m.stories[i].Status != status {
				m.stories[i].Status = status
				return true
			}
			return false
		}
	}
	return false
}

// resizeStream is called on WindowSizeMsg. It resizes the viewport and
// rebuilds the wrapped content cache using the new terminal width. Each raw
// stream line is re-wrapped via wrapLine so no content is clipped. Only
// called on window resize — new stream lines are appended incrementally in
// apply() to keep per-message work O(1).
func (m *dashboardModel) resizeStream() {
	if m.height < 6 {
		return
	}
	streamHeight := m.height - 3   // title + status + bar
	streamHeight -= len(m.stories) // story board
	streamHeight--                 // hint / help line below viewport
	if streamHeight < 5 {
		streamHeight = 5
	}
	m.vp.SetWidth(m.width)
	m.vp.SetHeight(streamHeight)
	// Rebuild wrapped content at the new width.
	m.streamContent = ""
	for _, line := range m.stream {
		m.streamContent += wrapLine(line, m.width) + "\n"
	}
	m.vp.SetContent(m.streamContent)
	if m.following {
		m.vp.GotoBottom()
	}
}

func (m *dashboardModel) View() tea.View {
	if m.pane.showRaw {
		return m.pane.view("claude output")
	}

	var b strings.Builder

	fmt.Fprintf(&b, "%s\n", titleStyle.Render("harness prd run"))

	// Status line.
	cur := m.currentID
	if cur == "" {
		cur = "starting…"
	}
	elapsed := time.Since(m.started).Round(time.Second)

	b.WriteString(m.spinner.View())
	b.WriteString(" ")
	b.WriteString(boldStyle.Render(cur))
	if m.currentTitle != "" {
		b.WriteString(" ")
		b.WriteString(mutedStyle.Render("·"))
		b.WriteString(" ")
		b.WriteString(activeStyle.Render(m.statusTitle()))
	}
	fmt.Fprintf(&b, " %s %s %s\n",
		mutedStyle.Render(fmt.Sprintf("%d/%d done", m.doneCount, len(m.stories))),
		mutedStyle.Render("·"),
		mutedStyle.Render(elapsed.String()))

	// Progress bar.
	fmt.Fprintf(&b, "%s\n", bar(m.doneCount, len(m.stories), 30))

	b.WriteString(m.renderBoard())
	fmt.Fprintf(&b, "%s\n", mutedStyle.Render(strings.Repeat("─", 40)))
	if m.height > 0 {
		b.WriteString(m.vp.View())
	} else {
		b.WriteString(m.streamContent)
	}

	if !m.finished {
		if m.following {
			b.WriteString(hintLine("↑↓ pgup pgdn g G scroll", "ctrl+o raw", "ctrl+c quit") + "\n")
		} else {
			b.WriteString(warnStyle.Render("↑ scrolled — G / End to follow latest output") + "\n")
		}
	}

	if m.finished {
		if m.err != nil {
			fmt.Fprintf(&b, "\n%s\n", failStyle.Render("✗ Run finished — press q or ctrl+c to exit"))
		} else {
			fmt.Fprintf(&b, "\n%s\n", checkStyle.Render("✓ Run finished — press q or ctrl+c to exit"))
		}
	}

	v := tea.NewView(b.String())
	v.AltScreen = true
	return v
}

// renderBoard renders the story board list.
func (m *dashboardModel) renderBoard() string {
	var b strings.Builder
	for _, s := range m.stories {
		icon, style := storyIcon(s.Status)
		line := fmt.Sprintf("  %s %s %s", icon, s.ID, s.Title)
		if s.ID == m.currentID {
			line = activeStyle.Render(line)
		} else {
			line = style.Render(line)
		}
		b.WriteString(line + "\n")
	}
	return b.String()
}

// statusTitle returns the current story title, truncated so the trailing
// progress/elapsed text stays visible within the terminal width.
func (m *dashboardModel) statusTitle() string {
	if m.width <= 0 {
		return m.currentTitle // width unknown (before first WindowSizeMsg)
	}
	budget := m.width - 40 // reserve spinner + ID + separators + progress + elapsed
	if budget < 8 {
		budget = 8
	}
	return ansi.Truncate(m.currentTitle, budget, "…")
}

func bar(done, total, width int) string {
	if total == 0 {
		return ""
	}
	filled := int(float64(done) / float64(total) * float64(width))
	if filled > width {
		filled = width
	}
	return checkStyle.Render(strings.Repeat("█", filled)) +
		mutedStyle.Render(strings.Repeat("░", width-filled))
}

// storyIcon returns the icon and per-status style for a board entry.
func storyIcon(status string) (string, lipgloss.Style) {
	switch status {
	case "done":
		return checkStyle.Render("✓"), doneStyle
	case "in-progress":
		return warnStyle.Render("▶"), warnStyle
	default:
		return mutedStyle.Render("○"), mutedStyle
	}
}
