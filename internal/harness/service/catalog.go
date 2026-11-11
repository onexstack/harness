// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

// Package service owns the local OneX backend services: which ones exist, how
// they are built and where their binaries land, which port each declares, and
// how to start, stop and inspect them.
//
// It is the domain half of `harness compose`. It deliberately imports neither
// cobra nor the CLI's options, so the lifecycle can be exercised without a
// command line and the command layer holds only wiring.
//
// # The catalog
//
// A catalog says which processes this checkout runs and what makes each one
// different from the conventions. Its shape is `processes:`, a map from name to
// an optional body — `agent:` with nothing under it means "and this one, with
// everything defaulted". The type is in schema.go, the reading of it in
// schema_load.go, and the rules that constrain it in schema_validate.go.
package service

import (
	"bytes"
	_ "embed"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/onexstack/onexstack/pkg/ptr"
)

// defaultYAML is the built-in catalog. It is the single source of the defaults
// so there is never a Go constant table and a YAML file saying the same thing.
//
//go:embed default.yaml
var defaultYAML []byte

// CatalogFile is the baseline a repo may check in. The leading dot is not
// decoration: the harness CLI's viper loads a file named `harness.yaml` from the
// working directory, and this name must never be picked up by that reader.
const CatalogFile = ".harness.yaml"

// HomeConfigFile is the machine-local config, relative to $HOME. Under the
// `service:` key it may overlay the catalog; the rest of the file belongs to
// other parts of the CLI.
const HomeConfigFile = ".harness/harness.yaml"

// ServiceKey is the top-level key this package reads out of the home config.
const ServiceKey = "service"

// Timeouts mirrors the old script's ONEX_* variables one-for-one, in seconds,
// so the two implementations can be compared without conversion.
type Timeouts struct {
	Term         int `yaml:"term"`
	JobTerm      int `yaml:"job_term"`
	Kill         int `yaml:"kill"`
	JobLeaseWait int `yaml:"job_lease_wait"`
	Health       int `yaml:"health"`
	JobHealth    int `yaml:"job_health"`
}

// BuildSpec describes how a service's binary is produced. Command is split on
// whitespace after {targets} is substituted, so any build tool works; the
// default is one `make` invocation for the whole selection (a second invocation
// would stamp the second half of the services with a different version — the
// Makefile reads the clock once per run).
type BuildSpec struct {
	Dir     string `yaml:"dir"`
	Command string `yaml:"command"`
	Target  string `yaml:"target"`
}

