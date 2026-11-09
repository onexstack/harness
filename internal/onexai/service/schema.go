// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package service

import (
	"maps"

	"github.com/onexstack/onexstack/pkg/ptr"
)

// Version is the catalog schema this package writes, and the highest it will
// read. A file declaring more than this is refused rather than half-understood:
// a newer file may mean something by a key this build would silently drop.
const Version = 2

// PortNone is what a process that does not listen says, in `port:`.
//
// Without it there would be no way to tell a process that has no port from one
// that merely left the key out, and the difference matters: the convention
// supplies a port key and a readiness probe to anything that listens, so a
// one-shot process that said nothing would be handed a URL to be ready at.
const PortNone = "none"

// ConfigNone is what a process that takes no config file says, in `config:`.
//
// It is for the kube-apiserver-style services, which are configured entirely by
// flags: the standard form of a launch is `<bin> --config <file> <args>`, and
// that would hand them an argument they do not accept, against a file that does
// not exist. `none` rather than leaving the key out, because an unset `config:`
// already means "resolve it from the conventions" — a different statement.
const ConfigNone = "none"

// Readiness condition kinds, as written in `depends_on.<name>.condition`.
//
// The set is closed and small on purpose. Each one is a question that can be
// answered by watching a process, so each can be waited for; a condition that
// needed anything more (ordering between two dependents, say) would have to be
// answered by something other than the process and does not belong here.
const (
	// CondStarted waits only for the process to have been launched. It is the
	// default because it is the only one that neither requires a health signal
	// nor assumes the dependency is a server.
	CondStarted = "process_started"
	// CondCompleted waits for the process to exit, successfully or not.
	CondCompleted = "process_completed"
	// CondCompletedSuccessfully waits for the process to exit with a success
	// code. It is what a one-shot dependency (a migration) needs.
	CondCompletedSuccessfully = "process_completed_successfully"
	// CondHealthy waits for the process to be running *and* ready.
	CondHealthy = "process_healthy"
	// CondLogReady waits for a line to appear in the process's log. It exists
	// because some services are ready before their health endpoint is honest —
	// ox-jobserver serves a static /healthz from a goroutine started before it
	// takes its lock lease, so the log line is the first moment it is really up.
	CondLogReady = "process_log_ready"
)

// Probe kinds, as written under `readiness_probe` / `liveness_probe`.
const (
	// ProbeExec runs a command and treats exit code 0 as a pass.
	ProbeExec = "exec"
	// ProbeHTTPGet is satisfied by an HTTP status.
	ProbeHTTPGet = "http_get"
	// ProbeTCP is satisfied by a listener. It is the whole of the readiness of a
	// service that exposes no health endpoint at all.
	ProbeTCP = "tcp"
)

// Restart policies.
const (
	// RestartNo never restarts a process that exits.
	RestartNo = "no"
	// RestartAlways restarts on any exit, including a clean one.
	RestartAlways = "always"
	// RestartOnFailure restarts only on a non-success exit code.
	RestartOnFailure = "on_failure"
	// RestartExitOnFailure restarts like RestartOnFailure and additionally ends
	// the whole project when the restart budget is exhausted.
	RestartExitOnFailure = "exit_on_failure"
)

// What to do when a liveness probe fails.
const (
	// LivenessRestart restarts the process. It is the default, because a
	// supervisor exists precisely so that nobody has to be watching.
	LivenessRestart = "restart"
	// LivenessNotify records the failure and does nothing else.
	LivenessNotify = "notify"
	// LivenessStop marks the process Stopped and leaves it down.
	LivenessStop = "stop"
)

// ShellSpec is how a command string becomes an argv.
//
// # Why a shell is configurable at all
//
// Every command this package runs from a string — a process's `command`, its
// `shutdown.command`, an `exec` probe — goes through a shell, because that is
// what a catalog writing `foo --bar | grep baz` means. Which shell is then a
// property of the machine, not of the catalog: a checkout that assumes bash and
// a machine whose /bin/sh is a minimal shell disagree about `[[` and about
// arrays, and the disagreement shows up as a service that will not start.
type ShellSpec struct {
	// Command is the shell itself. Default /bin/sh.
	Command string `yaml:"shell_command"`
	// Argument is what tells it the next argument is a command. Default -c.
	Argument string `yaml:"shell_argument"`
}

// ExecProbe runs a command.
type ExecProbe struct {
	Command    string `yaml:"command"`
	WorkingDir string `yaml:"working_dir"`
}

