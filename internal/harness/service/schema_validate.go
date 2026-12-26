// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package service

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/bmatcuk/doublestar/v4"
)

const (
	// defaultProbePeriod is how often a probe runs when it does not say.
	defaultProbePeriod = 10
	// defaultProbeTimeout bounds one check. It is deliberately shorter than the
	// period, so a slow check cannot make the next one late.
	defaultProbeTimeout = 1
	// defaultProbeSuccessThreshold of 1 means one pass is enough. A service
	// whose readiness flickers between two states would want more.
	defaultProbeSuccessThreshold = 1
	// defaultProbeFailureThreshold of 3 means a probe has to fail repeatedly
	// before it is believed, which is the difference between "unhealthy" and
	// "busy for a moment".
	defaultProbeFailureThreshold = 3
)

// knownSignals are the signals a shutdown may name. The list is closed because
// a typo would otherwise be discovered as a process that would not die.
var knownSignals = map[string]bool{
	"SIGHUP": true, "SIGINT": true, "SIGQUIT": true, "SIGKILL": true,
	"SIGTERM": true, "SIGUSR1": true, "SIGUSR2": true,
}

// Validate reports every way the catalog contradicts itself, all at once.
//
// All at once rather than at the first problem because the alternative is a
// user fixing one line, re-running, and being told about the next one. Each
// message names the process it is about, so the list reads as a to-do.
func (c *Config) Validate() error {
	names := c.Names()
	var errs []error

	for _, name := range names {
		errs = append(errs, c.validateProcess(name, c.Process(name))...)
	}
	if _, err := c.BuildGraph(names); err != nil {
		errs = append(errs, err)
	}
	return errors.Join(errs...)
}

func (c *Config) validateProcess(name string, p *Process) []error {
	if p == nil {
		return nil
	}
	var errs []error
	bad := func(format string, args ...any) {
		errs = append(errs, fmt.Errorf("%w: %s: %s", ErrBadCatalog, name, fmt.Sprintf(format, args...)))
	}

	// An empty value is not a mistake: it means "whatever the convention says",
	// which applyConventions has already filled in for a loaded catalog and
	// which a catalog being validated before it is written has not yet had.
	switch p.Restart {
	case "", RestartNo, RestartAlways, RestartOnFailure, RestartExitOnFailure:
	default:
		bad("restart %q is not one of no, always, on_failure, exit_on_failure", p.Restart)
	}
	switch p.LivenessAction {
	case "", LivenessRestart, LivenessNotify, LivenessStop:
	default:
		bad("liveness_action %q is not one of restart, notify, stop", p.LivenessAction)
	}
	if p.Shutdown.Signal != "" && !knownSignals[strings.ToUpper(p.Shutdown.Signal)] {
		bad("shutdown.signal %q is not a signal this can send", p.Shutdown.Signal)
	}

	// An exit code is a byte on the way out of a process, so a number outside
	// that range is a code nothing can return.
	for _, code := range p.SuccessExitCodes {
		if code < 0 || code > 255 {
			bad("success_exit_codes has %d, which is not an exit code (0-255)", code)
		}
	}

	// Two readiness answers would need a rule for what to do when they
	// disagree, and there is no such rule that is not a preference.
	if p.ReadinessProbe != nil && p.ReadyLogLine != "" {
		bad("readiness_probe and ready_log_line both decide readiness; keep one")
	}
	errs = append(errs, validateProbe(name, "readiness_probe", p.ReadinessProbe)...)
	errs = append(errs, validateProbe(name, "liveness_probe", p.LivenessProbe)...)

	// A replicated process's port, schedule and watch are refused earlier, while
	// the replicas are being expanded — see checkReplicable. They are not here
	// because by the time this runs there are no replicas left to refuse:
	// `replicas: 3` is three processes, each of which is a perfectly ordinary
	// single process.

	if p.Schedule != nil {
		if p.Schedule.Cron != "" && p.Schedule.Interval != "" {
			bad("schedule has both cron and interval; an interval is a cron with one field")
		}
		if p.Schedule.Cron == "" && p.Schedule.Interval == "" {
			bad("schedule needs either cron or interval")
		}
		// Only "forbid" is implemented, and the reason is structural rather
		// than unfinished: a supervised name has one process slot, so there is
		// no second run to allow and no previous one to replace. Accepting the
		// other two would be accepting a word that does nothing.
		switch p.Schedule.Concurrency {
		case "", "forbid":
		case "replace", "allow":
			bad("schedule.concurrency %q is not supported: a scheduled process has one slot, "+
				"so a run that is still going is skipped. Only 'forbid' is implemented", p.Schedule.Concurrency)
		default:
			bad("schedule.concurrency %q is not one of forbid, replace, allow", p.Schedule.Concurrency)
		}
		// "restart when it crashes" and "run on a timer" are two answers to
		// "when does this run".
		if p.Restart == RestartAlways {
			bad("schedule with restart: always: a scheduled process runs on its timer, not on its exit")
		}
		if tz := p.Schedule.Timezone; tz != "" {
			if _, err := time.LoadLocation(tz); err != nil {
				// Refused rather than defaulted: a job that silently ran in the
				// machine's zone instead of the one that was asked for is a job
				// that silently ran at the wrong hour.
				bad("schedule.timezone %q is not a zone this machine knows", tz)
			}
			if p.Schedule.Interval != "" {
				bad("schedule.timezone applies to cron, and an interval has no zone")
			}
		}
	}
	if p.Watch != nil {
		if len(p.Watch.Paths) == 0 {
			bad("watch has no files to watch")
		}
		for _, pattern := range append(append([]string{}, p.Watch.Paths...), p.Watch.Ignore...) {
			// `**` is supported — see the watcher — and so is anything else
			// doublestar reads. What is checked is that the pattern is a pattern
			// at all: one that cannot be parsed matches nothing, and a watch that
			// never fires is a file that changes with nothing happening.
			if !doublestar.ValidatePattern(pattern) {
				bad("watch pattern %q is not a valid pattern", pattern)
			}
		}
		if p.Watch.DebounceSeconds < 0 {
			bad("watch debounce_seconds is negative")
		}
	}

	for dep := range p.DependsOn {
		if dep == name {
			bad("depends_on itself")
			continue
		}
		other := c.Process(dep)
		if other == nil {
			bad("depends_on unknown process %q (known: %s)", dep, strings.Join(c.Names(), " "))
			continue
		}
		// A disabled process is dropped before anything runs, so waiting on one
		// would wait forever. Said here rather than discovered as a hang.
		if other.Disabled {
			bad("depends_on %q, which is disabled", dep)
		}
	}
	return errs
}

