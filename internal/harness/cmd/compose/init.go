// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package compose

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"gopkg.in/yaml.v3"

	cmdutil "code.feizaonet.com/ai/harness/internal/harness/cmd/util"
	svc "code.feizaonet.com/ai/harness/internal/harness/service"
	"github.com/onexstack/onexai/pkg/agentcli"
)

const initLong = `Work out this repository's service catalog, and write it to .harness.yaml.

The catalog is what everything else here reads: which services exist, which
binary is each one, how to find its port, and how to tell whether it is serving.
Writing it by hand means finding all of that out first, so this command does the
finding with a Claude Code agent: it explores the repository (the cmd/ tree, the
Makefile, each service's own config file), writes the catalog, and harness checks
that catalog before it is saved.

The agent runs with three read-only tools — Read, Glob and Grep — and every
other tool call it attempts is refused. It cannot change this repository; the
only file written is the catalog, and harness writes that one itself, after
parsing it.

An existing .harness.yaml is never overwritten without --overwrite. Run
"harness compose init --print-prompt" to see exactly what the agent is asked, and
--dry-run to see what it produced without saving it.`

const initExample = `  # Write a catalog for the repository in the current directory
  harness compose init

  # The same, without saving
  harness compose init --dry-run

  # Replace the catalog that is already here
  harness compose init --overwrite

  # What is the agent actually being asked?
  harness compose init --print-prompt

  # Bring an existing catalog up to the current schema, keeping its comments
  harness compose init --migrate

  # The same, to read before it is written
  harness compose init --migrate --dry-run

  # Another checkout's, by name or path
  harness compose init --migrate --namespace onex`

// initAgentTools is everything the agent may run. It is a read-only set on
// purpose: the catalog is the only file this command writes, and it is written
// here, after the agent's answer has been parsed — so the worst an agent that
// went off-script could do is answer badly.
var initAgentTools = []string{"Read", "Glob", "Grep"}

// initAgentTimeout bounds the exploration. An agent that cannot survey a
// repository in ten minutes is not about to, and an unbounded run against a
// directory tree it cannot finish reading would sit there.
const initAgentTimeout = 10 * time.Minute

func newCmdInit(o *Options) *cobra.Command {
	cmd := &cobra.Command{
		Use:     "init",
		Aliases: []string{"setup"},
		Short:   "Write a .harness.yaml service catalog for this repository",
		Long:    initLong,
		Example: initExample,
		Args:    cobra.NoArgs,
		// The verb reads the local directory; it takes no service names.
		SilenceUsage: true,
		Annotations:  verbAnnotations("Write a service catalog"),
		RunE: func(cmd *cobra.Command, _ []string) error {
			// -a is inherited from the parent, so this verb has to say no to it
			// rather than do something surprising with it: finding a catalog is
			// something done to one directory, and there is no reading of "all
			// of them" that a person would have meant.
			if o.All {
				return cmdutil.UsageErrorf(cmd,
					"-a/--all covers every registered namespace; init writes the catalog of the one you are standing in")
			}
			if o.Migrate {
				return runMigrate(cmd, o)
			}
			return runInit(cmd, o)
		},
	}
	// --overwrite, not --force: in this command group --force means "take the
	// port back from whatever holds it", and one word must not mean two things.
	cmd.Flags().BoolVar(&o.Overwrite, "overwrite", false, "Replace an existing .harness.yaml")
	addDryRunFlag(cmd, o)
	cmd.Flags().BoolVar(&o.PromptOnly, "print-prompt", false, "Print the prompt the agent is given, and run nothing")
	cmd.Flags().BoolVar(&o.Migrate, "migrate", false,
		"Rewrite an existing catalog in the current schema, keeping its comments")
	return cmd
}

// runMigrate brings a catalog written in the old schema up to the current one.
//
// # Why this is not done while reading
//
// A command that rewrote a checked-in file behind the caller's back would turn
// a `list` into a merge conflict. Reading the old shape is supported and stays
// supported, so there is never a reason to rewrite anything except by asking.
func runMigrate(cmd *cobra.Command, o *Options) error {
	if o.Overwrite {
		return cmdutil.UsageErrorf(cmd,
			"--overwrite is for init; --migrate always keeps the original as %s.v1.bak", svc.CatalogFile)
	}

	workDir, err := os.Getwd()
	if err != nil {
		return err
	}
	cfg, err := svc.Load(svc.LoadOptions{
		Repo: o.Namespace, WorkDir: workDir, Stderr: o.streams.ErrOut,
	})
	if err != nil {
		return err
	}
	target := filepath.Join(cfg.RepoRoot(), svc.CatalogFile)

	res, err := svc.MigrateV1(target, o.DryRun)
	if err != nil {
		return err
	}
	if o.DryRun {
		fmt.Fprintf(o.streams.Out, "\n--- %s (not written) ---\n%s", svc.CatalogFile, res.Text)
		return nil
	}

	fmt.Fprintf(o.streams.Out, "wrote %s — schema %d, %d processes\n", cfg.Short(target), res.To, len(res.Processes))
	fmt.Fprintf(o.streams.Out, "the original is at %s\n", cfg.Short(res.Backup))
	// The checkout that was migrated, not the one the command was run from:
	// the preview resolves each service's port out of that checkout's own
	// catalog and binaries, and pointing it at the wrong root would report
	// every port as unresolved — which reads as "the migration broke my
	// catalog" rather than "the preview looked in the wrong place".
	return showCatalog(o, cfg.RepoRoot(), target)
}

