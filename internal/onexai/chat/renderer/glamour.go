// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package renderer

import (
	"os"
	"strings"
	"sync"

	glamour "charm.land/glamour/v2"
	"charm.land/glamour/v2/ansi"
	"charm.land/glamour/v2/styles"
	"github.com/charmbracelet/colorprofile"
	"github.com/onexstack/onexstack/pkg/ptr"
)

// Colour palette aligned with the chat TUI's purple theme. Kept as hex so
// both glamour (block/inline styles) and chroma (code highlighting) share the
// same values, and so they read as true-colour on any terminal. Light values
// are deepened so they stay legible on white backgrounds.
const (
	colorHeadingDark  = "#7C3AED" // purple (headings) on dark
	colorHeadingLight = "#6D28D9" // deeper purple for light backgrounds
	colorLinkDark     = "#60A5FA" // blue (links) on dark
	colorLinkLight    = "#2563EB" // deeper blue for light backgrounds
	colorMuted        = "#6B7280" // gray (block-quote bar / muted text)
	bodyDark          = "#E5E7EB" // light-on-dark body text
	bodyLight         = "#1F2937" // dark-on-light body text
)

// Render converts a Markdown string to an ANSI-styled string wrapped to the
// given terminal width, using glamour (goldmark + chroma). Renderers are cached
// per (width, dark) because glamour's TermRenderer bakes in the wrap width and
// the theme at construction time and is comparatively expensive to build
// (goldmark parser + chroma formatter).
func Render(md string, width int, dark bool) string {
	if width < 1 {
		width = 1
	}

	// glamour's ANSIRenderer keeps mutable per-render state (block stack, table
	// element) and is therefore not safe for concurrent use. Serialise access
	// under a single mutex — cheap, since rendering only happens in the View
	// goroutine today.
	poolMu.Lock()
	defer poolMu.Unlock()

	key := renderKey{width: width, dark: dark}
	r, ok := pool[key]
	if !ok {
		r = newRenderer(width, dark)
		pool[key] = r
	}

	out, err := r.Render(md)
	if err != nil {
		// Never crash the TUI on a malformed document; fall back to raw text.
		return highlightMentionsANSI(md)
	}
	// glamour's Document style can emit a trailing newline; trim it so message
	// lines stay flush with the rest of the pane.
	out = strings.TrimRight(out, "\n")
	return highlightMentionsANSI(out)
}

// renderKey is the cache key for a glamour renderer: wrap width + theme.
type renderKey struct {
	width int
	dark  bool
}

var (
	poolMu sync.Mutex
	pool   = map[renderKey]*glamour.TermRenderer{}
)

// chromaFormatter picks the chroma formatter for the terminal's colour profile,
// degrading true-colour syntax highlighting to 256/16 colours (or no colour) on
// terminals that can't render 24-bit.
func chromaFormatter() string {
	switch colorprofile.Detect(os.Stdout, os.Environ()) {
	case colorprofile.TrueColor:
		return "terminal16m"
	case colorprofile.ANSI256:
		return "terminal256"
	case colorprofile.ANSI:
		return "terminal16"
	default: // ASCII / NoTTY / Unknown — strip colour entirely
		return "terminal"
	}
}

// newRenderer builds a glamour TermRenderer for a fixed wrap width + theme.
// The renderer is deliberately not shared across widths or themes.
func newRenderer(width int, dark bool) *glamour.TermRenderer {
	r, err := glamour.NewTermRenderer(
		glamour.WithStyles(customStyle(dark)),
		glamour.WithWordWrap(width),
		glamour.WithPreservedNewLines(),
		glamour.WithTableWrap(true),
		glamour.WithInlineTableLinks(true),
		glamour.WithChromaFormatter(chromaFormatter()),
		glamour.WithEmoji(),
	)
	if err != nil {
		// Should not happen with a built-in style; fall back to defaults so the
		// caller still gets a usable renderer.
		r, _ = glamour.NewTermRenderer(
			glamour.WithWordWrap(width),
			glamour.WithChromaFormatter(chromaFormatter()),
		)
	}
	return r
}

