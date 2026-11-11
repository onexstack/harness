package shell

import (
	"context"
	"strings"

	"charm.land/bubbletea/v2"
	"github.com/spf13/cobra"

	"code.feizaonet.com/ai/harness/internal/harness/store"
)

// Model is the top-level bubbletea model for the interactive shell.
//
// Layout:
//
//	──── harness ──────────────────────────────
//	  <output lines>
//	  <completion popup (conditional)>
//	❯ <input line + block cursor>
//	────                                        ← bottom separator
//	  <status bar>
type Model struct {
	line    *lineEditor
	exec    *executor
	history *History

	width  int
	height int

	running  bool
	quitting bool

	outputLines []string
	scrollOff   int

	cmdFactory func() *cobra.Command
}

func NewModel(cmdFactory func() *cobra.Command) Model {
	history := NewHistory(1000, openStore())
	exec := newExecutor(cmdFactory)

	fn := func(input string) []CompletionItem {
		return getCompletions(cmdFactory, input)
	}
	line := newLineEditor(history, fn)

	return Model{
		line:       line,
		exec:       exec,
		history:    history,
		cmdFactory: cmdFactory,
	}
}

// openStore opens the local SQLite store best-effort; a nil store falls back to
// the legacy plain-text history file.
func openStore() *store.Store {
	path, err := store.DefaultPath()
	if err != nil {
		return nil
	}
	st, err := store.Open(path)
	if err != nil {
		return nil
	}
	return st
}

func (m Model) Init() tea.Cmd { return nil }

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.line.SetWidth(msg.Width)
		return m, nil
	case tea.KeyPressMsg:
		return m.handleKey(msg)
	case commandOutputMessage:
		m.handleCommandOutput(msg)
		return m, nil
	}
	return m, nil
}

func (m Model) handleKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	if isCtrlC(msg) {
		if m.running {
			m.running = false
			return m, nil
		}
		m.quitting = true
		return m, tea.Quit
	}
	if isCtrlD(msg) && len(m.line.text) == 0 {
		m.quitting = true
		return m, tea.Quit
	}
	if m.running {
		return m, nil
	}
	if isCtrlL(msg) {
		m.outputLines = nil
		m.scrollOff = 0
		return m, nil
	}

	kt, _ := classifyKey(msg)
	switch kt {
	case kPageUp:
		m.scrollUp(5)
		return m, nil
	case kPageDown:
		m.scrollDown(5)
		return m, nil
	case kEnter:
		// When completions are showing, let the line editor handle Enter
		// to apply the selected completion (not execute the command).
		// The user presses Enter a second time — after the completion has
		// been applied and the popup is closed — to execute.
		if m.line.HasCompletions() {
			cmd := m.line.Update(msg)
			return m, cmd
		}
		return m, m.executeCurrentInput()
	}

	cmd := m.line.Update(msg)
	return m, cmd
}

func (m Model) executeCurrentInput() tea.Cmd {
	input := cleanInput(m.line.Text())
	if input == "" {
		return nil
	}

	switch strings.ToLower(input) {
	case "clear", "cls":
		m.outputLines = nil
		m.scrollOff = 0
		m.line.Clear()
		return nil
	case "exit", "quit", "q":
		m.quitting = true
		return tea.Quit
	case "help", "?":
		m.appendOutput(BoldStyle.Render("harness shell") + "\n" +
			"  /<command>      Run a harness command (Tab to complete)\n" +
			"  !<command>      Run a system shell command\n" +
			"  /clear          Clear output\n" +
			"  /exit, Ctrl+C   Quit\n" +
			"  Ctrl+L          Clear output\n" +
			"  ↑/↓             History\n" +
			"  Tab             Auto-complete\n" +
			"  PgUp/PgDn       Scroll\n")
		m.line.Clear()
		return nil
	}

	m.running = true
	return func() tea.Msg {
		r := m.exec.execute(context.Background(), m.line.Text())
		return commandOutputMessage{input: m.line.Text(), result: r}
	}
}

func (m *Model) handleCommandOutput(msg commandOutputMessage) {
	m.running = false
	m.appendOutput(InfoStyle.Render("$ " + msg.input))
	if msg.result.Err != nil {
		m.appendOutput(ErrorStyle.Render("Error: " + msg.result.Err.Error()))
	}
	if msg.result.Output != "" {
		for _, line := range strings.Split(strings.TrimRight(msg.result.Output, "\n"), "\n") {
			m.appendOutput(line)
		}
	}
	m.history.Add(msg.input)
	m.line.Clear()
	m.scrollOff = 0
}

func (m *Model) appendOutput(line string) {
	m.outputLines = append(m.outputLines, line)
	if len(m.outputLines) > 1000 {
		m.outputLines = m.outputLines[len(m.outputLines)-1000:]
	}
}

func (m *Model) scrollUp(n int) {
	visible := m.outputAreaHeight()
	maxOff := len(m.outputLines) - visible
	if maxOff < 0 {
		return
	}
	m.scrollOff += n
	if m.scrollOff > maxOff {
		m.scrollOff = maxOff
	}
}

func (m *Model) scrollDown(n int) {
	m.scrollOff -= n
	if m.scrollOff < 0 {
		m.scrollOff = 0
	}
}

// outputAreaHeight computes how many lines the output area should show so
// that the total View fits the terminal height exactly.
//
//	TOT = output
//	    + N (completions, 0 if hidden)
//	    + 1 (top sep)
//	    + 1 (input)
//	    + 1 (bot sep)
//	    + 1 (status)
//	     = output + N + 4
//
// → output = height - 4 - N
func (m *Model) outputAreaHeight() int {
	n := m.height - 4
	if m.line.HasCompletions() {
		n -= m.line.CompletionCount()
	}
	if n < 3 {
		n = 3
	}
	return n
}

// View renders the full TUI.
//
// Layout (Claude Code style):
//
//	  output lines...
//	  completions...
//	──── separator ──────────────────────────────
//	❯ /prompt
//	──── separator ──────────────────────────────
//	  status
func (m Model) View() tea.View {
	if m.quitting {
		_ = m.history.Save()
		return tea.NewView("Goodbye!\n")
	}

	w := m.width
	if w < 40 {
		w = 40
	}

	sep := MutedStyle.Render(repeat("─", w))

	// 1. Output lines (fill to exact height, no top separator).
	visible := m.outputAreaHeight()
	total := len(m.outputLines)

	shown := make([]string, visible)
	if total <= visible {
		for i := 0; i < total; i++ {
			shown[i] = m.outputLines[i]
		}
		for i := total; i < visible; i++ {
			shown[i] = ""
		}
	} else {
		start := total - visible - m.scrollOff
		if start < 0 {
			start = 0
		}
		copy(shown, m.outputLines[start:start+visible])
	}

	// 2. Completions (conditional, between output and separator).
	comp := m.line.renderCompletions()

	// 3. Input line (sandwiched between separators).
	input := m.line.View()

	// 4. Status bar.
	status := m.line.StatusLine()

	// Assemble → exact height rows.
	var parts []string
	parts = append(parts, shown...)
	if comp != "" {
		parts = append(parts, strings.Split(comp, "\n")...)
	}
	parts = append(parts, sep)
	parts = append(parts, input)
	parts = append(parts, sep)
	parts = append(parts, status)

	return tea.NewView(strings.Join(parts, "\n"))
}

func cleanInput(s string) string {
	return strings.TrimSpace(strings.TrimPrefix(s, "/"))
}

type commandOutputMessage struct {
	input  string
	result ExecResult
}
