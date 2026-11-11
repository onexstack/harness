// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package service

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"sort"

	"gopkg.in/yaml.v3"
)

const (
	// defaultHealthPath is the readiness path a process gets when it declares
	// no probe. Every OneX apiserver serves it.
	defaultHealthPath = "/healthz"
	// defaultPortKey is where a process's own config file keeps the address it
	// listens on, unless it says otherwise.
	defaultPortKey = "mesh.http-addr"
	// defaultBinPattern is the executable a service is built into unless it
	// says otherwise.
	defaultBinPattern = "ox-%s-apiserver"

	// defaultBackoffFactor and defaultBackoffCap bound the restart backoff when
	// a process does not choose. Together with a one-second base this is the
	// usual doubling curve from 1s to a minute.
	defaultBackoffFactor = 2.0
	defaultBackoffCap    = 60.0

	// DefaultLogLength is how many lines of a process's output stay in memory
	// when the catalog does not say. It bounds what a board can scroll back
	// through; the file on disk is unbounded and is the one that matters.
	//
	// It is exported and it lives here because the memory it bounds is the
	// supervisor's: a second copy of this number in that package would be a
	// second answer to a question the catalog has already answered.
	DefaultLogLength = 1000
)

// catalogLayer is one file's contribution to the catalog, held as bytes so that
// the same read can answer both "what does it say" and "in what order did it
// say it" — the second of which a decoded Go map cannot.
type catalogLayer struct {
	// label names the layer in messages. It is the path for a file and a
	// description for the built-in defaults.
	label string
	data  []byte
	// key, when set, is an enclosing key the catalog lives under. The home
	// config keeps it under `service:`, beside settings that belong to other
	// parts of the CLI, so that the CLI's own config reader never sees it.
	key string
}

// Load resolves the catalog: the embedded defaults, the repo's .harness.yaml,
// the machine-local `service:` block, an explicit file, then ONEX_* environment
// variables. Later layers win, merged per key — maps merge recursively, lists
// and scalars replace.
//
// A layer written in the old schema is rewritten as it is read (see
// schema_v1.go), per layer rather than once at the end: a checkout that has
// moved to `processes:` and a home config that has not must still merge by key,
// and they cannot merge if only one of them is in the new shape.
func Load(o LoadOptions) (*Config, error) {
	if o.HomeDir == "" {
		if h, err := os.UserHomeDir(); err == nil {
			o.HomeDir = h
		}
	}
	if o.WorkDir == "" {
		o.WorkDir, _ = os.Getwd()
	}
	if o.Stderr == nil {
		o.Stderr = os.Stderr
	}

	base, baseOrder, err := readLayer(catalogLayer{label: "built-in catalog", data: defaultYAML}, o.Stderr)
	if err != nil {
		return nil, fmt.Errorf("built-in catalog is not valid YAML: %w", err)
	}

	homePath := filepath.Join(o.HomeDir, HomeConfigFile)
	home, homeOrder, err := readLayerFile(catalogLayer{label: homePath, key: ServiceKey}, o.Stderr)
	if err != nil {
		return nil, err
	}

	var (
		explicit      map[string]any
		explicitOrder []string
	)
	if o.Explicit != "" {
		if explicit, explicitOrder, err = readLayerFile(catalogLayer{label: o.Explicit}, o.Stderr); err != nil {
			return nil, err
		}
	}

	repo, err := resolveRepo(o, home, explicit)
	if err != nil {
		return nil, err
	}

	repoPath := filepath.Join(repo, CatalogFile)
	// A root with no catalog of its own runs the built-in defaults, which is a
	// legitimate way to run and an easy way to be wrong: it is also exactly what a
	// mis-resolved root looks like from here, because the built-in defaults happen
	// to describe the same twelve services as the onex checkout. One line at load
	// time is what turns that from a build failing twenty seconds later on a
	// target make has never heard of into something the first line of output
	// explains. A catalog the caller named explicitly is a different case: that
	// document was asked for, and it may live anywhere.
	if o.Explicit == "" && !fileExists(repoPath) {
		warnf(o.Stderr, "no %s in %s: running the built-in defaults", CatalogFile, repo)
	}
	repoLayer, repoOrder, err := readLayerFile(catalogLayer{label: repoPath}, o.Stderr)
	if err != nil {
		return nil, err
	}

	// Layer order is also priority order: the last one to write a key wins.
	layers := []struct {
		m     map[string]any
		order []string
	}{
		{base, baseOrder},
		{repoLayer, repoOrder},
		{home, homeOrder},
		{explicit, explicitOrder},
		{envLayer(), nil},
	}

	merged := map[string]any{}
	var orders [][]string
	for _, l := range layers {
		merged = mergeMaps(merged, l.m)
		if len(l.order) > 0 {
			orders = append(orders, l.order)
		}
	}
	// The repo root is a resolution result, not something a later layer should
	// be able to contradict.
	merged["repo"] = repo

	selectProcesses(merged, orders, baseOrder, o.Stderr)

	if err := applyExtends(merged); err != nil {
		return nil, err
	}

	// ${VAR} expansion, last and over everything — after the layers have merged
	// and the templates have been applied, so that a variable may stand for a
	// whole argument list's worth of text wherever it was written.
	if !truthy(merged["disable_env_expansion"]) {
		expanded, _ := expandAll(merged, expansionFor(merged, repo)).(map[string]any)
		if expanded != nil {
			merged = expanded
		}
	}

	cfg := &Config{}
	if err := decodeStrict(merged, cfg, o.Stderr); err != nil {
		return nil, err
	}
	cfg.repoRoot = repo
	cfg.scale = o.Scale
	// The explicit file first: a caller that passed one asked for that document,
	// and the checkout's own file may not even exist.
	cfg.sourcePath = repoPath
	if o.Explicit != "" {
		cfg.sourcePath = o.Explicit
	}
	if !fileExists(cfg.sourcePath) {
		cfg.sourcePath = ""
	}
	cfg.stderr = o.Stderr
	cfg.order = mergeOrder(orders, cfg.Processes)
	if err := cfg.finalize(o.Stderr); err != nil {
		return nil, err
	}
	return cfg, nil
}

