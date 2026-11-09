// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package service

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// ReplicaSuffix is what makes a replica's name: the base name, a dash, and the
// replica's number, zero-padded so that a listing sorts the way a person reads
// it.
//
// The padding is three digits and grows only when there are more replicas than
// that can hold. It is part of the name rather than a detail of the formatting
// because a name is what appears in a log path, in `ls`, on an event and in
// whatever a person types back.
const (
	replicaDigits = 3
	// replicaVar and replicaNumVar are how a replica learns which one it is:
	// `{{.replica}}` in anything a catalog templates, and ONEX_REPLICA_NUM in
	// the environment. ONEX_PROC_NAME says which replica it is the long way.
	replicaVar    = "replica"
	replicaNumEnv = "ONEX_REPLICA_NUM"
	// replicasVar and replicasEnv say how many there are, so that a service can
	// divide work between the copies rather than each one doing all of it.
	replicasVar = "replicas"
	replicasEnv = "ONEX_REPLICAS"
)

// ReplicaName is the name one replica of a process runs under.
func ReplicaName(base string, i, total int) string {
	width := replicaDigits
	if digits := len(strconv.Itoa(total - 1)); digits > width {
		width = digits
	}
	return fmt.Sprintf("%s-%0*d", base, width, i)
}

// expandReplicas turns `replicas: 3` into three processes.
//
// # Why at load time
//
// A replica is not a kind of process the engine has to know about: it is three
// entries in the catalog that happen to be identical except for a number. The
// expansion happens once, here, and everything downstream — the graph, the
// state, the board, the log files, the control surface — sees ordinary
// processes. That is the whole of the design, and it is why this is forty lines
// rather than a second scheduler.
//
// The base name stays addressable: `Resolve` maps it to its replicas, so
// `compose start db` still means what it meant before anybody said `replicas:`.
func (c *Config) expandReplicas() error {
	var order []string
	for _, name := range c.Names() {
		p := c.Process(name)
		count := p.Replicas
		if scaled, ok := c.scale[name]; ok {
			// --scale, checked before anything else so that the count it names is
			// the one every rule below is applied to: `--scale db=3` on a process
			// that says nothing has to be refused for its port like any other
			// replication.
			if scaled < 1 {
				return fmt.Errorf("%w: --scale %s=%d: a run cannot have fewer than one",
					ErrBadCatalog, name, scaled)
			}
			count = scaled
		}
		if count <= 1 {
			order = append(order, name)
			continue
		}
		if err := checkReplicable(name, p, count); err != nil {
			return err
		}
		names := make([]string, 0, count)
		for i := 0; i < count; i++ {
			rep := p.Clone()
			rep.Replicas = 1
			repName := ReplicaName(name, i, count)
			// Set before anything renders: `{{.replica}}` is how a replica says
			// which of them it is, and a template that asks for it before it
			// exists renders as <no value>.
			rep.Vars = withReplicaVars(rep.Vars, i, count)
			c.Processes[repName] = rep
			names = append(names, repName)
			order = append(order, repName)
		}
		delete(c.Processes, name)
		if c.replicas == nil {
			c.replicas = map[string][]string{}
		}
		c.replicas[name] = names
	}
	c.order = order

	// One pass at the end rather than inside the loop: a process may depend on a
	// process that comes after it in the catalog, and the replica names have to
	// exist before any dependency can point at them.
	for name, p := range c.Processes {
		if len(p.DependsOn) == 0 {
			continue
		}
		if deps, err := c.expandDeps(name, p.DependsOn); err != nil {
			return err
		} else {
			p.DependsOn = deps
		}
	}
	return nil
}

