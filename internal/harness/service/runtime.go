// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package service

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"time"

	"code.feizaonet.com/ai/harness/internal/harness/store"
)

// Actions, as named on the command line and recorded in the event log.
const (
	ActionBuild   = "build"
	ActionStart   = "start"
	ActionStop    = "stop"
	ActionRestart = "restart"
	ActionList    = "list"
	ActionLogs    = "logs"
)

// Process and port states, reported separately rather than folded into one
// value: "the process is alive" and "the port is ours" are independent facts,
// and a single enum has to invent a combination for every pair of them.
const (
	ProcAlive   = "alive"
	ProcDead    = "dead"
	ProcUnknown = "unknown"

	PortOurs    = "ours"
	PortForeign = "foreign"
	PortFree    = "free"
	PortUnknown = "unknown"

	// Binary age: is the running process older than the code it came from?
	// Every value is lower case, and "?" rather than a guess.
	//
	// It is a -o json field and not a table column: Update, below, is the same
	// fact said as the question the reader has, and the table shows one of
	// them. "other" is the reason to keep it in the payload — it is the one
	// case Update alone flattens.
	BinAgeOK      = "ok"
	BinAgeStale   = "stale"
	BinAgeOther   = "other"
	BinAgeUnknown = "?"

	// Update is the same fact said as a question the reader has: would
	// starting this service now pick up something newer?
	UpdateYes     = "yes"
	UpdateNo      = "no"
	UpdateUnknown = "?"
)

// States are the one-word values Result.Summary takes. They are a closed set
// with exported names because the table colours them: a literal spelled
// differently at the printing end would not fail to compile, it would just
// silently lose its colour.
//
// See summarize for what each one means.
const (
	StateRunning   = "running"
	StateUnmanaged = "unmanaged"
	StateForeign   = "foreign"
	StateCrashed   = "crashed"
	StateStopped   = "stopped"
	StateNoBin     = "nobin"
	// StateNoPort is a service whose port could not be read out of its config,
	// so the number beside it is the built-in table's default rather than
	// anything this service was configured with. It sits with nobin and not
	// above it: both mean "nothing is running, and something has to be fixed
	// before anything can be".
	StateNoPort = "noport"
	// StatePlanned and StateFailed come from the write verbs rather than from
	// summarize: a dry run and a refusal are outcomes of start/stop, and the
	// table shows them in the same column.
	StatePlanned = "planned"
	StateFailed  = "failed"
	// StateSkipped is a service that was never started because what it declared
	// it depends on never became ready. It is not failed: nothing was wrong
	// with it, and the difference matters to whoever is reading the column —
	// one is a service to look at, the other is a service to start first.
	StateSkipped = "skipped"
)

// Causes are the machine-readable reasons a Result failed. A command that has
// twelve identical failures is a command that should say the fix once, and
// these are what make "twelve identical" a fact rather than a guess at the
// wording of Detail.
const (
	CauseNoBinary  = "no-binary"
	CauseNoConfig  = "no-config"
	CausePortHeld  = "port-held"
	CauseUnhealthy = "unhealthy"
	CauseLaunch    = "launch"
	CauseBuild     = "build"
	// CauseNamespaceUnavailable is a namespace a run under -a could not read: a
	// checkout that moved or was deleted, or a catalog that no longer parses.
	// It is a cause and not a warning because the run was asked to cover that
	// namespace, and a run that could not must not report success.
	CauseNamespaceUnavailable = "namespace-unavailable"
	// CauseDependency is a service that was not started because something it
	// depends on did not arrive.
	CauseDependency = "dependency"
)

