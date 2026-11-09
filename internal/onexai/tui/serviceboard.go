// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package tui

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	ansi "github.com/charmbracelet/x/ansi"
)

// BoardRow is one process as the board shows it.
type BoardRow struct {
	ID   string
	Port int
	// State is the lifecycle word, and Ready is the separate question of
	// whether the service is answering — a process can be running and not
	// serving, which is the state a person is most often looking for.
	State    string
	Ready    bool
	PID      int
	Restarts int
	Detail   string
	// Paused says the process is stopped by request, which is not one of the
	// states: it exists and holds what it holds, and is simply not being run.
	Paused bool
	// Silent is how long it has been since this process said anything, already
	// rendered — "" when it has said something recently. The driver decides what
	// "recently" means; the board only shows it, because the threshold is a
	// judgement about services rather than about drawing.
	Silent string
}

// BoardMessage is something the driver tells the board.
type BoardMessage struct {
	// Kind is "log", "note", "clear" or "stats". Rows are not sent: the board
	// reads them through its own refresh, so what it shows can never be a
	// snapshot the driver forgot to update.
	Kind    string
	Process string
	Line    string
}

// BoardOptions is what the board needs to draw itself.
type BoardOptions struct {
	// Title is the heading, e.g. "harness compose up · onex".
	Title string
	// Refresh returns the current rows. It is called on every tick and after
	// every key, so it must be cheap — a snapshot, not a query.
	Refresh func() []BoardRow

	// OnCommand is how a keystroke on a row reaches the driver: verb is one of
	// "restart", "stop", "pause", "unpause", or "signal:<name>", and name is the
	// process it was pressed on. It is called from the UI goroutine, so it must
	// not block — the driver's side of it hands the request to the supervisor
	// and returns.
	OnCommand func(name, verb string)

	// Info returns what is known about one process that the row cannot hold: its
	// description, where its config is, what it waits for. It is a callback
	// rather than a field because the board has no catalog — the rule this whole
	// layout rests on is that this package knows how to draw and not what a
	// service is.
	Info func(name string) []InfoLine

	// Dependents is what each process waits for, for the dependency pane. Empty
	// when there is nothing to show.
	Dependents func() []GraphNode

	// Signals are the names the supervisor can send, in the order they should be
	// offered. Empty means the signal dialog is not available.
	Signals []string
}

// InfoLine is one label/value pair of the information pane.
type InfoLine struct {
	Label string
	Value string
}

// GraphNode is one process and what it waits for, for the dependency pane.
type GraphNode struct {
	Name  string
	State string
	// Waits are the processes that have to be satisfied before this one starts.
	Waits []string
	// Group is the checkout this process belongs to, for a run that supervises
	// more than one: the graph is drawn in a section per checkout, because an
	// edge never crosses between them. Empty means one checkout, which is the
	// common case and needs no heading.
	Group string
}

