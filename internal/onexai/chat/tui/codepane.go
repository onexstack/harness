// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package tui

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/vt"
	"github.com/creack/pty"
)

// codePane embeds a real Claude Code session in the chat TUI's right-hand
// column.
//
// Claude Code is a full-screen terminal application, so "embed it" means
// "be its terminal": the process runs on a pty we own, its output is fed to a
// VT emulator, and the emulator's screen is rendered into the pane on every
// repaint. Keystrokes travel the other way through the same emulator, which is
// what encodes them the way a real terminal would (application cursor keys,
// bracketed paste, SGR mouse, ...).
//
// One pane drives one process. The chat model owns exactly one pane at a time:
// switching sessions closes the old one, and because the entry keeps its Claude
// session id, nothing is lost — reopening resumes it.
type codePane struct {
	name      string
	sessionID string
	workDir   string
	resume    bool

	emu  *vt.Emulator
	ptmx *os.File
	cmd  *exec.Cmd

	// events carries repaint pings and the final exit message to the UI loop.
	// Pings are dropped when the loop is behind (a newer frame makes an older
	// one redundant); the exit message is always delivered.
	events chan tea.Msg
	done   chan struct{}

	closeOnce sync.Once
	// mu serializes the emulator: output is parsed on the reader goroutine while
	// input, resizes and renders happen on the UI goroutine.
	mu sync.Mutex

	width, height int
	focused       bool
	exited        atomic.Bool
	startErr      error
}

// codeDirtyMessage tells the UI loop the pane's screen changed. Multiple pings can
// collapse into one repaint; the pane pointer lets a stale pane (already closed
// when the message was in flight) be ignored.
type codeDirtyMessage struct{ pane *codePane }

// codeExitMessage reports that the embedded claude process ended.
type codeExitMessage struct {
	pane *codePane
	err  error
}

// Bounds on the emulated terminal. A TUI asked to draw into one column does not
// fail gracefully, and the chat can be resized that small.
const (
	minCodeCols = 20
	minCodeRows = 5
)

func newCodePane(name, sessionID, workDir string, resume bool) *codePane {
	return &codePane{
		name:      name,
		sessionID: sessionID,
		workDir:   workDir,
		resume:    resume,
		events:    make(chan tea.Msg, 64),
		done:      make(chan struct{}),
	}
}

// start launches `claude` on a pty sized to the pane and returns the command
// that waits for the pane's first event.
//
// Claude Code runs its own interactive UI here, so no prompt is passed: the
// session is either new (--session-id) or an existing one we resume.
func (p *codePane) start(width, height int) tea.Cmd {
	p.width, p.height = clampPaneSize(width, height)

	bin, err := exec.LookPath("claude")
	if err != nil {
		p.startErr = fmt.Errorf("找不到 claude 可执行文件：%w", err)
		p.exited.Store(true)
		return nil
	}

	args := []string{}
	if p.resume {
		args = append(args, "--resume", p.sessionID)
	} else {
		args = append(args, "--session-id", p.sessionID)
	}

	cmd := exec.Command(bin, args...)
	if p.workDir != "" {
		cmd.Dir = p.workDir
	}
	cmd.Env = paneEnv()

	ptmx, err := pty.StartWithSize(cmd, &pty.Winsize{
		Cols: uint16(p.width),
		Rows: uint16(p.height),
	})
	if err != nil {
		p.startErr = fmt.Errorf("启动 claude 失败：%w", err)
		p.exited.Store(true)
		return nil
	}

	p.mu.Lock()
	p.emu = vt.NewEmulator(p.width, p.height)
	p.mu.Unlock()
	p.cmd, p.ptmx = cmd, ptmx

	go p.readLoop()
	go p.pumpInput()

	if p.focused {
		p.applyFocus(true)
	}
	return p.waitEvent()
}

// paneEnv is the environment the child sees. TERM and COLORTERM are set to what
// the emulator actually implements rather than inherited: the emulator answers
// xterm queries and understands 24-bit colour, but not the kitty keyboard
// protocol, and TERM is how the child decides which of those to try.
//
// Claude Code's own environment markers are dropped. The common case is a chat
// started from a terminal, but a chat started from inside Claude Code (an IDE
// task, a `!` command) would otherwise hand the child CLAUDE_CODE_CHILD_SESSION
// — which turns transcript saving off, i.e. makes every entry unresumable — and
// its parent's session id and messaging socket. This pane is a session of its
// own, so it gets a top-level environment.
func paneEnv() []string {
	env := make([]string, 0, len(os.Environ())+2)
	for _, kv := range os.Environ() {
		if strings.HasPrefix(kv, "TERM=") || strings.HasPrefix(kv, "COLORTERM=") {
			continue
		}
		if strings.HasPrefix(kv, "CLAUDE") || strings.HasPrefix(kv, "AI_AGENT=") {
			continue
		}
		env = append(env, kv)
	}
	return append(env, "TERM=xterm-256color", "COLORTERM=truecolor")
}