// readLayerFile reads a layer from disk. A file that is not there is an empty
// layer rather than an error: every layer but the built-in one is optional.
func readLayerFile(l catalogLayer, stderr io.Writer) (map[string]any, []string, error) {
	data, err := os.ReadFile(l.label)
	if os.IsNotExist(err) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, fmt.Errorf("read %s: %w", l.label, err)
	}
	l.data = data
	return readLayer(l, stderr)
}

// readLayer decodes one layer, rewriting it to the current schema if it is in
// the old one, and reports the order its processes were declared in.
func readLayer(l catalogLayer, stderr io.Writer) (map[string]any, []string, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal(l.data, &doc); err != nil {
		return nil, nil, fmt.Errorf("%s: %w", l.label, err)
	}
	root := documentRoot(&doc)
	if l.key != "" {
		root = childMapping(root, l.key)
	}
	if root == nil || root.Kind != yaml.MappingNode {
		return nil, nil, nil
	}

	var m map[string]any
	if err := root.Decode(&m); err != nil {
		return nil, nil, fmt.Errorf("%s: %w", l.label, err)
	}
	if len(m) == 0 {
		return nil, nil, nil
	}

	order := processKeys(root)
	if isV1(m) {
		warnf(stderr, "%s is schema v1; run %q to upgrade (reading it as v2)",
			l.label, "harness compose init --migrate")
		order = v1Order(m)
		m = adaptV1(m)
	}
	normalizeProcesses(m)
	return m, order, nil
}

// normalizeProcesses turns an empty process body into an empty map.
//
// `agent:` with nothing under it decodes to nil, and mergeMaps replaces a key
// whose overlay is not a map. So without this, a checkout that lists a service
// *without* describing it — the ordinary case, and the shape the old schema's
// bare `services:` list had — would erase the built-in catalog's description of
// that service instead of inheriting it. An empty body is the absence of an
// opinion and has to merge as no keys at all.
func normalizeProcesses(m map[string]any) {
	processes, _ := m["processes"].(map[string]any)
	for name, body := range processes {
		if body == nil {
			processes[name] = map[string]any{}
		}
	}
}

