package standard

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"code.feizaonet.com/ai/harness/internal/harness/standard"
)

// wizardStep is one step of the interactive generate wizard. A step with an
// empty options list is a free-text prompt; otherwise it is a single-select
// over a closed dictionary.
type wizardStep struct {
	key     string
	prompt  string
	options []string
	skip    bool // Esc/empty allowed (region)
}

// wizardModel drives the bubbletea wizard. The UI renders to stderr so stdout
// stays clean for the machine payload (the same contract as the rest of harness).
type wizardModel struct {
	steps  []wizardStep
	idx    int
	text   []rune
	cursor int
	selIdx int
	values map[string]string
	quit   bool
	done   bool
}

var (
	wizTitle = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#7C3AED"))
	wizMuted = lipgloss.NewStyle().Foreground(lipgloss.Color("#6B7280"))
	wizSel   = lipgloss.NewStyle().Foreground(lipgloss.Color("#7C3AED")).Bold(true)
)

func (m *wizardModel) current() *wizardStep { return &m.steps[m.idx] }

func (m *wizardModel) Init() tea.Cmd { return nil }

func (m *wizardModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	kp, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return m, nil
	}
	s := kp.String()
	if s == "ctrl+c" {
		m.quit = true
		return m, tea.Quit
	}

	step := m.current()
	if len(step.options) == 0 {
		return m.handleText(kp, s, step)
	}
	return m.handleSelect(s, step)
}

func (m *wizardModel) handleText(kp tea.KeyPressMsg, s string, step *wizardStep) (tea.Model, tea.Cmd) {
	switch s {
	case "enter":
		m.values[step.key] = strings.TrimSpace(string(m.text))
		return m, m.advance()
	case "backspace":
		if m.cursor > 0 {
			m.text = append(m.text[:m.cursor-1], m.text[m.cursor:]...)
			m.cursor--
		}
	case "delete":
		if m.cursor < len(m.text) {
			m.text = append(m.text[:m.cursor], m.text[m.cursor+1:]...)
		}
	case "left":
		if m.cursor > 0 {
			m.cursor--
		}
	case "right":
		if m.cursor < len(m.text) {
			m.cursor++
		}
	default:
		if t := kp.Key().Text; t != "" {
			m.insertString(t)
		}
	}
	return m, nil
}

func (m *wizardModel) handleSelect(s string, step *wizardStep) (tea.Model, tea.Cmd) {
	switch s {
	case "up":
		if m.selIdx > 0 {
			m.selIdx--
		}
	case "down":
		if m.selIdx < len(step.options)-1 {
			m.selIdx++
		}
	case "enter":
		m.values[step.key] = step.options[m.selIdx]
		return m, m.advance()
	case "esc":
		if step.skip {
			m.values[step.key] = ""
			return m, m.advance()
		}
	}
	return m, nil
}

func (m *wizardModel) insertString(s string) {
	r := []rune(s)
	if len(r) == 0 {
		return
	}
	tmp := make([]rune, 0, len(m.text)+len(r))
	tmp = append(tmp, m.text[:m.cursor]...)
	tmp = append(tmp, r...)
	tmp = append(tmp, m.text[m.cursor:]...)
	m.text = tmp
	m.cursor += len(r)
}

// advance moves to the next step, or quits after the last.
func (m *wizardModel) advance() tea.Cmd {
	m.idx++
	m.text = nil
	m.cursor = 0
	m.selIdx = 0
	if m.idx >= len(m.steps) {
		m.done = true
		return tea.Quit
	}
	return nil
}

func (m *wizardModel) View() tea.View {
	var b strings.Builder
	b.WriteString(wizTitle.Render("harness standard generate") + "\n\n")

	// After the final step, advance() bumps idx past the last step and Quit
	// renders one last frame; guard against indexing past the end.
	if m.idx >= len(m.steps) {
		b.WriteString(wizMuted.Render("完成") + "\n")
		return tea.NewView(b.String())
	}

	step := m.current()
	b.WriteString(step.prompt + "\n")
	if len(step.options) == 0 {
		left := string(m.text[:m.cursor])
		right := string(m.text[m.cursor:])
		b.WriteString("> " + left + "▏" + right + "\n")
	} else {
		for i, opt := range step.options {
			if i == m.selIdx {
				b.WriteString(wizSel.Render("❯ "+opt) + "\n")
			} else {
				b.WriteString("  " + opt + "\n")
			}
		}
	}
	b.WriteString("\n" + wizMuted.Render("↑↓ 选择 · enter 确认 · esc 跳过 · ctrl+c 取消") + "\n")
	return tea.NewView(b.String())
}

// runGenerateWizard runs the interactive generate wizard (the 17 号 (No. 17)
// Chain B flow) and returns the assembled resource request. The UI renders to
// stderr.
func runGenerateWizard(o *GenerateOptions) (standard.GenerateRequest, error) {
	set, err := loadSet()
	if err != nil {
		return standard.GenerateRequest{}, err
	}
	d := &set.Dictionary

	steps := []wizardStep{
		{key: "scope", prompt: "服务标识 scope（如 user-api）:"},
		{key: "env", prompt: "环境:", options: d.EnvIDs()},
		{key: "region", prompt: "地域（可跳过）:", options: d.RegionIDs(), skip: true},
		{key: "type", prompt: "资源类型:", options: d.ResourceTypeIDs()},
		{key: "seq", prompt: "实例序号（如 01，vpc/nat 可留空）:"},
	}

	m := &wizardModel{steps: steps, values: map[string]string{}}
	p := tea.NewProgram(m, tea.WithOutput(o.ErrOut), tea.WithInput(o.In))
	if _, err := p.Run(); err != nil {
		return standard.GenerateRequest{}, err
	}
	if m.quit || !m.done {
		return standard.GenerateRequest{}, fmt.Errorf("已取消")
	}

	return standard.GenerateRequest{
		Kind:   standard.KindResource,
		Scope:  m.values["scope"],
		Env:    m.values["env"],
		Region: m.values["region"],
		Type:   m.values["type"],
		Seq:    m.values["seq"],
	}, nil
}