// Result is one service's outcome. It is what -o json emits, so the fields are
// the raw observations and Summary is the derived convenience value the table
// shows.
type Result struct {
	Service string `json:"service"`
	Action  string `json:"action"`
	Summary string `json:"summary"`

	Process string `json:"process"`
	PortS   string `json:"port_state"`
	BinAge  string `json:"bin_age"`
	// Update is BinAge as the actionable question — see updateFor.
	Update string `json:"update"`
	// Managed distinguishes a process this command launched (and can stop as a
	// group) from one it merely found serving on the port. It is separate from
	// Process because "alive" and "ours to control" are different questions.
	Managed bool `json:"managed"`

	// Namespace is the registered label of the namespace this result came from.
	// It is stamped by the command layer rather than by the Runtime: the Runtime
	// acts in a namespace without needing to know what it is called, and the
	// label is a thing only the registry (and so the command layer) holds.
	Namespace string `json:"namespace,omitempty"`

	// PortSource says where Port came from: PortSourceConfig when it was read
	// out of the service's own config file, PortSourceDefault when it is the
	// built-in table's number standing in for a config that has none,
	// PortSourceUnknown when there is neither. It is a field and not a word in
	// SUMMARY because a caller that acts on a port — a script, a model — has to
	// be able to tell the two apart, and the number cannot say which it is.
	PortSource PortSource `json:"port_source,omitempty"`

	Port      int    `json:"port,omitempty"`
	PID       int    `json:"pid,omitempty"`
	Bin       string `json:"bin,omitempty"`
	StartedAt int64  `json:"started_at,omitempty"`
	Detail    string `json:"detail,omitempty"`
	Failed    bool   `json:"failed,omitempty"`

	// Description is what the catalog says this service is, for a reader who is
	// looking at eleven rows and does not know which is which. It comes from the
	// catalog rather than from the machine, so it is the one column here that is
	// the same everywhere this catalog is checked out.
	Description string `json:"description,omitempty"`
	// Restarts is how many times a supervisor has restarted this service since
	// it last stayed up. It stays zero unless one is running, because it is the
	// one fact here that no row on disk records.
	Restarts int `json:"restarts,omitempty"`
	// Supervised says this answer came from a running supervisor rather than
	// from the state rows.
	//
	// It is worth a field because the two answers look alike and mean different
	// things: a row says what the last command did, and a supervisor says what
	// is true now — including that a service is between incarnations, which no
	// row can express. A reader that needs to know which it is holding,
	// including a model deciding whether to act, should not have to infer it
	// from the wording of DETAIL.
	Supervised bool `json:"supervised,omitempty"`
	// Cause is the machine-readable reason a failure failed. It is what lets a
	// caller count the failures by cause and print the fix once, instead of
	// once per service.
	Cause string `json:"cause,omitempty"`

	// hadHandle records that a stored row named a process. It is what tells
	// "we started it and it is gone" (crashed) from "we stopped it" (stopped);
	// it stays unexported because it is an input to the summary, not an output.
	hadHandle bool
}

// StateStore is the slice of the local database this package needs. It is an
// interface so the lifecycle can be tested against a fake, and so a machine
// whose database could not be opened still runs (with a nil store) rather than
// refusing to start a service over a cache.
//
// Nothing here names a namespace, and that is the point: the store a Runtime is
// handed is already scoped to one (store.Store.ForCheckout), so the lifecycle
// reads and writes its own namespace's rows without having to remember which
// one it is in. store.Store deliberately does not implement this interface — a
// caller holding the unscoped handle does not compile.
type StateStore interface {
	GetLocalService(name string) (*store.LocalService, error)
	ListLocalServices() (map[string]*store.LocalService, error)
	PutLocalService(*store.LocalService) error
	AppendServiceEvent(*store.ServiceEvent) error
	ListServiceEvents(name string, limit int) ([]store.ServiceEvent, error)
}

// Lease answers what this machine remembers about a service having been stopped
// by force, across every namespace.
//
// It is a separate, deliberately unscoped question because the consequence it
// records is the machine's and not a namespace's: ox-jobserver's public.locks
// lease lives in a shared backend, so a forced stop in one checkout is a reason
// for a start in another to wait. Asked of the namespace-scoped store it would
// read a row nobody wrote and skip the wait — after which the replacement comes
// up answering /healthz while holding nothing (onex docs/fix.md #143).
type Lease interface {
	LastForcedStop(name string) (forced bool, stoppedAt int64)
}

// Paint renders one word for the terminal. The command layer supplies it,
// because the awkward split is the right one: this package knows what happened,
// the command knows how it should look.
type Paint func(word, text string) string

