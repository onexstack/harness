// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package compose

import (
	"errors"
	"fmt"
	"os"
	"os/exec"

	"github.com/spf13/cobra"

	cmdutil "code.feizaonet.com/ai/harness/internal/harness/cmd/util"
	svc "code.feizaonet.com/ai/harness/internal/harness/service"
)

const execLong = `Run a command with the environment and working directory a service gets.

It answers a question that is otherwise guesswork: which variables does this
service actually see, and from where does it read them? The environment is built
the same way the supervisor builds it — the checkout's .env files, the catalog's
environment, whatever env_cmds computed, then the process's own env_file and env,
then the names that say which process this is — so what you see here is what the
service sees.

Nothing about the service changes: it is not started, not stopped, and not
consulted. A service that is already running keeps running, with its own copy of
these variables, which is why the answer is a snapshot rather than a live view.

Without a command it starts $SHELL, which is the useful default: this is how you
get a prompt with the service's environment to poke at it.

Everything after the service name is the command, so flags belong to it:
` + "`harness compose exec agent ls -l /tmp`" + ` runs ls, not harness. Use -- when the
first word could be mistaken for a flag of this command.

The exit status is the command's.`

const execExample = `  # A shell with the service's environment
  harness compose exec agent

  # One question, answered
  harness compose exec agent -- env | sort

  # Where would this service read its config from?
  harness compose exec agent -- sh -c 'echo $ONEX_PROC_NAME; pwd'

  # A command whose own flags would otherwise be harness's
  harness compose exec agent -- ls -l /tmp`

func newCmdExec(o *Options) *cobra.Command {
	cmd := &cobra.Command{
		Use:          "exec <service> [-- command...]",
		Short:        "Run a command as a service would see the world",
		Long:         execLong,
		Example:      execExample,
		Args:         cobra.MinimumNArgs(1),
		SilenceUsage: true,
		Annotations:  verbAnnotations("Run a command with a service's environment"),
		RunE: func(cmd *cobra.Command, args []string) error {
			o.Services = args[:1]
			o.Passthrough = commandAfter(args, cmd.ArgsLenAtDash())
			return runExec(cmd, o)
		},
	}
	cmd.Flags().SetInterspersed(false) // everything after the service is the command
	addServiceConfigFlag(cmd, o)
	return cmd
}

func runExec(cmd *cobra.Command, o *Options) error {
	s, err := singleService(cmd, o)
	if err != nil {
		return err
	}
	argv := o.Passthrough
	if len(argv) == 0 {
		shell := os.Getenv("SHELL")
		if shell == "" {
			// The catalog's shell, which is /bin/sh unless it was told otherwise:
			// a machine with no $SHELL is a machine this still has to work on.
			shell = s.Config.ShellArgv()[0]
		}
		argv = []string{shell}
	}
	code, err := runChild(cmd, s, argv)
	if err != nil {
		return err
	}
	return exitLike(code)
}

// commandAfter splits the words that belong to the child program.
//
// Everything after the service name is the child's, and a "--" may be written in
// front of it, because that is how a person says "and here the flags stop being
// yours". Both spellings reach the same place: the verbs do not parse flags after
// their first positional (see SetInterspersed below), so the dash survives into
// the arguments rather than being consumed as a separator.
func commandAfter(args []string, dash int) []string {
	rest := args[1:]
	if dash > 0 {
		// Cobra did consume one, so it has already made the split.
		rest = args[dash:]
	}
	if len(rest) > 0 && rest[0] == "--" {
		rest = rest[1:]
	}
	return append([]string(nil), rest...)
}

// singleService resolves the one service a verb acts on, in the one checkout it
// acts in.
//
// Both of these verbs run something in a service's environment, and "a service's
// environment" is only meaningful for one of them: two checkouts' copies of the
// same name have two environments, and running the child twice because a flag
// said -a would be a surprise rather than a feature.
func singleService(cmd *cobra.Command, o *Options) (svc.Target, error) {
	if o.All {
		return svc.Target{}, cmdutil.UsageErrorf(cmd,
			"%s acts on one service in one checkout; -a/--all spans several", cmd.Name())
	}
	scope, err := svc.ResolveTargets(svc.TargetOptions{
		Namespace: o.Namespace,
		Explicit:  o.ServiceConfig,
		Names:     o.Services,
		Stderr:    o.streams.ErrOut,
	})
	if err != nil {
		return svc.Target{}, cmdutil.UsageErrorf(cmd, "%v", err)
	}
	if len(scope) != 1 {
		return svc.Target{}, cmdutil.UsageErrorf(cmd,
			"%s resolves to one checkout, not %d", cmd.Name(), len(scope))
	}
	t := scope[0]
	if t.Err != nil {
		return svc.Target{}, t.Err
	}
	if len(t.Names) != 1 {
		return svc.Target{}, cmdutil.UsageErrorf(cmd,
			"name one service (got %d); its environment is what this runs in", len(t.Names))
	}
	return t, nil
}

// runChild runs argv in the service's environment and working directory, with
// the terminal attached, and returns the status it exited with.
func runChild(cmd *cobra.Command, t svc.Target, argv []string) (int, error) {
	p := t.Config.Process(t.Names[0])
	if p == nil {
		return 0, fmt.Errorf("unknown service %q", t.Names[0])
	}
	c := exec.CommandContext(cmd.Context(), argv[0], argv[1:]...)
	c.Dir = svc.WorkingDir(p)
	c.Env = childEnv(t.Config, t.Names[0], p, t.Namespace.Name)
	// The terminal, not a buffer: the point of running something here is to
	// watch it happen, and a program that decides how to behave by looking at
	// its own stdout has to see the real thing.
	c.Stdin, c.Stdout, c.Stderr = os.Stdin, cmd.OutOrStdout(), cmd.ErrOrStderr()

	if err := c.Run(); err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			return exit.ExitCode(), nil
		}
		return 0, err
	}
	return 0, nil
}

// childEnv is the environment a child runs with: the machine's, the project's
// as the catalog resolves it, and the names that describe the run.
func childEnv(cfg *svc.Config, name string, p *svc.Process, namespace string) []string {
	env := append([]string(nil), os.Environ()...)
	for k, v := range cfg.ProcessEnv(p) {
		env = append(env, k+"="+v)
	}
	for k, v := range svc.RunEnv(name, namespace, p.Group) {
		env = append(env, k+"="+v)
	}
	return env
}

// exitLike ends this process the way the child ended.
//
// os.Exit rather than an error on the way out, because the status is the answer:
// `compose run migrate && deploy` is the shape this exists for, and an exit code of
// 1 for every failure would make every failure the same failure. Nothing is
// pending at this point — the child has been waited for and its output has gone
// straight to the terminal — so there is nothing an early exit can skip.
func exitLike(code int) error {
	if code == 0 {
		return nil
	}
	os.Exit(code)
	return nil
}
