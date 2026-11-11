// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

// Package compose implements the `harness compose` command group: build, start,
// stop, restart, list and logs for the local OneX backend services.
//
// # One MCP tool, six local verbs
//
// The parent command is the only thing registered as an MCP tool. It carries an
// --action enum and takes the service names positionally, so a model sees one
// tool with a small, uniform parameter set. The six verb subcommands exist for
// the local command line — they read better and give each verb its own help —
// and are excluded from MCP with cobrax.AnnotationMCPTool, which the tool
// registrar honours before any selector runs.
//
// Parent and verbs share one Options struct and one implementation: a verb
// subcommand pins the action and calls the same run(). There is no second code
// path to drift.
package compose

import (
	"context"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/feizaonet/cobrax"
	"github.com/spf13/cobra"
	"golang.org/x/term"
	"k8s.io/cli-runtime/pkg/genericiooptions"

	cmdutil "code.feizaonet.com/ai/harness/internal/harness/cmd/util"
	"code.feizaonet.com/ai/harness/internal/harness/render"
	svc "code.feizaonet.com/ai/harness/internal/harness/service"
	"code.feizaonet.com/ai/harness/internal/harness/service/api"
	"code.feizaonet.com/ai/harness/internal/harness/store"
)

// actions lists the lifecycle verbs, in the order help and completion show.
var actions = []string{
	svc.ActionBuild, svc.ActionStart, svc.ActionStop,
	svc.ActionRestart, svc.ActionList, svc.ActionLogs,
}

// actionSchema is the JSON Schema cobrax emits for --action. An enum, not a
// free string: a model that is about to stop a process should be choosing from
// a closed set, not spelling.
const actionSchema = `{"type":"string","enum":["build","start","stop","restart","list","logs"],` +
	`"description":"Which lifecycle action to perform. list is read-only; logs shows the tail of a service log; build compiles; start launches and waits until the service is serving and then returns, leaving the services unsupervised; stop terminates it; restart is stop-then-start, which the command line spells as start --restart."}`

// argDesc documents the positional service list for both help and the MCP tool
// schema (cobrax reads the cobrax.arg.0 annotation).
const argDesc = "Service names to act on, e.g. 'iam agent'. Omit to act on every service in scope."

