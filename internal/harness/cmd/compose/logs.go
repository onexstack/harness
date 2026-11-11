// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package compose

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"

	"github.com/spf13/cobra"

	cmdutil "code.feizaonet.com/ai/harness/internal/harness/cmd/util"
	svc "code.feizaonet.com/ai/harness/internal/harness/service"
)

// allowNonTTYFollow restores streaming for a pipe (harness compose logs -f iam |
// grep x). It is opt-in because the default of "no terminal, no stream" is what
// keeps an MCP tool call from hanging: cobrax captures a tool call's stdout into
// a buffer, so a non-terminal stdout is exactly how this command looks when a
// model asked.
const allowNonTTYFollow = "HARNESS_ALLOW_NONTTY_FOLLOW"

const logsLong = `Show the tail of a service's log.

The log is the service's own stdout and stderr, redirected to
<log_dir>/<namespace>/<service>.log and truncated on each start. The namespace
is in the path because without it two checkouts that both run an "agent" would
write one file — and since it is truncated on each start, starting one would
wipe the other's log. A log left at the old, namespace-less path by an earlier
harness is still read, and the command says when it did. --tail N prints the last
N lines; a file with fewer lines prints all of them.

--error keeps only the lines that are errors, and --since keeps only the ones
written inside a window ("--since 30m", "--since 1d"). Both read the loggers this
repo actually uses: a structured field, "level=error" or "level":"error" as
log/slog and logrus write them; klog's leading severity letter, as in
"E1015 09:22:05 ..."; and the bare word onex's services print after a timestamp,
as in "2026/10/15 00:09:36 WARN ...". A line that declares no level is not an
error — including the
banner the runtime prints before any logger exists — with one exception: the block
Go writes when a process dies carries no level at all, and it is kept, because
otherwise --error would show the error line before a crash and throw away the
reason for it.

--tail counts the lines you get, not the lines that were read: "--tail 20
--error" is the last twenty errors, however far back that reaches. With --since
and no --tail the window is the whole bound, since "what happened in the last
hour" is not answered by the last fifty lines of that hour. A line whose
timestamp cannot be read is left out of a window, and does not end it either.

--since cannot be combined with --follow: a window bounds the past, and
following appends the future to it. --error can.

--follow streams new output until interrupted. It needs a terminal, so it is not
available over MCP or through a pipe — there, the command prints the tail and
says so instead of blocking. To read further without following, call again with
a larger --tail. Set ` + allowNonTTYFollow + `=1 to stream into a pipe anyway.

With more than one service named, each block is preceded by a header. Following
is limited to a single service.`

const logsExample = `  # The last 50 lines (the default)
  harness compose logs iam

  # The last 200
  harness compose log iam --tail 200

  # Follow it
  harness compose log iam -f

  # Two at once, tailed
  harness compose log iam content --tail 20

  # Everything this machine has registered, each block labelled by its namespace
  harness compose logs -a`

func newCmdLogs(o *Options) *cobra.Command {
	cmd := &cobra.Command{
		Use:          "logs [service...]",
		Aliases:      []string{"log"},
		Short:        "Show the tail of a service log",
		Long:         logsLong,
		Example:      logsExample,
		Args:         cobra.ArbitraryArgs,
		SilenceUsage: true,
		Annotations:  verbAnnotations("OneX service logs"),
		RunE: func(cmd *cobra.Command, args []string) error {
			o.Services = args
			return run(cmd, o, svc.ActionLogs)
		},
	}
	addServiceConfigFlag(cmd, o)
	addLogFlags(cmd, o, "")
	return cmd
}

// runLogs tails (and optionally follows) the logs of the selected services.
//
// # Why it is driven from the whole scope and not namespace by namespace
//
// Every other verb can be called once per namespace and its output concatenated,
// because each namespace's part is independent. This one has two rules that are
// about the *selection* and not about a namespace: --follow streams one service,
// and a service's block is introduced by a header. Applied per namespace, the
// first would let a run follow one service from each of three namespaces in
// turn, and the second would print `==> agent <==` twice with nothing saying
// which one was which.
func runLogs(cmd *cobra.Command, ctx context.Context, units []unit, o *Options, opts svc.LogOptions) error {
	total := 0
	for _, u := range units {
		total += len(u.target.Names)
	}
	if o.Follow && total > 1 {
		return cmdutil.UsageErrorf(cmd, "--follow streams one service at a time; name a single service")
	}

	follow := o.Follow
	if follow && !stdoutIsTerminal() && os.Getenv(allowNonTTYFollow) != "1" {
		fmt.Fprintf(o.streams.ErrOut,
			"service logs --follow needs a terminal; showing the last %d lines instead "+
				"(use --tail N, or set %s=1)\n", o.Tail, allowNonTTYFollow)
		follow = false
	}

	if follow {
		// --error alongside --follow is a filter over a stream, which the line
		// writer holds a line back to answer correctly. --since alongside it was
		// refused before the scope was resolved.
		//
		// Ctrl-C ends the stream through the context rather than killing the
		// process where it stands, which is what lets the filter hand over the
		// line the file was in the middle of writing when it stopped. The
		// handler is dropped again on the way out, so a second one behaves as it
		// always did.
		ctx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
		defer stop()
		return units[0].rt.FollowLog(ctx, units[0].target.Names[0], opts, o.streams.Out)
	}

	multi := total > 1
	// A header over an empty block reads as a service that is broken rather
	// than one that is quiet, and when a filter is on, empty is the ordinary
	// case. So a filtered run collects each service's lines before saying
	// anything about them, while an unfiltered one streams as it always has.
	buffered := multi && (opts.Errors || !opts.Since.IsZero())

	printed := false
	for _, u := range units {
		for _, name := range u.target.Names {
			var buf bytes.Buffer
			out := io.Writer(o.streams.Out)
			if buffered {
				out = &buf
			}

			if err := u.rt.ShowLog(name, opts, out); err != nil {
				// A missing log is not a failure of the command as a whole when
				// several were asked for; report it and carry on.
				if !multi {
					return err
				}
				fmt.Fprintf(o.streams.ErrOut, "%s: %v\n", u.label(name), err)
				continue
			}
			if buffered && buf.Len() == 0 {
				continue
			}

			if multi {
				if printed {
					fmt.Fprintln(o.streams.Out)
				}
				fmt.Fprintf(o.streams.Out, "==> %s <==\n", u.label(name))
			}
			printed = true
			if buffered {
				_, _ = io.Copy(o.streams.Out, &buf)
			}
		}
	}
	return nil
}

// label names one service in the output: with the namespace when the run spans
// more than one, without it otherwise.
func (u unit) label(name string) string {
	if len(u.target.Namespace.Name) == 0 {
		return name
	}
	return u.target.Namespace.Name + ": " + name
}