func runInit(cmd *cobra.Command, o *Options) error {
	dir, err := os.Getwd()
	if err != nil {
		return err
	}
	target := filepath.Join(dir, svc.CatalogFile)

	if o.PromptOnly {
		fmt.Fprint(o.streams.Out, catalogPrompt)
		return nil
	}

	if _, err := os.Stat(target); err == nil && !o.Overwrite {
		return fmt.Errorf("%s already exists; use --overwrite to replace it", svc.CatalogFile)
	}

	if _, err := exec.LookPath(agentcli.DefaultBin); err != nil {
		return fmt.Errorf("%s is not on PATH, and this command works by driving it: %w",
			agentcli.DefaultBin, err)
	}

	fmt.Fprintf(o.streams.Out, "exploring %s\n", dir)
	answer, err := askAgent(cmd, o, dir)
	if err != nil {
		return err
	}

	data := newlineTerminated(stripFences(answer))
	cfg, err := validateCatalog(data)
	if err != nil {
		return fmt.Errorf("the agent's catalog does not parse: %w\n--- it wrote ---\n%s", err, indent(data))
	}

	if o.DryRun {
		fmt.Fprintf(o.streams.Out, "\n--- %s (not written) ---\n%s", svc.CatalogFile, data)
		return nil
	}
	if err := os.WriteFile(target, data, 0o644); err != nil {
		return err
	}
	fmt.Fprintf(o.streams.Out, "\nwrote %s — %d processes\n", svc.CatalogFile, len(cfg.Processes))

	return showCatalog(o, dir, target)
}

// askAgent runs the agent over dir and returns its final answer, printing the
// tools it reaches for as they happen. It is the only place a subprocess is
// started, so it is also the only place the permission handshake has to be
// answered: an unanswered request does not fail, it blocks the run until the
// timeout, which is a worse way to learn that the agent wanted to write a file.
func askAgent(cmd *cobra.Command, o *Options, dir string) (string, error) {
	ctx := cmd.Context()
	if ctx == nil {
		ctx = context.Background()
	}

	runner, err := agentcli.New(agentcli.Options{
		WorkDir:        dir,
		AllowedTools:   initAgentTools,
		Timeout:        initAgentTimeout,
		Stderr:         o.streams.ErrOut,
		PermissionMode: agentcli.PermissionStdio,
	})
	if err != nil {
		return "", err
	}
	defer runner.Close()

	events := make(chan agentcli.Event, 64)
	drained := make(chan struct{})
	go func() {
		defer close(drained)
		for ev := range events {
			if ev.Control != nil {
				// Denied, and said so on screen: an agent that keeps reaching
				// for a shell it cannot have looks like a hang otherwise, and
				// the reader is owed the reason it is being slow.
				_ = runner.RespondPermission(ctx, ev.Control.RequestID, agentcli.PermissionResult{
					Message: refusal(ev.Control.ToolName),
				})
				fmt.Fprintf(o.streams.Out, "  %s — refused\n",
					strings.TrimRight(ev.Control.ToolName+" "+toolTarget(ev.Control.Input), " "))
				continue
			}
			if line := agentToolLine(ev); line != "" {
				fmt.Fprintln(o.streams.Out, line)
			}
		}
	}()

	res, runErr := runner.Run(ctx, catalogPrompt, events)
	<-drained

	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	if runErr != nil {
		return "", fmt.Errorf("the agent exited with an error: %w", runErr)
	}
	answer := strings.TrimSpace(res.Answer)
	if res.IsError {
		return "", fmt.Errorf("the agent reported a failed run: %s", answer)
	}
	if answer == "" {
		return "", errors.New("the agent produced nothing")
	}
	return res.Answer, nil
}

// agentToolLine is the one line an event gets, when it is worth one. Only tool
// calls are shown: the answer is the catalog, and it is printed once, by the
// code that validates it, rather than twice.
//
// A call to a tool this command does not grant is marked as such. It is shown
// at all because the agent reaching for a shell is the reason a run takes the
// time it does, and the mark is what keeps the line from reading as if the
// command had run.
func agentToolLine(ev agentcli.Event) string {
	for _, b := range ev.Blocks() {
		if b.Type != "tool_use" {
			continue
		}
		line := "  " + strings.TrimRight(b.Name+" "+toolTarget(b.Input), " ")
		if !toolAvailable(b.Name) {
			line += " — refused"
		}
		return line
	}
	return ""
}