const composeLong = `Manage the local OneX backend services: build, start, up, stop, list, logs.

The action to perform is --action (or a verb subcommand). Each name below is
also the value of --action, except init, which is a verb only — it is local, and
no model reaches it (see below). restart is an --action and nothing more: the
word is kept for callers that already send it, and the command it performs is
spelled "start --restart".

  list      report every service — state, port, pid, start time, binary age.
            Read-only. (Alias: ls)
  logs      show the tail of a service's log (--tail N). (Alias: log)
  build     compile binaries with one build invocation. (Alias: b)
  start     launch services and wait until each is really serving, then return.
            The supervisor that does the launching is the process that ran this
            command, so what it leaves behind is nobody's.
  up        stay and supervise: restart what fails, take down what stops
            answering, and report what went wrong for good. Foreground, with a
            live board when there is a terminal to draw it on.
  stop      terminate services, process group first, then escalate. (Alias: down)
  init      work out this repository's service catalog and write .harness.yaml.
            Local only — it drives a Claude Code agent over the checkout, which
            is not something a model should be able to start with a flag.
            (Alias: setup)

# start or up: the one question that separates them

Two of these verbs start services, and what separates them is not how much they
start but who is still watching when they return:

                        nothing stopped first   stopped first
  nobody watching       start                   start --restart
  something watching    up                      (up's own restart policy)

start brings services up, waits until each is really serving, and returns. What
it leaves behind is nobody's: nothing brings a service back when it exits, and
nothing takes down one that stops answering. That is the right shape for a
script that starts something and then uses it, and the wrong one for a service
that has to still be there in the morning. A run of start that leaves something
unsupervised says so when it returns, in case that was not what was meant.

up is the other half of that pair: it stays in the foreground and supervises,
which is the only way anything here gets restarted after it fails. It takes a
lock on the checkout, so it is one supervisor per checkout — and with -a it is
one per checkout for every registered one at once, each with its own lock and
its own socket, under one board.

There used to be a third verb, restart, which was stop-then-start. It is gone
because it was never a third thing: it is start with the stop half switched on,
and reading it as a sibling of up is how a supervised stack gets quietly left
unsupervised. "harness compose restart" and "rs" still run, and now say so.

List hides the DETAIL column by default; "list -o wide" shows it. The state
word in the table is coloured in a terminal — green running, cyan for a service
this command did not start, red for one that is broken or whose port is held by
something else, yellow for one with no binary yet. The colour is the only thing
NO_COLOR or a redirected stdout turns off; the word itself is always there.

"harness cmp" is short for "harness compose".

Naming services limits the action to them ("iam agent"); with none named, every
catalogued service is acted on. The catalog comes from
<onex-checkout>/.harness.yaml, overlaid by the "service:" block of
~/.harness/harness.yaml. When those are absent the built-in defaults apply, and
the checkout is found by walking up from the working directory (or from
--namespace / ONEX_REPO_ROOT).

# -a/--all: every namespace, not just this one

A namespace is one checkout's catalog — one directory, one set of services, one
log directory. By default it is the one this directory resolves to. -a acts on
every namespace this machine has registered instead, which is what makes it
possible to stop or inspect a service from anywhere, without first working out
which directory it lives in. Each checkout is registered the first time a
command resolves it; the list is a readable file you may edit, at
~/.harness/namespaces.yaml.

Naming a service under -a means you have one service in mind, so a name that
exists in more than one namespace is refused rather than guessed at — the error
names the ones it found and you pick with --namespace <name>. With no names,
nothing is refused: -a covers everything, and the table grows a NAMESPACE column
to keep the two rows called "agent" apart.

# -n/--namespace: which checkout

--namespace names the one to act on, in either of the two ways a checkout can be
named: a namespace this machine has registered — the NAMESPACE column of a list
-a, or a name the ambiguity errors above print — or the directory of one. It is
the only way to act on a checkout from a directory that is not its own; a
directory passed here is looked for the way the working directory is (its
.harness.yaml, or the onex checkout itself). ONEX_REPO_ROOT and a "repo:" key in a
config file say the same thing for a shell that would rather say it once.

Which of the two a value is depends on how it is written, because a name and a
directory of the same name are two different checkouts: a bare word is a name
(-n onex is the namespace), and a directory is written as a path (-n ./onex).
Run from a directory that has a subdirectory called onex, the bare word means
the namespace, and the run says so when the two are not the same place.

One verb reads -a in a way of its own, and only because it owns processes. up
supervises: it takes a lock per checkout, opens a socket per checkout and keeps a
log directory per checkout, so "-a up" is one supervisor per registered checkout
under one board rather than several selections in one run. That is why -a is
refused for up over TCP (one address cannot serve several supervisors) and why
the board names its rows by namespace ("onex/agent"), while everything else about
it is the same reading: the registry is the scope and the names narrow it — "up
-a iam" supervises iam in every checkout that defines one. (init refuses -a
outright: it writes the catalog of the directory it is run in.)

Two namespaces that define a service of the same name are usually two different
services, and they run side by side: each resolves its own service's config file,
and the port comes out of that file. They collide only when those files give one
port — two working copies of the same repository, or a service whose machine
config is missing the key the port lives under and both fall back to the same
built-in number. A machine holds one of each port, so at most one of them can be
listening: "start" refuses the ones that come second, and "stop" is unmoved by it —
stopping something that is not running is a no-op. --force under -a takes a port
from another namespace's process, which is occasionally what you mean and never
what you meant by accident.

List is honest about the difference between "a process exists" and "the service
is serving": the process is matched by pid AND start time (a recycled pid is not
mistaken for ours), and the port is only reported as ours when the process
holding it is this service's own binary. Run "harness compose list --help" for
what each column and state means.

A service counts as started only when it answers GET /healthz with 200 — or, for
the payment fixture that has no health endpoint, when its port is listening —
and only then if the listener is the binary this command meant to start.
ox-jobserver is stricter: its /healthz answers before it holds its lease, so it
is started only once its log says "Successfully started watch server".

Stopping signals the whole process group (every service here is launched in its
own session), SIGTERM first and SIGKILL only after the grace period. It also
stops a copy of the same binary that this command did not launch, but never a
process belonging to something else — a foreign listener is reported, not
killed, unless --force says to take the port back. "stop" and "start --restart"
both take --force; it applies to the stop half, and never to harness itself or
the process that started it (see "compose stop --help"). --force on a start
that is not also a restart is refused rather than implied, because the two
decisions are not the same one.

For machine/LLM consumption prefer -o json.`

const composeExample = `  # Every service that needs starting
  harness compose start

  # Just two of them
  harness compose start iam agent

  # Keep them up, restarting whatever fails
  harness compose up

  # What is running right now, as data
  harness compose ls -o json

  # Rebuild, then replace what is already running
  harness compose start --restart --build iam

  # Bring one back even though something else holds its port
  harness compose start --restart --force agent

  # The last 100 log lines of one service
  harness compose log iam --tail 100

  # Rebuild everything, then restart everything
  harness compose start --restart --build

  # From anywhere: every namespace this machine has registered
  harness compose ls -a

  # From anywhere: one namespace, by the name it is registered under
  harness compose ls -n onex

  # The one service called agent, and every namespace that defines it
  harness compose -a ls agent

  # From anywhere: whichever namespace has iam, supervised
  harness compose -a up iam`