// RunServiceBoard renders a live board on stderr while fn supervises, and
// returns fn's error.
//
// # Why this is not RunDashboard
//
// The dashboard next door is a story board for the PRD loop: its title, its
// progress bar and its reading of Ctrl-C are all written into it, and its
// Ctrl-C means "cancel the run and let me look at the last frame". A supervisor
// needs the other reading — Ctrl-C is how you stop the services, and pressing
// it should visibly do that rather than leave a picture on the screen.
// What this does reuse is everything below the model: the log ring, the raw
// overlay, the scroll handling, the palette.
func RunServiceBoard(raw *LogView, o BoardOptions, fn func(ctx context.Context, send func(BoardMessage)) error) error {
	_, cancel := context.WithCancel(context.Background())
	m := newBoardModel(raw, o, cancel)
	m.run = func(ctx context.Context, send func(BoardMessage)) error { return fn(ctx, send) }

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

type boardDoneMessage struct{ err error }

type boardModel struct {
	title     string
	refresh   func() []BoardRow
	onCommand func(name, verb string)
	run       func(ctx context.Context, send func(BoardMessage)) error

	rows    []BoardRow
	cursor  int
	info    func(string) []InfoLine
	graph   func() []GraphNode
	signals []string
	pinned  string // a process name, or "" for the merged stream
	logs    map[string]*LogView
	merged  *LogView
	filter  string
	editing bool

	vp        viewport.Model
	following bool
	// view is what the middle pane is showing. It is one value rather than a
	// flag per panel, because exactly one of them can be up at a time and a set
	// of booleans would be a state that can be wrong.
	view boardView
	// collapsed is the dependency pane's fold state, by process name.
	collapsed map[string]bool
	// treeCursor is the row of the dependency pane the selection is on, which
	// is what folding acts on.
	treeCursor int
	// signalCursor is the signal the dialog has highlighted.
	signalCursor int
	// stats is the totals line the driver sends, rendered already: what a
	// process costs is a question for the operating system, and this package
	// draws what it is given.
	stats string
	pane  *rawPane

	width  int
	height int

	finished bool
	err      error
	prog     *tea.Program
	cancel   context.CancelFunc
}

func newBoardModel(raw *LogView, o BoardOptions, cancel context.CancelFunc) *boardModel {
	return &boardModel{
		title:     o.Title,
		refresh:   o.Refresh,
		onCommand: o.OnCommand,
		info:      o.Info,
		graph:     o.Dependents,
		signals:   o.Signals,
		logs:      map[string]*LogView{},
		merged:    raw,
		following: true,
		collapsed: map[string]bool{},
		pane:      newRawPane(raw),
		vp:        viewport.New(),
		cancel:    cancel,
	}
}

// boardView is what the middle pane is showing.
type boardView int

const (
	viewLog boardView = iota
	viewHelp
	viewInfo
	viewTree
	viewSignal
	viewList
)

// helpText is the key list, shown in place of the log pane.
//
// It replaces the pane rather than floating over it because there is no overlay
// machinery here worth building for one screen of text, and because the log is
// the one thing a reader can wait for.
func helpText() string {
	rows := [][2]string{
		{"↑ ↓  j k", "选进程（顶部那一行跟着换）"},
		{"space", "展开/收起服务列表：一次看全部服务的状态"},
		{"enter", "把日志面板钉在选中的进程上（就是只看这一个；再按一次取消）"},
		{"a", "回到全部进程的合并日志（钉住的反操作）"},
		{"p", "暂停 / 恢复选中的进程（保住端口和内存，进程还在）"},
		{"r / s", "重启 / 停止选中的进程"},
		{"R", "重启全部进程（要大写：小写 r 只重启选中的那个。按依赖顺序，等价 start --restart）"},
		{"B  b", "编译后重启全部进程（大小写都行，等价 start --restart --build）"},
		{"x", "给选中的进程发信号"},
		{"i", "选中进程的详情（描述、端口、配置、依赖）"},
		{"t", "依赖图（enter 折叠 / 展开，esc 退出）"},
		{"f", "跟随 / 取消跟随"},
		{"/", "过滤日志行"},
		{"ctrl+o", "全屏 raw（未加工的合并输出）"},
		{"g G pgup pgdn", "滚动（列表展开时翻的是光标，面板跟着它）"},
		{"?", "收起这份帮助"},
		{"q / ctrl+c", "停止全部并退出"},
	}
	var b strings.Builder
	for _, r := range rows {
		b.WriteString("  " + activeStyle.Render(r[0]) + mutedStyle.Render("  "+r[1]) + "\n")
	}
	return b.String()
}

// command asks the driver to do something to the selected process. Reporting
// the outcome is the driver's business: it is the one that can talk to the
// supervisor, and the board finds out what happened the same way it finds out
// anything else — from the next tick.
func (m *boardModel) command(verb string) {
	if m.onCommand == nil || m.cursor < 0 || m.cursor >= len(m.rows) {
		return
	}
	m.onCommand(m.rows[m.cursor].ID, verb)
}

// project asks the driver for something that acts on every process rather than
// on the one the cursor is on, which is why it names none: the verbs are the
// whole of what is being asked for.
//
// A finished run has nothing to act on — the supervisor is gone and what it
// watched is nobody's now — so the keys do nothing rather than asking for
// something that can only fail.
func (m *boardModel) project(verb string) {
	if m.onCommand == nil || m.finished {
		return
	}
	m.onCommand("", verb)
}

func (m *boardModel) Init() tea.Cmd {
	return tea.Batch(m.runLoop, m.tick())
}

func (m *boardModel) tick() tea.Cmd {
	return tea.Tick(200*time.Millisecond, func(time.Time) tea.Msg { return boardTickMessage{} })
}

type boardTickMessage struct{}

func (m *boardModel) runLoop() tea.Msg {
	err := m.run(context.Background(), m.send)
	return boardDoneMessage{err: err}
}

// send is called only from inside the run loop, which Init starts — sending to
// a program that has not begun running blocks.
func (m *boardModel) send(msg BoardMessage) {
	if m.prog == nil {
		return
	}
	m.prog.Send(msg)
}

func (m *boardModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.pane.width, m.pane.height = msg.Width, msg.Height
		m.resize()

	case boardTickMessage:
		m.readRows()
		m.renderPane()
		if m.finished {
			return m, nil
		}
		return m, m.tick()

	case BoardMessage:
		m.apply(msg)

	case boardDoneMessage:
		m.err = msg.err
		m.finished = true
		// One last read, so the final frame is the final state rather than the
		// state a tick ago.
		m.readRows()
		m.renderPane()
		return m, nil

	case tea.KeyPressMsg:
		return m, m.handleKey(msg)
	}
	return m, nil
}