// documentRoot unwraps a document node to the mapping it holds.
func documentRoot(n *yaml.Node) *yaml.Node {
	if n == nil {
		return nil
	}
	if n.Kind == yaml.DocumentNode && len(n.Content) > 0 {
		return n.Content[0]
	}
	return n
}

// childMapping returns the value node of key, when it is a mapping.
func childMapping(n *yaml.Node, key string) *yaml.Node {
	if n == nil || n.Kind != yaml.MappingNode {
		return nil
	}
	for i := 0; i+1 < len(n.Content); i += 2 {
		if n.Content[i].Value != key {
			continue
		}
		if v := n.Content[i+1]; v.Kind == yaml.MappingNode {
			return v
		}
		return nil
	}
	return nil
}

// processKeys returns the order the processes were declared in.
//
// It reads the YAML node rather than the decoded map because Go maps have no
// order, and the order is a decision: it is what a process starts in. Reading
// it costs nothing here and saves every file from having to repeat its own
// process list in a `start_order:` that could drift from it.
func processKeys(root *yaml.Node) []string {
	procs := childMapping(root, "processes")
	if procs == nil {
		return nil
	}
	out := make([]string, 0, len(procs.Content)/2)
	for i := 0; i+1 < len(procs.Content); i += 2 {
		out = append(out, procs.Content[i].Value)
	}
	return out
}

// mergeOrder combines the declaration orders of every layer.
//
// The highest layer that mentions a process decides where it sits, because that
// is the layer whose author was thinking about this checkout. A process that no
// layer lists in order (it can only have come from a merge of nested keys) is
// appended by name, so the result is stable from run to run.
func mergeOrder(orders [][]string, present map[string]*Process) []string {
	seen := make(map[string]bool, len(present))
	var out []string
	for i := len(orders) - 1; i >= 0; i-- {
		for _, name := range orders[i] {
			if seen[name] || present[name] == nil {
				continue
			}
			seen[name] = true
			out = append(out, name)
		}
	}
	var rest []string
	for name := range present {
		if !seen[name] {
			rest = append(rest, name)
		}
	}
	sort.Strings(rest)
	return append(out, rest...)
}

// selectProcesses narrows the merged `processes:` map down to the ones the
// checkout actually runs.
//
// # Why `processes:` needs a rule of its own
//
// It is both a selection and a set of descriptions, and which one a layer is
// depends on where the layer sits. The built-in catalog names every service it
// is able to describe, and a checkout names the ones it runs — often fewer. If
// the layers merged like any other map the result would be their union, and a
// checkout that runs five services would be handed twelve, five of which it has
// no binaries for.
//
// So the highest layer that names any processes decides which ones exist, and
// every lower mention of one of those names is a description rather than a
// second declaration. That is the job `services:` and `overrides:` did as two
// keys in the old schema, done by one key and the layer it came from.
//
// A layer naming no processes at all — the environment layer, or a home config
// that only sets paths — selects nothing, and the next one down decides.
func selectProcesses(merged map[string]any, orders [][]string, builtinOrder []string, stderr io.Writer) {
	procs, _ := merged["processes"].(map[string]any)
	if len(procs) == 0 || len(orders) == 0 {
		return
	}
	// orders holds only the layers that named something, base first, so the
	// last one is the highest.
	selected := make(map[string]bool, len(orders[len(orders)-1]))
	for _, name := range orders[len(orders)-1] {
		selected[name] = true
	}
	known := make(map[string]bool, len(builtinOrder))
	for _, name := range builtinOrder {
		known[name] = true
	}

	for name := range procs {
		if selected[name] {
			continue
		}
		// Dropping a description of a service the built-in catalog knows is
		// ordinary: narrowing the list is how a checkout runs a subset, and the
		// built-in exceptions for the services it left out come along with it.
		// A name that is nowhere is a typo, and a typo that silently does
		// nothing is the one kind of mistake worth a line of stderr.
		if !known[name] {
			warnf(stderr, "%s: unknown service; ignored", name)
		}
		delete(procs, name)
	}
}

