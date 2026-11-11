// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package code

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"time"

	"code.feizaonet.com/ai/harness/internal/harness/prd/display"
	"github.com/onexstack/onexai/pkg/agentcli"
	"golang.org/x/term"
)

// defaultTimeout bounds one supervised run when the caller says nothing. It is a
// backstop against an agent that wedges, not a budget.
const defaultTimeout = 30 * time.Minute

// runStream is the third backend: harness drives the agent itself. It starts
// `claude --output-format stream-json`, decodes the stream through
// pkg/agentcli, renders the events itself, and answers permission
// requests on the terminal.
//
// The other two backends each give one of those up: --native hands the terminal
// over, so nothing can be intercepted, and the default Agent SDK backend talks a
// protocol of its own. This tier goes through the shared runtime because it is
// also what the chat runs when it drives a local agent — there is one
// stream-json parser in this repository, and this is a caller of it.
func (o *Options) runStream(ctx context.Context, prompt string) error {
	if o.PermissionMode != agentcli.PermissionSkip && !stdinIsTerminal() {
		// Nobody is there to answer. Starting anyway would hang on the first tool
		// that needs approval, with no way out and nothing on screen to say why,
		// so the caller is told what to do instead.
		return errors.New("stdin is not a terminal, so no approval prompt can be answered; " +
			"run this from a terminal, or pass --permission-mode=skip to run the tools unapproved")
	}

	// The formatters emit ANSI styling; a caller reading piped output does not
	// want it. This is the repository's single "human or machine" switch.
	display.SetPlain(!stdoutIsTerminal())

	var (
		logFile  *os.File
		writeLog func(line string)
	)
	if o.LogPath != "" {
		f, err := os.Create(o.LogPath)
		if err != nil {
			return fmt.Errorf("open transcript %s: %w", o.LogPath, err)
		}
		defer f.Close()
		logFile = f
		writeLog = func(line string) { logFile.WriteString(line + "\n") }
	}

	// --timeout 0 means no bound, and the runtime spells that as a negative one.
	timeout := o.Timeout
	if timeout == 0 {
		timeout = -1
	}

	runner, err := agentcli.New(agentcli.Options{
		WorkDir:         o.WorkDir,
		Resume:          o.Resume,
		PermissionMode:  o.PermissionMode,
		Model:           o.Model,
		AllowedTools:    o.AllowedTools,
		DisallowedTools: o.DisallowedTools,
		Timeout:         timeout,
		OnLine:          writeLog,
		// Live stderr: an agent that fails to start says so there, and a CLI
		// should not swallow that until the run is over.
		Stderr: os.Stderr,
	})
	if err != nil {
		return err
	}
	defer runner.Close()

	events := make(chan agentcli.Event, 64)
	drained := make(chan struct{})

	// Approvals happen on the goroutine reading events, not the one running: the
	// runner blocks until the process ends, and a permission request arrives —
	// and is answered — while it is running.
	go func() {
		defer close(drained)
		for ev := range events {
			if ev.Control != nil {
				if err := o.answerPermission(ctx, runner, ev.Control); err != nil {
					fmt.Fprintf(os.Stderr, "  %s\n", err)
				}
				continue
			}
			if line := display.RenderEvent(ev); line != "" {
				fmt.Fprint(os.Stdout, line)
			}
		}
	}()

	res, runErr := runner.Run(ctx, prompt, events)
	<-drained

	if res.SessionID != "" {
		fmt.Fprintf(os.Stderr, "\n  session %s · resume with: harness code --stream --resume %s\n",
			res.SessionID, res.SessionID)
	}
	if o.LogPath != "" {
		fmt.Fprintf(os.Stderr, "  transcript: %s\n", o.LogPath)
	}

	switch {
	case runErr == nil:
		return nil
	case errors.Is(runErr, context.Canceled):
		// Ctrl-C is not a failure to report; the caller already knows.
		return context.Canceled
	default:
		return runErr
	}
}

// answerPermission shows one tool call and asks the terminal about it. It blocks
// the run until the operator answers, which is the whole point of the handshake:
// the alternative is running the tool unasked.
func (o *Options) answerPermission(ctx context.Context, runner *agentcli.Runner, req *agentcli.PermissionRequest) error {
	// Only this goroutine answers, so the map needs no lock of its own.
	if o.allowAll[req.ToolName] {
		return runner.RespondPermission(ctx, req.RequestID, agentcli.PermissionResult{Allow: true})
	}

	var input map[string]any
	if len(req.Input) > 0 && json.Unmarshal(req.Input, &input) != nil {
		input = map[string]any{"input": string(req.Input)}
	}
	fmt.Fprint(os.Stdout, "\n"+display.FormatToolUse(req.ToolName, input))
	fmt.Fprint(os.Stdout, "  approve? [y]es / [n]o / [a]lways this tool: ")

	answer, err := o.readLine()
	if err != nil {
		// Nothing can be read from the terminal — an EOF, a closed pipe. Refusing
		// is the only safe reading of that; leaving the agent blocked on a prompt
		// nobody can see again is not.
		return runner.RespondPermission(ctx, req.RequestID, agentcli.PermissionResult{
			Message: "no answer could be read from the terminal",
		})
	}

	switch strings.ToLower(strings.TrimSpace(answer)) {
	case "y", "yes":
		return runner.RespondPermission(ctx, req.RequestID, agentcli.PermissionResult{Allow: true})
	case "a", "always":
		if o.allowAll == nil {
			o.allowAll = map[string]bool{}
		}
		o.allowAll[req.ToolName] = true
		return runner.RespondPermission(ctx, req.RequestID, agentcli.PermissionResult{Allow: true})
	default:
		return runner.RespondPermission(ctx, req.RequestID, agentcli.PermissionResult{
			Message: "the operator declined " + req.ToolName,
		})
	}
}

// readLine reads one line of operator input. The reader is kept between prompts
// so that a line the operator typed ahead is not dropped.
func (o *Options) readLine() (string, error) {
	if o.stdin == nil {
		o.stdin = bufio.NewReader(os.Stdin)
	}
	line, err := o.stdin.ReadString('\n')
	if err != nil && line == "" {
		return "", err
	}
	return line, nil
}

// promptFromArgs joins the command's arguments into the prompt to send.
func promptFromArgs(args []string) (string, error) {
	prompt := strings.TrimSpace(strings.Join(args, " "))
	if prompt == "" {
		return "", errors.New(`a prompt is required, for example: harness code --stream "what does this repo do?"`)
	}
	return prompt, nil
}

func stdinIsTerminal() bool  { return term.IsTerminal(int(os.Stdin.Fd())) }
func stdoutIsTerminal() bool { return term.IsTerminal(int(os.Stdout.Fd())) }

// interruptible cancels on Ctrl-C. runner.Close then signals the agent's whole
// process group, so an interrupted run leaves no orphaned tools behind.
func interruptible(parent context.Context) (context.Context, context.CancelFunc) {
	return signal.NotifyContext(parent, os.Interrupt)
}
