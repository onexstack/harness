// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package service

import (
	"fmt"
	"os"
	"strings"

	"gopkg.in/yaml.v3"
)

// MigrateResult is what a migration did.
type MigrateResult struct {
	Path string
	From int
	To   int
	// Backup is the file the original was kept as, empty for a dry run.
	Backup string
	// Text is the rewritten file, whether or not it was written.
	Text string
	// Processes are the process names the rewritten file declares, in order.
	Processes []string
}

// MigrateV1 rewrites a schema-1 catalog as the current schema.
//
// # Why this moves nodes rather than re-encoding a map
//
// The catalogs that need migrating are mostly prose: the comments explain why
// each entry differs from the conventions, and they are the part a reader
// learns from. Decoding to a map and encoding again would throw all of them
// away, and a migration that costs a file its documentation is one nobody runs.
// So the rewrite works on the YAML tree, where a comment belongs to a node and
// moves with it — and where the one thing that does not move is taken care of
// explicitly (see migrateOverrides).
//
// The cost is that the output is re-indented and its blank lines are dropped:
// the tree has no memory of either. Both are cosmetic, and both are bounded by
// the backup this takes first.
func MigrateV1(path string, dryRun bool) (*MigrateResult, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	var doc yaml.Node
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	top := documentRoot(&doc)
	if top == nil || top.Kind != yaml.MappingNode {
		return nil, fmt.Errorf("%w: %s is not a catalog", ErrBadCatalog, path)
	}

	var asMap map[string]any
	if err := top.Decode(&asMap); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if !isV1(asMap) {
		return nil, fmt.Errorf("%w: %s is already schema %d, nothing to do", ErrBadCatalog, path, Version)
	}

	res := &MigrateResult{Path: path, From: 1, To: Version}
	res.Processes = migrateCatalog(top)
	setVersion(top)

	var buf strings.Builder
	enc := yaml.NewEncoder(&buf)
	// Two spaces, which is what these files are written in. The encoder's
	// default is four, and a migration that re-indented every line would bury
	// the change it is asking somebody to review.
	enc.SetIndent(2)
	if err := enc.Encode(&doc); err != nil {
		return nil, err
	}
	if err := enc.Close(); err != nil {
		return nil, err
	}
	res.Text = buf.String()

	if dryRun {
		return res, nil
	}
	res.Backup = path + ".v1.bak"
	if err := os.WriteFile(res.Backup, raw, 0o644); err != nil {
		return nil, fmt.Errorf("write the backup %s: %w", res.Backup, err)
	}
	if err := os.WriteFile(path, []byte(res.Text), 0o644); err != nil {
		return nil, fmt.Errorf("write %s: %w", path, err)
	}
	return res, nil
}

// migrateCatalog turns a schema-1 document into a schema-2 one in place, and
// returns the process names it declares.
func migrateCatalog(top *yaml.Node) []string {
	names := []string{}
	if i, _, val := pairAt(top, "services"); i >= 0 {
		// The list was the order and nothing else; in the new shape that is
		// what start_order is for. The key node keeps its comments, so the
		// paragraph explaining the order stays with the order.
		top.Content[i].Value = "start_order"
		for _, item := range val.Content {
			names = append(names, item.Value)
		}
	}

	processes := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
	for _, name := range names {
		processes.Content = append(processes.Content, scalarNode(name), nullNode())
	}
	migrateOverrides(top, processes, &names)

	// Inserted where `services` was, which is where a reader looks for it.
	at := len(top.Content)
	if i, _, _ := pairAt(top, "start_order"); i >= 0 {
		at = i + 2
	} else if i, _, _ := pairAt(top, "version"); i >= 0 {
		at = i + 2
	}
	insertPair(top, at, "processes", processes)

	for i := 0; i+1 < len(processes.Content); i += 2 {
		adaptProcessNode(processes.Content[i+1])
	}
	return names
}

// migrateOverrides moves every entry of `overrides` into `processes`.
//
// # The one thing node movement does not carry
//
// A comment explaining a service sits on the service's *key* node, and merging
// an override into a process means one of the two key nodes has to go. So the
// surviving one is given the other's comments first — without which the
// explanation of why a service differs from the conventions is exactly what a
// migration loses, which is the whole point of doing it on the tree.
func migrateOverrides(top, processes *yaml.Node, names *[]string) {
	i, _, overrides := pairAt(top, "overrides")
	if i < 0 || overrides == nil || overrides.Kind != yaml.MappingNode {
		return
	}
	removePair(top, "overrides")

	for j := 0; j+1 < len(overrides.Content); j += 2 {
		nameNode, body := overrides.Content[j], overrides.Content[j+1]
		if k, existing, _ := pairAt(processes, nameNode.Value); k >= 0 {
			carryComments(existing, nameNode)
			processes.Content[k+1] = body
			continue
		}
		// An override for a service this layer does not list is still a
		// description of it — the machine-local override that adjusts one
		// service and selects none is the common shape.
		processes.Content = append(processes.Content, nameNode, body)
		*names = append(*names, nameNode.Value)
	}
}

// adaptProcessNode rewrites the field-level differences in one process.
func adaptProcessNode(body *yaml.Node) {
	if body == nil || body.Kind != yaml.MappingNode {
		return
	}
	adaptHealth(body)
	adaptStop(body)
	adaptStart(body)
}

