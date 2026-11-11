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
)

// RunSteps runs fn while rendering a title plus a growing spinner/step list on
// stderr. fn runs in a goroutine; the step callback advances the active step.
// fn's returned label becomes the final outcome line (coloured by err == nil).
//
// It returns fn's error, or context.Canceled when the user interrupts with
// Ctrl+C. Use it for slow/structured commands (verify, review, translate, …)
// whose machine payload is written to stdout by the caller after RunSteps
// returns.
func RunSteps(title string, fn func(ctx context.Context, step func(label string)) (string, error)) error {
	return RunStepsWithRaw(title, nil, fn)
}

// RunStepsWithRaw is RunSteps with an optional raw transcript. When raw is
// non-nil, Ctrl+O toggles a full-screen view of the raw subprocess output that
// producers append to it.
func RunStepsWithRaw(title string, raw *LogView, fn func(ctx context.Context, step func(label string)) (string, error)) error {
	ctx, cancel := context.WithCancel(context.Background())
	m := &stepsModel{
		title:   title,
		run:     fn,
		pane:    newRawPane(raw),
		ctx:     ctx,
		cancel:  cancel,
		started: time.Now(),
		spinner: spinner.New(spinner.WithSpinner(spinner.MiniDot), spinner.WithStyle(activeStyle)),
	}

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

// stepState is the lifecycle of a single progress-list line.
type stepState int

const (
	stepActive stepState = iota
	stepDone
	stepFailed
)

type step struct {
	state stepState
	label string
}

type stepMessage struct{ label string }

type finishedMessage struct {
	label string
	err   error
}

// rawTickMessage requests a repaint of the raw output overlay.
type rawTickMessage struct{}

type stepsModel struct {
	title   string
	steps   []step
	spinner spinner.Model
	started time.Time

	pane   *rawPane // nil disables the Ctrl+O raw overlay
	width  int
	height int

	err  error
	done bool

	prog   *tea.Program
	ctx    context.Context
	cancel context.CancelFunc

	run func(ctx context.Context, step func(label string)) (string, error)
}

func (m *stepsModel) Init() tea.Cmd {
	cmds := []tea.Cmd{m.spinner.Tick, m.runStep}
	if m.pane.raw != nil {
		cmds = append(cmds, m.rawTick())
	}
	return tea.Batch(cmds...)
}

// runStep runs fn in a tea.Cmd goroutine and reports completion.
func (m *stepsModel) runStep() tea.Msg {
	label, err := m.run(m.ctx, m.activate)
	return finishedMessage{label: label, err: err}
}

// activate forwards a step transition into the bubbletea loop (Send is safe
// from any goroutine).
func (m *stepsModel) activate(label string) {
	if m.prog != nil {
		m.prog.Send(stepMessage{label: label})
	}
}

// rawTick re-arms the periodic repaint of the raw overlay while it is visible.
func (m *stepsModel) rawTick() tea.Cmd {
	return tea.Tick(250*time.Millisecond, func(time.Time) tea.Msg { return rawTickMessage{} })
}

func (m *stepsModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.pane.width = msg.Width
		m.pane.height = msg.Height

	case spinner.TickMsg:
		var cmd tea.Cmd
		m.spinner, cmd = m.spinner.Update(msg)
		return m, cmd

	case stepMessage:
		m.activateStep(msg.label)
		return m, nil

	case rawTickMessage:
		if m.pane.showRaw {
			m.pane.refresh()
		}
		// Stop ticking once the run is done or when there is no raw view.
		if m.done || m.pane.raw == nil {
			return m, nil
		}
		return m, m.rawTick()

	case finishedMessage:
		m.err = msg.err
		m.finish(msg.label, msg.err == nil)
		return m, tea.Quit

	case tea.KeyPressMsg:
		if isQuitKey(msg) {
			m.cancel()
			m.err = context.Canceled
			m.finish("Cancelled", false)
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
	}
	return m, nil
}

// activateStep marks the current active step done and appends a new active one.
func (m *stepsModel) activateStep(label string) {
	for i := range m.steps {
		if m.steps[i].state == stepActive {
			m.steps[i].state = stepDone
		}
	}
	m.steps = append(m.steps, step{state: stepActive, label: label})
}

// finish finalises the step list with the outcome. Idempotent.
func (m *stepsModel) finish(label string, ok bool) {
	if m.done {
		return
	}
	m.done = true
	for i := range m.steps {
		if m.steps[i].state == stepActive {
			m.steps[i].state = stepDone
		}
	}

	if label == "" {
		if ok {
			label = "Done"
		} else {
			label = "Failed"
		}
	}
	if ok {
		m.steps = append(m.steps, step{state: stepDone, label: label})
	} else {
		m.steps = append(m.steps, step{state: stepFailed, label: label})
	}
}

func (m *stepsModel) View() tea.View {
	if m.pane.showRaw {
		return m.pane.view(m.title)
	}

	var b strings.Builder
	fmt.Fprintf(&b, "%s\n", titleStyle.Render(m.title))

	for _, s := range m.steps {
		switch s.state {
		case stepDone:
			fmt.Fprintf(&b, "%s %s\n", checkStyle.Render("✓"), doneStyle.Render(s.label))
		case stepFailed:
			fmt.Fprintf(&b, "%s %s\n", checkStyle.Render("✗"), failStyle.Render(s.label))
		case stepActive:
			fmt.Fprintf(&b, "%s %s\n", m.spinner.View(), activeStyle.Render(s.label))
		}
	}

	if !m.done {
		elapsed := time.Since(m.started).Round(time.Second)
		b.WriteString("\n" + hintLine(fmt.Sprintf("elapsed %s", elapsed), "ctrl+o raw", "ctrl+c cancel") + "\n")
	}

	return tea.NewView(b.String())
}

// isQuitKey reports the Ctrl+C chord.
func isQuitKey(msg tea.KeyPressMsg) bool {
	k := msg.Key()
	return k.Mod.Contains(tea.ModCtrl) && k.Code == 'c'
}

// isCtrlO reports the Ctrl+O chord, which toggles the raw subprocess-output view.
func isCtrlO(msg tea.KeyPressMsg) bool {
	k := msg.Key()
	return k.Mod.Contains(tea.ModCtrl) && k.Code == 'o'
}

// closeOverlay reports a keypress that closes the raw overlay (Esc or q).
func closeOverlay(msg tea.KeyPressMsg) bool {
	k := msg.Key()
	return k.Code == tea.KeyEsc || k.Text == "q"
}

// scrollViewport applies pager-style scroll keys to vp. It reports whether the
// key was consumed as a scroll key.
func scrollViewport(vp *viewport.Model, msg tea.KeyPressMsg) bool {
	k := msg.Key()
	switch {
	case k.Code == tea.KeyUp || k.Text == "k":
		vp.ScrollUp(1)
	case k.Code == tea.KeyDown || k.Text == "j":
		vp.ScrollDown(1)
	case k.Code == tea.KeyPgUp:
		vp.PageUp()
	case k.Code == tea.KeyPgDown:
		vp.PageDown()
	case k.Code == tea.KeyHome || k.Text == "g":
		vp.GotoTop()
	case k.Code == tea.KeyEnd || k.Text == "G":
		vp.GotoBottom()
	default:
		return false
	}
	return true
}
