// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT-style
// license that can be found in the LICENSE file.

package tui

import "strings"

// treeRow is one line of the dependency pane: a process, or the heading of one
// checkout's section — a run over several checkouts has several graphs in it,
// and edges do not cross between them.
type treeRow struct {
	Name    string
	State   string
	Depth   int
	Section string
	// Parents are the other processes this one waits for, when it waits for more
	// than the one it is drawn under: a tree cannot show a node twice, and a node
	// that quietly lost an edge would be a graph that lies.
	Parents []string
	// Foldable is whether anything is hidden underneath; Collapsed whether it is.
	Foldable  bool
	Collapsed bool
}

// The marks the tree is drawn with. Foldable nodes get a triangle that says
// which way they are, and everything else a dot.
const (
	foldedMark   = "▸ "
	unfoldedMark = "▾ "
	leafMark     = "· "
	treeIndent   = "  "
)

// graphTree lays a project's dependencies out as indented rows, in the order the
// graph was given: the processes that wait for nothing first, and each one's
// dependents below it.
//
// # Why a tree and not every edge
//
// A process may wait for several others, and a process may be waited for by
// several. A picture of every edge is a drawing with lines crossing it, which is
// not something a terminal does well. So a node is drawn once — under the first
// process that leads to it — and its other dependencies are named beside it. What
// comes out is the shape of the startup, which is what a person is looking at,
// with the exceptions still visible.
//
// The order is the caller's, and it is the list's: a picture that reordered
// itself would be a second opinion about what starts first.
//
// A run over several checkouts is several graphs rather than one: the edges are
// within a checkout, and the names are qualified, so the sections are consecutive
// runs of the same Group and each gets a heading.
func graphTree(nodes []GraphNode, collapsed map[string]bool) []treeRow {
	var out []treeRow
	for len(nodes) > 0 {
		group := nodes[0].Group
		end := 0
		for end < len(nodes) && nodes[end].Group == group {
			end++
		}
		if group != "" {
			out = append(out, treeRow{Section: group})
		}
		out = append(out, oneGraph(nodes[:end], collapsed)...)
		nodes = nodes[end:]
	}
	return out
}

// oneGraph is one checkout's own dependency tree.
func oneGraph(nodes []GraphNode, collapsed map[string]bool) []treeRow {
	byName := make(map[string]GraphNode, len(nodes))
	children := map[string][]string{}
	var roots []string
	for _, n := range nodes {
		byName[n.Name] = n
	}
	for _, n := range nodes {
		if len(n.Waits) == 0 {
			roots = append(roots, n.Name)
			continue
		}
		// Under its first dependency, in the order the caller gave: the picture
		// has to pick one, and picking by the catalog's own order picks the same
		// way every time.
		parent := n.Waits[0]
		children[parent] = append(children[parent], n.Name)
	}

	var out []treeRow
	drawn := map[string]bool{}
	var walk func(name string, depth int, under string)
	walk = func(name string, depth int, under string) {
		n, known := byName[name]
		if !known || drawn[name] {
			return
		}
		drawn[name] = true

		row := treeRow{
			Name:      name,
			State:     n.State,
			Depth:     depth,
			Foldable:  len(children[name]) > 0,
			Collapsed: collapsed[name],
		}
		for _, w := range n.Waits {
			if w != under {
				row.Parents = append(row.Parents, w)
			}
		}
		out = append(out, row)
		if row.Collapsed {
			// Everything underneath is accounted for and not drawn: a folded
			// branch is hidden, not missing, and the sweep at the end of this
			// function is for nodes nothing reached at all.
			markBelow(children, drawn, name)
			return
		}
		for _, kid := range children[name] {
			walk(kid, depth+1, name)
		}
	}

	for _, r := range roots {
		walk(r, 0, "")
	}
	// Anything not reachable from a root — which a well-formed catalog cannot
	// produce, and which is worse to drop silently than to draw flat.
	for _, n := range nodes {
		if !drawn[n.Name] {
			walk(n.Name, 0, "")
		}
	}
	return out
}

// markBelow records a whole subtree as accounted for, so that the sweep for
// unreachable nodes does not draw what a fold is hiding.
func markBelow(children map[string][]string, drawn map[string]bool, name string) {
	for _, kid := range children[name] {
		if drawn[kid] {
			continue
		}
		drawn[kid] = true
		markBelow(children, drawn, kid)
	}
}

// renderTree draws the rows: the selection marker, indentation, the fold mark,
// the name, whatever else it waits for, and the state word. A section heading is
// drawn as a heading rather than as a row, because it is nothing the keys act on.
func renderTree(rows []treeRow, selected string) string {
	var b strings.Builder
	for _, r := range rows {
		if r.Section != "" {
			b.WriteString("  " + activeStyle.Render(r.Section) + "\n")
			continue
		}
		marker := "  "
		if r.Name == selected {
			marker = activeStyle.Render("▶ ")
		}
		mark := leafMark
		if r.Foldable {
			mark = unfoldedMark
			if r.Collapsed {
				mark = foldedMark
			}
		}
		line := marker + strings.Repeat(treeIndent, r.Depth) + mutedStyle.Render(mark) + r.Name
		if len(r.Parents) > 0 {
			line += mutedStyle.Render("  also waits for " + strings.Join(r.Parents, ", "))
		}
		if r.State != "" {
			line += "  " + stateStyle(r.State).Render(strings.ToLower(r.State))
		}
		b.WriteString(line + "\n")
	}
	return b.String()
}