// readRows takes the driver's snapshot and keeps the cursor on one of the rows
// it holds: a process that has gone away between two reads would otherwise leave
// the cursor on a row that is no longer drawn, and the selection row and
// commands are both read through it.
func (m *boardModel) readRows() {
	m.rows = m.refresh()
	m.cursor = min(max(m.cursor, 0), max(len(m.rows)-1, 0))
}

func (m *boardModel) handleKey(msg tea.KeyPressMsg) tea.Cmd {
	if m.pane.raw != nil && isCtrlO(msg) {
		m.pane.toggle()
		return nil
	}
	if m.pane.showRaw {
		if m.pane.handleKey(msg) {
			m.pane.showRaw = false
		}
		return nil
	}
	if m.editing {
		if closeOverlay(msg) {
			m.editing = false
			return nil
		}
		if applyFilterInput(&m.filter, msg) {
			m.renderPane()
		}
		return nil
	}

	if isQuitKey(msg) {
		// Ctrl-C is the stop, not just the exit: it cancels the context the
		// supervisor is running under, and the supervisor takes the services
		// down on its way out.
		m.cancel()
		m.err = context.Canceled
		return tea.Quit
	}

	// The panes own the arrows while one of them is up: a dialog whose list
	// could not be moved through would be a dialog with one answer.
	switch m.view {
	case viewTree:
		return m.treeKey(msg)
	case viewSignal:
		return m.signalKey(msg)
	case viewList:
		// Only the keys that mean something different in the list are taken
		// here. Everything else falls through to the keys below, so restarting
		// or pausing several processes in a row is a keystroke each rather than
		// a trip through the log pane.
		if m.listKey(msg) {
			return nil
		}
	case viewInfo, viewHelp:
		if closeOverlay(msg) {
			m.view = viewLog
			m.renderPane()
			return nil
		}
	}

	switch msg.Key().Code {
	case tea.KeyUp:
		if m.cursor > 0 {
			m.cursor--
		}
	case tea.KeyDown:
		if m.cursor < len(m.rows)-1 {
			m.cursor++
		}
	case tea.KeyEnter:
		m.pin()
	case tea.KeyEscape:
		m.view = viewLog
		m.pinned = ""
		m.renderPane()
	default:
		switch msg.Key().Text {
		case "k":
			if m.cursor > 0 {
				m.cursor--
			}
		case "j":
			if m.cursor < len(m.rows)-1 {
				m.cursor++
			}
		case "a":
			m.pinned = ""
			m.renderPane()
		case " ":
			m.toggleView(viewList)
		case "q":
			// The same as Ctrl-C: this command's whole job is to keep services
			// up, so there is no way to leave that is not also a stop.
			m.cancel()
			m.err = context.Canceled
			return tea.Quit
		case "?":
			m.toggleView(viewHelp)
		case "i":
			m.toggleView(viewInfo)
		case "t":
			// Folding needs something to fold, so the tree is offered only when
			// the driver has one to give.
			if m.graph != nil {
				m.toggleView(viewTree)
			}
		case "x":
			if len(m.signals) > 0 {
				m.signalCursor = 0
				m.toggleView(viewSignal)
			}
		case "p":
			m.togglePause()
		case "r":
			m.command("restart")
		case "s":
			m.command("stop")
		case "R":
			// Shift, and only shift: the lowercase key is the per-process
			// restart right above, and a board where `r` sometimes meant one
			// process and sometimes meant all of them would be a board where
			// nobody could predict what `r` does.
			m.project("restart-all")
		case "B", "b":
			// Either case, because nothing else here wants the lowercase one:
			// saying "B" on a button and then ignoring the b somebody types is
			// a key that looks broken.
			m.project("rebuild-all")
		case "/":
			m.editing = true
		case "f":
			m.following = !m.following
		default:
			// The keys that page a pane mean a page of processes in the list: the
			// pane follows the cursor rather than the other way round, so a scroll
			// that left the cursor behind would be undone a moment later, and a key
			// that visibly does nothing is worse than one that does something else.
			if m.view == viewList && pageCursor(&m.cursor, msg, len(m.rows), m.vp.Height()) {
				break
			}
			if scrollViewport(&m.vp, msg) {
				m.following = m.vp.AtBottom()
			}
		}
	}
	// While the list is up, the pane it is drawn in has to follow every key that
	// got this far. The arrows are the case that matters: they move a cursor the
	// log pane has no use for, so this is the only place that knows the list may
	// have scrolled. It is a rebuild of at most the processes there are, once per
	// keystroke, which is what the log pane does on its own tick anyway.
	if m.view == viewList {
		m.renderPane()
	}
	return nil
}