// Config is the resolved catalog plus the paths derived from it.
type Config struct {
	Version           int    `yaml:"version"`
	Repo              string `yaml:"repo"`
	BinDir            string `yaml:"bin_dir"`
	ConfigDir         string `yaml:"config_dir"`
	FallbackConfigDir string `yaml:"fallback_config_dir"`
	LogDir            string `yaml:"log_dir"`
	GOOS              string `yaml:"goos"`
	GOARCH            string `yaml:"goarch"`

	Build    BuildSpec `yaml:"build"`
	Timeouts Timeouts  `yaml:"timeouts"`
	// Shell is how a command string becomes an argv. See ShellArgv.
	Shell ShellSpec `yaml:"shell"`
	// Vars are template variables every process may use. A process's own Vars
	// win over these.
	Vars map[string]string `yaml:"vars"`

	// Environment is injected into every process. It is the project-level half
	// of the environment stack; a process's own Env and EnvFile go on top of it.
	Environment map[string]string `yaml:"environment"`
	EnvFile     []string          `yaml:"env_file"`
	// EnvCmds are commands whose output becomes the value of a variable:
	// `env_cmds: {GIT_SHA: "git rev-parse --short HEAD"}`. They run once per
	// start, into the project's half of the environment. See env_cmds.go for why
	// they are off unless the caller asks for them.
	EnvCmds map[string]string `yaml:"env_cmds"`
	// DisableEnvExpansion turns off ${VAR} expansion. It is read on the raw map
	// (see schema_load.go), because expansion happens over the merged layers and
	// not over this struct; the field is here so that the key is one this
	// decoder recognises rather than one it reports as unknown.
	DisableEnvExpansion bool `yaml:"disable_env_expansion"`

	// LogLength is how many lines of a process's output a reader keeps in
	// memory. It bounds the supervisor's ring buffers and the TUI's panes; the
	// file on disk is unbounded and is the one that matters for forensics.
	LogLength int `yaml:"log_length"`

	// OrderedShutdown stops processes in reverse dependency order rather than
	// all at once.
	//
	// It is a pointer because a bool's zero value is false and this one means
	// true: a dependent should not be alive while the thing it depends on is
	// going away, so ordering is what a catalog gets by not saying anything.
	// Use ShutdownInOrder rather than reading this.
	OrderedShutdown *bool `yaml:"ordered_shutdown"`

	// Processes is the catalog. The order they are declared in is the order they
	// start in, which is why the loader reads it from the YAML node rather than
	// from this map — see schema_load.go.
	Processes map[string]*Process `yaml:"processes"`
	// Templates are reusable process fragments, applied by `extends`.
	Templates map[string]*Process `yaml:"templates"`

	// StartOrder and StopOrder override the declaration order when a checkout
	// needs an order that is not its declaration order.
	StartOrder []string `yaml:"start_order"`
	StopOrder  []string `yaml:"stop_order"`

	// Extensions are the `x-` keys a catalog may carry for something that reads
	// it and is not this program: an editor, a generator, a person's notes.
	//
	// They are not free-form: checkExtensions warns about and drops anything
	// without the prefix. That is what keeps them from becoming a hiding place
	// for a misspelling — the warning a typo like `proceses:` produces is one of
	// the few things standing between a catalog and a service that silently does
	// nothing.
	Extensions map[string]any `yaml:",inline"`

	// repoRoot is the absolute, symlink-free checkout root the paths above are
	// derived from. Kept separate from Repo so a config that leaves Repo empty
	// still records where it was found.
	repoRoot string

	// sourcePath is the file the repo layer was read from, for a caller that has
	// to say where a value came from.
	sourcePath string

	// stderr is where non-fatal catalog warnings go (a missing port key, a
	// layer still in the old schema). Carried on the config because the lookups
	// that warn happen long after Load returns.
	stderr io.Writer

	// order is the declaration order of Processes, as read from the YAML.
	order []string

	// replicas maps a base name to the names it was expanded into. It is what
	// keeps the base name addressable after the expansion, which is the
	// difference between `replicas:` being a detail of the catalog and being a
	// thing every command has to know about.
	replicas map[string][]string

	// envCmdValues is what this run's env_cmds printed. It is filled by the
	// caller that decided to run them (see RunEnvCmds), so that a config which
	// merely got loaded — a `compose ls`, a `compose config` — never runs a command.
	envCmdValues map[string]string

	// scale is --scale, which overrides a process's replica count for this run.
	// It is consumed by expandReplicas and kept so that a message about a
	// replicated process can say where the number came from.
	scale map[string]int
}

// LoadOptions controls where the catalog is read from. Every field has a
// development default, so the zero value is usable.
type LoadOptions struct {
	// Repo is the onex checkout root as the caller already resolved it: the value
	// of --namespace, or ONEX_REPO_ROOT, or a `repo:` key. It stays a path even
	// though the flag that carries it now names a namespace, because everything
	// under here is paths and the naming step is the flag's business
	// (see locateRepo).
	Repo     string
	Explicit string // --service-config: an explicit catalog file, highest priority
	HomeDir  string // default: os.UserHomeDir()
	WorkDir  string // default: os.Getwd(); used only for repo auto-detection
	Stderr   io.Writer
	// Scale overrides how many replicas a process has, for this run only.
	//
	// It is here rather than applied afterwards because the replica count is
	// spent while the catalog is read: `replicas: 3` becomes three processes
	// before anything else looks at the catalog, and an override that arrived
	// later would have to undo that. Nothing is written: the catalog on disk
	// keeps its own number, and the next run without --scale runs it.
	Scale map[string]int
}