// Options holds the flags shared by the parent command and the verb
// subcommands. A verb pins Action; the parent takes it from --action.
type Options struct {
	// Action is the lifecycle verb. Only the parent registers --action.
	Action string
	// Services is the positional service list; empty means every service.
	Services []string

	// All is -a/--all: act on every namespace registered on this machine,
	// instead of the one this directory resolves to. It is the parent's
	// persistent flag, so every verb takes it and so does the MCP tool.
	All bool

	Tail   int
	Follow bool
	DryRun bool
	Output string

	// Errors and Since are the logs filters: only error lines, and only what was
	// written inside a window. Since stays a string because the flag takes `1d`
	// and `1w`, which a duration-typed flag cannot (cobrax pins a regexp on the
	// type, and that regexp has no d in it).
	Errors bool
	Since  string

	// Conveniences registered only on the verb subcommands, so the MCP tool's
	// schema stays small. Force is the sharpest of them: it lives on the verbs
	// that end in a stop — stop, and start when it is also a restart — and never
	// on the MCP tool, so a model cannot talk itself into killing a process this
	// command cannot account for. On start it is refused outright unless
	// --restart is there, because "make sure this is up" must not quietly become
	// "kill whatever is holding the port".
	//
	// Overwrite is init's and is deliberately not Force. Force takes a port back
	// from another process; replacing a catalog file is a different decision,
	// and one word for both would make the group's sharpest flag ambiguous.
	BuildMode bool
	// RestartMode is `start --restart`: stop the selection first, then start it.
	// It is a flag and not a verb because it is not a third kind of thing to do.
	// start already answers "does anything watch them when this returns?" with
	// "no", and the stop half only changes what happens on the way in.
	RestartMode bool
	Force       bool
	Overwrite   bool
	History     int

	// Namespace is -n/--namespace: the checkout to act on, named as a registered
	// namespace or as a directory. It is one string for both because a namespace
	// is the label a checkout is registered under, and the path is the same
	// checkout said the long way. Which of the two a value means is decided by how
	// it is written — a bare word is a name, a path is a path — and not by trying
	// the directory first, which is what made `-n onex` mean a Helm chart of the
	// same name (see locateRepo).
	Namespace     string
	ServiceConfig string

	// AllowEnvCmds is consent to run the commands a catalog declares in
	// `env_cmds`. Like Force it is a verb-level flag and never on the MCP tool:
	// it is the one setting in a catalog that is code rather than a name, so it
	// is asked for at the moment somebody is running something, not carried
	// around by default.
	AllowEnvCmds bool

	// Status narrows the list to the states named, and Quiet prints only the
	// names. Both belong to the one verb that reports state: they are what a
	// script asks with, and everything they can say is already in the table.
	Status []string
	Quiet  bool

	// RevealSecrets belongs to the config verb: by default the values of
	// credential-shaped variables are masked, because this is the command whose
	// output gets pasted somewhere.
	RevealSecrets bool

	// Passthrough is what the caller put after the service name, for the two
	// verbs that hand it to another program: the command `exec` runs, and the
	// extra arguments `run` appends. It is not a set of arguments to harness,
	// which is why it is not part of Services.
	Passthrough []string

	// ConfigOutput is config's own --output.
	//
	// It is a field of its own rather than a second default on Output, because
	// Output is one variable shared by every verb's flag: registering a second
	// flag on it with a different default would change that variable for all of
	// them, and `compose list` would print yaml.
	ConfigOutput string

	// Groups narrows a selection to the services carrying one of these labels.
	// It is registered on the two verbs that act on a set rather than on one —
	// up and list — and an empty value is no filter, which is what leaves every
	// other verb's behaviour alone.
	Groups []string

	// PromptOnly belongs to the init verb: it prints what the agent would be
	// asked and runs nothing, which is the only way to review a prompt that is
	// otherwise buried in a subprocess.
	PromptOnly bool
	// Migrate belongs to the init verb too: it rewrites a catalog written in
	// the old schema rather than asking an agent to write a new one.
	Migrate bool

	factory cmdutil.Factory
	streams genericiooptions.IOStreams
}

// NewCmdCompose returns the `compose` parent command with its verb
// subcommands. The parent is the MCP tool; each subcommand is excluded.
func NewCmdCompose(f cmdutil.Factory, ioStreams genericiooptions.IOStreams) *cobra.Command {
	o := &Options{factory: f, streams: ioStreams}

	cmd := &cobra.Command{
		Use:     "compose [flags] [service...]",
		Aliases: []string{"cmp"},
		Short:   "Manage the local OneX backend services",
		Long:    composeLong,
		Example: composeExample,
		Args:    cobra.ArbitraryArgs,
		// The lifecycle prints its own, better-targeted errors; cobra's usage
		// dump after each one would bury them.
		SilenceUsage:      true,
		DisableAutoGenTag: true,
		Annotations: map[string]string{
			cobrax.AnnotationTitle:           "OneX local services",
			cobrax.AnnotationReadOnly:        "false",
			cobrax.AnnotationDestructive:     "true",
			cobrax.AnnotationIdempotent:      "false",
			cobrax.AnnotationOpenWorld:       "false",
			cobrax.AnnotationArgPrefix + "0": argDesc,
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			o.Services = args
			if !validAction(o.Action) {
				return cmdutil.UsageErrorf(cmd, "--action %q is not one of %s",
					o.Action, strings.Join(actions, ", "))
			}
			return run(cmd, o, o.Action)
		},
	}

	// The two scope flags are persistent, so every verb takes them and so does
	// the parent — which is the form a model sees, since the parent is the one
	// MCP tool. --all is a deliberate exception to the rule that keeps the sharp
	// flags (--force) off the tool: what it widens is the scope of a verb the
	// model could already ask for, and the schema says so.
	//
	// --namespace goes with it because without it -a is half-wired over MCP: the
	// ambiguity error tells the caller to narrow with --namespace, and a flag
	// the error can name has to be one the caller could have passed. They are
	// the same kind of widening — both decide which catalog is read, and a
	// catalog carries the command a build runs — so exposing one and not the
	// other would buy nothing but an inconsistency.
	//
	// -n is the namespace's shorthand and not --tail's, even though tail(1)
	// would claim it: pflag admits one shorthand per letter, and this flag is
	// registered on the parent as persistence while --tail is registered twice,
	// once for the parent's --action logs and once on the logs verb. The
	// narrower scope does not win that. `compose logs --tail N` is also the form
	// kubectl and docker taught, so nothing is lost but a habit.
	cmd.PersistentFlags().BoolVarP(&o.All, "all", "a", false, allUsage)
	_ = cmd.PersistentFlags().SetAnnotation("all", "jsonschema", []string{allSchema})
	cmd.PersistentFlags().StringVarP(&o.Namespace, "namespace", "n", "", namespaceUsage)
	_ = cmd.PersistentFlags().SetAnnotation("namespace", "jsonschema", []string{namespaceSchema})

	cmd.Flags().StringVar(&o.Action, "action", svc.ActionList,
		fmt.Sprintf("Action to perform: %s", strings.Join(actions, "|")))
	addLogFlags(cmd, o, "logs: ")
	addDryRunFlag(cmd, o)
	cmd.Flags().StringVarP(&o.Output, "output", "o", "table", outputUsage)
	cmdutil.RegisterEnumCompletion(cmd, "action", actions)
	cmdutil.RegisterEnumCompletion(cmd, "output", render.FormatsWide)
	_ = cmd.Flags().SetAnnotation("action", "jsonschema", []string{actionSchema})

	cmd.AddCommand(
		newCmdInit(o),
		newCmdBuild(o),
		newCmdStart(o),
		newCmdUp(o),
		newCmdStop(o),
		newCmdRestart(o),
		newCmdList(o),
		newCmdConfig(o),
		newCmdExec(o),
		newCmdRun(o),
		newCmdPause(o),
		newCmdUnpause(o),
		newCmdLogs(o),
		newCmdAPI(o),
	)
	return cmd
}