// readLoop parses the child's output into the emulator and reports its exit.
func (p *codePane) readLoop() {
	buf := make([]byte, 32*1024)
	for {
		n, err := p.ptmx.Read(buf)
		if n > 0 {
			p.mu.Lock()
			if p.emu != nil {
				_, _ = p.emu.Write(buf[:n])
			}
			p.mu.Unlock()
			p.ping()
		}
		if err != nil {
			break
		}
	}

	// Wait reaps the process; the read error above is the pty's "the other end
	// is gone", not the exit status we want to report.
	waitErr := p.cmd.Wait()
	p.exited.Store(true)
	// Release the input side too: nothing will ever read a key again. The screen
	// stays readable, which is what the chat keeps showing.
	p.mu.Lock()
	if p.emu != nil {
		_ = p.emu.Close()
	}
	p.mu.Unlock()

	select {
	case p.events <- codeExitMessage{pane: p, err: waitErr}:
	case <-p.done:
	}
}

// pumpInput forwards everything the emulator turns into input bytes (keys,
// pastes, mouse reports) to the child.
func (p *codePane) pumpInput() {
	buf := make([]byte, 4096)
	for {
		n, err := p.emu.Read(buf)
		if n > 0 && p.ptmx != nil {
			if _, werr := p.ptmx.Write(buf[:n]); werr != nil {
				return
			}
		}
		if err != nil {
			return
		}
	}
}

// waitEvent blocks until the pane has something to report. It is the pane's
// counterpart to the chat's waitForFrame.
func (p *codePane) waitEvent() tea.Cmd {
	return func() tea.Msg {
		select {
		case msg := <-p.events:
			// Give a burst of output a few milliseconds to land before repainting:
			// Claude Code writes many small chunks per frame, and redrawing the
			// chat for each one would cap throughput far below what the terminal
			// itself can show.
			if _, ok := msg.(codeDirtyMessage); ok {
				time.Sleep(16 * time.Millisecond)
			}
			return msg
		case <-p.done:
			return nil
		}
	}
}

// ping asks for a repaint, dropping the request when one is already pending.
func (p *codePane) ping() {
	select {
	case p.events <- codeDirtyMessage{pane: p}:
	default:
	}
}

// close terminates the session and releases its pty. The entry's Claude session
// id survives, so this is a pause, not a loss: opening the entry again resumes.
func (p *codePane) close() {
	p.closeOnce.Do(func() {
		close(p.done)
		if p.ptmx != nil {
			_ = p.ptmx.Close()
		}
		if p.cmd != nil && p.cmd.Process != nil {
			_ = p.cmd.Process.Kill()
		}
		if p.emu != nil {
			p.mu.Lock()
			_ = p.emu.Close()
			p.mu.Unlock()
		}
	})
}

// handleKey forwards one keystroke to the child.
func (p *codePane) handleKey(msg tea.KeyPressMsg) {
	if p.emu == nil || p.exited.Load() {
		return
	}
	k := msg.Key()

	// The emulator implements no kitty keyboard protocol, so Shift+Enter would
	// encode to nothing. Claude Code reads Option+Enter as "insert a newline",
	// and ESC CR is how a terminal spells that, so the two are the same key to
	// the child.
	if k.Code == tea.KeyEnter && k.Mod.Contains(tea.ModShift) {
		p.sendText("\x1b\r")
		return
	}

	p.mu.Lock()
	p.emu.SendKey(uv.KeyPressEvent{
		Text:        k.Text,
		Mod:         k.Mod,
		Code:        k.Code,
		ShiftedCode: k.ShiftedCode,
		BaseCode:    k.BaseCode,
		IsRepeat:    k.IsRepeat,
	})
	p.mu.Unlock()
}

// paste forwards bracketed-paste content; the emulator wraps it in the bracket
// sequences only when the child asked for them.
func (p *codePane) paste(text string) {
	if p.emu == nil || p.exited.Load() {
		return
	}
	p.mu.Lock()
	p.emu.Paste(text)
	p.mu.Unlock()
}

func (p *codePane) sendText(text string) {
	if p.emu == nil {
		return
	}
	p.mu.Lock()
	p.emu.SendText(text)
	p.mu.Unlock()
}