// resolveRepo finds the onex checkout root: the flag, then the environment, then
// a `repo:` key in either config file, then a walk up from the working directory
// looking for markers, and finally a named error. A wrong guess here would point
// every path at the wrong checkout, so no guess is made.
//
// The first four are all one value as far as naming goes, so all four go through
// locateRepo: a name is a name, a path is a path, wherever it was written.
func resolveRepo(o LoadOptions, home, explicit map[string]any) (string, error) {
	for _, cand := range []string{
		o.Repo,
		os.Getenv("ONEX_REPO_ROOT"),
		stringField(home, "repo"),
		stringField(explicit, "repo"),
	} {
		if cand != "" {
			return locateRepo(cand, o.WorkDir, o.HomeDir, o.Stderr), nil
		}
	}
	if found := walkUpForRepo(o.WorkDir); found != "" {
		return found, nil
	}
	return "", fmt.Errorf("%w: pass --namespace <onex checkout> or set ONEX_REPO_ROOT", ErrNoRepo)
}

// locateRepo turns one --namespace value into a path.
//
// A value written as a path is a path: absolute, rooted at ~, or carrying a
// separator (`./onex`, `../beta`). Anything else is a bare word, and a bare word
// is the name of a registered namespace.
//
// The rule is the flag's own sentence, read the way kubectl reads a name: a bare
// word is a name until it is written as a path. The label has to resolve because
// it is what the ambiguity error recommends — "-a said 'agent' is in onex and
// harness, use --namespace onex" is only useful if `--namespace onex` works — and
// someone who does not know which checkout holds a service certainly does not
// know its path either.
//
// # Why the path does not win
//
// This used to try the value as a path first and only then as a name, and that
// made `-n onex` mean whatever directory happened to be called `onex` under the
// working directory. Run from manifests/charts inside the onex checkout — where a
// Helm chart is called `onex` — and the namespace `onex` resolved to the chart:
// the build directory defaults to the checkout root, so `make` ran in a directory
// with no Makefile and died on a target it had never heard of. The chart directory
// holds no .harness.yaml either, so the services came from the built-in defaults
// and not one line of the output said the checkout was the wrong one.
//
// A bare word that names no namespace is still taken as a path, so a typo reports
// itself later, next to the checkout that was read ("no binary there — ... covers
// 12 services" is a much better error than "unknown namespace" for a typo in a
// path).
//
// Relative values resolve against workDir, which is the working directory the
// caller resolved and the same one walkUpForRepo climbs from: one directory, one
// answer.
func locateRepo(value, workDir, home string, stderr io.Writer) string {
	expanded := expandHome(value, home)
	if looksLikePath(expanded) {
		return absFrom(expanded, workDir)
	}

	reg, err := LoadRegistry(home)
	if err != nil {
		// Not fatal here, and not quiet either: an unreadable registry is why a
		// name would stop resolving, and the path below may still be right.
		warnf(stderr, "%v; %q is being read as a path", err, value)
		return absFrom(expanded, workDir)
	}
	ns, ok := reg.Lookup(value)
	if !ok {
		return absFrom(expanded, workDir)
	}
	// A same-named directory under the working directory is the one case where "a
	// bare word is a name" is worth saying out loud: that directory is what the
	// value would have meant under the old rule, and the two are not the same
	// place. The answer does not change — a bare word is a name — but a user who
	// watched `-n onex` resolve to a chart once should be told, not left to work
	// out which of the two answered.
	if local := absFrom(expanded, workDir); dirExists(local) && !ns.SamePath(local) {
		warnf(stderr, "--namespace %s is the registered namespace %s; the directory %s is a different one — pass ./%s to name that directory",
			value, ns.Path, local, value)
	}
	return ns.Path
}

// looksLikePath reports whether a value was written as a path rather than as a
// name. `.` and `..` are paths, `onex` is a name.
func looksLikePath(v string) bool {
	return v != "" && (filepath.IsAbs(v) || strings.HasPrefix(v, "~") || strings.ContainsAny(v, "/\\"))
}

// absFrom makes p absolute against workDir, the directory a relative value is
// relative to. An empty workDir leaves it to the process's own working directory,
// which is what absPathOrSelf already falls back to.
func absFrom(p, workDir string) string {
	if filepath.IsAbs(p) || workDir == "" {
		return absPathOrSelf(p)
	}
	return absPathOrSelf(filepath.Join(workDir, p))
}

// repoMarkers are the files whose presence identifies the checkout. They are
// checked in, so a machine that has only ever run the CLI still resolves the
// same root as the machine that built it.
var repoMarkers = []string{
	filepath.Join("scripts", "restart-onex.sh"),
	CatalogFile,
}

