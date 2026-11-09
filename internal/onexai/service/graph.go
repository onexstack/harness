// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package service

import (
	"fmt"
	"sort"
	"strings"
)

// Graph is the dependency structure of a catalog selection.
//
// It is built from the catalog rather than from a running supervisor, because
// "what depends on what" is a property of the configuration: it is the same
// answer before anything has started, and it is what lets a start be ordered
// and a failure be explained without asking a process anything.
type Graph struct {
	// order is the declaration order, which is the tie-break for everything
	// below. A graph that ordered siblings by map iteration would start the same
	// services in a different order on every run, and the one time it mattered
	// would be the one time nobody could reproduce it.
	order []string

	// deps are direct dependencies; rdeps is the same edge read backwards.
	deps  map[string][]string
	rdeps map[string][]string

	index map[string]int
}

// BuildGraph builds the dependency graph for the given selection.
//
// Dependencies outside the selection are ignored rather than rejected: running
// one service of a checkout is the ordinary way to work on it, and "agent needs
// iam" is not a reason to refuse `compose restart agent` on a machine where iam is
// managed by something else.
func (c *Config) BuildGraph(sel []string) (*Graph, error) {
	g := &Graph{
		order: append([]string(nil), sel...),
		deps:  make(map[string][]string, len(sel)),
		rdeps: make(map[string][]string, len(sel)),
		index: make(map[string]int, len(sel)),
	}
	in := make(map[string]bool, len(sel))
	for i, name := range sel {
		g.index[name] = i
		in[name] = true
	}

	for _, name := range sel {
		p := c.Process(name)
		if p == nil {
			continue
		}
		for dep, edge := range p.DependsOn {
			if dep == name {
				return nil, fmt.Errorf("%w: %s depends on itself", ErrBadCatalog, name)
			}
			if !in[dep] {
				continue
			}
			if edge != nil && edge.Condition != "" && !validCondition(edge.Condition) {
				return nil, fmt.Errorf("%w: %s depends on %s with unknown condition %q",
					ErrBadCatalog, name, dep, edge.Condition)
			}
			g.deps[name] = append(g.deps[name], dep)
			g.rdeps[dep] = append(g.rdeps[dep], name)
		}
	}

	for _, m := range []map[string][]string{g.deps, g.rdeps} {
		for _, names := range m {
			// Sorted by declaration index: a depends_on written as a YAML map
			// has no order of its own to inherit.
			sort.Slice(names, func(i, j int) bool { return g.index[names[i]] < g.index[names[j]] })
		}
	}

	if cycle := g.findCycle(); len(cycle) > 0 {
		return nil, fmt.Errorf("%w: dependency cycle: %s", ErrBadCatalog, strings.Join(cycle, " -> "))
	}
	return g, nil
}

// ConditionName turns a condition into something a person would read, for the
// messages that have to say what a service was waiting for.
func ConditionName(cond string) string {
	switch cond {
	case CondStarted:
		return "started"
	case CondCompleted:
		return "finished"
	case CondCompletedSuccessfully:
		return "finished successfully"
	case CondHealthy:
		return "healthy"
	case CondLogReady:
		return "ready (by its log)"
	default:
		return cond
	}
}

// validCondition reports whether a depends_on condition is one this package
// knows how to wait for.
func validCondition(c string) bool {
	switch c {
	case CondStarted, CondCompleted, CondCompletedSuccessfully, CondHealthy, CondLogReady:
		return true
	default:
		return false
	}
}

// Condition returns the condition on the edge from name to dep, defaulting to
// CondStarted — the only condition that asks nothing of the dependency.
func (g *Graph) Condition(c *Config, name, dep string) string {
	if p := c.Process(name); p != nil {
		if edge := p.DependsOn[dep]; edge != nil && edge.Condition != "" {
			return edge.Condition
		}
	}
	return CondStarted
}