// applyExtends resolves every `extends:` against the merged `templates:` block,
// filling in only the keys a process left out, and then removes the link.
//
// # Why this runs on the raw map and not on the decoded structs
//
// "Left out" is a fact about a YAML mapping and not about a Go struct. A struct
// cannot tell `restart: no` from a missing `restart:`, and a template that
// filled the latter while respecting the former is exactly the behaviour a
// reader expects. The map can tell them apart for free, so the merge happens
// while the difference still exists.
func applyExtends(merged map[string]any) error {
	templates, _ := merged["templates"].(map[string]any)
	processes, _ := merged["processes"].(map[string]any)

	for name, raw := range processes {
		proc := asMap(raw)
		if proc == nil {
			continue
		}
		seen := map[string]bool{}
		for {
			ref, _ := proc["extends"].(string)
			if ref == "" {
				break
			}
			if seen[ref] {
				return fmt.Errorf("%w: %s extends %q in a cycle", ErrBadCatalog, name, ref)
			}
			seen[ref] = true

			tmpl := asMap(templates[ref])
			if tmpl == nil {
				return fmt.Errorf("%w: %s extends unknown template %q", ErrBadCatalog, name, ref)
			}
			for k, v := range tmpl {
				if k == "extends" {
					continue
				}
				if _, set := proc[k]; !set {
					proc[k] = v
				}
			}
			// A template may extend another; the chain ends where it ends.
			if next, ok := tmpl["extends"].(string); ok {
				proc["extends"] = next
			} else {
				delete(proc, "extends")
			}
		}
		processes[name] = proc
	}
	return nil
}

// finalize fills every field a config may leave out and applies the conventions
// the catalog is built on.
func (c *Config) finalize(stderr io.Writer) error {
	if c.GOOS == "" {
		c.GOOS = runtime.GOOS
	}
	if c.GOARCH == "" {
		c.GOARCH = runtime.GOARCH
	}
	if c.BinDir == "" {
		c.BinDir = filepath.Join("_output", "platforms", c.GOOS, c.GOARCH)
	}
	if !filepath.IsAbs(c.BinDir) {
		c.BinDir = filepath.Join(c.repoRoot, c.BinDir)
	}
	if c.ConfigDir == "" {
		c.ConfigDir = filepath.Join("~", ".onex")
	}
	c.ConfigDir = expandHome(c.ConfigDir, homeDir())
	if c.FallbackConfigDir == "" {
		c.FallbackConfigDir = "configs"
	}
	if !filepath.IsAbs(c.FallbackConfigDir) {
		c.FallbackConfigDir = filepath.Join(c.repoRoot, c.FallbackConfigDir)
	}
	if c.LogDir == "" {
		// Literal /tmp, not os.TempDir(): on macOS the latter is $TMPDIR,
		// a per-user /var/folders path. The logs the shell script wrote — and
		// that the forwarding shim still produces callers expecting — live in
		// /tmp/onex-logs, and a default that pointed somewhere else would look
		// like "this service has no log" right after a service wrote one.
		c.LogDir = "/tmp/onex-logs"
	}
	c.LogDir = expandHome(c.LogDir, homeDir())

	c.Timeouts = withTimeoutDefaults(c.Timeouts)
	// The shell and the log length are conventions too, and they are filled in
	// here rather than defaulted at the point of use so that a catalog which is
	// printed says what the run will do. A `shell_command: ""` in that document
	// reads as "no shell", and the truth is /bin/sh.
	if c.Shell.Command == "" {
		c.Shell.Command = defaultShellCommand
	}
	if c.Shell.Argument == "" {
		c.Shell.Argument = defaultShellArgument
	}
	if c.LogLength <= 0 {
		c.LogLength = DefaultLogLength
	}

	if c.Build.Dir == "" {
		c.Build.Dir = c.repoRoot
	} else if !filepath.IsAbs(c.Build.Dir) {
		c.Build.Dir = filepath.Join(c.repoRoot, c.Build.Dir)
	}
	if c.Build.Command == "" {
		c.Build.Command = "make {targets}"
	}
	if c.Build.Target == "" {
		c.Build.Target = "build.{goos}_{goarch}.{bin}"
	}

	if len(c.Processes) == 0 {
		return fmt.Errorf("%w: no processes listed", ErrBadCatalog)
	}

	for name, p := range c.Processes {
		if p == nil {
			// A process named with a null body is the ordinary way to say "and
			// this one, with everything defaulted" — `agent:` and nothing else.
			p = &Process{}
			c.Processes[name] = p
		}
	}
	// A catalog may carry keys for whoever reads it next, and it may not carry
	// a misspelling: both go through the same list, and only the first kind stays.
	for _, unknown := range c.DropUnknownKeys() {
		warnf(stderr, "catalog: unknown field %s (ignored)", unknown)
	}
	// Replicas first: a replica is an ordinary process that happens to be one of
	// several, and everything below sees it that way. The expansion sets
	// `{{.replica}}` before anything renders, so a command line may say which
	// copy it is.
	if err := c.expandReplicas(); err != nil {
		return err
	}
	for name, p := range c.Processes {
		// Templates before conventions, so that a value a template supplied is
		// treated like any other value a catalog wrote.
		if err := c.renderProcess(name, p); err != nil {
			return err
		}
		applyConventions(name, p)
	}
	if len(c.StartOrder) == 0 {
		c.StartOrder = nil
	}
	if len(c.StopOrder) == 0 {
		c.StopOrder = nil
	}
	if err := c.Validate(); err != nil {
		return err
	}
	// Disabled processes go after validation rather than before it, so that
	// validation can still name them: "agent depends on migrate, which is
	// disabled" is a message somebody can act on, and "agent depends on unknown
	// process migrate" is not.
	c.pruneDisabled()
	return nil
}