// pageCursor moves a list's cursor by the keys that page a pane, and reports
// whether the key was one of them. The page keeps one line of the previous one
// in view, which is how a pager pages and what keeps the reader oriented.
func pageCursor(cursor *int, msg tea.KeyPressMsg, rows, page int) bool {
	if rows == 0 {
		return false
	}
	step := max(page-1, 1)
	switch {
	case msg.Key().Code == tea.KeyPgDown:
		*cursor = min(*cursor+step, rows-1)
	case msg.Key().Code == tea.KeyPgUp:
		*cursor = max(*cursor-step, 0)
	case msg.Key().Code == tea.KeyHome || msg.Key().Text == "g":
		*cursor = 0
	case msg.Key().Code == tea.KeyEnd || msg.Key().Text == "G":
		*cursor = rows - 1
	default:
		return false
	}
	return true
}

// listKey handles the keys that mean something different in the open list: it
// is a pane over the log, so leaving it is a key of its own, and choosing from
// it does what choosing a process means everywhere else on this board — pins
// its log. It reports whether the key was one of its own.
func (m *boardModel) listKey(msg tea.KeyPressMsg) bool {
	switch {
	case closeOverlay(msg), msg.Key().Text == " ":
		// Esc and q mean "leave this pane" on the other panes too (see
		// closeOverlay), and here they leave the pin alone: what the log pane is
		// showing is not what this key is about.
		m.toggleView(viewList)
		return true
	case msg.Key().Code == tea.KeyEnter:
		// Choosing a process leaves the list: it is a picker, and a picker that
		// stayed open would hide the log it just chose. The view is set first so
		// that pinning rebuilds the log rather than the list it is leaving.
		m.view = viewLog
		m.pin()
		return true
	}
	return false
}

// toggleView shows a pane, or closes it when it is already up.
func (m *boardModel) toggleView(v boardView) {
	if m.view == v {
		m.view = viewLog
		m.renderPane()
		return
	}
	m.view = v
	if v == viewTree {
		m.treeCursor = 0
	}
	if v == viewList {
		// The list shares the log's viewport, so where the log was scrolled to
		// would otherwise be where the list opens: a reader who was at the end
		// of a long log would open an already-scrolled list. It goes back to the
		// top, and the cursor — the thing the list is for — is scrolled into
		// view from there.
		m.vp.GotoTop()
	}
}

// togglePause pauses the selected process, or lets it run again when it is
// already paused.
//
// One key for both because it is one question — should this be running right
// now? — and the row already says which answer is in force.
func (m *boardModel) togglePause() {
	if m.cursor < 0 || m.cursor >= len(m.rows) {
		return
	}
	if m.rows[m.cursor].Paused {
		m.command("unpause")
		return
	}
	m.command("pause")
}

// treeKey is the dependency pane's keys: the arrows move a cursor through what
// is drawn, and enter folds or unfolds what it is on.
func (m *boardModel) treeKey(msg tea.KeyPressMsg) tea.Cmd {
	if closeOverlay(msg) {
		m.view = viewLog
		m.renderPane()
		return nil
	}
	rows := m.treeRows()
	switch msg.Key().Code {
	case tea.KeyUp:
		if m.treeCursor > 0 {
			m.treeCursor--
		}
	case tea.KeyDown:
		if m.treeCursor < len(rows)-1 {
			m.treeCursor++
		}
	case tea.KeyEnter:
		// A section heading is a heading, not a node: there is nothing under it
		// to fold, and folding it would be folding a checkout.
		if m.treeCursor < len(rows) && rows[m.treeCursor].Name != "" {
			name := rows[m.treeCursor].Name
			m.collapsed[name] = !m.collapsed[name]
		}
	}
	return nil
}