// verbAnnotations marks a verb subcommand as local-only. cobrax's registrar
// honours AnnotationMCPTool before any selector, so the marker is the whole
// mechanism — there is no allow/deny list to keep in sync.
func verbAnnotations(title string) map[string]string {
	return map[string]string{
		cobrax.AnnotationMCPTool:         "false",
		cobrax.AnnotationTitle:           title,
		cobrax.AnnotationArgPrefix + "0": argDesc,
	}
}

func validAction(a string) bool {
	for _, x := range actions {
		if x == a {
			return true
		}
	}
	return false
}

// addServiceConfigFlag registers the one flag that really is local to the verbs.
//
// Every other flag that says where the catalog comes from is on the parent, so
// that the MCP tool can use it; this one names a file rather than a checkout
// harness knows about, and it is a thing a person does while editing a catalog,
// not a thing to ask a model for.
func addServiceConfigFlag(cmd *cobra.Command, o *Options) {
	cmd.Flags().StringVar(&o.ServiceConfig, "service-config", "",
		"Path to an explicit service catalog file (highest priority)")
}

// outputUsage is shared by the parent and the verbs so the two cannot drift.
const outputUsage = "Output format: table, wide, json, yaml (wide adds the columns that do not fit)"

// allUsage is -a/--all. It is registered once, on the parent, as a persistent
// flag, so there is no second wording to keep in step.
const allUsage = "Act on every registered namespace, not just the one this directory resolves to (compose up supervises all of them at once, each with its own lock and socket)"

// allSchema is what the MCP tool says about --all. The tool description has no
// room for the parts that matter — that a name in two namespaces is refused
// rather than guessed at, and that two services sharing a name share a port —
// and a model that discovers either by experiment has already acted.
const allSchema = `{"type":"boolean","description":"Act on every OneX checkout registered on this machine instead of the single one the working directory resolves to. With service names given, a name that exists in more than one namespace is refused rather than guessed at; narrow it with --namespace. (compose up is the exception, because it supervises rather than acting on a selection: there, -a is one supervisor per registered checkout, and a name two of them define is supervised in both.) With none given, every service of every namespace is selected; note that when two namespaces resolve a service onto one port — which is what happens when they are two working copies of the same repository — only one of them can be serving. Services that merely share a name are different services and run side by side."}`

// sinceSchema tells the MCP tool what --since takes. Unattended, a model would
// try a bare number, or an absolute timestamp, and the flag takes neither.
const sinceSchema = `{"type":"string","description":"Show only what was written within the last window, e.g. 30m, 2h, 1d, 1w, or a sum like 1h30m or 2d12h. Not an absolute date. Without --tail the window bounds the output; it cannot be combined with --follow."}`

// namespaceUsage and namespaceSchema word -n/--namespace once, for the parent
// and the verbs that inherit it.
const namespaceUsage = "Which checkout to act on: a registered namespace by name, or its directory written as a path"

const namespaceSchema = `{"type":"string","description":"Which checkout to act on, as the name of a namespace harness has registered (the NAMESPACE column of a list -a) or as the directory of one written as a path (./onex, /abs/onex). A bare word is always the name: --namespace onex means the registered namespace onex, never a subdirectory of that name in the working directory — write ./onex for the directory. Defaults to the checkout the working directory resolves to. This is also how a service name that exists in more than one namespace is disambiguated: --namespace accepts the same name the ambiguity error prints."}`

// forceUsage is shared by the verbs that stopped being polite — stop, and the
// stop half of restart — so the flag means the same thing in both.
const forceUsage = "Kill every process holding the service's port, whoever started it; never harness itself"

// dryRunUsage is shared by every command that can preview, so one flag cannot
// come to be worded six ways. Whatever a verb's preview shows in particular
// belongs in that verb's Long text, not in a second copy of this string.
const dryRunUsage = "Print what would be done, and do nothing"

// buildUsage is shared by the two verbs that compose a build with a lifecycle
// action. There is no flag in the other direction — nothing on "build" reaches a
// lifecycle verb — because that would give one behaviour two spellings, and the
// pair would drift apart.
const buildUsage = "Build the selected services first"