// sendMouse forwards a mouse event with pane-relative coordinates. The emulator
// drops it unless the child enabled a mouse tracking mode, so an app that does
// not want the mouse (most of Claude Code's dialogs) never sees one.
func (p *codePane) sendMouse(ev uv.MouseEvent) {
	if p.emu == nil || p.exited.Load() {
		return
	}
	p.mu.Lock()
	p.emu.SendMouse(ev)
	p.mu.Unlock()
}

// resize tracks the chat layout. The child is told through TIOCSWINSZ, which is
// how a terminal app learns to redraw at the new size.
func (p *codePane) resize(width, height int) {
	width, height = clampPaneSize(width, height)
	if width == p.width && height == p.height {
		return
	}
	p.width, p.height = width, height

	if p.emu != nil {
		p.mu.Lock()
		p.emu.Resize(width, height)
		p.mu.Unlock()
	}
	if p.ptmx != nil {
		_ = pty.Setsize(p.ptmx, &pty.Winsize{
			Cols: uint16(width),
			Rows: uint16(height),
		})
	}
}

func (p *codePane) applyFocus(focused bool) {
	if p.emu == nil {
		return
	}
	p.mu.Lock()
	if focused {
		p.emu.Focus()
	} else {
		p.emu.Blur()
	}
	p.mu.Unlock()
}

func (p *codePane) focus() {
	if p.focused {
		return
	}
	p.focused = true
	p.applyFocus(true)
}

func (p *codePane) blur() {
	if !p.focused {
		return
	}
	p.focused = false
	p.applyFocus(false)
}

// render draws the current screen. Lines are truncated to the pane width
// (styles preserved) and padded to its height so the chat's layout arithmetic
// holds even while the child is mid-redraw.
func (p *codePane) render() string {
	if p.startErr != nil {
		return titleStyle.Render("编码") + "\n\n" +
			errorStyle.Render(p.startErr.Error()) + "\n\n" +
			mutedStyle.Render("确认 claude 已在 PATH 中，按 F3 重新启动。")
	}
	if p.emu == nil {
		return mutedStyle.Render("正在启动编码会话…")
	}

	p.mu.Lock()
	raw := p.emu.Render()
	p.mu.Unlock()

	lines := strings.Split(raw, "\n")
	if len(lines) > p.height {
		lines = lines[:p.height]
	}
	for i, line := range lines {
		lines[i] = ansi.Truncate(line, p.width, "")
	}
	for len(lines) < p.height {
		lines = append(lines, "")
	}
	return strings.Join(lines, "\n")
}

// cursor returns the child's caret in pane-relative cells, for the chat to draw
// the terminal cursor there. Claude Code hides it while it is working, which is
// the same information a real terminal would show.
func (p *codePane) cursor() (x, y int, shape tea.CursorShape, ok bool) {
	if p.emu == nil || p.exited.Load() {
		return 0, 0, 0, false
	}
	p.mu.Lock()
	hidden := p.emu.CursorHidden()
	pos := p.emu.CursorPosition()
	style, _ := p.emu.CursorStyle()
	p.mu.Unlock()

	if hidden {
		return 0, 0, 0, false
	}
	x, y = pos.X, pos.Y
	if x < 0 || x >= p.width || y < 0 || y >= p.height {
		return 0, 0, 0, false
	}
	switch style {
	case vt.CursorUnderline:
		shape = tea.CursorUnderline
	case vt.CursorBar:
		shape = tea.CursorBar
	default:
		shape = tea.CursorBlock
	}
	return x, y, shape, true
}

// selectionText returns the text on rows y1..y2 of the emulated screen, for the
// chat's drag-to-copy. Only the screen is readable: the emulator keeps
// scrollback, but a selection is always made on what is visible.
func (p *codePane) selectionText(y1, y2 int) string {
	if p.emu == nil {
		return ""
	}
	if y1 > y2 {
		y1, y2 = y2, y1
	}
	lines := make([]string, 0, y2-y1+1)

	p.mu.Lock()
	for y := y1; y <= y2; y++ {
		if y < 0 || y >= p.height {
			continue
		}
		var sb strings.Builder
		for x := 0; x < p.width; x++ {
			c := p.emu.CellAt(x, y)
			if c == nil || c.Width == 0 {
				continue
			}
			sb.WriteString(c.String())
		}
		lines = append(lines, strings.TrimRight(sb.String(), " "))
	}
	p.mu.Unlock()

	return strings.Join(lines, "\n")
}

// screenText returns the plain text on the emulated screen, rows joined by
// newlines. It is how the model reads a message Claude Code printed and left
// behind (see the resume fallback).
func (p *codePane) screenText() string {
	return p.selectionText(0, p.height-1)
}

func clampPaneSize(width, height int) (int, int) {
	if width < minCodeCols {
		width = minCodeCols
	}
	if height < minCodeRows {
		height = minCodeRows
	}
	return width, height
}