// pruneDisabled drops the processes a catalog turned off.
//
// The declaration order drops them too: an order is a list of names to start,
// and a name with no process behind it would be a row nothing could fill.
func (c *Config) pruneDisabled() {
	var order []string
	for _, name := range c.order {
		if p := c.Processes[name]; p != nil && p.Disabled {
			delete(c.Processes, name)
			continue
		}
		order = append(order, name)
	}
	c.order = order
	for name, p := range c.Processes {
		if p != nil && p.Disabled {
			// A process the order never named, because it came from a layer the
			// order does not cover.
			delete(c.Processes, name)
		}
	}
}

// applyConventions supplies what a process may leave out. These are the same
// rules written at the top of default.yaml, and they live here rather than
// being spelled out twelve times in that file for the same reason the file
// itself gives: two copies of the same fact drift.
func applyConventions(name string, p *Process) {
	if p.Bin == "" {
		p.Bin = fmt.Sprintf(defaultBinPattern, name)
	}
	if p.Port == "" {
		p.Port = defaultPortKey
	}
	if p.Restart == "" {
		p.Restart = RestartNo
	}
	if p.LivenessAction == "" {
		p.LivenessAction = LivenessRestart
	}
	if p.Shutdown.Signal == "" {
		p.Shutdown.Signal = "SIGTERM"
	}
	if p.Replicas <= 0 {
		p.Replicas = 1
	}
	if p.BackoffFactor <= 0 {
		p.BackoffFactor = defaultBackoffFactor
	}
	if p.BackoffCapSeconds <= 0 {
		p.BackoffCapSeconds = defaultBackoffCap
	}
	// A process that listens and says nothing else is ready when its health
	// endpoint answers — that is what every OneX apiserver serves, and the rule
	// the old schema wrote at the top of default.yaml.
	if p.ReadinessProbe == nil && p.ReadyLogLine == "" && p.Port != "" && p.Port != PortNone {
		p.ReadinessProbe = &Probe{HTTPGet: &HTTPGetProbe{Path: defaultHealthPath}}
	}
	withProbeDefaults(p.ReadinessProbe)
	withProbeDefaults(p.LivenessProbe)
}