// adaptHealth turns the two-mode health spec into probes.
func adaptHealth(m *yaml.Node) {
	i, key, health := pairAt(m, "health")
	if i < 0 || health == nil {
		return
	}
	mode := scalarOf(health, "mode")
	path := scalarOf(health, "path")
	requireLog := scalarOf(health, "require_log")
	removePair(m, "health")

	var replacement *yaml.Node
	switch {
	case requireLog != "":
		// The old schema only ever gave one readiness answer, and a raised log
		// line meant the log line.
		replacement = mapNode("ready_log_line", scalarNode(requireLog))
	case mode == HealthPort:
		replacement = mapNode("readiness_probe", mapNode("tcp", emptyMapNode()))
	case path != "" && path != defaultHealthPath:
		replacement = mapNode("readiness_probe",
			mapNode("http_get", mapNode("path", scalarNode(path))))
	default:
		// Everything the health spec said is what the conventions already say,
		// so it is left out: the rewritten file keeps saying only what the
		// original said.
		return
	}
	carryComments(replacement.Content[0], key)
	insertPairNode(m, i, replacement)
}

// adaptStop turns the old stop tuning into the shutdown chain and the lease.
func adaptStop(m *yaml.Node) {
	i, key, stop := pairAt(m, "stop")
	if i < 0 || stop == nil {
		return
	}
	removePair(m, "stop")

	term := childNode(stop, "term_timeout")
	lease := childNode(stop, "lease_wait")
	// Stepped in nodes, not in pairs: a pair is two entries in a mapping's
	// Content, and advancing by one would put the second pair in the middle of
	// the first.
	inserted := 0
	if term != nil {
		pair := mapNode("shutdown", mapNode("timeout_seconds", term))
		carryComments(pair.Content[0], key)
		insertPairNode(m, i+inserted, pair)
		inserted += 2
	}
	if lease != nil {
		pair := mapNode("lease", mapNode("wait_seconds", lease))
		if inserted == 0 {
			carryComments(pair.Content[0], key)
		}
		insertPairNode(m, i+inserted, pair)
	}
}

// adaptStart lifts the old launch adjustment up to the process itself.
func adaptStart(m *yaml.Node) {
	i, key, start := pairAt(m, "start")
	if i < 0 || start == nil || start.Kind != yaml.MappingNode {
		return
	}
	removePair(m, "start")

	inserted := 0
	for _, field := range []string{"args", "env"} {
		if val := childNode(start, field); val != nil {
			pair := mapNode(field, val)
			if inserted == 0 {
				carryComments(pair.Content[0], key)
			}
			insertPairNode(m, i+inserted, pair)
			inserted += 2
		}
	}
}

// setVersion writes the schema the file has been brought to.
func setVersion(top *yaml.Node) {
	if i, _, val := pairAt(top, "version"); i >= 0 {
		val.Value = fmt.Sprint(Version)
		val.Tag = "!!int"
		return
	}
	insertPair(top, 0, "version", scalarNode(fmt.Sprint(Version)))
}

// ---------------------------------------------------------------------------
// node plumbing

func pairAt(m *yaml.Node, key string) (int, *yaml.Node, *yaml.Node) {
	if m == nil || m.Kind != yaml.MappingNode {
		return -1, nil, nil
	}
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			return i, m.Content[i], m.Content[i+1]
		}
	}
	return -1, nil, nil
}

func removePair(m *yaml.Node, key string) {
	if i, _, _ := pairAt(m, key); i >= 0 {
		m.Content = append(m.Content[:i], m.Content[i+2:]...)
	}
}

func insertPair(m *yaml.Node, at int, key string, val *yaml.Node) {
	insertPairNode(m, at, mapNode(key, val))
}

// insertPairNode puts a whole key/value pair into a mapping at a position.
func insertPairNode(m *yaml.Node, at int, pair *yaml.Node) {
	if at < 0 || at > len(m.Content) {
		at = len(m.Content)
	}
	tail := append([]*yaml.Node(nil), m.Content[at:]...)
	m.Content = append(m.Content[:at], pair.Content...)
	m.Content = append(m.Content, tail...)
}

func scalarNode(v string) *yaml.Node {
	return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: v}
}

func nullNode() *yaml.Node {
	return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!null", Value: ""}
}

func emptyMapNode() *yaml.Node {
	return &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
}

// mapNode builds a one-entry mapping out of a key and a value node.
func mapNode(key string, val *yaml.Node) *yaml.Node {
	return &yaml.Node{
		Kind:    yaml.MappingNode,
		Tag:     "!!map",
		Content: []*yaml.Node{scalarNode(key), val},
	}
}

func childNode(m *yaml.Node, key string) *yaml.Node {
	if _, _, val := pairAt(m, key); val != nil {
		return val
	}
	return nil
}

func scalarOf(m *yaml.Node, key string) string {
	child := childNode(m, key)
	if child == nil || child.Kind != yaml.ScalarNode {
		return ""
	}
	return child.Value
}

// carryComments gives dst the comments of src, when dst has none.
//
// Only when dst has none: the surviving node's own explanation is the one
// written for the file being migrated, and overwriting it with the overlay's
// would trade one account for another.
func carryComments(dst, src *yaml.Node) {
	if dst == nil || src == nil {
		return
	}
	if dst.HeadComment == "" {
		dst.HeadComment = src.HeadComment
	}
	if dst.LineComment == "" {
		dst.LineComment = src.LineComment
	}
	if dst.FootComment == "" {
		dst.FootComment = src.FootComment
	}
}