// signalKey is the signal dialog's keys. It ends in one of two ways: a signal is
// chosen and sent, or the dialog is closed and nothing is.
func (m *boardModel) signalKey(msg tea.KeyPressMsg) tea.Cmd {
	if closeOverlay(msg) {
		m.view = viewLog
		m.renderPane()
		return nil
	}
	switch msg.Key().Code {
	case tea.KeyUp:
		if m.signalCursor > 0 {
			m.signalCursor--
		}
	case tea.KeyDown:
		if m.signalCursor < len(m.signals)-1 {
			m.signalCursor++
		}
	case tea.KeyEnter:
		if m.cursor >= 0 && m.cursor < len(m.rows) && m.signalCursor < len(m.signals) {
			m.command("signal:" + m.signals[m.signalCursor])
		}
		m.view = viewLog
		m.renderPane()
	}
	return nil
}

// treeRows is the dependency pane's content, folded as the reader left it.
func (m *boardModel) treeRows() []treeRow {
	if m.graph == nil {
		return nil
	}
	return graphTree(m.graph(), m.collapsed)
}

// pin selects the process whose log the pane shows.
func (m *boardModel) pin() {
	if m.cursor < 0 || m.cursor >= len(m.rows) {
		return
	}
	name := m.rows[m.cursor].ID
	if m.pinned == name {
		m.pinned = ""
	} else {
		m.pinned = name
	}
	m.renderPane()
}

func (m *boardModel) apply(msg BoardMessage) {
	switch msg.Kind {
	case "clear":
		// The supervisor forgot this process's output; the pane showing it has
		// to forget too, or the two disagree about what is still there.
		if lv, ok := m.logs[msg.Process]; ok {
			lv.Clear()
			m.renderPane()
		}
	case "log":
		m.logsFor(msg.Process).Append(msg.Line)
		// The merged stream carries the name of whoever said it: in a view of
		// twelve processes, a line without one is a line a reader cannot place.
		m.merged.Append(msg.Process + " " + msg.Line)
		if m.pinned == msg.Process || m.pinned == "" {
			m.renderPane()
		}
	case "note":
		m.merged.Append("· " + msg.Detail())
		m.renderPane()
	case "stats":
		// The totals, which the driver samples on its own slower clock: they are
		// a conversation with the operating system about every pid, and the rows
		// are a snapshot the supervisor already holds.
		m.stats = msg.Line
	}
}

// Detail is the note's text. A note has no line number to speak of, so the
// driver puts its prose in Line like a log line would; this is the only place
// that knows the two arrive the same way.
func (b BoardMessage) Detail() string {
	if b.Line != "" {
		return b.Line
	}
	return b.Process
}

func (m *boardModel) logsFor(name string) *LogView {
	if lv, ok := m.logs[name]; ok {
		return lv
	}
	lv := NewLogView(500)
	m.logs[name] = lv
	return lv
}

// renderPane rebuilds whatever the middle pane is showing. Both the log and the
// list are drawn in the same viewport, so a rebuild has to know which one is up
// — a tick that only ever rebuilt the log would silently replace an open list
// with the log twice a second.
func (m *boardModel) renderPane() {
	if m.view == viewList {
		m.renderList()
		return
	}
	m.renderLog()
}

// renderList draws the processes into the pane and keeps the one the cursor is
// on in view.
//
// The scrolling is deliberately the smallest that works rather than
// viewport.EnsureVisible, which puts the line it is given at the top of the
// pane: a list that jumps by a screen every time the cursor touches its bottom
// edge is one nobody can read while walking down it.
func (m *boardModel) renderList() {
	m.vp.SetContent(m.listContent())
	if len(m.rows) == 0 {
		return
	}
	cursor := min(max(m.cursor, 0), len(m.rows)-1)
	top := m.vp.YOffset()
	height := m.vp.Height()
	switch {
	case cursor < top:
		m.vp.SetYOffset(cursor)
	case cursor >= top+height:
		m.vp.SetYOffset(cursor - height + 1)
	}
}

// listContent is the open list: every process, one line each, in the order the
// driver gave them.
func (m *boardModel) listContent() string {
	var b strings.Builder
	for i, r := range m.rows {
		b.WriteString(m.rowLine(i, r) + "\n")
	}
	return b.String()
}

// renderLog rebuilds the log pane from whichever source is selected.
func (m *boardModel) renderLog() {
	content := m.paneContent()
	m.vp.SetContent(content)
	if m.following {
		m.vp.GotoBottom()
	}
}

// paneContent is the text the log pane shows: one process when one is pinned,
// everything otherwise, filtered by whatever the reader typed.
func (m *boardModel) paneContent() string {
	source := m.merged
	if m.pinned != "" {
		source = m.logsFor(m.pinned)
	}
	if source == nil {
		return ""
	}
	lines := source.Lines()
	var b strings.Builder
	for _, line := range lines {
		if m.filter != "" && !strings.Contains(line, m.filter) {
			continue
		}
		b.WriteString(wrapLine(line, m.width) + "\n")
	}
	return b.String()
}

