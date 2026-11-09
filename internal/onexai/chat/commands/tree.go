// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package commands

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strings"
)

// Flag describes a command-line flag for completion.
type Flag struct {
	Name      string `json:"name"`
	Shorthand string `json:"shorthand"`
	Usage     string `json:"usage"`
}

// Node is one node in the command tree (a command or subcommand).
type Node struct {
	Name        string  `json:"name"`
	Short       string  `json:"short"`
	Group       string  `json:"group"`
	Dangerous   bool    `json:"dangerous"`
	Flags       []Flag  `json:"flags"`
	Subcommands []*Node `json:"subcommands"`

	// Local marks a client-side "global" command (e.g. /cd, /users) that is
	// handled entirely in the TUI and never sent to the server. Local commands
	// live under the same "/" prefix and popup as remote commands but are
	// dispatched client-side and take precedence over a same-named remote one.
	Local bool `json:"-"`
}

// Candidate is a single completion suggestion for the popup / TAB completion.
type Candidate struct {
	Display string // shown in the popup, e.g. "deploy" or "--env"
	Insert  string // token to substitute for the current token
	Desc    string // short help
	Group   string // group label (for command grouping)
	Danger  bool   // dangerous command (needs confirmation)
}

// LoadTree fetches the full command tree from GET /v1/commands/tree.
func (r *Registry) LoadTree(serverURL, token string) error {
	req, err := http.NewRequest(http.MethodGet, serverURL+"/v1/commands/tree", nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return fmt.Errorf("failed to fetch command tree: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("server returned HTTP %d", resp.StatusCode)
	}
	var result struct {
		Commands []*Node `json:"commands"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return fmt.Errorf("failed to decode command tree: %w", err)
	}
	r.mu.Lock()
	r.tree = result.Commands
	r.mu.Unlock()
	return nil
}

// Tree returns the loaded command tree (may be nil if not loaded).
func (r *Registry) Tree() []*Node {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.tree
}

// AddLocal prepends client-side "global" command nodes (marked Local) to the
// tree so they appear in completion and /help alongside remote commands. They
// are prepended so they sort ahead of remote commands and win on name clashes;
// any existing top-level node with the same name is removed so the global one
// shadows it (no duplicate completion entry).
func (r *Registry) AddLocal(nodes ...*Node) {
	r.mu.Lock()
	defer r.mu.Unlock()
	local := make(map[string]struct{}, len(nodes))
	for _, n := range nodes {
		n.Local = true
		local[n.Name] = struct{}{}
	}
	kept := r.tree[:0:0]
	for _, n := range r.tree {
		if _, clash := local[n.Name]; !clash {
			kept = append(kept, n)
		}
	}
	r.tree = append(append([]*Node{}, nodes...), kept...)
}

// IsLocal reports whether name is a client-side "global" command that must be
// handled in the TUI (never sent to the server).
func (r *Registry) IsLocal(name string) bool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	for _, n := range r.tree {
		if n.Name == name {
			return n.Local
		}
	}
	return false
}

// SetArgHook registers a dynamic positional-argument completion function for a
// command path (e.g. "cd" or "emojis"). The hook is invoked when the resolved
// node is a leaf and the current token is a positional argument (not a flag).
// Passing a nil fn removes the hook.
func (r *Registry) SetArgHook(path string, fn func(partial string) []Candidate) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.argHooks == nil {
		r.argHooks = make(map[string]func(string) []Candidate)
	}
	if fn == nil {
		delete(r.argHooks, path)
		return
	}
	r.argHooks[path] = fn
}

// FindNode walks the tree along the given command path and returns the matching
// node, or nil. path is the sequence of command/subcommand names.
func (r *Registry) FindNode(path []string) *Node {
	r.mu.RLock()
	nodes := r.tree
	r.mu.RUnlock()
	var found *Node
	for _, name := range path {
		found = nil
		for _, n := range nodes {
			if n.Name == name {
				found = n
				break
			}
		}
		if found == nil {
			return nil
		}
		nodes = found.Subcommands
	}
	return found
}

// IsDangerous reports whether the command line invokes a command (or
// subcommand) marked dangerous (needs confirmation before running).
func (r *Registry) IsDangerous(line string) bool {
	if !strings.HasPrefix(line, "/") {
		return false
	}
	fields := strings.Fields(line[1:])
	r.mu.RLock()
	nodes := r.tree
	r.mu.RUnlock()
	for _, f := range fields {
		if strings.HasPrefix(f, "-") {
			break // reached flags
		}
		var next *Node
		for _, n := range nodes {
			if n.Name == f {
				next = n
				break
			}
		}
		if next == nil {
			break
		}
		if next.Dangerous {
			return true
		}
		nodes = next.Subcommands
	}
	return false
}

// Candidates returns completion candidates for a command line (e.g. "/deploy ap")
// plus the rune index in line where the current token begins (for replacement).
//
// Rules: the last whitespace-delimited token is the one being completed. A token
// starting with "-" completes the current (sub)command's flags; otherwise it
// completes subcommand names (or top-level commands when no command matched yet).
func (r *Registry) Candidates(line string) (cands []Candidate, tokenStart int) {
	if !strings.HasPrefix(line, "/") {
		return nil, 0
	}
	body := line[1:] // strip leading "/"
	endsWithSpace := strings.HasSuffix(body, " ")
	fields := strings.Fields(body)

	// Determine the current (last) token and where it starts in `line`.
	cur := ""
	if !endsWithSpace && len(fields) > 0 {
		cur = fields[len(fields)-1]
		tokenStart = strings.LastIndex(line, cur)
	} else {
		tokenStart = len(line)
	}

	// The completed path is all fields except the current token.
	path := fields
	if cur != "" {
		path = fields[:len(fields)-1]
	}

	// Resolve the node for the completed path (nil path => top-level commands).
	var node *Node
	var siblings []*Node
	if len(path) == 0 {
		r.mu.RLock()
		siblings = r.tree
		r.mu.RUnlock()
	} else {
		node = r.FindNode(path)
		if node == nil {
			return nil, tokenStart
		}
		siblings = node.Subcommands
	}

	// Look up a dynamic-argument hook for the resolved command path.
	r.mu.RLock()
	hook := r.argHooks[strings.Join(path, " ")]
	r.mu.RUnlock()

	appendFlags := func(prefix string) {
		for _, f := range node.Flags {
			if prefix == "" || strings.HasPrefix(f.Name, prefix) {
				cands = append(cands, Candidate{
					Display: "--" + f.Name,
					Insert:  "--" + f.Name,
					Desc:    f.Usage,
				})
			}
		}
	}

	switch {
	case strings.HasPrefix(cur, "-") && node != nil:
		// Complete flags of the current node.
		appendFlags(strings.TrimLeft(cur, "-"))
	case node != nil && len(node.Subcommands) == 0 && hook != nil:
		// Leaf command with a dynamic positional-argument completer
		// (e.g. /cd <room>, /emojis <name>). The hook filters by cur and may
		// return Insert != Display (e.g. emoji glyphs).
		cands = append(cands, hook(cur)...)
	case len(siblings) > 0:
		// Complete subcommand / top-level command names.
		for _, n := range siblings {
			if strings.HasPrefix(n.Name, cur) {
				cands = append(cands, Candidate{
					Display: n.Name,
					Insert:  n.Name,
					Desc:    n.Short,
					Group:   n.Group,
					Danger:  n.Dangerous,
				})
			}
		}
	case node != nil && len(node.Flags) > 0:
		// Leaf command with no subcommands: offer its command-line options.
		appendFlags(strings.TrimLeft(cur, "-"))
	}
	sort.Slice(cands, func(i, j int) bool { return cands[i].Display < cands[j].Display })
	return cands, tokenStart
}