// Runtime carries out the lifecycle. It owns no policy of its own — every
// decision (which services, in what order, how long to wait) came from the
// catalog or the command line.
type Runtime struct {
	cfg        *Config
	store      StateStore
	lease      Lease
	supervisor Supervisor
	out        io.Writer // progress; nil when the caller wants only the final payload
	errOut     io.Writer
	buildOut   io.Writer // a build's own output, as it happens; nil means buffer it
	dryRun     bool
	// force lifts stop's ownership test: see stopPortHolders.
	force bool
	// allowEnvCmds is the caller having said it wants the commands a catalog
	// declares in `env_cmds` run. False means the variables they would have set
	// are missing, and the run says so.
	allowEnvCmds bool
	paint        Paint
	// namespace is the label of the namespace this Runtime acts in. It reaches
	// the log path (one directory per namespace) and, when the caller asked for
	// one, the prefix of every progress line.
	namespace string
	// width is the service column, set by fit from the selection being acted
	// on so that every line of a run lines up with every other.
	width int
	// nsWidth is the namespace column. Zero means the column is not shown,
	// which is what a single-namespace run wants: its output stays
	// byte-identical to what it was before `-a` existed.
	nsWidth int

	selfPID       int
	selfAncestors map[int]bool
}

// Options configures a Runtime.
type Options struct {
	Config *Config
	Store  StateStore
	// Lease is where a forced jobserver stop is remembered. Nil falls back to
	// the scoped store's own row, which is right for a single-namespace run and
	// for tests; a caller that can span namespaces should always supply it.
	Lease Lease
	// Supervisor, when set, is a running `compose up` this Runtime consults before
	// it decides anything from the rows on disk. Nil is the ordinary case: no
	// supervisor is running, and everything is answered from the machine's own
	// state.
	Supervisor Supervisor
	Out        io.Writer
	ErrOut     io.Writer
	// BuildOut is where a build's own output — the compiler's, not this
	// package's — goes as it is written, for a caller with a screen: minutes of
	// nothing is what a reader cannot tell from a build that has hung. Nil keeps
	// it to the failure tail, which is what a caller piping a command's output
	// wants; setting it also means the tail is not printed twice.
	BuildOut io.Writer
	DryRun   bool
	// Force makes stop take its port back from whatever holds it, instead of
	// only from a process running this service's own binary. It never extends
	// to harness itself or to this process's ancestors.
	Force bool
	// Quiet suppresses progress output so a caller emitting a machine payload
	// (-o json) gets nothing else on stdout.
	Quiet bool
	// AllowEnvCmds runs the commands a catalog declares in `env_cmds`. See
	// RunEnvCmds for why they are off unless a caller asks.
	AllowEnvCmds bool
	// Paint colours a status word. Nil leaves every line plain, which is what
	// a non-terminal writer wants anyway.
	Paint Paint

	// Namespace is the label of the namespace this Runtime acts in. It names
	// the log directory, so it must be set on every run that starts a service.
	// A command that only reads paths (init's preview) may leave it empty.
	Namespace string
	// NamespaceWidth and ServiceWidth are the widths the caller measured across
	// every namespace in one run, so that lines from different namespaces line
	// up with each other instead of each block having its own layout.
	//
	// NamespaceWidth > 0 is also what asks for the namespace column at all: one
	// namespace needs no label on every line, and it is the common case.
	// ServiceWidth == 0 means "measure it from this Runtime's own selection".
	NamespaceWidth int
	ServiceWidth   int

	// Sole says this run covers one namespace and no other. It is what makes a
	// log left at the pre-namespace path readable without having to attribute
	// it, there being nobody else it could have come from. See
	// Runtime.readLogPath.
	Sole bool
}

// NewRuntime builds a Runtime from resolved options.
func NewRuntime(o Options) *Runtime {
	r := &Runtime{
		cfg:        o.Config,
		store:      o.Store,
		lease:      o.Lease,
		supervisor: o.Supervisor,
		out:        o.Out,
		errOut:     o.ErrOut,
		buildOut:   o.BuildOut,
		dryRun:     o.DryRun,
		force:      o.Force,
		paint:      o.Paint,

		allowEnvCmds: o.AllowEnvCmds,
		namespace:    o.Namespace,
		width:        o.ServiceWidth,
		nsWidth:      o.NamespaceWidth,
	}
	if o.Quiet {
		r.out = nil
	}
	if r.errOut == nil {
		r.errOut = os.Stderr
	}
	r.selfPID = os.Getpid()
	r.selfAncestors = map[int]bool{}
	for _, pid := range Ancestors(r.selfPID) {
		r.selfAncestors[pid] = true
	}
	return r
}