// resize reapplies the terminal size to the pane and the viewport.
//
// The pane is the whole screen less the furniture around it, and deliberately
// not less anything per process: how many services a project has is not a reason
// for its logs to be unreadable. The list of them is one keystroke away and
// scrolls (see viewList).
func (m *boardModel) resize() {
	if m.height < 8 {
		return
	}
	// Title, blank, the selection row, two rules, the blank between them and
	// the hint — and one more for the totals, when the driver has sent them.
	fixed := 7
	if m.stats != "" {
		fixed++
	}
	m.vp.SetWidth(m.width)
	m.vp.SetHeight(max(m.height-fixed, 4))
	m.renderPane()
}

func (m *boardModel) View() tea.View {
	if m.pane.showRaw {
		return m.pane.view(m.title)
	}

	var b strings.Builder
	fmt.Fprintf(&b, "%s\n", titleStyle.Render(m.title))
	// The totals go under the title rather than in the hint line: they are about
	// the project, and the hint line is about this reader's keys.
	if m.stats != "" {
		b.WriteString(mutedStyle.Render("  "+m.stats) + "\n")
	}
	b.WriteString("\n")
	b.WriteString(m.selector() + "\n")
	b.WriteString(m.rule())
	switch {
	case m.view == viewHelp:
		b.WriteString(helpText())
	case m.view == viewInfo:
		b.WriteString(m.infoPane())
	case m.view == viewTree:
		b.WriteString(m.treePane())
	case m.view == viewSignal:
		b.WriteString(m.signalPane())
	case m.view == viewList, m.height > 0:
		// The list is drawn in the same viewport as the log, so it is drawn the
		// same way — and it is drawn from the viewport even before the board has
		// been sized, rather than falling back on the log it is covering.
		b.WriteString(m.vp.View())
	default:
		b.WriteString(m.paneContent())
	}
	b.WriteString("\n")
	b.WriteString(m.rule())
	b.WriteString(m.hint())
	v := tea.NewView(b.String())
	v.AltScreen = true
	return v
}

// infoPane is what is known about the selected process and cannot fit in a row.
func (m *boardModel) infoPane() string {
	name := m.selected()
	if name == "" {
		return mutedStyle.Render("  没有选中的进程") + "\n"
	}
	var b strings.Builder
	b.WriteString(activeStyle.Render("  "+name) + "\n")
	if m.info == nil {
		return b.String()
	}
	for _, line := range m.info(name) {
		if line.Value == "" {
			continue
		}
		b.WriteString("  " + mutedStyle.Render(fmt.Sprintf("%-14s", line.Label)) + line.Value + "\n")
	}
	return b.String()
}

// treePane draws the dependency graph, folded as the reader left it.
func (m *boardModel) treePane() string {
	rows := m.treeRows()
	if len(rows) == 0 {
		return mutedStyle.Render("  这个项目没有声明依赖") + "\n"
	}
	selected := ""
	if m.treeCursor >= 0 && m.treeCursor < len(rows) {
		selected = rows[m.treeCursor].Name
	}
	return renderTree(rows, selected)
}

// signalPane is the dialog: the signals the supervisor can send, with one
// highlighted, and the process they would go to.
func (m *boardModel) signalPane() string {
	var b strings.Builder
	b.WriteString(mutedStyle.Render("  发送给 ") + activeStyle.Render(m.selected()) + "\n")
	for i, sig := range m.signals {
		marker := "  "
		text := mutedStyle.Render(sig)
		if i == m.signalCursor {
			marker = activeStyle.Render("▶ ")
			text = activeStyle.Render(sig)
		}
		b.WriteString(marker + text + "\n")
	}
	return b.String()
}

// selected is the process the list's cursor is on.
func (m *boardModel) selected() string {
	if m.cursor < 0 || m.cursor >= len(m.rows) {
		return ""
	}
	return m.rows[m.cursor].ID
}

