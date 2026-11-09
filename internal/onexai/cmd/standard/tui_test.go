package standard

import "testing"

// TestWizardAdvancePastLastStep guards against the index-out-of-range panic:
// after the final step is confirmed, advance() bumps idx past the last step and
// bubbletea renders one final frame before Quit takes effect. View() must not
// index the steps slice at that point.
func TestWizardAdvancePastLastStep(t *testing.T) {
	m := &wizardModel{
		steps: []wizardStep{
			{key: "scope", prompt: "scope"},
			{key: "seq", prompt: "seq"},
		},
		values: map[string]string{},
	}
	// Complete both steps, ending past the last index.
	m.idx = 0
	if cmd := m.advance(); cmd != nil {
		t.Fatalf("advance step 1 returned a quit cmd, want nil")
	}
	if m.idx != 1 {
		t.Fatalf("after step 1, idx = %d, want 1", m.idx)
	}
	if cmd := m.advance(); cmd == nil {
		t.Fatalf("advance last step returned nil, want tea.Quit")
	}
	if m.idx != 2 {
		t.Fatalf("after last step, idx = %d, want 2", m.idx)
	}
	if !m.done {
		t.Fatalf("expected done=true")
	}

	// The final frame after advancing past the last step must not panic.
	_ = m.View()
}