// HTTPGetProbe asks a URL for a status code.
//
// Host and Scheme have defaults rather than being required, because every
// probe this package performs is against a service on this machine: `http`,
// `127.0.0.1`. Port defaults to the process's own resolved port, which is the
// only port it could sensibly be.
type HTTPGetProbe struct {
	Host       string `yaml:"host"`
	Scheme     string `yaml:"scheme"`
	Path       string `yaml:"path"`
	Port       int    `yaml:"port"`
	StatusCode int    `yaml:"status_code"`
}

// TCPProbe is satisfied by a listener.
type TCPProbe struct {
	Host string `yaml:"host"`
	Port int    `yaml:"port"`
}

// Probe is one liveness or readiness check, with the timing that governs it.
//
// Exactly one of the three kinds is set. A probe with none of them is a
// configuration error, not a probe that always passes: a check that cannot fail
// is worse than no check, because it looks like one.
type Probe struct {
	Exec    *ExecProbe    `yaml:"exec"`
	HTTPGet *HTTPGetProbe `yaml:"http_get"`
	TCP     *TCPProbe     `yaml:"tcp"`

	// InitialDelaySeconds holds the first check off until the process has had a
	// chance to start. Without it a probe can kill a service for being slow.
	InitialDelaySeconds int `yaml:"initial_delay_seconds"`
	// PeriodSeconds is the gap between checks.
	PeriodSeconds int `yaml:"period_seconds"`
	// TimeoutSeconds bounds one check.
	TimeoutSeconds int `yaml:"timeout_seconds"`
	// SuccessThreshold is how many consecutive passes mean "healthy". The
	// default of 1 makes a single pass enough.
	SuccessThreshold int `yaml:"success_threshold"`
	// FailureThreshold is how many consecutive failures mean "unhealthy".
	FailureThreshold int `yaml:"failure_threshold"`
}

// Kind names the check this probe performs, for messages.
func (p *Probe) Kind() string {
	switch {
	case p == nil:
		return ""
	case p.Exec != nil:
		return ProbeExec
	case p.HTTPGet != nil:
		return ProbeHTTPGet
	case p.TCP != nil:
		return ProbeTCP
	default:
		return ""
	}
}

// ShutdownSpec is how a process is asked to stop before it is killed.
type ShutdownSpec struct {
	// Command runs once before the signal. A service that has a graceful quiesce
	// step nobody can reach with a signal uses this.
	Command string `yaml:"command"`
	// Signal is sent to the whole process group. Default SIGTERM.
	Signal string `yaml:"signal"`
	// TimeoutSeconds is how long to wait after the signal before SIGKILL.
	// Zero falls back to the global timeouts.
	TimeoutSeconds int `yaml:"timeout_seconds"`
}

// ScheduleSpec runs a process on a timer instead of on `up`.
//
// Cron and Interval are alternatives: an interval is a cron with one field, and
// accepting both at once would make the question "which wins" a thing a reader
// has to know.
type ScheduleSpec struct {
	Cron     string `yaml:"cron"`
	Interval string `yaml:"interval"`
	// Concurrency is what to do when the previous run is still going: forbid
	// (the default) skips this tick, replace kills the previous run first, allow
	// runs them side by side.
	Concurrency string `yaml:"concurrency"`
	// RunOnStart runs the process once as soon as the supervisor starts, rather
	// than waiting for the first tick of the timer. It is what a scheduled job
	// wants when "and also when the machine comes up" is the point.
	RunOnStart bool `yaml:"run_on_start"`
	// Timezone is the zone the cron expression is read in, e.g. "Asia/Shanghai".
	// Empty means the machine's. It applies to cron and not to an interval: an
	// interval is a duration, and a duration has no zone.
	Timezone string `yaml:"timezone"`
}

// WatchSpec restarts a process when files it cares about change.
type WatchSpec struct {
	Paths  []string `yaml:"watch"`
	Ignore []string `yaml:"ignore"`
	// Restart says whether to act on a change or only report it. It is a pointer
	// because "absent" means yes and false means no.
	Restart *bool `yaml:"restart"`
	// Cascade restarts everything that depends on the process too. It is a
	// pointer for the same reason Restart is, and it means yes: a dependent left
	// talking to a service that has been replaced is the inconsistency a watch
	// exists to avoid.
	Cascade *bool `yaml:"cascade"`
	// DebounceSeconds is how long a change has to stop changing before it counts.
	// An editor saving a file is several events in a row, and a build writes a
	// tree of them; the delay is what turns both into one restart. Zero means the
	// default.
	DebounceSeconds float64 `yaml:"debounce_seconds"`
	// DisableDefaultExcludes watches directories and file names that are never
	// anybody's source — .git, node_modules, *.log — as well. It exists for the
	// rare tree that keeps something it cares about in one of them.
	DisableDefaultExcludes bool `yaml:"disable_default_excludes"`
}