// selector is the one line the board keeps for the processes themselves: the
// one the cursor is on, with what it is doing. Without it there would be no way
// to say what the keys would act on — the list that used to be here is behind
// the space bar (see viewList).
//
// The line is cut to the terminal's width rather than left to be cut by it: the
// frame is drawn into a screen of a fixed size, so what does not fit loses its
// right end. Cutting it here is what decides which end that is — the process is
// never what goes, and the warning goes before the row does.
func (m *boardModel) selector() string {
	if len(m.rows) == 0 {
		return mutedStyle.Render("  starting…")
	}
	line := m.rowLine(m.cursor, m.rows[m.cursor])
	// The warning is only worth the room while the list is folded: with the
	// list open, the state of every process is already on the screen.
	var warn string
	if m.view != viewList {
		warn = attentionLine(attention(m.rows))
	}
	return fitLine(line, warn, m.affordance(), m.width)
}

// affordance says how to open or close the list, on the line the reader is
// already looking at.
//
// Deliberately not the ▸/▾ the dependency tree folds with: those are on the same
// screen (one keystroke away) and mean the opposite thing — there, ▾ is the open
// state.
func (m *boardModel) affordance() string {
	if len(m.rows) == 0 {
		return ""
	}
	if m.view == viewList {
		return mutedStyle.Render("⌃ 空格收起")
	}
	return mutedStyle.Render("⌄ 空格看全部")
}

// attention names the processes a reader should know about without opening the
// list, in the order they are drawn.
//
// Two states qualify, and both are the ones the totals line cannot show: a
// process that failed for good (Error — it is not coming back), and one that is
// running but has said nothing for long enough that the driver said so. The rest
// of the unhappy states — Pending, Launching, Restarting — are visible as the
// gap in "N/M running" on the line above, and a process that was paused was
// paused on purpose.
func attention(rows []BoardRow) []string {
	var out []string
	for _, r := range rows {
		if r.State == "Error" || r.Silent != "" {
			out = append(out, r.ID)
		}
	}
	return out
}

// attentionLine renders those names as the sentence appended to the selection
// row, or "" when there is nothing to say. It names at most three: this shares a
// line with the selection, and the list is one keystroke away for the rest.
func attentionLine(names []string) string {
	if len(names) == 0 {
		return ""
	}
	shown := names[:min(len(names), 3)]
	text := fmt.Sprintf("⚠ %d 个服务需要关注：%s", len(names), strings.Join(shown, "、"))
	if len(names) > len(shown) {
		text += " 等"
	}
	return warnStyle.Render(text)
}

// fitLine places the selection row, the warning and the affordance on one line
// of at most width columns, giving up room in that order of importance: the row
// is what the keys act on, the warning is what must not be missed, and the
// affordance is the one part the hint line below also spells out.
func fitLine(row, warn, afford string, width int) string {
	const gap = "   "
	full := joinParts(gap, row, warn, afford)
	if width <= 0 || ansi.StringWidth(full) <= width {
		return full
	}
	// The affordance is the only part that can go entirely.
	without := joinParts(gap, row, warn)
	if warn == "" || ansi.StringWidth(without) <= width {
		return ansi.Cut(without, 0, width)
	}
	// The warning is longer than the room it is sharing. The row keeps the columns
	// that say which process it is — a name, a port, a state — and the warning
	// takes what is left, cut to it: on a terminal this narrow the count is what
	// sends a reader to the list, and the names are in it.
	const rowFloor = 32
	room := min(max(width-ansi.StringWidth(gap+warn), min(ansi.StringWidth(row), rowFloor)), width)
	return ansi.Cut(row, 0, room) + ansi.Cut(gap+warn, 0, width-room)
}

// joinParts joins the non-empty parts with gap.
func joinParts(gap string, parts ...string) string {
	kept := make([]string, 0, len(parts))
	for _, p := range parts {
		if p != "" {
			kept = append(kept, p)
		}
	}
	return strings.Join(kept, gap)
}

func (m *boardModel) rowLine(i int, r BoardRow) string {
	// The marker is the whole of the selection indication. Restyling the row to
	// say "this one" would take away the colour that says what state it is in,
	// and the state is what a reader is looking at.
	marker := "  "
	switch {
	case m.pinned == r.ID:
		marker = activeStyle.Render("● ")
	case i == m.cursor:
		marker = activeStyle.Render("▶ ")
	}

	state := r.State
	switch {
	case r.Paused:
		// Paused is not one of the states — the process is Running and stays
		// Running — so it is said here, where the reader is looking for what
		// this process is doing.
		state = warnStyle.Render("paused")
	case r.State == "Running" && r.Ready:
		state = checkStyle.Render("ready")
	case r.State == "Running":
		state = warnStyle.Render("running")
	default:
		state = stateStyle(r.State).Render(strings.ToLower(r.State))
	}

	detail := r.Detail
	if r.Restarts > 0 && !strings.Contains(detail, "restart") {
		restarts := fmt.Sprintf("%d restarts", r.Restarts)
		if detail == "" {
			detail = restarts
		} else {
			detail = detail + " · " + restarts
		}
	}
	// A process that is up and has said nothing for a long time is the one a
	// reader cannot otherwise pick out: "ready" and "hung" look the same.
	if r.Silent != "" && !r.Paused {
		noOutput := "no output for " + r.Silent
		if detail == "" {
			detail = noOutput
		} else {
			detail = detail + " · " + noOutput
		}
	}
	if detail == "" {
		detail = dimmed(r)
	}

	line := fmt.Sprintf("%s%-12s %-6s %s", marker, r.ID, portCell(r.Port), state)
	if detail != "" {
		line += "  " + mutedStyle.Render(detail)
	}
	return line
}

