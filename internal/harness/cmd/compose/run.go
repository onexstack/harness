// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package compose

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"
)

const runLong = `Run one service in the foreground, with its output on your terminal.

It is the service's own command, launched the way the supervisor would launch it
— the same binary, the same --config, the same working directory and environment
— but nothing supervises it: no state is recorded, no probe is waited for, no
restart happens, and when it exits you get your prompt back with its exit status.

That is what makes it the answer to "why does this service refuse to start". A
supervised service's first seconds are written to a log file, and by the time you
read that log the process has already been restarted or given up; running it here
puts the same output where you are looking, and leaves it running so you can
watch what it does next. Stop it with Ctrl-C: it is in the foreground, so that
works.

Arguments after the service name are appended the way the catalog would append
them — as argv for a binary, as text for a process whose command is a command
line.

A service that is already running is neither stopped nor consulted. Two of the
same service may well fight over a port; that is the disagreement this is meant
to show you.

Nothing is written: not the state rows, not the log file, not the namespace
registry.`

const runExample = `  # Run it here, and watch
  harness compose run agent

  # With extra arguments, as if the catalog had them
  harness compose run agent --log-level=debug

  # The one-shot service, whose output nobody usually sees
  harness compose run migrate

  # A command line's own arguments are appended to that line
  harness compose run worker -- --verbose`

func newCmdRun(o *Options) *cobra.Command {
	cmd := &cobra.Command{
		Use:          "run <service> [-- args...]",
		Short:        "Run a service in the foreground, unsupervised",
		Long:         runLong,
		Example:      runExample,
		Args:         cobra.MinimumNArgs(1),
		SilenceUsage: true,
		Annotations:  verbAnnotations("Run one OneX service in the foreground"),
		RunE: func(cmd *cobra.Command, args []string) error {
			o.Services = args[:1]
			o.Passthrough = commandAfter(args, cmd.ArgsLenAtDash())
			return runRun(cmd, o)
		},
	}
	cmd.Flags().SetInterspersed(false) // everything after the service is the service's
	addServiceConfigFlag(cmd, o)
	return cmd
}

func runRun(cmd *cobra.Command, o *Options) error {
	t, err := singleService(cmd, o)
	if err != nil {
		return err
	}
	name := t.Names[0]
	p := t.Config.Process(name)
	if p == nil {
		return fmt.Errorf("unknown service %q", name)
	}

	// LaunchArgs answers both forms already: a binary with `--config` in front of
	// its arguments, or the shell with the command line as its last word. The
	// extra arguments follow the same rule — appended to the line for one, and
	// to the argv for the other — which is what makes `run` and the supervisor
	// agree about what an argument means.
	bin, argv := t.Config.LaunchArgs(name)
	if p.Command != "" {
		if len(o.Passthrough) > 0 {
			argv[len(argv)-1] += " " + strings.Join(o.Passthrough, " ")
		}
	} else {
		argv = append(argv, o.Passthrough...)
	}

	code, err := runChild(cmd, t, append([]string{bin}, argv...))
	if err != nil {
		return err
	}
	return exitLike(code)
}