// LeaseSpec describes a lock a service must wait out before it can start.
//
// It exists because ox-jobserver's own health endpoint cannot tell a working
// jobserver from one that is spinning: it serves /healthz from a goroutine
// started before the lease is taken. So the lease is the real gate, and waiting
// is the only way to honour it.
type LeaseSpec struct {
	// Key names the lock. It is recorded so that a lease and its wait are
	// described in one place.
	Key string `yaml:"key"`
	// WaitSeconds is how long the lease may still be held by a process we had to
	// SIGKILL. Zero falls back to the global timeouts.
	WaitSeconds int `yaml:"wait_seconds"`
}

// DependsOn is one dependency edge.
type DependsOn struct {
	// Condition is one of the Cond* kinds. Empty means CondStarted.
	Condition string `yaml:"condition"`
}

// Process is one entry of the catalog: a service's process, after conventions
// have been applied.
type Process struct {
	// Bin is the executable's name — the cmd/ directory name in the onex repo.
	Bin string `yaml:"bin"`
	// Command overrides the executable entirely, with {bin_path} and the other
	// placeholders available. Bin still names the file for the build and for the
	// staleness check, so a process that sets Command usually sets Bin too.
	Command string `yaml:"command"`
	// Port is a dotted path into the process's own config file, e.g.
	// "mesh.http-addr" or the root-level "listen". A plain integer is taken as
	// the port itself.
	Port string `yaml:"port"`
	// PortFallback is used when the port cannot be read out of the config file.
	// It must never stop us from *stopping* an already-running process, so a
	// service whose config is missing still has to be stoppable.
	PortFallback int `yaml:"port_fallback"`
	// Config pins the config file, overriding the ConfigPath convention.
	Config string `yaml:"config"`
	// Args are appended to the standard `--config <path>` invocation.
	Args []string `yaml:"args"`
	// WorkingDir is the process's directory. Empty means the user's home, not
	// the checkout: see Launch for why that is load-bearing.
	WorkingDir string `yaml:"working_dir"`

	Env     map[string]string `yaml:"env"`
	EnvFile []string          `yaml:"env_file"`

	// Group labels the process for runtime grouping (`--groups`). It is not the
	// namespace: a namespace is a checkout, and it scopes the state rows.
	Group []string `yaml:"group"`

	// Vars are the process's own template variables, over the project's. See
	// schema_template.go for what may be templated and what the sandbox is.
	Vars map[string]string `yaml:"vars"`

	// DisableCommandTemplate turns off rendering `command` and nothing else,
	// which is what the field says: a command line is where a catalog's own
	// shell syntax collides with a template's braces.
	DisableCommandTemplate bool `yaml:"is_template_disabled"`

	// Description is a sentence for a reader. It reaches a board, `list -o
	// wide` and the API, and changes nothing about the run.
	Description string `yaml:"description"`

	// LogLocation is where this process's output goes, relative to the checkout
	// or absolute. Empty means the catalog's log_dir and the service's name,
	// which is what every service here uses.
	LogLocation string `yaml:"log_location"`
	// TruncateLog empties what the supervisor remembers of this process's
	// output each time it starts it. The file on disk is untouched: a restart is
	// where the interesting output begins, and a board that kept showing the
	// previous attempt's lines would be showing the wrong run.
	//
	// It forgets what has been remembered, which is not the same as erasing the
	// past: the output reaches memory through a follower that polls the file, so
	// a line written by the previous attempt that the follower had not yet read
	// arrives after the truncation like any other. A process that lives longer
	// than a poll interval does not have that gap.
	TruncateLog bool `yaml:"truncate_log"`
	// DisableAnsiColors strips escape sequences out of this process's output
	// before anything in memory shows it. The file keeps them, because a file is
	// the record; a service whose output is a wall of colour codes is the reason
	// this exists, and the terminal reading the file can render them.
	DisableAnsiColors bool `yaml:"disable_ansi_colors"`

	DependsOn map[string]*DependsOn `yaml:"depends_on"`

	ReadinessProbe *Probe `yaml:"readiness_probe"`
	LivenessProbe  *Probe `yaml:"liveness_probe"`
	// LivenessAction is what a failed liveness probe does. Empty means
	// LivenessRestart.
	LivenessAction string `yaml:"liveness_action"`
	// ReadyLogLine is an alternative readiness signal for a service whose health
	// endpoint is not honest yet. It and ReadinessProbe are mutually exclusive:
	// two readiness answers would need a rule for disagreeing.
	ReadyLogLine string `yaml:"ready_log_line"`

	Restart string `yaml:"restart"`
	// SuccessExitCodes are exit codes that count as having worked, besides
	// zero. A service that uses a non-zero code to mean "nothing to do" needs
	// them, or it is restarted for succeeding.
	SuccessExitCodes []int `yaml:"success_exit_codes"`

	// MaxRestarts bounds *consecutive* failures; a process that stays up long
	// enough resets the count. Zero means unbounded.
	MaxRestarts       int     `yaml:"max_restarts"`
	BackoffSeconds    float64 `yaml:"backoff_seconds"`
	BackoffFactor     float64 `yaml:"backoff_factor"`
	BackoffCapSeconds float64 `yaml:"backoff_cap_seconds"`

	// ExitOnEnd and ExitOnSkipped end the whole project rather than just this
	// process. They exist for one-shot processes whose failure makes everything
	// else pointless.
	ExitOnEnd     bool `yaml:"exit_on_end"`
	ExitOnSkipped bool `yaml:"exit_on_skipped"`

	Shutdown ShutdownSpec `yaml:"shutdown"`
	Lease    *LeaseSpec   `yaml:"lease"`

	// Replicas runs several copies. It is mutually exclusive with Port: N
	// replicas sharing one config file would race for one port, so a replicated
	// process has to pick its own through the {replica} placeholder.
	Replicas int `yaml:"replicas"`
	// Disabled keeps a process out of a run without deleting its entry.
	Disabled bool `yaml:"disabled"`

	Schedule *ScheduleSpec `yaml:"schedule"`
	Watch    *WatchSpec    `yaml:"watch"`

	// Extensions are this process's own `x-` keys. See Config.Extensions for
	// what they are for and why anything else is dropped with a warning.
	Extensions map[string]any `yaml:",inline"`

	// Extends names a template in the `templates:` block. It is applied within
	// one layer, before layers are merged, so that a later layer overriding one
	// field does not discard the fields the template supplied.
	//
	// Nothing here reads this field, and that is not an oversight: extends is
	// resolved on the raw map (see applyExtends), which needs to know which keys
	// a process actually wrote — a question a decoded struct cannot answer. The
	// field's job is to be the one this decoder recognises, so that `extends:` is
	// a key it knows rather than one it reports as unknown.
	Extends string `yaml:"extends"`
}

