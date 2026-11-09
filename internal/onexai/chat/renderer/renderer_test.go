// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package renderer

import (
	"image"
	"image/color"
	"regexp"
	"strings"
	"testing"
)

// stripANSI removes SGR/escape sequences so tests can assert on visible text
// regardless of styling.
var reANSI = regexp.MustCompile(`\x1b\[[0-9;]*m`)

func stripANSI(s string) string { return reANSI.ReplaceAllString(s, "") }

func TestRenderMarkdown(t *testing.T) {
	tests := []struct {
		name string
		md   string
		want string // a substring expected in the visible (ANSI-stripped) output
	}{
		{"heading", "# Title", "Title"},
		{"bold", "**bold**", "bold"},
		{"code block", "```go\nfunc main() {}\n```", "func"},
		{"link", "[text](https://example.com)", "text"},
		{"list", "- item one\n- item two", "item one"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out := stripANSI(Render(tt.md, 80, true))
			if !strings.Contains(out, tt.want) {
				t.Fatalf("Render(%q) = %q, want substring %q", tt.md, out, tt.want)
			}
		})
	}
}

// Render must not panic on malformed or empty input.
func TestRenderMalformed(t *testing.T) {
	for _, md := range []string{"", "**unclosed", "```go\nunclosed fence", "|a|b|\n|---|---|"} {
		_ = Render(md, 40, true)
	}
}

// Render must be concurrency-safe: the renderer pool is guarded by a mutex.
func TestRenderConcurrent(t *testing.T) {
	done := make(chan struct{})
	for i := 0; i < 8; i++ {
		go func() {
			for j := 0; j < 20; j++ {
				_ = Render("# Heading\n\nsome **bold** text with `code`", 60, true)
			}
			done <- struct{}{}
		}()
	}
	for i := 0; i < 8; i++ {
		<-done
	}
}

func TestHighlightMentionsANSI(t *testing.T) {
	// The plain-text mention highlighter must not corrupt ANSI SGR sequences.
	in := "\x1b[1mhello \x1b[0m@alice and @bob"
	out := highlightMentionsANSI(in)
	if !strings.Contains(out, "@alice") || !strings.Contains(out, "@bob") {
		t.Fatalf("mention output lost mentions: %q", out)
	}
	if !strings.Contains(out, "\x1b[1m") {
		t.Fatalf("mention output dropped SGR escape: %q", out)
	}
}

func TestHighlightMentions(t *testing.T) {
	out := HighlightMentions("hi @bob!")
	if !strings.Contains(out, "@bob") {
		t.Fatalf("HighlightMentions lost mention: %q", out)
	}
}

func TestHalfBlockRender(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 4, 4))
	for y := 0; y < 4; y++ {
		for x := 0; x < 4; x++ {
			img.Set(x, y, color.RGBA{R: uint8(x * 60), G: 0, B: uint8(y * 60), A: 255})
		}
	}
	backend := NewHalfBlockBackend()
	lines := backend.Render(img, 4)

	// 4px tall → 2 half-block rows.
	if len(lines) != 2 {
		t.Fatalf("got %d lines, want 2", len(lines))
	}
	// Each row is a true-colour half-block cell (U+2580).
	for _, l := range lines {
		if !strings.Contains(l, "▀") {
			t.Fatalf("line %q missing half-block character", l)
		}
	}
}

// A 1×1 image must still render one row without panicking.
func TestHalfBlockRenderDegenerate(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 1, 1))
	lines := NewHalfBlockBackend().Render(img, 60)
	if len(lines) == 0 {
		t.Fatal("expected at least one line")
	}
}