// dimmed is the trailing text for an ordinary row: a pid when there is one, so
// that "which process is this" is answerable without another command.
func dimmed(r BoardRow) string {
	if r.PID != 0 {
		return fmt.Sprintf("pid %d", r.PID)
	}
	return ""
}

func portCell(port int) string {
	if port == 0 {
		return "-"
	}
	return fmt.Sprintf("%d", port)
}

// stateStyle picks the colour for a lifecycle word.
func stateStyle(state string) lipgloss.Style {
	switch state {
	case "Error":
		return failStyle
	case "Completed", "Stopped":
		return mutedStyle
	case "Skipped":
		return warnStyle
	case "Restarting", "Launching", "Pending", "Terminating", "Scheduled":
		return warnStyle
	default:
		return doneStyle
	}
}

func (m *boardModel) rule() string {
	width := m.width
	if width <= 0 {
		width = 40
	}
	return mutedStyle.Render(strings.Repeat("─", width)) + "\n"
}

// hint is the bottom line: the two things on this board that act on the whole
// project, and then the keys for wherever the reader currently is.
//
// The buttons come first for a reason that is about the terminal rather than
// about emphasis: the frame is drawn into a fixed screen, so a line wider than
// the terminal loses its right end rather than wrapping — and the end of a long
// key list is what falls off first. An action nobody can see is one nobody
// presses.
//
// They are not offered once the run is over: everything is stopped by then, and
// there is nothing left to restart.
func (m *boardModel) hint() string {
	if m.finished {
		return m.keyHint()
	}
	return joinParts("   ", m.actions(), m.keyHint())
}

// actions renders the two buttons.
func (m *boardModel) actions() string {
	return activeStyle.Render("[R 重启全部]") + "  " + activeStyle.Render("[B 编译重启]")
}

// keyHint is the key list for whatever is showing.
func (m *boardModel) keyHint() string {
	if m.editing {
		return mutedStyle.Render("filter: "+m.filter+"▏") + mutedStyle.Render("  ·  ") +
			mutedStyle.Render("enter to keep, esc to clear")
	}
	// A pane that is up says how to leave it, in place of the list's own keys:
	// the moment a reader needs the hint is the moment they are somewhere else.
	switch m.view {
	case viewTree:
		return hintLine("↑↓ move", "enter fold", "esc close")
	case viewSignal:
		return hintLine("↑↓ choose", "enter send to "+m.selected(), "esc cancel")
	case viewInfo, viewHelp:
		return hintLine("esc close", "? help")
	case viewList:
		// The list answers the keys the row list used to: the same commands,
		// one after another, without going back through the log for each.
		return hintLine("↑↓ select", "enter pin", "r/s/p act on the cursor", "esc close")
	}
	parts := []string{
		"↑↓ select", "enter pin", "space list", "p pause", "r restart", "s stop", "x signal",
		"i info", "t graph", "/ filter", "ctrl+o raw", "? help", "ctrl+c stop and exit",
	}
	// What the pane is showing, said first — because the log of one process and
	// the log of all of them look alike whenever the pinned one is the only one
	// talking. Pinned, the line also says the key that undoes it (`a`); showing
	// everything, that key is the `enter pin` already in the list, and the way
	// out is not the key that got you in.
	if m.pinned != "" {
		parts = append([]string{"showing " + m.pinned, "a for all"}, parts...)
	} else {
		parts = append([]string{"showing all processes"}, parts...)
	}
	if m.finished {
		return hintLine(parts...) + "\n" + m.finishedLine()
	}
	return hintLine(parts...)
}

func (m *boardModel) finishedLine() string {
	if m.err != nil && m.err != context.Canceled {
		return failStyle.Render("✗ " + m.err.Error())
	}
	return checkStyle.Render("✓ everything is stopped — press q to exit")
}