// TopoOrder returns the selection in an order that respects every dependency,
// ties broken by declaration order.
//
// # Why Kahn and not depth-first
//
// Kahn's algorithm computes an in-degree for every node and drains the ones
// with none, which means the leftovers at the end are exactly the nodes that
// are in a cycle or waiting on one. A depth-first search can detect a cycle but
// has to be run again to say which nodes were involved.
func (g *Graph) TopoOrder() []string {
	// A node's in-degree is how many things must come before it, which is
	// exactly its own dependency list.
	indeg := make(map[string]int, len(g.order))
	for _, n := range g.order {
		indeg[n] = len(g.deps[n])
	}

	ready := make([]string, 0, len(g.order))
	for _, n := range g.order {
		if indeg[n] == 0 {
			ready = append(ready, n)
		}
	}

	out := make([]string, 0, len(g.order))
	for len(ready) > 0 {
		// The lowest declaration index first, so siblings keep their order.
		sort.Slice(ready, func(i, j int) bool { return g.index[ready[i]] < g.index[ready[j]] })
		n := ready[0]
		ready = ready[1:]
		out = append(out, n)

		for _, r := range g.rdeps[n] {
			indeg[r]--
			if indeg[r] == 0 {
				ready = append(ready, r)
			}
		}
	}
	// Anything left is in a cycle; BuildGraph rejects those, so reaching here
	// with a short result would be a bug in this function rather than in a
	// catalog. It is appended anyway so callers never lose a name.
	if len(out) < len(g.order) {
		for _, n := range g.order {
			if indeg[n] > 0 {
				out = append(out, n)
			}
		}
	}
	return out
}

// Dependencies returns what name waits for, directly.
func (g *Graph) Dependencies(name string) []string {
	return append([]string(nil), g.deps[name]...)
}

// Dependents returns everything that transitively depends on name, in an order
// that respects their own dependencies.
//
// The order is the point: a file change that restarts a service has to restart
// what was built on top of it too, and restarting a dependent before the thing
// it depends on would leave the run inconsistent for as long as the second
// restart takes. A Kahn drain over the subgraph gives that order for free.
func (g *Graph) Dependents(name string) []string {
	// The subgraph reachable backwards from name.
	reachable := map[string]bool{}
	queue := []string{name}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		for _, d := range g.rdeps[cur] {
			if reachable[d] || d == name {
				continue
			}
			reachable[d] = true
			queue = append(queue, d)
		}
	}
	if len(reachable) == 0 {
		return nil
	}

	// Draining it in dependency order is TopoOrder restricted to those nodes.
	indeg := map[string]int{}
	for n := range reachable {
		for _, d := range g.deps[n] {
			if reachable[d] {
				indeg[n]++
			}
		}
	}
	var ready []string
	for n := range reachable {
		if indeg[n] == 0 {
			ready = append(ready, n)
		}
	}

	var out []string
	for len(ready) > 0 {
		sort.Slice(ready, func(i, j int) bool { return g.index[ready[i]] < g.index[ready[j]] })
		n := ready[0]
		ready = ready[1:]
		out = append(out, n)
		for _, r := range g.rdeps[n] {
			if !reachable[r] {
				continue
			}
			indeg[r]--
			if indeg[r] == 0 {
				ready = append(ready, r)
			}
		}
	}
	return out
}

// findCycle returns one dependency cycle as a path, or nil.
func (g *Graph) findCycle() []string {
	const (
		white = 0 // unvisited
		grey  = 1 // on the current path
		black = 2 // finished
	)
	color := make(map[string]int, len(g.order))
	var path []string

	var visit func(n string) []string
	visit = func(n string) []string {
		color[n] = grey
		path = append(path, n)
		for _, d := range g.deps[n] {
			switch color[d] {
			case grey:
				// Found the back edge; the cycle is the path from d onwards.
				for i, p := range path {
					if p == d {
						return append(append([]string(nil), path[i:]...), d)
					}
				}
				return append(append([]string(nil), path...), d)
			case white:
				if cycle := visit(d); cycle != nil {
					return cycle
				}
			}
		}
		path = path[:len(path)-1]
		color[n] = black
		return nil
	}

	for _, n := range g.order {
		if color[n] == white {
			if cycle := visit(n); cycle != nil {
				return cycle
			}
		}
	}
	return nil
}
