// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package tui

import (
	"strings"

	"github.com/sahilm/fuzzy"
)

// fuzzyMatch reports whether query q fuzzy-matches target s. It delegates to
// github.com/sahilm/fuzzy, which does Sublime-Text/VSCode-style subsequence
// matching with scoring (case-insensitive via equalFold; camelCase, separator,
// and adjacency bonuses). So "chz" matches "chatzilla" and a partial Chinese
// name still matches the full name.
//
// The library treats an empty pattern as "no match" (Find returns nil), but at
// the call sites an empty query means "show everything", so that case is
// handled here explicitly.
func fuzzyMatch(s, q string) bool {
	q = strings.TrimSpace(q)
	if q == "" {
		return true
	}
	return len(fuzzy.Find(q, []string{s})) > 0
}
