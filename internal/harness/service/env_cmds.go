// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package service

import (
	"context"
	"fmt"
	"os/exec"
	"sort"
	"strings"
	"time"
)

// EnvCmdTimeout bounds one env_cmd.
//
// A variable's value is wanted before anything starts, so a command that hangs
// would hang the whole startup with nothing to show for it. Two seconds is the
// budget for the shape these have — asking git what the revision is, asking the
// machine what it is called — and a command that needs longer is a script, which
// belongs in the service that needs it rather than in the environment of all of
// them.
const EnvCmdTimeout = 2 * time.Second

// RunEnvCmds runs the project's `env_cmds` and returns what each printed.
//
// # Why this is not done at load time
//
// A catalog is loaded by every verb: `compose ls` loads one, `compose config` loads one.
// Running a command from a checkout's YAML while answering "what is running"
// would be a status command with a side effect, and an expensive one — so the
// decision belongs to the two paths that are about to launch something, and it
// arrives here as an explicit call.
//
// # Why it is off unless asked for
//
// `env_cmds` runs a string from a file through a shell with no restriction on
// what it may be. Everything else in a catalog names a thing (a binary, a path,
// a signal); this one is code. A checkout is a thing people clone and run, so
// the answer is not to refuse the feature but to refuse to *silently* execute
// it: `--allow-env-cmds` is the same shape of consent as `--api-insecure`, and
// a catalog that declares env_cmds without it gets a warning naming what it
// lost.
//
// A command that fails is reported and left out rather than aborting the run:
// the variables that did work are still worth having, and a start that refuses
// to happen because `git` is not installed would be a bad trade. The errors are
// returned so the caller can say so out loud — silence here would be a variable
// that is mysteriously empty.
func (c *Config) RunEnvCmds(ctx context.Context) (map[string]string, []error) {
	if len(c.EnvCmds) == 0 {
		return nil, nil
	}
	names := make([]string, 0, len(c.EnvCmds))
	for name := range c.EnvCmds {
		names = append(names, name)
	}
	// Map order is random; a deterministic order makes a run that prints its
	// warnings twice-in-a-row identical, which is what a person comparing two
	// logs needs.
	sort.Strings(names)

	values := make(map[string]string, len(c.EnvCmds))
	var errs []error
	for _, name := range names {
		out, err := c.runEnvCmd(ctx, c.EnvCmds[name])
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", name, err))
			continue
		}
		values[name] = out
	}
	return values, errs
}

// runEnvCmd runs one command and returns its trimmed standard output.
//
// Only stdout is read, and that is the interface: a value is one line, so
// anything a command wants to say about itself goes to stderr where it cannot
// become part of the value by accident.
func (c *Config) runEnvCmd(ctx context.Context, command string) (string, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	ctx, cancel := context.WithTimeout(ctx, EnvCmdTimeout)
	defer cancel()

	shell := c.ShellArgv()
	cmd := exec.CommandContext(ctx, shell[0], append(shell[1:], command)...)
	// The checkout, not the home directory a service runs in: the commands that
	// want a directory at all want the repository's.
	cmd.Dir = c.RepoRoot()
	out, err := cmd.Output()
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

// SetEnvCmdValues records what this run's env_cmds produced, so that every
// process launched afterwards sees them.
func (c *Config) SetEnvCmdValues(values map[string]string) { c.envCmdValues = values }

// EnvCmdValues is what this run's env_cmds produced, or nil when they were not
// run.
func (c *Config) EnvCmdValues() map[string]string { return c.envCmdValues }