// customStyle starts from glamour's dark (or light) theme and overrides a
// handful of colours and margins to match the chat TUI's purple palette and to
// avoid any leading/trailing blank lines or horizontal padding.
func customStyle(dark bool) ansi.StyleConfig {
	var (
		s                   ansi.StyleConfig
		heading, link, body string
	)
	if dark {
		s = styles.DarkStyleConfig
		heading, link, body = colorHeadingDark, colorLinkDark, bodyDark
	} else {
		s = styles.LightStyleConfig
		heading, link, body = colorHeadingLight, colorLinkLight, bodyLight
	}

	// Document: no margin, no surrounding blank lines, default text colour
	// aligned with the TUI's body text.
	s.Document.Margin = ptr.To(uint(0))
	s.Document.BlockPrefix = ""
	s.Document.BlockSuffix = ""
	s.Document.Color = ptr.To(body)

	// Headings: purple, with per-level emphasis (H1 underlined, H3 italic).
	s.Heading.Color = ptr.To(heading)
	s.Heading.Bold = ptr.To(true)
	s.H1.Color = ptr.To(heading)
	s.H1.BackgroundColor = nil // drop the dark theme's purple background
	s.H1.Underline = ptr.To(true)
	s.H2.Color = ptr.To(heading)
	s.H3.Color = ptr.To(heading)
	s.H3.Italic = ptr.To(true)

	// Code block: no margin, custom chroma token colours matched to the theme.
	s.CodeBlock.Margin = ptr.To(uint(0))
	chroma := chromaTheme(dark)
	s.CodeBlock.Chroma = &chroma

	// Links: blue, underlined.
	s.Link.Color = ptr.To(link)
	s.Link.Underline = ptr.To(true)
	s.LinkText.Color = ptr.To(link)

	// Block quote: an indented, muted body with a coloured left bar that echoes
	// the mention-bar marker in the message view.
	s.BlockQuote.Indent = ptr.To(uint(1))
	s.BlockQuote.IndentToken = ptr.To("▎ ")
	s.BlockQuote.Color = ptr.To(colorMuted)

	// Horizontal rule: rendered in the theme's border colour.
	border := "#9CA3AF"
	if !dark {
		border = "#6B7280"
	}
	s.HorizontalRule.Color = ptr.To(border)

	return s
}

// chromaTheme returns the chroma token palette glamour uses for fenced code
// blocks, matched to the dark or light theme.
func chromaTheme(dark bool) ansi.Chroma {
	if dark {
		return ansi.Chroma{
			Text:                ansi.StylePrimitive{Color: ptr.To("#BCBCBC")},
			Keyword:             ansi.StylePrimitive{Color: ptr.To("#C586C0"), Bold: ptr.To(true)},
			KeywordReserved:     ansi.StylePrimitive{Color: ptr.To("#C586C0")},
			KeywordType:         ansi.StylePrimitive{Color: ptr.To("#C586C0")},
			LiteralString:       ansi.StylePrimitive{Color: ptr.To("#CE9178")},
			LiteralStringEscape: ansi.StylePrimitive{Color: ptr.To("#CE9178")},
			LiteralNumber:       ansi.StylePrimitive{Color: ptr.To("#B5CEA8")},
			Comment:             ansi.StylePrimitive{Color: ptr.To("#6B7280"), Italic: ptr.To(true)},
			CommentPreproc:      ansi.StylePrimitive{Color: ptr.To("#6B7280")},
			Name:                ansi.StylePrimitive{Color: ptr.To("#60A5FA")},
			NameTag:             ansi.StylePrimitive{Color: ptr.To("#60A5FA")},
			NameFunction:        ansi.StylePrimitive{Color: ptr.To("#60A5FA")},
			NameClass:           ansi.StylePrimitive{Color: ptr.To("#60A5FA")},
			Background:          ansi.StylePrimitive{BackgroundColor: ptr.To("#303030")},
		}
	}
	return ansi.Chroma{
		Text:                ansi.StylePrimitive{Color: ptr.To("#1F2937")},
		Keyword:             ansi.StylePrimitive{Color: ptr.To("#7C3AED"), Bold: ptr.To(true)},
		KeywordReserved:     ansi.StylePrimitive{Color: ptr.To("#7C3AED")},
		KeywordType:         ansi.StylePrimitive{Color: ptr.To("#7C3AED")},
		LiteralString:       ansi.StylePrimitive{Color: ptr.To("#059669")},
		LiteralStringEscape: ansi.StylePrimitive{Color: ptr.To("#059669")},
		LiteralNumber:       ansi.StylePrimitive{Color: ptr.To("#B45309")},
		Comment:             ansi.StylePrimitive{Color: ptr.To("#6B7280"), Italic: ptr.To(true)},
		CommentPreproc:      ansi.StylePrimitive{Color: ptr.To("#6B7280")},
		Name:                ansi.StylePrimitive{Color: ptr.To("#2563EB")},
		NameTag:             ansi.StylePrimitive{Color: ptr.To("#2563EB")},
		NameFunction:        ansi.StylePrimitive{Color: ptr.To("#2563EB")},
		NameClass:           ansi.StylePrimitive{Color: ptr.To("#2563EB")},
		Background:          ansi.StylePrimitive{BackgroundColor: ptr.To("#F3F4F6")},
	}
}