// tailUsage and followUsage are the logs wordings. The parent registers them
// behind a "logs: " prefix (see addLogFlags), because on the parent they apply
// to a single --action; TestTheParentLogFlagsAreTheVerbFlagsPrefixed pins that
// relation, and TestAFlagNameMeansTheSameThingOnEveryCommand pins the rest.
const tailUsage = "Number of trailing lines to show"

const errorUsage = "Show only lines that are errors: a level of error, fatal or panic, " +
	"in any of the shapes these logs are written in, plus the block a dying process " +
	"leaves behind. A line that declares no level is not one — the startup banner is not an error"

const sinceUsage = "Show only what was written in the last window: 30m, 2h, 1d, 1w, or a sum " +
	"like 1h30m. Without --tail the window is the whole bound; lines with no readable " +
	"timestamp are left out; and it cannot be combined with --follow"

const followUsage = "Stream new output until interrupted. It needs a terminal, " +
	"so it is not available over MCP or through a pipe — there the command prints " +
	"the tail and says so instead of blocking; call again with a larger --tail to read further."

const groupsUsage = "Only services carrying one of these group labels"

// addGroupsFlag registers --groups on the verbs that act on a set. See
// Options.Groups for why it is not on all of them.
func addGroupsFlag(cmd *cobra.Command, o *Options) {
	cmd.Flags().StringSliceVar(&o.Groups, "groups", nil, groupsUsage)
}

func addOutputFlag(cmd *cobra.Command, o *Options) {
	cmd.Flags().StringVarP(&o.Output, "output", "o", "table", outputUsage)
	cmdutil.RegisterEnumCompletion(cmd, "output", render.FormatsWide)
}

func addDryRunFlag(cmd *cobra.Command, o *Options) {
	cmd.Flags().BoolVar(&o.DryRun, "dry-run", false, dryRunUsage)
}

// addAllowEnvCmdsFlag registers the one flag that decides whether a catalog's
// `env_cmds` run. It is on the verbs that start something and nowhere else: a
// status command has no business executing a checkout's YAML, and the flag is
// consent for a run rather than a property of a catalog.
func addAllowEnvCmdsFlag(cmd *cobra.Command, o *Options) {
	cmd.Flags().BoolVar(&o.AllowEnvCmds, "allow-env-cmds", false,
		"Run the commands the catalog declares in env_cmds (they are code from a file, so they are off by default)")
}

// listStates are the words --status accepts: the STATE column's own vocabulary,
// because a filter whose words did not match the column it filters would be a
// second thing to learn.
var listStates = []string{
	svc.StateRunning, svc.StateUnmanaged, svc.StateForeign, svc.StateCrashed,
	svc.StateStopped, svc.StateNoBin, svc.StateNoPort,
}

// addListFlags registers the two flags a script asks with.
func addListFlags(cmd *cobra.Command, o *Options) {
	cmd.Flags().StringSliceVar(&o.Status, "status", nil,
		"Only show these states: "+strings.Join(listStates, ", ")+" (comma-separated, repeatable)")
	cmdutil.RegisterEnumCompletion(cmd, "status", listStates)
	cmd.Flags().BoolVarP(&o.Quiet, "quiet", "q", false, "Only print the service names, one per line")
}

// addLogFlags registers --tail and --follow with one wording each. prefix is ""
// on the logs verb and "logs: " on the parent, where the flags apply to only one
// --action and the prefix is the only thing that says so.
//
// --tail has no shorthand: tail(1)'s -n belongs to --namespace here, because
// that flag is on every verb and a line count is on one (see the registration
// on the parent for the whole reason).
func addLogFlags(cmd *cobra.Command, o *Options, prefix string) {
	cmd.Flags().IntVar(&o.Tail, "tail", 50, prefix+tailUsage)
	cmd.Flags().BoolVarP(&o.Follow, "follow", "f", false, prefix+followUsage)
	cmd.Flags().BoolVar(&o.Errors, "error", false, prefix+errorUsage)
	cmd.Flags().StringVar(&o.Since, "since", "", prefix+sinceUsage)
	_ = cmd.Flags().SetAnnotation("since", "jsonschema", []string{sinceSchema})
}

