// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package tui

import (
	"strings"
	"testing"
)

func TestEmojiMatchesPrefix(t *testing.T) {
	matches := emojiMatches("smi", 50)
	if len(matches) == 0 {
		t.Fatal("expected at least one emoji matching prefix 'smi'")
	}
	for _, m := range matches {
		if !strings.HasPrefix(m.Name, "smi") {
			t.Fatalf("match %q does not have prefix 'smi'", m.Name)
		}
		if m.Glyph == "" {
			t.Fatalf("match %q has empty glyph", m.Name)
		}
	}
}

func TestEmojiMatchesCap(t *testing.T) {
	// Empty prefix matches everything; ensure the cap is respected.
	if got := len(emojiMatches("", 10)); got != 10 {
		t.Fatalf("expected cap of 10, got %d", got)
	}
}

func TestEmojiPopupItemsInsertIsGlyph(t *testing.T) {
	items := emojiPopupItems("smile")
	if len(items) == 0 {
		t.Fatal("expected popup items for 'smile'")
	}
	for _, it := range items {
		// Display is the ":shortcode:", Insert is the glyph — they must differ,
		// which is exactly what the command-tree completion protocol cannot carry.
		if !strings.HasPrefix(it.display, ":") || !strings.HasSuffix(it.display, ":") {
			t.Fatalf("display %q is not a :shortcode:", it.display)
		}
		if it.insert == it.display || it.insert == "" {
			t.Fatalf("insert %q should be the glyph, distinct from display %q", it.insert, it.display)
		}
	}
}