// Config exposes the resolved catalog (the command layer needs paths for the
// log subcommand and the service list for help).
func (r *Runtime) Config() *Config { return r.cfg }

func (r *Runtime) errf(format string, args ...any) {
	fmt.Fprintf(r.errOut, format+"\n", args...)
}

func (r *Runtime) getRow(name string) (*store.LocalService, error) {
	if r.store == nil {
		return nil, store.ErrNotFound
	}
	row, err := r.store.GetLocalService(name)
	if errors.Is(err, store.ErrNotFound) {
		return nil, nil
	}
	return row, err
}

func (r *Runtime) record(name, action, result string, pid int, detail string, started time.Time) {
	if r.store == nil {
		return
	}
	_ = r.store.AppendServiceEvent(&store.ServiceEvent{
		Name:       name,
		Action:     action,
		Result:     result,
		Pid:        pid,
		Detail:     detail,
		DurationMS: time.Since(started).Milliseconds(),
	})
}

func handleOf(row *store.LocalService) Handle {
	return Handle{Pid: row.Pid, Pgid: row.Pgid, StartTimeMS: row.ProcStartMS, BinPath: row.BinPath}
}

// rowIsOurs reports whether a stored row describes this namespace's service.
//
// The ownership question it was written for is now settled by the store's key:
// the handle a Runtime holds is scoped to one namespace (store.ForCheckout), so
// a row it can see is a row its namespace wrote. What is left is the second
// invariant — the row says it is ours, and its binary says otherwise — which
// means the database was edited by hand, or a bin_dir moved under a row that
// was written before it. Either way, not ours to act on.
//
// A row with no bin_path fails this too: rows predating the column have nothing
// to match, and the port-based path — which is scoped by binary path and so
// correct regardless — decides instead.
func (r *Runtime) rowIsOurs(name string, row *store.LocalService) bool {
	return row != nil && row.BinPath != "" && sameFile(row.BinPath, r.cfg.BinPath(name))
}

// logPath is where a service's stdout and stderr are redirected.
//
// # Why it is namespaced
//
// It used to be <log_dir>/<name>.log, which is a path two namespaces share.
// Two checkouts that both run something called "agent" then write one file —
// and because launch truncates it (process_unix.go), starting one wipes the
// other's live log. Worse, jobserver's readiness gate reads that file for a
// line ("Successfully started watch server"), so a leftover line from the other
// namespace's jobserver is read as proof that ours took its lease, and a
// spinning process is reported started.
//
// The namespace's directory is its registered label, so it is a name a person
// can read and type. Two namespaces cannot share a label: the registry
// disambiguates at registration (see registry.go).
func (r *Runtime) logPath(name string) string {
	return r.cfg.LogPath(r.namespace, name)
}

// ---------------------------------------------------------------------------
// output

// report is one service's outcome, in the parts a line of output is made of.
// The verbs fill it in where the facts are known and print it once, rather than
// printing the story as it happens: a service that has been taken down and put
// back up is one line, not two, and restart needs both halves anyway.
type report struct {
	// result is the same outcome for -o json, the event log and the exit code.
	result Result
	// planned marks a dry run: nothing was done, and reason says what would be.
	planned bool
	// reason is why the action failed, in a reader's words.
	reason string
	// skip says why a start left the service as it was.
	skip string
	// stopped describes each process this command stopped, as
	// "79460 (an ox-jobserver from another checkout)".
	stopped []string
	// oldPid was serving before this action, newPid after. Zero means there was
	// nobody there, or nobody was launched.
	oldPid, newPid int
	// replaced is the pid a start had to displace to launch newPid.
	replaced int
	// notes are the lines that did not fit on the service's own line.
	notes []string
}

