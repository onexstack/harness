//go:build windows

package cmd

import "golang.org/x/sys/windows"

// init switches the console code pages to UTF-8 (65001) so legacy conhost
// terminals render Go's UTF-8 output correctly (Chinese, emoji, box drawing).
// Windows Terminal defaults to UTF-8, so this is a harmless no-op there.
// Errors are ignored because this only affects cosmetic rendering.
func init() {
	_ = windows.SetConsoleOutputCP(65001)
	_ = windows.SetConsoleCP(65001)
}
