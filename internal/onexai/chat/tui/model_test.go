// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package tui

import "testing"

func TestEnterAppendsSpace(t *testing.T) {
	tests := []struct {
		name string
		text string
		want bool
	}{
		{"flag awaiting value", "/oncall --level", true},
		{"flag followed by space submits", "/oncall --level ", false},
		{"flag with value submits", "/oncall --level 3", false},
		{"short flag", "/close -f", true},
		{"plain message", "hello world", false},
		{"empty input", "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := &Model{input: newInputBox(nil)}
			m.input.SetText(tt.text)
			if got := m.enterAppendsSpace(); got != tt.want {
				t.Fatalf("enterAppendsSpace(%q) = %v, want %v", tt.text, got, tt.want)
			}
		})
	}
}