// run is the single implementation every action goes through. It resolves the
// scope once — one namespace, or every registered one under -a — and then hands
// each namespace to its own Runtime, because a Runtime is bound to one catalog
// and every path it derives comes from that catalog.
func run(cmd *cobra.Command, o *Options, action string) error {
	if err := checkCombinations(cmd, o, action); err != nil {
		return err
	}

	// Parsed before the scope is resolved: a mistyped window should be reported
	// as a mistyped window, not after a catalog has been read and a registry
	// possibly written.
	var logOpts svc.LogOptions
	if action == svc.ActionLogs {
		var err error
		if logOpts, err = logOptions(o, cmd.Flags().Changed("tail"), time.Now()); err != nil {
			return cmdutil.UsageErrorf(cmd, "%v", err)
		}
	}

	scope, err := svc.ResolveTargets(svc.TargetOptions{
		All:       o.All,
		Namespace: o.Namespace,
		Explicit:  o.ServiceConfig,
		Names:     o.Services,
		Stderr:    o.streams.ErrOut,
	})
	if err != nil {
		return cmdutil.UsageErrorf(cmd, "%v", err)
	}

	ctx := cmd.Context()
	if ctx == nil {
		ctx = context.Background()
	}

	// json/yaml is a machine payload: the progress lines a human wants would
	// corrupt it, so the runtime is silent and only the result is printed.
	quiet := !render.IsTable(o.Output)
	nsWidth, svcWidth := measure(scope)

	// The lease is one question that is deliberately not asked per namespace —
	// jobserver's lock belongs to the machine — so it is taken from the raw
	// store while every other call goes through a view scoped to one namespace.
	var lease svc.Lease
	var base *store.Store
	if s := o.factory.Session().Store; s != nil {
		base, lease = s, s
	}

	units := make([]unit, 0, len(scope))
	results := make([]svc.Result, 0, len(scope))
	for _, t := range scope.Ordered(action) {
		rt, ok := o.buildRuntime(t, base, lease, quiet, nsWidth, svcWidth)
		if !ok {
			// A namespace that will not load is a failure of the run and not a
			// note on stderr: -a was asked to act on every registered namespace,
			// and one of them could not be acted on. Saying so in a result is
			// what makes the exit code honest.
			results = append(results, unavailableResult(t))
			continue
		}
		if action == svc.ActionLogs {
			units = append(units, unit{target: t, rt: rt})
			continue
		}
		names := t.Names
		if len(o.Groups) > 0 {
			// Neither group nor namespace is the other: this narrows what a
			// namespace already selected, and a filter matching nothing is a
			// usage error rather than a run that quietly did nothing.
			filtered, ferr := filterGroups(t.Config, names, o.Groups)
			if ferr != nil {
				return cmdutil.UsageErrorf(cmd, "%v", ferr)
			}
			names = filtered
		}
		// Stamped here rather than in the Runtime: the label lives in the
		// registry, which is the command layer's, and the Runtime acts in a
		// namespace without needing to know what it is called.
		rs := runIn(ctx, rt, action, names, o)
		for i := range rs {
			rs[i].Namespace = t.Namespace.Name
		}
		results = append(results, rs...)
	}

	if action == svc.ActionLogs {
		return runLogs(cmd, ctx, units, o, logOpts)
	}

	if action == svc.ActionList {
		// The filter runs before anything is printed, and before the exit code is
		// decided: a list narrowed to nothing is an answer, not a failure, and a
		// caller asking "is anything crashed?" should get an empty output and a
		// zero status.
		filtered, err := filterStatus(cmd, results, o.Status)
		if err != nil {
			return err
		}
		results = filtered
		if o.Quiet {
			return printNames(o.streams.Out, results)
		}
	}

	switch {
	case action == svc.ActionList && o.History > 0:
		if err := renderListWithHistory(o, units, results); err != nil {
			return err
		}
	case quiet || action == svc.ActionList:
		if err := renderResults(o.streams.Out, o.Output, results); err != nil {
			return err
		}
	}

	// The ownership line, and the one place the two commands that start things
	// are told apart at the moment somebody could have picked wrong. The guard
	// is asked here as well as inside the note because the guard is also what
	// keeps a list or a stop from probing for supervisors it has no use for.
	//
	// It goes to stderr: stdout is the payload, and the note is not part of it.
	if action == svc.ActionStart || action == svc.ActionRestart {
		if note := unsupervisedNote(action, results, supervisedNamespaces(scope), o.Output); note != "" {
			fmt.Fprint(o.streams.ErrOut, note)
		}
	}

	if n := countFailed(results); n > 0 {
		return fmt.Errorf("%d of %d service actions failed%s", n, len(results), failureHint(results, scope))
	}
	return nil
}

// unit is one namespace with the Runtime that carries out the action in it.
// Everything a verb does happens through one of these, and the namespace's name
// is on it because that is what the output has to say beside each line.
type unit struct {
	target svc.Target
	rt     *svc.Runtime
}

// runIn is one namespace's share of an action: the switch that used to be run's
// whole body, called once per namespace.
func runIn(ctx context.Context, rt *svc.Runtime, action string, names []string, o *Options) []svc.Result {
	switch action {
	case svc.ActionList:
		return rt.List(names)
	case svc.ActionBuild:
		// Compile and stop. Rebuilding and putting it live is one command, but
		// it is spelled on the verb that does the putting-live (start --build,
		// restart --build): a build is a phase of a lifecycle action, not an
		// action that reaches back into one.
		return rt.Build(ctx, names)
	case svc.ActionStart:
		if o.BuildMode {
			// The build happens inside the namespace, not once in front of the
			// loop: a build compiles one checkout's binaries, and running it
			// against a single --namespace would put the other namespaces' services
			// live on whichever build was already there.
			built := rt.Build(ctx, names)
			if anyFailed(built) {
				return built
			}
			return append(built, rt.Start(ctx, names)...)
		}
		return rt.Start(ctx, names)
	case svc.ActionStop:
		return rt.Stop(ctx, names)
	case svc.ActionRestart:
		if o.BuildMode {
			built := rt.Build(ctx, names)
			if anyFailed(built) {
				return built
			}
			return append(built, rt.Restart(ctx, names)...)
		}
		return rt.Restart(ctx, names)
	}
	return nil
}