// render turns a report into its status word and the sentence after it. Success
// is the quiet case: the word says what happened, and the parenthetical only
// carries what the word cannot.
func (rep report) render() (status, tail string) {
	switch {
	case rep.planned:
		return "planned", ": " + rep.reason
	case rep.reason != "":
		tail = ": " + rep.reason
		if len(rep.stopped) > 0 {
			tail += " (killed pid " + strings.Join(rep.stopped, ", ") + ")"
		}
		return "failed", tail
	case rep.skip != "":
		return "skipped", ": " + rep.skip
	}

	var parts []string
	switch {
	case len(rep.stopped) > 0:
		parts = append(parts, "killed pid "+strings.Join(rep.stopped, ", "))
	case rep.oldPid > 0 && rep.newPid > 0:
		parts = append(parts, fmt.Sprintf("pid %d -> %d", rep.oldPid, rep.newPid))
	case rep.oldPid > 0:
		parts = append(parts, fmt.Sprintf("pid %d", rep.oldPid))
	case rep.newPid > 0 && rep.replaced > 0:
		parts = append(parts, fmt.Sprintf("pid %d, replacing %d", rep.newPid, rep.replaced))
	case rep.newPid > 0:
		parts = append(parts, fmt.Sprintf("pid %d", rep.newPid))
	}

	switch {
	case rep.newPid > 0 && rep.oldPid > 0:
		status = "restarted"
	case rep.newPid > 0:
		status = "started"
	default:
		status = "stopped"
		// A stop of something that was not running is a no-op, and saying so
		// is the difference between "done" and "there was nothing to do".
		if len(parts) == 0 {
			parts = append(parts, "nothing was running")
		}
	}
	if len(parts) > 0 {
		tail = " (" + strings.Join(parts, ", ") + ")"
	}
	return status, tail
}

// fit sets the service column from the selection about to be acted on. It
// leaves a width the caller measured alone: that width was taken across every
// namespace in the run, and replacing it here would make each namespace's block
// line up with itself and nothing else.
func (r *Runtime) fit(names []string) {
	if r.width > 0 {
		return
	}
	for _, n := range names {
		if len(n) > r.width {
			r.width = len(n)
		}
	}
}

// show prints one service's outcome and the lines that belong under it.
func (r *Runtime) show(rep report) {
	status, tail := rep.render()
	r.line(rep.result.Service, rep.result.Port, status, tail)
	for _, n := range rep.notes {
		r.note(n)
	}
}

// nsCell is the namespace column's leading cell: the label on the service's own
// line, blank on its continuation lines. It is empty — and costs nothing — when
// the run covers one namespace, because then every line would repeat the same
// word.
func (r *Runtime) nsCell(blank bool) string {
	if r.nsWidth <= 0 {
		return ""
	}
	label := r.namespace
	if blank {
		label = ""
	}
	return fmt.Sprintf("%-*s  ", r.nsWidth, label)
}

// line is the shape every lifecycle line has: optionally the namespace, the
// service, its port, a status word, and whatever the word cannot carry.
func (r *Runtime) line(name string, port int, status, tail string) {
	if r.out == nil {
		return
	}
	if r.paint != nil {
		status = r.paint(status, status)
	}
	fmt.Fprintf(r.out, "%s%-*s  %-5s  %s%s\n", r.nsCell(false), r.width, name, portCell(port), status, tail)
}

// note is a continuation line: it lines up under the message column of the line
// above it, so a service's caveats stay visibly attached to it.
func (r *Runtime) note(text string) {
	if r.out == nil {
		return
	}
	fmt.Fprintf(r.out, "%s%-*s  %-5s  %s\n", r.nsCell(true), r.width, "", "", text)
}

func (r *Runtime) headline(status, tail string) {
	if r.out == nil {
		return
	}
	if r.paint != nil {
		status = r.paint(status, status)
	}
	fmt.Fprintf(r.out, "%s%s%s\n", r.nsCell(false), status, tail)
}

// portCell is the port column. A service whose port cannot be read still gets a
// row, and "-" is the honest value in it.
func portCell(port int) string {
	if port <= 0 {
		return "-"
	}
	return strconv.Itoa(port)
}

// ---------------------------------------------------------------------------
// helpers

// ---------------------------------------------------------------------------
// helpers
// ---------------------------------------------------------------------------

func writeTail(w io.Writer, path string, n int) {
	if path == "" || n <= 0 {
		return
	}
	_ = TailFile(path, n, w)
}

func writeBufferTail(w io.Writer, buf *bytes.Buffer, n int) {
	lines := strings.Split(strings.TrimRight(buf.String(), "\n"), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	for _, l := range lines {
		fmt.Fprintln(w, l)
	}
}
