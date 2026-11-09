package shell

import "charm.land/bubbletea/v2"

// Key classification constants for the shell.
const (
	kUnknown = iota
	kEnter
	kTab
	kShiftTab
	kUp
	kDown
	kLeft
	kRight
	kHome
	kEnd
	kBackspace
	kDelete
	kEsc
	kCtrlA
	kCtrlC
	kCtrlD
	kCtrlE
	kCtrlK
	kCtrlL
	kCtrlU
	kCtrlW
	kPageUp
	kPageDown
	kPrintable
)

// classifyKey converts a bubbletea/v2 KeyPressMsg into a key type + single
// rune (for printable characters).
func classifyKey(msg tea.KeyPressMsg) (int, rune) {
	k := msg.Key()

	// --- Special keys by Code ---
	switch k.Code {
	case tea.KeyEnter:
		return kEnter, 0
	case tea.KeyUp:
		return kUp, 0
	case tea.KeyDown:
		return kDown, 0
	case tea.KeyLeft:
		return kLeft, 0
	case tea.KeyRight:
		return kRight, 0
	case tea.KeyHome:
		return kHome, 0
	case tea.KeyEnd:
		return kEnd, 0
	case tea.KeyBackspace:
		return kBackspace, 0
	case tea.KeyDelete:
		return kDelete, 0
	case tea.KeyEsc:
		return kEsc, 0
	case tea.KeyPgUp:
		return kPageUp, 0
	case tea.KeyPgDown:
		return kPageDown, 0
	case tea.KeyTab:
		if k.Mod&tea.ModShift != 0 {
			return kShiftTab, 0
		}
		return kTab, 0
	}

	// --- Ctrl combos ---
	if k.Mod&tea.ModCtrl != 0 {
		switch k.Code {
		case 'a', 'A':
			return kCtrlA, 0
		case 'c', 'C':
			return kCtrlC, 0
		case 'd', 'D':
			return kCtrlD, 0
		case 'e', 'E':
			return kCtrlE, 0
		case 'k', 'K':
			return kCtrlK, 0
		case 'l', 'L':
			return kCtrlL, 0
		case 'u', 'U':
			return kCtrlU, 0
		case 'w', 'W':
			return kCtrlW, 0
		}
	}

	// --- Printable ---
	if k.Text != "" {
		runes := []rune(k.Text)
		return kPrintable, runes[0]
	}
	if k.Code > 31 && k.Code < 0x7F && k.Mod&tea.ModCtrl == 0 {
		return kPrintable, k.Code
	}

	return kUnknown, 0
}

func isCtrlC(msg tea.KeyPressMsg) bool { k, _ := classifyKey(msg); return k == kCtrlC }
func isCtrlD(msg tea.KeyPressMsg) bool { k, _ := classifyKey(msg); return k == kCtrlD }
func isCtrlL(msg tea.KeyPressMsg) bool { k, _ := classifyKey(msg); return k == kCtrlL }