func validateProbe(name, which string, p *Probe) []error {
	if p == nil {
		return nil
	}
	switch p.Kind() {
	case ProbeExec:
		// harness:ignore code-quality-r04: whitespace-only exec command is invalid
		if strings.TrimSpace(p.Exec.Command) == "" {
			return []error{fmt.Errorf("%w: %s: %s.exec needs a command", ErrBadCatalog, name, which)}
		}
	case ProbeHTTPGet:
		if p.HTTPGet.Path == "" && p.HTTPGet.Port == 0 {
			return []error{fmt.Errorf("%w: %s: %s.http_get needs a path or a port", ErrBadCatalog, name, which)}
		}
	case ProbeTCP:
	default:
		return []error{fmt.Errorf("%w: %s: %s has no check; use exec, http_get or tcp",
			ErrBadCatalog, name, which)}
	}
	if p.SuccessThreshold < 0 || p.FailureThreshold < 0 ||
		p.PeriodSeconds < 0 || p.TimeoutSeconds < 0 || p.InitialDelaySeconds < 0 {
		return []error{fmt.Errorf("%w: %s: %s has a negative setting", ErrBadCatalog, name, which)}
	}
	return nil
}

// withProbeDefaults fills in the timing a probe leaves out. It runs as part of
// applying conventions, so that everything downstream — the supervisor, the
// API, a message about a failure — sees a probe that is fully specified.
func withProbeDefaults(p *Probe) {
	if p == nil {
		return
	}
	if p.PeriodSeconds <= 0 {
		p.PeriodSeconds = defaultProbePeriod
	}
	if p.TimeoutSeconds <= 0 {
		p.TimeoutSeconds = defaultProbeTimeout
	}
	if p.SuccessThreshold <= 0 {
		p.SuccessThreshold = defaultProbeSuccessThreshold
	}
	if p.FailureThreshold <= 0 {
		p.FailureThreshold = defaultProbeFailureThreshold
	}
}

// Groups returns the union of every process's group labels, sorted.
//
// It is what `--groups` completes against, and what a message about an unknown
// group can list.
func (c *Config) Groups() []string {
	seen := map[string]bool{}
	for _, p := range c.Processes {
		for _, g := range p.Group {
			seen[g] = true
		}
	}
	out := make([]string, 0, len(seen))
	for g := range seen {
		out = append(out, g)
	}
	sort.Strings(out)
	return out
}

// InGroups reports whether a process is a member of any of the given groups. An
// empty filter matches everything, which is what makes `--groups` absent and
// `--groups` empty mean the same thing.
func (c *Config) InGroups(name string, groups []string) bool {
	if len(groups) == 0 {
		return true
	}
	p := c.Process(name)
	if p == nil {
		return false
	}
	want := make(map[string]bool, len(groups))
	for _, g := range groups {
		want[g] = true
	}
	for _, g := range p.Group {
		if want[g] {
			return true
		}
	}
	return false
}