// toolAvailable reports whether the agent may run this tool here.
func toolAvailable(name string) bool {
	for _, t := range initAgentTools {
		if t == name {
			return true
		}
	}
	return false
}

// toolTarget is the part of a tool call a reader recognises it by: the file it
// read, the pattern it searched for, the command it wanted to run. An input that
// will not decode leaves the call named and nothing else.
func toolTarget(input json.RawMessage) string {
	var in struct {
		FilePath string `json:"file_path"`
		Path     string `json:"path"`
		Pattern  string `json:"pattern"`
		Glob     string `json:"glob"`
		Command  string `json:"command"`
	}
	if len(input) > 0 {
		_ = json.Unmarshal(input, &in)
	}
	for _, s := range []string{in.FilePath, in.Path, in.Glob, in.Command, in.Pattern} {
		if s != "" {
			return s
		}
	}
	return ""
}

// refusal is what the agent is told when it reaches for a tool this command
// does not give it. It is written to be read by the agent rather than by a
// person: naming the tools it does have is what stops it asking again.
func refusal(tool string) string {
	return tool + " is not available here: harness compose init may only read " +
		"this repository, with " + strings.Join(initAgentTools, ", ") + ". " +
		"Write the catalog from what you can read."
}

// stripFences removes a markdown code fence, which the agent is told not to
// write and does anyway about as often as any model does. Refusing the answer
// over three backticks would be a bad trade.
func stripFences(s string) []byte {
	t := strings.TrimSpace(s)
	if !strings.HasPrefix(t, "```") {
		return []byte(t)
	}
	if i := strings.IndexByte(t, '\n'); i >= 0 {
		t = t[i+1:]
	}
	if i := strings.LastIndex(t, "```"); i >= 0 {
		t = t[:i]
	}
	return []byte(strings.TrimSpace(t))
}

// newlineTerminated gives the file the newline an editor, a diff and a shell
// prompt all expect to find at the end of one.
func newlineTerminated(data []byte) []byte {
	if len(data) == 0 || data[len(data)-1] == '\n' {
		return data
	}
	return append(data, '\n')
}

// validateCatalog parses a candidate the way the loader will read it, and
// checks the things that are wrong on their face — before they become a file
// that every later command reads and none of them explains.
//
// Unknown keys are an error here rather than the warning the loader gives: a
// misspelled key in a file a machine just wrote is a mistake, and the loader's
// warning would scroll past in the middle of a run.
func validateCatalog(data []byte) (*svc.Config, error) {
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	var cfg svc.Config
	if err := dec.Decode(&cfg); err != nil {
		return nil, err
	}
	// `x-` keys are a catalog's own annotations and are kept; anything else the
	// decoder let through is a key nothing here reads, which in a file just
	// written is a misspelling.
	if unknown := cfg.DropUnknownKeys(); len(unknown) > 0 {
		return nil, fmt.Errorf("unknown field %s", strings.Join(unknown, ", "))
	}

	if len(cfg.Processes) == 0 {
		return nil, errors.New("processes: is empty")
	}
	for name := range cfg.Processes {
		// harness:ignore code-quality-r04: whitespace-only process name is invalid
		if strings.TrimSpace(name) == "" {
			return nil, errors.New("a process name is empty")
		}
	}
	// The loader warns about a catalog that contradicts itself and then runs it
	// anyway, because a warning never stops work that was already going. A file
	// a machine has just written is a different case: nothing is running yet,
	// and a message here is read rather than scrolled past.
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	return &cfg, nil
}

// showCatalog reads back what was just written and reports it the way list
// does. The point is the port column: a catalog whose port keys are wrong
// resolves no ports, and that is worth knowing now rather than at the first
// start.
func showCatalog(o *Options, dir, target string) error {
	cfg, err := svc.Load(svc.LoadOptions{
		Repo: dir, WorkDir: dir, Explicit: target, Stderr: o.streams.ErrOut,
	})
	if err != nil {
		return fmt.Errorf("wrote %s, but it does not load: %w", svc.CatalogFile, err)
	}
	names, err := cfg.Resolve(nil)
	if err != nil {
		return err
	}
	rt := svc.NewRuntime(svc.Options{
		Config: cfg, Out: o.streams.Out, ErrOut: o.streams.ErrOut,
		Paint: colorizer(colorEnabled()).status,
	})
	return renderResults(o.streams.Out, "table", rt.List(names))
}

// indent puts the agent's answer under the error that rejected it, so a failure
// shows what it was rejecting instead of only saying that it did.
func indent(data []byte) string {
	lines := strings.Split(string(data), "\n")
	for i, l := range lines {
		lines[i] = "  " + l
	}
	return strings.Join(lines, "\n")
}
