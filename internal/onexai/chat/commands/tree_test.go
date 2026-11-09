// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package commands

import (
	"strings"
	"testing"
)

func TestAddLocalAndIsLocal(t *testing.T) {
	r := New()
	r.tree = []*Node{{Name: "askai", Short: "Ask AI", Group: "AI"}}
	r.AddLocal(&Node{Name: "cd", Short: "Switch", Group: "Global"})

	if !r.IsLocal("cd") {
		t.Fatal("cd should be local")
	}
	if r.IsLocal("askai") {
		t.Fatal("askai should not be local")
	}
	// Local nodes are prepended so they win on name clashes / sort first.
	if r.tree[0].Name != "cd" {
		t.Fatalf("expected cd prepended, got %q", r.tree[0].Name)
	}
}

func TestCandidatesDynamicArgHook(t *testing.T) {
	r := New()
	r.AddLocal(&Node{Name: "cd", Short: "Switch"}) // leaf command
	r.SetArgHook("cd", func(partial string) []Candidate {
		all := []Candidate{{Display: "# room", Insert: "room"}, {Display: "# random", Insert: "random"}}
		var out []Candidate
		for _, c := range all {
			if partial == "" || strings.HasPrefix(c.Insert, partial) {
				out = append(out, c)
			}
		}
		return out
	})

	// Partial "r" → both room/random; token starts at index 4 in "/cd r".
	cands, tokenStart := r.Candidates("/cd r")
	if len(cands) != 2 {
		t.Fatalf("expected 2 candidates for /cd r, got %d: %+v", len(cands), cands)
	}
	if tokenStart != 4 {
		t.Fatalf("expected tokenStart 4, got %d", tokenStart)
	}
	// Sorted by Display: "# random" < "# room".
	if cands[0].Insert != "random" || cands[1].Insert != "room" {
		t.Fatalf("expected sorted-by-display candidates, got %+v", cands)
	}

	// A more specific prefix "ro" narrows to just "room".
	if cands, _ := r.Candidates("/cd ro"); len(cands) != 1 || cands[0].Insert != "room" {
		t.Fatalf("expected only room for /cd ro, got %+v", cands)
	}

	// Trailing space → empty partial → all candidates.
	cands, _ = r.Candidates("/cd ")
	if len(cands) != 2 {
		t.Fatalf("expected 2 candidates for /cd <space>, got %d", len(cands))
	}
}

func TestAddLocalShadowsRemote(t *testing.T) {
	r := New()
	r.tree = []*Node{{Name: "help", Short: "remote help"}, {Name: "askai"}}
	r.AddLocal(&Node{Name: "help", Short: "global help", Group: "Global"})

	// Exactly one "help" (the global one) should remain — no duplicate.
	n := 0
	for _, node := range r.tree {
		if node.Name == "help" {
			n++
			if !node.Local || node.Short != "global help" {
				t.Fatalf("help should be the global node, got %+v", node)
			}
		}
	}
	if n != 1 {
		t.Fatalf("expected exactly one help node, got %d", n)
	}
	// Completion for /h returns a single help entry.
	if cands, _ := r.Candidates("/h"); len(cands) != 1 || cands[0].Display != "help" {
		t.Fatalf("expected single help candidate, got %+v", cands)
	}
}

func TestCandidatesSubcommandsAndFlagFallback(t *testing.T) {
	r := New()
	r.tree = []*Node{
		{
			Name:        "oncall",
			Subcommands: []*Node{{Name: "list", Short: "list on-call"}},
			Flags:       []Flag{{Name: "team"}},
		},
		{
			Name:  "close",
			Flags: []Flag{{Name: "reason"}, {Name: "force"}},
		},
	}

	// "/oncall " (trailing space) → its subcommands auto-list.
	if cands, _ := r.Candidates("/oncall "); len(cands) != 1 || cands[0].Insert != "list" {
		t.Fatalf("expected subcommand 'list' for /oncall <space>, got %+v", cands)
	}

	// "/close " (leaf, no subcommands) → all its flags list.
	cands, _ := r.Candidates("/close ")
	if len(cands) != 2 || cands[0].Insert != "--force" || cands[1].Insert != "--reason" {
		t.Fatalf("expected flags --force/--reason for /close <space>, got %+v", cands)
	}

	// "/close --r" → flag prefix match.
	if c, _ := r.Candidates("/close --r"); len(c) != 1 || c[0].Insert != "--reason" {
		t.Fatalf("expected --reason for /close --r, got %+v", c)
	}
}

func TestCandidatesTopLevelStillWorks(t *testing.T) {
	r := New()
	r.AddLocal(&Node{Name: "cd"}, &Node{Name: "clear"})
	cands, _ := r.Candidates("/c")
	if len(cands) != 2 {
		t.Fatalf("expected cd + clear for /c, got %d: %+v", len(cands), cands)
	}
}