// hasCheckoutMarkers reports whether dir itself is a checkout root, by the same
// evidence walkUpForRepo accepts while climbing.
//
// It is a question about one directory rather than about a search, because it has
// a second caller: the registry (see Register) accepts a root only when there is
// a checkout in it, so a directory that merely shares a name with one — the Helm
// chart called `onex` — never becomes a namespace that -a would later run.
func hasCheckoutMarkers(dir string) bool {
	for _, m := range repoMarkers {
		if fileExists(filepath.Join(dir, m)) {
			return true
		}
	}
	// A go.mod naming the module is the other unambiguous marker.
	b, err := os.ReadFile(filepath.Join(dir, "go.mod"))
	return err == nil && bytes.Contains(b, []byte("module github.com/feizaonet/onex"))
}

// walkUpForRepo climbs from dir towards / looking for a marker, stopping at the
// home directory so a stray .harness.yaml in ~ is not mistaken for the checkout.
func walkUpForRepo(dir string) string {
	if dir == "" {
		return ""
	}
	dir, err := filepath.Abs(dir)
	if err != nil {
		return ""
	}
	home, _ := os.UserHomeDir()
	for {
		if hasCheckoutMarkers(dir) {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir || dir == home {
			return ""
		}
		dir = parent
	}
}

// envLayer maps the old script's ONEX_* variables onto the config shape, so the
// forwarding shim and any existing automation keep working unchanged.
func envLayer() map[string]any {
	env := os.Getenv
	out := map[string]any{}
	set := func(key, val string) {
		if val != "" {
			out[key] = val
		}
	}
	set("bin_dir", env("ONEX_BIN_DIR"))
	set("config_dir", env("ONEX_CONFIG_DIR"))
	set("log_dir", env("ONEX_LOG_DIR"))
	set("goos", env("GOOS"))
	set("goarch", env("GOARCH"))

	timeouts := map[string]any{}
	timeout := func(key, name string) {
		// Parsed to an int here: the value travels as a YAML scalar and the
		// target field is an int, and a quoted "7" would fail to decode rather
		// than be coerced. An unparseable value is left alone, so a typo falls
		// back to the configured default instead of failing the command.
		if v := env(name); v != "" {
			if n, err := strconv.Atoi(v); err == nil {
				timeouts[key] = n
			}
		}
	}
	timeout("term", "ONEX_TERM_TIMEOUT")
	timeout("job_term", "ONEX_JOB_TERM_TIMEOUT")
	timeout("kill", "ONEX_KILL_TIMEOUT")
	timeout("job_lease_wait", "ONEX_JOB_LEASE_WAIT")
	timeout("health", "ONEX_HEALTH_TIMEOUT")
	timeout("job_health", "ONEX_JOB_HEALTH_TIMEOUT")
	if len(timeouts) > 0 {
		out["timeouts"] = timeouts
	}
	return out
}

// Readiness probe kinds that predate the probe types, kept as words because the
// schema-1 reader has to recognise them.
const (
	HealthHTTP = "http"
	HealthPort = "port"
)

// Names returns the processes in catalog order.
//
// A Config assembled by hand rather than loaded has no declaration order to
// report, so its names come back sorted: an order nobody chose is better
// spelled deterministically than spelled by Go's map iteration.
func (c *Config) Names() []string {
	if len(c.order) > 0 {
		return append([]string(nil), c.order...)
	}
	names := make([]string, 0, len(c.Processes))
	for n := range c.Processes {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}

// ShutdownInOrder reports whether the project stops one process at a time, in
// reverse dependency order.
func (c *Config) ShutdownInOrder() bool {
	return ptr.FromOr(c.OrderedShutdown, true)
}

// Has reports whether name names something this catalog runs. A replicated
// process is known by its base name as well as by each of its replicas: the
// base name is what a person typed before there were replicas, and what the
// catalog says.
func (c *Config) Has(name string) bool {
	if _, ok := c.Processes[name]; ok {
		return true
	}
	return len(c.replicas[name]) > 0
}

// Process returns the resolved entry for name.
func (c *Config) Process(name string) *Process { return c.Processes[name] }

// RepoRoot is the absolute checkout root the catalog was resolved against.
func (c *Config) RepoRoot() string { return c.repoRoot }

// SourcePath is the file this catalog's own layer was read from. It is empty for
// a catalog assembled in memory, and points at the explicit --service-config
// file when one was given.
func (c *Config) SourcePath() string { return c.sourcePath }

// Narrow returns a catalog holding only the named processes, in the order they
// were named.
//
// The entries are shared rather than copied, which is safe because nothing
// writes to a resolved process, and the fields that are this value's own — the
// map, the declaration order, the replica index — are rebuilt. Templates and
// the start/stop orders are dropped: they describe how to arrive at what is
// already here.
func (c *Config) Narrow(names []string) (*Config, error) {
	out := ptr.Clone(c)
	out.Processes = make(map[string]*Process, len(names))
	order := make([]string, 0, len(names))
	for _, name := range names {
		group := c.ReplicasOf(name)
		if len(group) == 0 {
			return nil, fmt.Errorf("%w: unknown service %q (known: %s)",
				ErrBadCatalog, name, c.knownNames())
		}
		for _, rep := range group {
			if _, ok := out.Processes[rep]; ok {
				continue
			}
			out.Processes[rep] = c.Process(rep)
			order = append(order, rep)
		}
	}
	out.Templates = nil
	out.StartOrder, out.StopOrder = nil, nil
	out.order = order
	return out, nil
}

// Resolve turns a user-supplied name list into the services to act on. An empty
// list means every service; an unknown name is an error naming the known ones
// rather than a silent no-op.
//
// "all" is not special here, and that is deliberate: it used to be a second
// spelling of "every service", one letter away from -a/--all, which means every
// *namespace*. Two commands that differ by a flag being about twice as
// destructive is the kind of pair that must not share a word. So "all" is now
// just an unknown name, and the command layer says what it meant to anyone who
// types it.
func (c *Config) Resolve(names []string) ([]string, error) {
	if len(names) == 0 {
		return c.Names(), nil
	}
	var out []string
	seen := map[string]bool{}
	for _, n := range names {
		group := c.ReplicasOf(n)
		if len(group) == 0 {
			return nil, fmt.Errorf("%w: unknown service %q (known: %s)",
				ErrBadCatalog, n, c.knownNames())
		}
		// A base name stands for everything it was expanded into: `compose start db`
		// meant the database before there were replicas and still does, and one
		// of three copies is not what anybody asking for the database wants.
		for _, name := range group {
			if !seen[name] {
				seen[name] = true
				out = append(out, name)
			}
		}
	}
	return out, nil
}

// StartNames orders sel for starting: the configured start order first, with
// jobserver last, then anything the order did not mention.
func (c *Config) StartNames(sel []string) []string { return c.ordered(sel, c.StartOrder, true) }

// StopNames orders sel for stopping: jobserver first, so its lease window opens
// as early as possible and closes while the rest of the stop is still running.
func (c *Config) StopNames(sel []string) []string { return c.ordered(sel, c.StopOrder, false) }

// ordered filters an order down to the selection. An explicit order is taken as
// given — writing one is a statement about the order — while the default is the
// declaration order with jobserver moved to one end.
func (c *Config) ordered(sel []string, explicit []string, jobLast bool) []string {
	in := map[string]bool{}
	for _, s := range sel {
		in[s] = true
	}

	order := explicit
	if len(order) == 0 {
		order = c.Names()
		if jobLast {
			order = moveToEnd(order, Jobserver)
		} else {
			order = moveToFront(order, Jobserver)
		}
	}

	var out []string
	used := map[string]bool{}
	for _, n := range order {
		if in[n] && !used[n] {
			used[n] = true
			out = append(out, n)
		}
	}
	// Anything selected but not in the order keeps its declared position.
	for _, n := range c.Names() {
		if in[n] && !used[n] {
			used[n] = true
			out = append(out, n)
		}
	}
	return out
}

func moveToEnd(order []string, name string) []string {
	out := make([]string, 0, len(order))
	found := false
	for _, n := range order {
		if n == name {
			found = true
			continue
		}
		out = append(out, n)
	}
	if found {
		out = append(out, name)
	}
	return out
}

func moveToFront(order []string, name string) []string {
	out := make([]string, 0, len(order))
	found := false
	for _, n := range order {
		if n == name {
			found = true
			continue
		}
		out = append(out, n)
	}
	if found {
		out = append([]string{name}, out...)
	}
	return out
}

// Jobserver is the one service whose lease makes start and stop order
// observable.
const Jobserver = "jobserver"

// BinPath is the absolute path of a service's executable.
func (c *Config) BinPath(name string) string {
	return filepath.Join(c.BinDir, c.Process(name).Bin)
}

// Short names a path the way a message should: relative to the checkout when it
// lives there, ~-relative when it is under the home directory, and as it is
// otherwise.
//
// It exists because the prefix is the same on every line of a run and says
// nothing: twelve lines beginning with the same 80 characters is how a real
// problem ("no binary") hides behind a wall of text. The checkout itself is
// named once, in the summary.
func (c *Config) Short(path string) string {
	if path == "" {
		return path
	}
	if c.repoRoot != "" {
		if rel, err := filepath.Rel(c.repoRoot, path); err == nil && !strings.HasPrefix(rel, "..") {
			return rel
		}
	}
	if home, err := os.UserHomeDir(); err == nil && strings.HasPrefix(path, home+string(filepath.Separator)) {
		return "~" + strings.TrimPrefix(path, home)
	}
	return path
}

// ConfigPath is the config file the service will be told to read: the machine's
// own copy when it exists (it is what a running process reads, and what holds
// the port), the committed one otherwise. A process may pin it with `config:`.
func (c *Config) ConfigPath(name string) string {
	if p := c.Process(name).Config; p == ConfigNone {
		// The process said it takes no config file. There is no path to resolve,
		// and returning the convention's would name a file it never reads.
		return ""
	} else if p != "" {
		return expandHome(p, homeDir())
	}
	bin := c.Process(name).Bin
	local := filepath.Join(c.ConfigDir, bin+".yaml")
	if fileExists(local) {
		return local
	}
	return filepath.Join(c.FallbackConfigDir, bin+".yaml")
}

// WorkingDir is where a process runs.
//
// The user's home directory, not the checkout, and that is load-bearing: the
// services resolve their own configuration relative to where they are run, and
// running one from a checkout makes it read the checkout's committed configs
// instead of the machine's live ones. A process that names its own directory
// gets that instead — it is how a service whose data lives somewhere specific
// says so.
//
// It is one function rather than a rule each launcher remembers, because the
// supervisor, the one-shot start and `exec` all have to agree: the same catalog
// has to mean the same directory whichever one of them ran.
func WorkingDir(p *Process) string {
	if p != nil && p.WorkingDir != "" {
		return p.WorkingDir
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "."
	}
	return home
}

// Describe is what the catalog says a service is, in one sentence. A process
// that says nothing describes itself as nothing, which is the honest answer:
// inventing one from the name would be a fact this program made up.
func (c *Config) Describe(name string) string {
	if p := c.Process(name); p != nil {
		return p.Description
	}
	return ""
}

// LogPath is where a process's output goes.
//
// It takes the namespace as an argument rather than reading it from somewhere,
// because the namespace is not a property of the catalog: it is which checkout
// this is, and a config that recorded it would be wrong on every other machine
// that cloned the repository. Having one function for the path is what keeps
// the one-shot verbs and the supervisor from each remembering the same three
// segments and disagreeing on the third.
//
// A process may name its own location instead, which is the exception and not
// the rule: log_dir and the namespace are how logs from several services are
// found without reading the catalog, and a process that leaves is one a person
// has to remember. It is honoured because the alternative is a setting that
// looks like it works, and the common case — the eleven built-in services —
// says nothing and keeps the default.
func (c *Config) LogPath(namespace, name string) string {
	if p := c.Process(name); p != nil && p.LogLocation != "" {
		return c.resolvePath(p.LogLocation)
	}
	return filepath.Join(c.LogDir, namespace, name+".log")
}

// resolvePath turns a catalog's path into an absolute one: relative paths are
// relative to the checkout, as every other path in a catalog is.
func (c *Config) resolvePath(path string) string {
	path = expandHome(path, homeDir())
	if filepath.IsAbs(path) {
		return path
	}
	return filepath.Join(c.repoRoot, path)
}

// defaultShellCommand and defaultShellArgument are what a catalog that says
// nothing about its shell gets.
//
// /bin/sh rather than bash: it is on every system this runs on, and a catalog
// that needs bash's own syntax is one that should say so.
const (
	defaultShellCommand  = "/bin/sh"
	defaultShellArgument = "-c"
)

// ShellArgv is the argv prefix that turns a command string into a command:
// the shell, and the flag that says the next argument is the command.
func (c *Config) ShellArgv() []string {
	shell := c.Shell.Command
	if shell == "" {
		shell = defaultShellCommand
	}
	flag := c.Shell.Argument
	if flag == "" {
		flag = defaultShellArgument
	}
	return []string{shell, flag}
}

// LaunchArgs returns the executable and arguments a process is started with.
//
// The default is the one the whole system already assumes: the built binary,
// with `--config <its own config file>` in front of whatever the catalog adds.
//
// A process that sets `command` gives up that injection and hands its command
// line to the shell instead, because a command that says what to run has also
// said how. Its `args` are then text appended to that line rather than argv
// entries the binary receives — which is the difference between the two forms
// and the reason `command` is for services that are not this binary.
func (c *Config) LaunchArgs(name string) (string, []string) {
	p := c.Process(name)
	if p.Command != "" {
		line := c.expand(name, p.Command)
		if len(p.Args) > 0 {
			line += " " + strings.Join(p.Args, " ")
		}
		return c.ShellArgv()[0], append(c.ShellArgv()[1:], line)
	}
	bin := c.BinPath(name)
	cfgPath := c.ConfigPath(name)
	if cfgPath == "" {
		// A process with no config file gets its arguments as they are: there is
		// no `--config` to put in front of them.
		return bin, append([]string{}, p.Args...)
	}
	argv := []string{"--config", cfgPath}
	return bin, append(argv, p.Args...)
}

// expand substitutes the placeholders a catalog may write in `command`.
//
// The set is closed and small, and none of them can do anything: there is no
// way to read a file, run a program or reach the environment. That matters
// because this text comes from a file in a checkout, which is a thing somebody
// clones and runs — the substitutions are a way to spell a path, and nothing
// more.
func (c *Config) expand(name, s string) string {
	if !strings.ContainsRune(s, '{') {
		return s
	}
	return strings.NewReplacer(
		"{name}", name,
		"{bin}", c.Process(name).Bin,
		"{bin_path}", c.BinPath(name),
		"{config_path}", c.ConfigPath(name),
		"{bin_dir}", c.BinDir,
		"{goos}", c.GOOS,
		"{goarch}", c.GOARCH,
	).Replace(s)
}

// BuildTarget renders the make target for one service.
func (c *Config) BuildTarget(name string) string {
	return strings.NewReplacer(
		"{goos}", c.GOOS,
		"{goarch}", c.GOARCH,
		"{bin}", c.Process(name).Bin,
		"{svc}", name,
	).Replace(c.Build.Target)
}

// BuildCommand renders the build invocation for a set of services. Every target
// goes into one command so the whole selection shares a single version stamp.
func (c *Config) BuildCommand(names []string) (dir string, argv []string) {
	targets := make([]string, 0, len(names))
	for _, n := range names {
		targets = append(targets, c.BuildTarget(n))
	}
	line := strings.ReplaceAll(c.Build.Command, "{targets}", strings.Join(targets, " "))
	return c.Build.Dir, strings.Fields(line)
}

// TermTimeout returns the SIGTERM patience for a service, in seconds.
//
// It answers for a name the catalog does not hold, because these are tuning
// numbers with a sensible answer for any service and asking about one that is
// not there is a question a reader should get an answer to rather than a panic.
func (c *Config) TermTimeout(name string) int {
	if p := c.Process(name); p != nil && p.Shutdown.TimeoutSeconds > 0 {
		return p.Shutdown.TimeoutSeconds
	}
	if name == Jobserver {
		return c.Timeouts.JobTerm
	}
	return c.Timeouts.Term
}

// HealthTimeout returns the readiness budget for a service, in seconds.
func (c *Config) HealthTimeout(name string) int {
	if name == Jobserver {
		return c.Timeouts.JobHealth
	}
	return c.Timeouts.Health
}

// LeaseWait returns how long to wait for jobserver's public.locks lease to
// expire after it had to be SIGKILLed.
func (c *Config) LeaseWait(name string) int {
	if p := c.Process(name); p != nil && p.Lease != nil && p.Lease.WaitSeconds > 0 {
		return p.Lease.WaitSeconds
	}
	return c.Timeouts.JobLeaseWait
}
