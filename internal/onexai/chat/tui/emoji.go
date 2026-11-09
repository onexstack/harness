// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package tui

import (
	"regexp"
	"sort"
	"strings"

	"github.com/enescakir/emoji"
)

// emojiMap maps :shortcode: to the emoji character.
var emojiMap = map[string]string{
	"smile":       "😄",
	"grin":        "😁",
	"joy":         "😂",
	"wink":        "😉",
	"heart":       "❤️",
	"thumbsup":    "👍",
	"+1":          "👍",
	"thumbsdown":  "👎",
	"-1":          "👎",
	"ok":          "👌",
	"clap":        "👏",
	"pray":        "🙏",
	"fire":        "🔥",
	"tada":        "🎉",
	"rocket":      "🚀",
	"eyes":        "👀",
	"thinking":    "🤔",
	"cry":         "😢",
	"sob":         "😭",
	"laughing":    "😆",
	"sweat_smile": "😅",
	"100":         "💯",
	"check":       "✅",
	"x":           "❌",
	"warning":     "⚠️",
	"bug":         "🐛",
	"star":        "⭐",
	"bulb":        "💡",
	"wave":        "👋",
}

var reEmoji = regexp.MustCompile(`:([a-z0-9_+-]+):`)

// expandEmoji replaces :shortcode: tokens with their emoji. It first consults
// the small curated map, then falls back to the full enescakir emoji set.
// Unknown codes are left untouched.
func expandEmoji(s string) string {
	return reEmoji.ReplaceAllStringFunc(s, func(m string) string {
		code := m[1 : len(m)-1]
		if e, ok := emojiMap[code]; ok {
			return e
		}
		if g := emoji.Parse(m); g != m {
			return g
		}
		return m
	})
}

// emojiMatch is a single emoji name→glyph pair.
type emojiMatch struct {
	Name  string // shortcode without colons, e.g. "smile"
	Glyph string // "😄"
}

// emojiMatches returns emoji entries whose name has the given prefix (the token
// after ":" or "/emojis "), sorted by name and capped to limit (0 = no cap) to
// keep the popup responsive — matches narrow quickly as the user types.
func emojiMatches(partial string, limit int) []emojiMatch {
	partial = strings.ToLower(strings.TrimPrefix(partial, ":"))

	var out []emojiMatch
	for code, glyph := range emoji.Map() {
		name := strings.Trim(code, ":")
		if partial != "" && !strings.HasPrefix(name, partial) {
			continue
		}
		out = append(out, emojiMatch{Name: name, Glyph: glyph})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out
}

// emojiPopupItems builds completion popup rows for the ":name" inline emoji
// picker. Each row displays ":shortcode:" but inserts the actual glyph. With an
// empty partial it lists every emoji alphabetically (the popup windows them);
// typing narrows the list, exactly like "/" command completion.
func emojiPopupItems(partial string) []popupItem {
	matches := emojiMatches(partial, 0)
	items := make([]popupItem, 0, len(matches))
	for _, m := range matches {
		items = append(items, popupItem{
			display: ":" + m.Name + ":",
			insert:  m.Glyph,
			desc:    m.Glyph,
		})
	}
	return items
}
