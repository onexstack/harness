// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

// Package commands provides client-side command discovery for TUI tab completion.
// It fetches available commands from the server REST API and merges them with
// locally discovered custom commands under .harness/commands/.
package commands

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"sync"
)

// CommandInfo is a client-side summary of a single server command.
type CommandInfo struct {
	Name  string `json:"name"`
	Short string `json:"short"`
	Group string `json:"group"`
}

// Registry holds the set of known commands for tab completion.
type Registry struct {
	mu       sync.RWMutex
	commands map[string]CommandInfo
	tree     []*Node // full command tree (loaded from /v1/commands/tree)
	// argHooks maps a command path (e.g. "cd") to a dynamic positional-argument
	// completion function, used for leaf commands like /cd <room> or /emojis <name>.
	argHooks map[string]func(partial string) []Candidate
}

// New returns an empty Registry.
func New() *Registry {
	return &Registry{commands: make(map[string]CommandInfo)}
}

// Load fetches the command list from the server and merges local discoveries.
func (r *Registry) Load(serverURL, token string) error {
	remote, err := fetchRemote(serverURL, token)
	if err != nil {
		return err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, c := range remote {
		r.commands[c.Name] = c
	}
	return nil
}

// Register adds a locally discovered command.
func (r *Registry) Register(c CommandInfo) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.commands[c.Name] = c
}

// Names returns a sorted list of all known command names (without leading "/").
func (r *Registry) Names() []string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	names := make([]string, 0, len(r.commands))
	for name := range r.commands {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// List returns all flat commands (from GET /v1/commands) sorted by name. Used
// by /help as a fallback when the full command tree was not loaded.
func (r *Registry) List() []CommandInfo {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]CommandInfo, 0, len(r.commands))
	for _, c := range r.commands {
		out = append(out, c)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// Complete returns all command names whose prefix matches input (without "/").
func (r *Registry) Complete(input string) []string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	var matches []string
	for name := range r.commands {
		if strings.HasPrefix(name, input) {
			matches = append(matches, name)
		}
	}
	sort.Strings(matches)
	return matches
}

// fetchRemote calls GET /v1/commands on the server and returns the list.
func fetchRemote(serverURL, token string) ([]CommandInfo, error) {
	req, err := http.NewRequest(http.MethodGet, serverURL+"/v1/commands", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+token)

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch command list: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("server returned HTTP %d", resp.StatusCode)
	}

	var result []CommandInfo
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("failed to decode command list: %w", err)
	}
	return result, nil
}