// checkReplicable refuses the settings that cannot mean anything for a process
// that exists several times over.
func checkReplicable(name string, p *Process, count int) error {
	bad := func(why string) error {
		return fmt.Errorf("%w: %s would run as %d replicas and has %s", ErrBadCatalog, name, count, why)
	}
	// A port is one address on one machine. Even `port: none` is required rather
	// than merely recommended: a process that says nothing is given the port key
	// by convention, so silence is the one answer that is certainly wrong.
	if p.Port != PortNone {
		return bad("a port; copies of one process would race for one address. " +
			"Set port: none and let each replica find its own, or run one")
	}
	if p.Schedule != nil {
		return bad("a schedule; one timer cannot be several timers. Give each copy its own entry")
	}
	if p.Watch != nil {
		return bad("a watch; one tree of files cannot be watched on behalf of several copies")
	}
	if _, self := p.DependsOn[name]; self {
		return bad("a dependency on itself, which every copy would have")
	}
	return nil
}

// expandDeps rewrites the dependency edges that name a replicated process into
// the edges that name its copies.
//
// A dependency on `db` when db runs three times is a dependency on each of
// them: the dependent needs all three to be up, not an abstraction of them. An
// edge written to a replica by name — `db-001` — is left alone, which is how a
// catalog addresses one copy on purpose.
func (c *Config) expandDeps(name string, deps map[string]*DependsOn) (map[string]*DependsOn, error) {
	out := make(map[string]*DependsOn, len(deps))
	for dep, edge := range deps {
		group := c.replicas[dep]
		if len(group) == 0 {
			out[dep] = edge
			continue
		}
		// A copy depending on the group it belongs to would be the copies
		// waiting for each other.
		if c.replicaBase(name) == dep {
			return nil, fmt.Errorf("%w: %s depends on %s, whose copies include itself",
				ErrBadCatalog, name, dep)
		}
		for _, rep := range group {
			out[rep] = edge
		}
	}
	return out, nil
}

// withReplicaVars gives one replica the two variables that say which one it is.
func withReplicaVars(vars map[string]string, i, total int) map[string]string {
	out := make(map[string]string, len(vars)+2)
	for k, v := range vars {
		out[k] = v
	}
	out[replicaVar] = strconv.Itoa(i)
	out[replicasVar] = strconv.Itoa(total)
	return out
}

// ReplicasOf returns the names one catalog entry was expanded into: the entry
// itself when it was not replicated, and nothing at all when there is no such
// entry.
//
// It is what makes the base name still addressable. Everything that turns a
// name a person typed into names to act on goes through here, so `compose start db`
// means three replicas for the same reason `compose start` with no arguments does.
func (c *Config) ReplicasOf(name string) []string {
	if group := c.replicas[name]; len(group) > 0 {
		return append([]string(nil), group...)
	}
	if _, ok := c.Processes[name]; ok {
		return []string{name}
	}
	return nil
}

// Replicated returns the base names this catalog expanded, sorted.
func (c *Config) Replicated() []string {
	out := make([]string, 0, len(c.replicas))
	for base := range c.replicas {
		out = append(out, base)
	}
	sort.Strings(out)
	return out
}

// replicaBase is the base name a replica came from, or the name itself when it
// is not one.
func (c *Config) replicaBase(name string) string {
	for base, group := range c.replicas {
		for _, rep := range group {
			if rep == name {
				return base
			}
		}
	}
	return name
}

// ReplicaVars is which copy a process is and how many there are, read from the
// variables the expansion left on it.
//
// It answers false for a process that is not a replica, which is nearly all of
// them: one of one is not a fact worth telling a service about.
func ReplicaVars(p *Process) (num, total int, ok bool) {
	if p == nil || p.Vars == nil {
		return 0, 0, false
	}
	num, err := strconv.Atoi(p.Vars[replicaVar])
	if err != nil {
		return 0, 0, false
	}
	total, err = strconv.Atoi(p.Vars[replicasVar])
	if err != nil || total <= 1 {
		return 0, 0, false
	}
	return num, total, true
}

// knownNames is what the "known:" list of an error should say.
//
// A replicated process appears once, under the base name a person would have
// typed, rather than once per copy: that list is there to help somebody who
// mistyped, and four names differing by a digit help nobody.
func (c *Config) knownNames() string {
	seen := map[string]bool{}
	out := make([]string, 0, len(c.Processes))
	for _, name := range c.Names() {
		base := c.replicaBase(name)
		if seen[base] {
			continue
		}
		seen[base] = true
		out = append(out, base)
	}
	return strings.Join(out, " ")
}