// Succeeded reports whether an exit code counts as this process having worked:
// zero, or any code the catalog named.
func (p *Process) Succeeded(code int) bool {
	if code == 0 {
		return true
	}
	for _, c := range p.SuccessExitCodes {
		if c == code {
			return true
		}
	}
	return false
}

// Clone returns a deep copy, so that applying a template or a convention to one
// process cannot reach another that shares a map or slice with it.
func (p *Process) Clone() *Process {
	if p == nil {
		return nil
	}
	out := ptr.Clone(p)
	out.Args = append([]string(nil), p.Args...)
	out.EnvFile = append([]string(nil), p.EnvFile...)
	out.SuccessExitCodes = append([]int(nil), p.SuccessExitCodes...)
	out.Group = append([]string(nil), p.Group...)
	if p.Env != nil {
		out.Env = make(map[string]string, len(p.Env))
		for k, v := range p.Env {
			out.Env[k] = v
		}
	}
	if p.DependsOn != nil {
		out.DependsOn = make(map[string]*DependsOn, len(p.DependsOn))
		for k, v := range p.DependsOn {
			out.DependsOn[k] = ptr.Clone(v)
		}
	}
	out.ReadinessProbe = ptr.Clone(p.ReadinessProbe)
	out.LivenessProbe = ptr.Clone(p.LivenessProbe)
	out.Lease = ptr.Clone(p.Lease)
	out.Schedule = ptr.Clone(p.Schedule)
	if p.Watch != nil {
		watch := ptr.Clone(p.Watch)
		watch.Paths = append([]string(nil), p.Watch.Paths...)
		watch.Ignore = append([]string(nil), p.Watch.Ignore...)
		out.Watch = watch
	}
	if p.Extensions != nil {
		out.Extensions = make(map[string]any, len(p.Extensions))
		maps.Copy(out.Extensions, p.Extensions)
	}
	if p.Vars != nil {
		out.Vars = make(map[string]string, len(p.Vars))
		maps.Copy(out.Vars, p.Vars)
	}
	return out
}