// buildRuntime wires one namespace for the lifecycle: its catalog, its slice of
// the local database (already scoped to it), and the two widths the caller
// measured across the whole run. It reports false for a namespace that would
// not load.
func (o *Options) buildRuntime(t svc.Target, base *store.Store, lease svc.Lease, quiet bool, nsWidth, svcWidth int) (*svc.Runtime, bool) {
	if t.Config == nil {
		return nil, false
	}

	// The store reaches the lifecycle already scoped to the namespace, so no
	// call site there has to remember which one it is in — and an unscoped
	// handle does not compile, so a new call site cannot forget either.
	var st svc.StateStore
	if base != nil {
		st = base.ForCheckout(store.NamespaceKey(t.Config.RepoRoot()))
	}

	// A running supervisor is consulted when there is one, and not otherwise.
	// Reachable answers by asking, not by connecting: a socket file outlives the
	// process that made it, and a caller that believed the file would wait for a
	// connection timeout on every command. When there is no supervisor this
	// returns an error immediately and the Runtime answers from the rows, which
	// is what it did before there was a control surface.
	var sup svc.Supervisor
	if c, err := api.Reachable(t.Config); err == nil {
		sup = c
	}

	// The label is always set — it names this namespace's log directory — and
	// the width is what asks for it to be printed. Zero means the run covers one
	// namespace, where a column of the same word is noise and would change the
	// output of every command that existed before -a.
	return svc.NewRuntime(svc.Options{
		Config:         t.Config,
		Store:          st,
		Lease:          lease,
		Supervisor:     sup,
		Out:            o.streams.Out,
		ErrOut:         o.streams.ErrOut,
		DryRun:         o.DryRun,
		Force:          o.Force,
		AllowEnvCmds:   o.AllowEnvCmds,
		Quiet:          quiet,
		Paint:          colorizer(colorEnabled()).status,
		Namespace:      t.Namespace.Name,
		NamespaceWidth: nsWidth,
		ServiceWidth:   svcWidth,
	}), true
}

// measure is the column layout for a run that may span namespaces: one width
// per column, taken across everything the run will touch, so the output reads as
// one table instead of one per namespace.
//
// A single-namespace run measures nothing and passes nothing, which is what
// keeps its output byte-identical to what it was before -a existed: there the
// Runtime measures its own service column, as it always has.
func measure(scope svc.Targets) (nsWidth, serviceWidth int) {
	if !scope.Multi() {
		return 0, 0
	}
	for _, t := range scope {
		nsWidth = max(nsWidth, len(t.Namespace.Name))
		for _, n := range t.Names {
			serviceWidth = max(serviceWidth, len(n))
		}
	}
	return nsWidth, serviceWidth
}

// unavailableResult is what a namespace that would not load contributes. It is a
// failed Result rather than a warning so it reaches the JSON payload, the table
// and the exit code — a run that could not cover part of its scope must not
// report success.
func unavailableResult(t svc.Target) svc.Result {
	return svc.Result{
		Namespace: t.Namespace.Name,
		Service:   t.Namespace.Name,
		Summary:   svc.StateFailed,
		Failed:    true,
		Cause:     svc.CauseNamespaceUnavailable,
		Detail:    t.Err.Error(),
	}
}

// checkCombinations refuses what has no meaning: the flag pair that cannot both
// be meant, and the one word that stopped being a second spelling of
// "everything".
//
// Everything else composes. In particular -a with --namespace is not a conflict but
// a narrowing, and it has to work: it is what the ambiguity error tells the user
// to type.
func checkCombinations(cmd *cobra.Command, o *Options, action string) error {
	// "all" used to mean every service in the catalog. It is one letter and one
	// dash from -a/--all meaning every namespace, and the two differ by how much
	// of the machine they touch, so they must not share a word. Saying so is the
	// whole of the removal: an unknown name is otherwise reported as an unknown
	// name, which is a worse answer to a user who thought they knew this word.
	for _, name := range o.Services {
		if name == "all" {
			return cmdutil.UsageErrorf(cmd,
				"%q is not a service name; -a/--all covers every registered namespace, and omitting the names covers every service of one", name)
		}
	}

	// An explicit catalog file is one namespace's catalog; -a is about having
	// more than one.
	if o.All && o.ServiceConfig != "" {
		return cmdutil.UsageErrorf(cmd, "-a/--all acts on every namespace, and --service-config names exactly one catalog")
	}

	// --force takes a port back from whatever holds it, which is a decision to
	// kill something. On the verbs that stop, that is what the flag is for. On a
	// start that is not also a restart there is no stop half to apply it to, and
	// the innocent reading of "start --force" — make sure this is up, harder —
	// is not what it would do. So it is refused here rather than quietly
	// switching the stop half on: the two decisions are different ones, and a
	// flag that makes them for the reader is how "start" becomes a verb nobody
	// can predict.
	if o.Force && action == svc.ActionStart {
		return cmdutil.UsageErrorf(cmd,
			"--force applies to the stop half of a restart; add --restart to stop the services first")
	}
	return nil
}

