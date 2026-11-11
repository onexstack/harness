// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package compose

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	cmdutil "code.feizaonet.com/ai/harness/internal/harness/cmd/util"
	svc "code.feizaonet.com/ai/harness/internal/harness/service"
	"code.feizaonet.com/ai/harness/internal/harness/service/api"
)

const pauseLong = `Stop services from being scheduled, without taking them down.

It is SIGSTOP, and the difference from "stop" is the whole point: a stopped
service is gone and has to come back up, while a paused one resumes exactly where
it was — same process, same port, same open files, same half-finished work.
Pausing is for putting something aside for a minute, not for shutting it down.

While a service is paused nothing supervises it: its health checks are not
evaluated and its watched files are not looked at. They have to be, or the
supervisor would restart it for failing checks it cannot answer while stopped,
which is the pause undone by the thing asking for it.

A paused service still holds its port and still appears in the list. Stopping or
restarting it works, and unpauses on the way.

This is a command to a running supervisor: a service nobody is supervising has
no paused state, because nobody would be holding it. Use "stop" for those.

See "harness compose unpause" for the other half.`

const pauseExample = `  # Put one aside for a moment
  harness compose pause agent

  # A whole group of them
  harness compose pause --groups core

  # Back again
  harness compose unpause agent`

const unpauseLong = `Let paused services run again.

It is SIGCONT to what "pause" stopped, and it is not a start: a service that was
paused resumes where it was, and one that was never paused is left alone rather
than being started or restarted.

See "harness compose pause" for what a pause does and does not do.`

const unpauseExample = `  # One of them
  harness compose unpause agent

  # Everything that is paused in this checkout
  harness compose unpause`

func newCmdPause(o *Options) *cobra.Command {
	return controlVerb(controlVerbSpec{
		use:     "pause [service...]",
		short:   "Stop services from being scheduled, without taking them down",
		long:    pauseLong,
		example: pauseExample,
		title:   "Pause OneX services",
		o:       o,
		verb:    "pause",
		call:    func(c *api.Client, name string) error { return c.Pause(name) },
		did:     "paused",
	})
}

func newCmdUnpause(o *Options) *cobra.Command {
	return controlVerb(controlVerbSpec{
		use:     "unpause [service...]",
		short:   "Let paused services run again",
		long:    unpauseLong,
		example: unpauseExample,
		title:   "Unpause OneX services",
		o:       o,
		verb:    "unpause",
		call:    func(c *api.Client, name string) error { return c.Unpause(name) },
		did:     "unpaused",
	})
}

// controlVerbSpec is what the verbs that talk to a supervisor have in common.
//
// They are the same shape — resolve the services, find the supervisor, ask it
// about each one, print what happened — and the differences are four words. A
// second copy of that shape is a second place for the "no supervisor" message to
// be got wrong.
type controlVerbSpec struct {
	use, short, long, example, title string
	o                                *Options
	verb                             string
	call                             func(c *api.Client, name string) error
	// did is the past tense for the one-line report.
	did string
}

func controlVerb(spec controlVerbSpec) *cobra.Command {
	o := spec.o
	cmd := &cobra.Command{
		Use:          spec.use,
		Short:        spec.short,
		Long:         spec.long,
		Example:      spec.example,
		Args:         cobra.ArbitraryArgs,
		SilenceUsage: true,
		Annotations:  verbAnnotations(spec.title),
		RunE: func(cmd *cobra.Command, args []string) error {
			o.Services = args
			return runControl(cmd, o, spec)
		},
	}
	addServiceConfigFlag(cmd, o)
	addGroupsFlag(cmd, o)
	return cmd
}

// runControl asks a running supervisor to do one thing per service.
//
// One verb per service rather than a batch: the supervisor is one process away,
// the answer for each is independent, and a failure on the third service should
// not stop the other two from being told.
func runControl(cmd *cobra.Command, o *Options, spec controlVerbSpec) error {
	if o.All {
		return cmdutil.UsageErrorf(cmd,
			"%s acts on one checkout's supervisor; -a/--all spans several", spec.verb)
	}
	if o.DryRun {
		// A dry run is a preview of what this command would do, and what it
		// would do is send a signal to a running process. There is nothing to
		// preview that the state does not already say.
		return cmdutil.UsageErrorf(cmd, "%s has no --dry-run: it acts on a process that is already running", spec.verb)
	}

	scope, err := svc.ResolveTargets(svc.TargetOptions{
		Namespace: o.Namespace,
		Explicit:  o.ServiceConfig,
		Names:     o.Services,
		Stderr:    o.streams.ErrOut,
	})
	if err != nil {
		return cmdutil.UsageErrorf(cmd, "%v", err)
	}
	if len(scope) != 1 {
		return cmdutil.UsageErrorf(cmd, "%s resolves to one checkout, not %d", spec.verb, len(scope))
	}
	t := scope[0]
	if t.Err != nil {
		return t.Err
	}

	client, err := api.Reachable(t.Config)
	if err != nil {
		return fmt.Errorf("no supervisor is running for %s: %s is a supervisor's state, "+
			"so it needs one (start it with \"harness compose up\")", t.Namespace.Name, spec.verb)
	}

	names, err := filterGroups(t.Config, t.Names, o.Groups)
	if err != nil {
		return cmdutil.UsageErrorf(cmd, "%v", err)
	}

	var failed []string
	for _, name := range names {
		if err := spec.call(client, name); err != nil {
			failed = append(failed, name)
			fmt.Fprintf(o.streams.ErrOut, "%s: %v\n", name, err)
			continue
		}
		fmt.Fprintf(o.streams.Out, "%-*s %s\n", widthOf(names), name, spec.did)
	}
	if len(failed) > 0 {
		return fmt.Errorf("%d of %d services could not be %sed: %s",
			len(failed), len(names), spec.verb, strings.Join(failed, " "))
	}
	return nil
}

// widthOf is the column the names line up in, so that a run over several
// services reads as one block rather than a ragged list.
func widthOf(names []string) int {
	w := 0
	for _, n := range names {
		if len(n) > w {
			w = len(n)
		}
	}
	return w
}
