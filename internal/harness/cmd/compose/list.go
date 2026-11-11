// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package compose

import (
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	cmdutil "code.feizaonet.com/ai/harness/internal/harness/cmd/util"
	svc "code.feizaonet.com/ai/harness/internal/harness/service"
)

const listLong = `List the state of the local OneX services. Read-only: it changes nothing.

Each service is described by several independent columns rather than one word,
because they can disagree and the disagreement is the interesting part:

  STARTED    when the running process started ("-" when nothing is running).
             Last, because it dates the state rather than describing it.

  UPDATE     would starting this service now pick up something newer?
               no      the process is not older than its binary
               yes     it is — either the binary was rebuilt after the process
                       started, or the process is running a copy of the binary
                       from a different checkout. The raw field behind this,
                       "bin_age" (ok/stale/other), tells the two apart and is
                       in -o json.
               ?       the comparison could not be made: no binary, or the
                       process start time could not be read

  STATE      one word for what the service is:
               running    serving, and started by this command
               unmanaged  serving, but started by something else — by hand, or
                          by the older script. It holds the port, so calling it
                          "stopped" would be the most dangerous of the lies
               foreign    the port is held by a binary that is not this
                          service's
               crashed    this command started it, and it is gone now
               stopped    nothing is running
               nobin      nothing is running and no binary has been built
               noport     nothing is running and its config has no port to
                          read: the number in the PORT column is the built-in
                          default, not where this service would listen. DETAIL
                          names the key and the file that is missing it

  DETAIL     the part STATE cannot carry, when there is one. Hidden by default:
             it is long, it is empty for most services, and when it is not it
             only re-explains the STATE beside it. "-o wide" brings it back, as
             the last column.

In a terminal the STATE is coloured, and so is UPDATE when it is "yes": green
for running, cyan for a service serving on a handle this command does not own
(unmanaged, or the plan a dry run printed), red for foreign/crashed/failed —
the states that want a look — yellow for nobin, and no colour at all for
stopped, which is where a service is meant to rest. Foreground only, so the
column keeps its shape; NO_COLOR or a redirected stdout drops all of it.

The raw fields behind all of that — process, managed, port_state — are in
-o json, for a caller that would rather read them and decide for itself.
"?" is reported rather than a guess whenever a comparison cannot be made.

With -a the table covers every registered namespace, and gains a NAMESPACE
column so that the two rows called "agent" are telling apart. The column is
absent otherwise: a column whose every cell repeats the same word is width, not
information.

Because this command is read-only it does not reconcile the stored state: a
service that died on its own is reported as crashed without anything being
written. Nothing about a service is written either — the one file it may touch
is the machine's namespace list, and only the first time it is run in a checkout
this machine has not seen. Use --history to see the recorded actions behind the
current state.

For machine/LLM consumption prefer -o json.`

const listExample = `  # Every service, as a table
  harness compose list

  # The same, plus the DETAIL column and its explanations
  harness compose list -o wide

  # The same, as data
  harness compose ls -o json

  # Two of them, with their last few recorded actions
  harness compose list iam agent --history 5

  # Every service this machine has registered, from anywhere
  harness compose list -a`

func newCmdList(o *Options) *cobra.Command {
	cmd := &cobra.Command{
		Use:          "list [service...]",
		Aliases:      []string{"ls"},
		Short:        "List the state of OneX services",
		Long:         listLong,
		Example:      listExample,
		Args:         cobra.ArbitraryArgs,
		SilenceUsage: true,
		Annotations:  verbAnnotations("List OneX services"),
		RunE: func(cmd *cobra.Command, args []string) error {
			o.Services = args
			return run(cmd, o, svc.ActionList)
		},
	}
	addServiceConfigFlag(cmd, o)
	addOutputFlag(cmd, o)
	addGroupsFlag(cmd, o)
	addListFlags(cmd, o)
	cmd.Flags().IntVar(&o.History, "history", 0, "Also show the last N recorded actions per service")
	return cmd
}

// filterStatus drops the rows whose state was not asked for, and refuses a word
// that is not a state at all: a filter that matched nothing because it was
// misspelled would look exactly like a run in which nothing is running.
func filterStatus(cmd *cobra.Command, results []svc.Result, want []string) ([]svc.Result, error) {
	if len(want) == 0 {
		return results, nil
	}
	keep := make(map[string]bool, len(want))
	for _, w := range want {
		state := strings.ToLower(strings.TrimSpace(w))
		if !slices.Contains(listStates, state) {
			return nil, cmdutil.UsageErrorf(cmd,
				"--status %s: not a state; the states are %s", w, strings.Join(listStates, ", "))
		}
		keep[state] = true
	}
	out := make([]svc.Result, 0, len(results))
	for _, r := range results {
		if keep[r.Summary] {
			out = append(out, r)
		}
	}
	return out, nil
}

// printNames is -q: the names, and nothing else on stdout.
func printNames(out io.Writer, results []svc.Result) error {
	for _, r := range results {
		if _, err := fmt.Fprintln(out, r.Service); err != nil {
			return err
		}
	}
	return nil
}