// failureHint is what goes under "error: N of M failed": the namespaces the
// command actually read its paths from, and the one fix that covers the
// failures it can explain.
//
// It is said once, at the end, because the failures it explains are the ones
// that arrive a dozen times at once — a missing binary says the same thing on
// every line, and a prefix repeated twelve times is how a wrong --namespace hides.
// For the same reason the "no binary there" advice is printed once, and only
// when every failing namespace needs it: said per namespace it would be the
// wall of text it is meant to replace.
func failureHint(results []svc.Result, scope svc.Targets) string {
	causes := map[string]int{}
	namespaces := map[string]bool{}
	for _, r := range results {
		if r.Failed {
			causes[r.Cause]++
			namespaces[r.Namespace] = true
		}
	}

	var b strings.Builder
	if len(scope) == 1 {
		fmt.Fprintf(&b, "\n       checkout in use: %s", scope[0].Config.RepoRoot())
	} else {
		b.WriteString("\n       namespaces in use:")
		for _, t := range scope {
			if !namespaces[t.Namespace.Name] {
				continue
			}
			path := t.Namespace.Path
			if t.Config != nil {
				path = t.Config.RepoRoot()
			}
			fmt.Fprintf(&b, "\n         %s  %s", t.Namespace.Name, path)
		}
	}

	if causes[svc.CauseNoBinary] > 0 {
		// Every failure being "no binary" is what makes one sentence cover all
		// of them. A run where only some failed has causes that differ, and the
		// sentence would be advice for a problem the other lines do not have.
		only := len(causes) == 1 && causes[svc.CauseNoBinary] == countFailed(results)
		if only {
			b.WriteString("\n       no binary there — \"harness compose build\" builds them; " +
				"--namespace (or ONEX_REPO_ROOT) points at another checkout")
		}
	}
	return b.String()
}

func renderResults(w io.Writer, format string, results []svc.Result) error {
	wide := render.ParseFormat(format) == render.FormatWide
	multi := namespacesIn(results)
	paint := colorizer(colorEnabled())
	rows := make([][]string, 0, len(results))
	for _, r := range results {
		rows = append(rows, listCells(r, wide, multi, paint))
	}
	return render.RenderColor(w, format, results, listHeaders(wide, multi), rows, bool(paint))
}

// namespacesIn reports whether the results come from more than one namespace,
// which is what asks for the NAMESPACE column.
//
// It is counted from the results and not from the scope on purpose: a scope of
// three namespaces that produced results for one of them — `-a list iam` where
// only one checkout has an iam — is a one-namespace table, and a column whose
// every cell is the same word is not information, it is width.
func namespacesIn(results []svc.Result) bool {
	seen := ""
	for _, r := range results {
		if r.Namespace == "" {
			continue
		}
		if seen == "" {
			seen = r.Namespace
			continue
		}
		if r.Namespace != seen {
			return true
		}
	}
	return false
}

func dash(n int) string {
	if n <= 0 {
		return "-"
	}
	return fmt.Sprint(n)
}

// startedCell renders a process start time in local time.
func startedCell(unix int64) string {
	if unix <= 0 {
		return "-"
	}
	return time.Unix(unix, 0).Format("2006-01-02 15:04:05")
}

// listRow is a list result plus the recent lifecycle events the caller asked to
// see. It exists only for -o json/yaml, where the events are a field rather than
// a trailing section.
type listRow struct {
	svc.Result
	Events []store.ServiceEvent `json:"events,omitempty"`
}

// renderListWithHistory prints the state table and, under it, the last few
// recorded actions per service — the answer to "why is it in this state".
func renderListWithHistory(o *Options, units []unit, results []svc.Result) error {
	runtimes := make(map[string]*svc.Runtime, len(units))
	for _, u := range units {
		runtimes[u.target.Namespace.Name] = u.rt
	}

	// Keyed by (namespace, service), not by service. Two namespaces can both
	// have an "agent", and one checkout's recorded actions shown under the
	// other's name would be a plain lie about why that row reads the way it
	// does — in the one feature whose whole job is answering "why".
	events := make(map[svcKey][]store.ServiceEvent, len(results))
	for _, r := range results {
		rt := runtimes[r.Namespace]
		if rt == nil {
			continue
		}
		if evs, err := rt.Events(r.Service, o.History); err == nil && len(evs) > 0 {
			events[svcKey{r.Namespace, r.Service}] = evs
		}
	}

	if !render.IsTable(o.Output) {
		rows := make([]listRow, 0, len(results))
		for _, r := range results {
			rows = append(rows, listRow{Result: r, Events: events[svcKey{r.Namespace, r.Service}]})
		}
		return render.RenderColor(o.streams.Out, o.Output, rows, nil, nil, false)
	}

	if err := renderResults(o.streams.Out, o.Output, results); err != nil {
		return err
	}
	for _, r := range results {
		evs := events[svcKey{r.Namespace, r.Service}]
		if len(evs) == 0 {
			continue
		}
		// Named the same way the table's rows are: prefixed with the namespace
		// when the run spans more than one.
		heading := r.Service
		if r.Namespace != "" {
			heading = r.Namespace + ": " + r.Service
		}
		fmt.Fprintf(o.streams.Out, "\n%s: recent actions\n", heading)
		for _, e := range evs {
			when := time.Unix(e.At, 0).Format("2006-01-02 15:04:05")
			detail := e.Detail
			if detail != "" {
				detail = " — " + detail
			}
			fmt.Fprintf(o.streams.Out, "  %s  %s %s (%dms)%s\n", when, e.Action, e.Result, e.DurationMS, detail)
		}
	}
	return nil
}

// svcKey is what a service is identified by when more than one namespace can
// define it.
type svcKey struct{ namespace, service string }

func anyFailed(results []svc.Result) bool { return countFailed(results) > 0 }

func countFailed(results []svc.Result) int {
	n := 0
	for _, r := range results {
		if r.Failed {
			n++
		}
	}
	return n
}

// stdoutIsTerminal reports whether the process's stdout is attached to a
// terminal. cobrax captures a tool call's stdout into a buffer, so this is also
// the distinction between "a person is watching" and "a model asked".
func stdoutIsTerminal() bool {
	return term.IsTerminal(int(os.Stdout.Fd()))
}
