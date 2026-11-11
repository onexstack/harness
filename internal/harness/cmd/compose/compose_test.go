// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package compose

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"testing"

	"github.com/feizaonet/cobrax"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
	"k8s.io/cli-runtime/pkg/genericiooptions"

	svc "code.feizaonet.com/ai/harness/internal/harness/service"
)

// buildTree assembles the command group. The factory is nil on purpose: the
// tree's construction must not need one, so that listing or completing the
// commands works on a machine with no OneX configuration at all.
func buildTree(t *testing.T) *cobra.Command {
	t.Helper()
	streams := genericiooptions.IOStreams{Out: &strings.Builder{}, ErrOut: &strings.Builder{}}
	return NewCmdCompose(nil, streams)
}

func findChild(t *testing.T, parent *cobra.Command, name string) *cobra.Command {
	t.Helper()
	for _, c := range parent.Commands() {
		if c.Name() == name {
			return c
		}
	}
	t.Fatalf("subcommand %q not found", name)
	return nil
}

// mcpVisible mirrors cobrax's rule: a command reachable as an MCP tool is one
// that is runnable and not marked AnnotationMCPTool=false.
func mcpVisible(cmd *cobra.Command) bool {
	if v, ok := cmd.Annotations[cobrax.AnnotationMCPTool]; ok && v == "false" {
		return false
	}
	return cmd.Run != nil || cmd.RunE != nil || cmd.PreRun != nil || cmd.PreRunE != nil
}

func TestOnlyTheParentCommandIsAnMCPTool(t *testing.T) {
	parent := buildTree(t)

	if !mcpVisible(parent) {
		t.Fatal("the parent command must be registered as the MCP tool")
	}
	for _, c := range parent.Commands() {
		if mcpVisible(c) {
			t.Errorf("subcommand %q would also be registered as an MCP tool", c.Name())
		}
		if v := c.Annotations[cobrax.AnnotationMCPTool]; v != "false" {
			t.Errorf("subcommand %q is not excluded from MCP (annotation = %q)", c.Name(), v)
		}
	}
}

func TestEveryVerbExists(t *testing.T) {
	parent := buildTree(t)
	for _, name := range actions {
		if name == "" {
			continue
		}
		findChild(t, parent, name)
	}
}

func TestParentCarriesTheMCPParameterSurface(t *testing.T) {
	parent := buildTree(t)

	// These are what a model sees. The count stays small on purpose, but two of
	// them — --all and --namespace — are the scope, and a scope flag the tool cannot
	// pass is worse than not having it: -a's ambiguity error tells the caller to
	// narrow with --namespace, which is advice the caller has to be able to take.
	//
	// Read from LocalFlags and not Flags: this is the set cobrax builds the
	// tool's input schema from, and Flags alone does not hold the persistent
	// ones — so asserting on Flags would pass for a flag the model cannot
	// actually pass, which is the one mistake this test exists to catch.
	for _, flag := range []string{"action", "tail", "follow", "error", "since", "dry-run", "output", "all", "namespace"} {
		if parent.LocalFlags().Lookup(flag) == nil {
			t.Errorf("the MCP tool does not expose --%s", flag)
		}
	}
	// The service list is positional, so it shows up in Use rather than as a flag.
	if !strings.Contains(parent.Use, "[service...]") {
		t.Errorf("the MCP tool's Use %q does not declare the positional service list", parent.Use)
	}
	if parent.Annotations[cobrax.AnnotationArgPrefix+"0"] == "" {
		t.Error("the positional service list has no description for the MCP schema")
	}

	// The conveniences live on the local verbs only, so the tool's schema stays
	// small. --force is the sharpest of them: a model must not be able to reach
	// it, so it stays out of the MCP surface entirely.
	for _, flag := range []string{"service-config", "build", "verbose", "force"} {
		if parent.LocalFlags().Lookup(flag) != nil {
			t.Errorf("--%s should be a verb-level flag, not on the MCP tool", flag)
		}
	}
}

// TestAllIsPersistentAndInherited: -a is one flag, registered once, and the
// verbs take it because they inherit it — not because each of them declared its
// own copy of the same word.
func TestAllIsPersistentAndInherited(t *testing.T) {
	parent := buildTree(t)

	f := parent.PersistentFlags().Lookup("all")
	if f == nil {
		t.Fatal("--all is not on the parent's persistent flags, so the verbs would not inherit it")
	}
	if f.Shorthand != "a" {
		t.Errorf("--all's shorthand is %q, want a", f.Shorthand)
	}
	if f.Usage != allUsage {
		t.Errorf("--all is worded %q, want the shared %q", f.Usage, allUsage)
	}
	if schema := f.Annotations["jsonschema"]; len(schema) != 1 || !strings.Contains(schema[0], `"boolean"`) {
		t.Errorf("--all has no boolean jsonschema for the MCP tool: %v", schema)
	}

	// InheritedFlags is where a verb's copy lands, and it is the set cobra
	// parses a verb's arguments against — LocalFlags on the parent is where the
	// MCP schema reads it from. Both are asserted because they are the two
	// readers that matter and they read different sets.
	for _, c := range parent.Commands() {
		found := c.InheritedFlags().Lookup("all")
		if found == nil {
			t.Errorf("the %s verb does not inherit --all", c.Name())
		} else if found.Shorthand != "a" {
			t.Errorf("the %s verb inherited --all without its shorthand", c.Name())
		}
		if c.InheritedFlags().Lookup("namespace") == nil {
			t.Errorf("the %s verb does not inherit --namespace", c.Name())
		}
	}
}

// TestAllParsesBeforeOrAfterTheVerb pins what a persistent flag is for: both
// spellings work, and the flag reaches the verb that ran. The verbs' own
// RunE are replaced so the parse is exercised without stopping anything.
func TestAllParsesBeforeOrAfterTheVerb(t *testing.T) {
	for _, args := range [][]string{
		{"-a", "stop", "agent"},
		{"stop", "-a", "agent"},
		{"stop", "--all", "agent"},
		{"-a", "--action", "stop", "agent"},
	} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			parent := buildTree(t)

			var ran, got bool
			record := func(c *cobra.Command, _ []string) error {
				ran = true
				v, err := c.Flags().GetBool("all")
				got = v
				return err
			}
			parent.RunE = record
			findChild(t, parent, "stop").RunE = record

			parent.SetArgs(args)
			if err := parent.Execute(); err != nil {
				t.Fatalf("Execute: %v", err)
			}
			if !ran {
				t.Fatalf("Execute(%v) ran nothing", args)
			}
			if !got {
				t.Errorf("Execute(%v) left --all false", args)
			}
		})
	}
}

// TestNamespaceAndTailDoNotFightOverN is the one shorthand collision this
// command has, and it is a parse rather than a lookup because that is the only
// way it would be found otherwise: pflag panics when two flags in one set claim
// a letter, so a registration that changed its mind fails the first `compose
// logs` anyone runs, not a table of flags a test reads.
//
// -n is --namespace's because that flag is on every verb, including the ones
// that never read a log. --tail keeps the word and gives up the letter, which is
// the form kubectl and docker taught anyway.
func TestNamespaceAndTailDoNotFightOverN(t *testing.T) {
	parent := buildTree(t)

	f := parent.PersistentFlags().Lookup("namespace")
	if f == nil {
		t.Fatal("--namespace is not on the parent's persistent flags")
	}
	if f.Shorthand != "n" {
		t.Errorf("--namespace's shorthand is %q, want n", f.Shorthand)
	}
	if tail := parent.Flags().Lookup("tail"); tail != nil && tail.Shorthand != "" {
		t.Errorf("--tail on the parent still claims -%s", tail.Shorthand)
	}

	// Both orders, because that is what being persistent buys — and the logs
	// verb is the one that carries both flags at once, so it is where a
	// collision would surface.
	for _, args := range [][]string{
		{"-n", "onex", "logs", "iam", "--tail", "5"},
		{"logs", "-n", "onex", "iam", "--tail", "5"},
	} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			parent := buildTree(t)

			var ns string
			var tail int
			record := func(c *cobra.Command, _ []string) error {
				var err error
				if ns, err = c.Flags().GetString("namespace"); err != nil {
					return err
				}
				if tail, err = c.Flags().GetInt("tail"); err != nil {
					return err
				}
				return nil
			}
			parent.RunE = record
			findChild(t, parent, "logs").RunE = record

			parent.SetArgs(args)
			if err := parent.Execute(); err != nil {
				t.Fatalf("Execute: %v", err)
			}
			if ns != "onex" {
				t.Errorf("--namespace = %q, want onex", ns)
			}
			if tail != 5 {
				t.Errorf("--tail = %d, want 5", tail)
			}
		})
	}
}

// TestInitRefusesAll runs the real verb: the refusal is the first thing its RunE
// does, so nothing reaches the agent or the filesystem, and the flag the parent
// made every verb inherit is one every verb has an opinion about.
func TestInitRefusesAll(t *testing.T) {
	parent := buildTree(t)
	parent.SetArgs([]string{"init", "-a"})

	err := parent.Execute()
	if err == nil {
		t.Fatal("init -a was accepted")
	}
	if !strings.Contains(err.Error(), "-a/--all") {
		t.Errorf("init's refusal does not name the flag: %v", err)
	}
}

// TestServiceConfigRefusesAllAndNothingElse covers the one flag pair that has no
// meaning together — an explicit catalog is one namespace's, and -a is about
// having more than one — next to the pairs that do compose, including -a with
// --namespace, which is the advice the ambiguity error gives.
func TestServiceConfigRefusesAll(t *testing.T) {
	cmd := buildTree(t)
	err := checkCombinations(cmd, &Options{All: true, ServiceConfig: "catalog.yaml"}, svc.ActionList)
	if err == nil {
		t.Error("-a with --service-config was accepted")
	}
	if err := checkCombinations(cmd, &Options{All: true}, svc.ActionList); err != nil {
		t.Errorf("-a alone was refused: %v", err)
	}
	if err := checkCombinations(cmd, &Options{ServiceConfig: "catalog.yaml"}, svc.ActionList); err != nil {
		t.Errorf("--service-config alone was refused: %v", err)
	}
}

// TestAllIsNotAServiceNameHere: the word is refused with an explanation, and not
// left to fall out as an unknown name. A user who typed it thinks they know what
// it does, so "no such service" is the one answer that does not help them.
func TestAllIsNotAServiceNameHere(t *testing.T) {
	cmd := buildTree(t)

	for _, names := range [][]string{{"all"}, {"iam", "all"}} {
		err := checkCombinations(cmd, &Options{Services: names}, svc.ActionList)
		if err == nil {
			t.Errorf("services %v were accepted", names)
			continue
		}
		for _, want := range []string{"not a service name", "-a/--all", "omitting"} {
			if !strings.Contains(err.Error(), want) {
				t.Errorf("the refusal of %v does not mention %q: %v", names, want, err)
			}
		}
	}
	// A name that merely contains the word is a name.
	if err := checkCombinations(cmd, &Options{Services: []string{"all-the-things"}}, svc.ActionList); err != nil {
		t.Errorf("a real name was refused: %v", err)
	}
}

func TestOnlyTheStoppingVerbsCanForce(t *testing.T) {
	parent := buildTree(t)

	// stop ends in a stop, so it may take a port back by force. start may too,
	// but only as a restart: --force is the stop half's flag, and a start that
	// is not also a restart has no stop half for it to apply to. The rule that
	// keeps that true is TestForceOnStartNeedsRestart.
	for _, name := range []string{"stop", "restart", "start"} {
		c := findChild(t, parent, name)
		f := c.Flags().Lookup("force")
		if f == nil {
			t.Fatalf("the %s verb is missing --force", name)
		}
		if f.Usage != forceUsage {
			t.Errorf("the %s verb words --force differently: %q", name, f.Usage)
		}
	}
	// Killing a process this command cannot account for is a decision for the
	// person at the keyboard, and these verbs have no business growing it. init
	// is on the list because the flag that replaces a catalog file is
	// --overwrite: one word, one meaning, and --force is the port's.
	for _, name := range []string{"build", "list", "logs", "init"} {
		if c := findChild(t, parent, name); c.Flags().Lookup("force") != nil {
			t.Errorf("the %s verb has --force; only the stopping verbs may take a port by force", name)
		}
	}
}

// TestForceOnStartNeedsRestart is the rule that let start grow a --force
// without becoming the verb the test above used to forbid.
//
// "make sure this is up" must not quietly become "kill whatever is holding the
// port": that is a different decision, and a flag that makes it on the reader's
// behalf is how a verb stops being predictable. So --force on a start that is
// not also a restart is refused, with the one word that fixes it in the error.
func TestForceOnStartNeedsRestart(t *testing.T) {
	parent := buildTree(t)

	err := checkCombinations(parent, &Options{Force: true}, svc.ActionStart)
	if err == nil {
		t.Fatal("--force on a start that is not a restart was accepted")
	}
	for _, want := range []string{"--force", "--restart"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("the refusal does not mention %q: %v", want, err)
		}
	}
	// With a stop half to apply it to, and on the verb that always had it, the
	// flag is unchanged.
	for _, action := range []string{svc.ActionRestart, svc.ActionStop} {
		if err := checkCombinations(parent, &Options{Force: true}, action); err != nil {
			t.Errorf("--force was refused for the %s action: %v", action, err)
		}
	}
}

// TestRestartIsTheRetiredSpelling pins what the fold produced: one verb that
// answers "who is watching?", one flag for the stop half, and the old word kept
// alive only far enough that a script and a habit still work.
func TestRestartIsTheRetiredSpelling(t *testing.T) {
	parent := buildTree(t)

	f := findChild(t, parent, "start").Flags().Lookup("restart")
	if f == nil {
		t.Fatal("the start verb has no --restart, so \"stop then start\" has no spelling")
	}
	if f.Usage != restartUsage {
		t.Errorf("--restart is worded %q; want %q", f.Usage, restartUsage)
	}

	// The retired verb is still a verb — `rs` has to keep working — but it is
	// out of the list and says where it went. Both halves matter: a word that
	// vanished breaks callers, and a word still listed teaches the mistake this
	// change exists to stop.
	restart := findChild(t, parent, "restart")
	if !restart.Hidden {
		t.Error("the retired restart verb is still listed in help")
	}
	if !strings.Contains(restart.Deprecated, "start --restart") {
		t.Errorf("restart's deprecation notice does not name the new spelling: %q", restart.Deprecated)
	}
}

// TestUnsupervisedNote is the ownership line: the only thing on screen that says
// which of the two things that start services just ran. Every rule here exists
// to keep it from being said when it would be false.
func TestUnsupervisedNote(t *testing.T) {
	running := svc.Result{Service: "iam", Namespace: "onex", PID: 4321}
	failed := svc.Result{Service: "iam", Namespace: "onex", Failed: true, Action: svc.ActionStart}
	nowhere := svc.Result{Service: "iam", Namespace: "onex", Summary: svc.StateStopped}

	tests := []struct {
		name       string
		action     string
		results    []svc.Result
		supervised map[string]bool
		format     string
		want       bool
	}{
		{"a start that left something running", svc.ActionStart, []svc.Result{running}, nil, "table", true},
		{"the same via the retired verb", svc.ActionRestart, []svc.Result{running}, nil, "table", true},
		{"wide is still a table", svc.ActionStart, []svc.Result{running}, nil, "wide", true},
		{"a machine payload has no room for it", svc.ActionStart, []svc.Result{running}, nil, "json", false},
		{"and neither does yaml", svc.ActionStart, []svc.Result{running}, nil, "yaml", false},
		{"a run that failed is already saying something", svc.ActionStart, []svc.Result{failed}, nil, "table", false},
		{"and one failing line is enough", svc.ActionStart, []svc.Result{running, failed}, nil, "table", false},
		{"nothing is running to warn about", svc.ActionStart, []svc.Result{nowhere}, nil, "table", false},
		{"a live supervisor owns it", svc.ActionStart, []svc.Result{running}, map[string]bool{"onex": true}, "table", false},
		{"but not the next namespace over", svc.ActionStart,
			[]svc.Result{running, {Service: "iam", Namespace: "other", PID: 99}},
			map[string]bool{"onex": true}, "table", true},
		{"stop leaves nothing behind", svc.ActionStop, []svc.Result{running}, nil, "table", false},
		{"nor does a list", svc.ActionList, []svc.Result{running}, nil, "table", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := unsupervisedNote(tt.action, tt.results, tt.supervised, tt.format)
			if (got != "") != tt.want {
				t.Errorf("unsupervisedNote = %q; want a note: %v", got, tt.want)
			}
		})
	}
}

func TestOutputOffersWide(t *testing.T) {
	parent := buildTree(t)
	list := findChild(t, parent, "list")

	for _, c := range []*cobra.Command{parent, list} {
		f := c.Flags().Lookup("output")
		if f == nil {
			t.Fatalf("%q has no --output", c.CommandPath())
		}
		if v, err := c.Flags().GetString("output"); err != nil || v != "table" {
			t.Errorf("%q defaults --output to %q, want table", c.CommandPath(), v)
		}
		if !strings.Contains(f.Usage, "wide") {
			t.Errorf("%q does not mention wide in --output's usage: %q", c.CommandPath(), f.Usage)
		}
	}
}

func TestActionFlagIsAnEnum(t *testing.T) {
	parent := buildTree(t)
	schema := parent.Flags().Lookup("action").Annotations["jsonschema"]
	if len(schema) != 1 || !strings.Contains(schema[0], `"enum"`) {
		t.Fatalf("--action has no enum annotation, so a model would be guessing: %v", schema)
	}
	for _, a := range actions {
		if !strings.Contains(schema[0], `"`+a+`"`) {
			t.Errorf("the enum does not list %q", a)
		}
	}
}

// holds reports whether a command can take a flag, whether it declares it
// itself or inherits it from a parent.
//
// Flags() cannot answer that on its own: it holds a command's own flags merged
// with its parents' persistent ones, and whether that merge has happened yet
// depends on what else has been asked of the tree — so the same question gets
// two answers in one test. LocalFlags is this command's own set and
// InheritedFlags is the other half.
func holds(c *cobra.Command, name string) bool {
	return c.LocalFlags().Lookup(name) != nil || c.InheritedFlags().Lookup(name) != nil
}

func TestVerbsCarryTheCatalogFlags(t *testing.T) {
	parent := buildTree(t)
	start := findChild(t, parent, "start")

	// --namespace is inherited from the parent; the others are the verb's own.
	for _, flag := range []string{"namespace", "service-config", "output"} {
		if !holds(start, flag) {
			t.Errorf("the start verb is missing --%s", flag)
		}
	}
	// "Inherited" and not merely "present": Flags() holds a command's own flags
	// merged with everything its parents persist, so it cannot tell the two
	// apart. Defined once on the parent is what keeps the wording from having
	// seven copies to drift between.
	if start.InheritedFlags().Lookup("namespace") == nil {
		t.Error("--namespace is not inherited from the parent")
	}
	if start.PersistentFlags().Lookup("namespace") != nil {
		t.Error("the start verb declares its own --namespace; the parent already has one")
	}
	if !holds(start, "build") {
		t.Error("the start verb is missing --build")
	}
	if holds(start, "action") {
		t.Error("a verb must not also take --action; the verb is the action")
	}
}

func TestNoVerbShadowsTheRootConfigFlag(t *testing.T) {
	// The root command owns a persistent --config. A local flag of the same
	// name would silently win over it, and the value the user typed would go
	// nowhere. The catalog override is called --service-config for this reason.
	parent := buildTree(t)
	for _, c := range append([]*cobra.Command{parent}, parent.Commands()...) {
		if c.Flags().Lookup("config") != nil {
			t.Errorf("%q declares a local --config, which would shadow the global one", c.CommandPath())
		}
	}
}

func TestLogsVerbHasEveryReadFlag(t *testing.T) {
	logs := findChild(t, buildTree(t), "logs")
	for _, flag := range []string{"tail", "follow", "error", "since"} {
		if logs.Flags().Lookup(flag) == nil {
			t.Errorf("the logs verb is missing --%s", flag)
		}
	}
}

func TestListVerbHasHistory(t *testing.T) {
	list := findChild(t, buildTree(t), "list")
	if list.Flags().Lookup("history") == nil {
		t.Error("the list verb is missing --history")
	}
}

func TestListVerbHasAShortAlias(t *testing.T) {
	list := findChild(t, buildTree(t), "list")
	if len(list.Aliases) == 0 {
		t.Error("the list verb has no short alias")
	}
}

func TestBuildIsAPhaseAndTakesNoStartFlag(t *testing.T) {
	build := findChild(t, buildTree(t), "build")

	// A build is a phase of a lifecycle action, never an action that reaches
	// back into one. Rebuild-and-restart is "restart --build"; --start here was
	// a second spelling of exactly that, under a name that said "start".
	for _, name := range []string{"start", "build"} {
		if build.Flags().Lookup(name) != nil {
			t.Errorf("the build verb has --%s; a build composes with nothing", name)
		}
	}
	if build.Flags().Lookup("dry-run") == nil {
		t.Error("the build verb lost --dry-run")
	}
}

func TestOnlyStartAndRestartComposeWithBuild(t *testing.T) {
	parent := buildTree(t)
	// restart is the retired spelling and keeps --build because `rs --build`
	// is a thing fingers already type; the verb a reader is meant to find is
	// start, which is where --build is documented and where --restart lives.
	for _, name := range []string{"start", "restart"} {
		f := findChild(t, parent, name).Flags().Lookup("build")
		if f == nil {
			t.Fatalf("the %s verb is missing --build", name)
		}
		if f.Usage != buildUsage {
			t.Errorf("the %s verb words --build differently: %q", name, f.Usage)
		}
	}
	// stop has nothing to build for; the rest act on state rather than on a
	// process.
	for _, name := range []string{"stop", "list", "logs", "init"} {
		if findChild(t, parent, name).Flags().Lookup("build") != nil {
			t.Errorf("the %s verb has --build", name)
		}
	}
}

// prefixedOnParent names the flags the parent words with the action they belong
// to: there they apply to a single --action, and the "logs: " prefix is the only
// thing that says so. The relation is pinned, not merely excused, by
// TestTheParentLogFlagsAreTheVerbFlagsPrefixed.
var prefixedOnParent = map[string]bool{"tail": true, "follow": true, "error": true, "since": true}

// TestAFlagNameMeansTheSameThingOnEveryCommand is the rule this group was
// missing. It is what catches the next --dry-run-shaped mistake — six
// registrations, six different strings — without anyone having to notice it.
func TestAFlagNameMeansTheSameThingOnEveryCommand(t *testing.T) {
	parent := buildTree(t)
	usages := map[string]map[string]string{} // flag -> wording -> the first command to word it so

	var walk func(*cobra.Command)
	walk = func(c *cobra.Command) {
		c.Flags().VisitAll(func(f *pflag.Flag) {
			if f.Name == "help" || prefixedOnParent[f.Name] {
				return
			}
			if usages[f.Name] == nil {
				usages[f.Name] = map[string]string{}
			}
			if _, seen := usages[f.Name][f.Usage]; !seen {
				usages[f.Name][f.Usage] = c.CommandPath()
			}
		})
		for _, child := range c.Commands() {
			walk(child)
		}
	}
	walk(parent)

	for name, seen := range usages {
		if len(seen) < 2 {
			continue
		}
		lines := make([]string, 0, len(seen))
		for usage, path := range seen {
			lines = append(lines, fmt.Sprintf("%s: %q", path, usage))
		}
		sort.Strings(lines)
		t.Errorf("--%s is worded %d ways; share a const, or add it to prefixedOnParent:\n  %s",
			name, len(seen), strings.Join(lines, "\n  "))
	}
}

// TestTheParentLogFlagsAreTheVerbFlagsPrefixed pins the exemption above as a
// relation rather than a hole: the parent's wording is the verb's, announced
// with the one action it belongs to.
func TestTheParentLogFlagsAreTheVerbFlagsPrefixed(t *testing.T) {
	parent := buildTree(t)
	logs := findChild(t, parent, "logs")
	for _, name := range []string{"tail", "follow", "error", "since"} {
		onParent, onLogs := parent.Flags().Lookup(name), logs.Flags().Lookup(name)
		if onParent == nil || onLogs == nil {
			t.Fatalf("--%s must exist on both the parent and the logs verb", name)
		}
		if onParent.Usage != "logs: "+onLogs.Usage {
			t.Errorf("the parent's --%s reads %q; want the verb's wording behind a \"logs: \" prefix: %q",
				name, onParent.Usage, "logs: "+onLogs.Usage)
		}
	}
}

// TestVerbsHaveTheAliasesTheyShould pins the alias set rather than asserting a
// rule about it, because the interesting part is the exception: `up` used to be
// an alias of `start`, and now it is a verb of its own that behaves the way the
// word suggests. A test that said "every verb has a short alias" would have to
// be satisfied by inventing one for `up`, which is already the short spelling,
// and by leaving `start` with a second name for something it no longer does.
func TestVerbsHaveTheAliasesTheyShould(t *testing.T) {
	parent := buildTree(t)
	if len(parent.Aliases) == 0 {
		t.Error("the compose command has no short alias")
	}

	want := map[string][]string{
		"list":    {"ls"},
		"logs":    {"log"},
		"build":   {"b"},
		"restart": {"rs"},
		"stop":    {"down"},
		"init":    {"setup"},
		// start, up and api have none, on purpose: each is already the short
		// spelling of what it does.
		"start": nil,
		"up":    nil,
		"api":   nil,
		// config, exec and run have none, on the same grounds as start and up:
		// each is already the word somebody types, and a short form would be a
		// second thing to learn for no fewer keystrokes.
		"config":  nil,
		"exec":    nil,
		"run":     nil,
		"unpause": nil,
		// pause is spelled out in full for the same reason, and because its
		// opposite is `unpause`: a one-letter alias on one half of a pair and
		// not the other would be a pair that does not look like one.
		"pause": nil,
	}
	for _, c := range parent.Commands() {
		got, known := want[c.Name()]
		if !known {
			t.Errorf("verb %s is not in this table; add it with the alias it should have", c.Name())
			continue
		}
		if !equalStrings(c.Aliases, got) {
			t.Errorf("%s aliases = %v, want %v", c.Name(), c.Aliases, got)
		}
	}
	for name := range want {
		if findVerb(parent, name) == nil {
			t.Errorf("the table names %s, which is not a verb", name)
		}
	}
}

func findVerb(parent *cobra.Command, name string) *cobra.Command {
	for _, c := range parent.Commands() {
		if c.Name() == name {
			return c
		}
	}
	return nil
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// TestUpRefusesWhatItCannotDo pins up's refusals, which are the whole of its
// argument checking: each of these would otherwise be a run that starts
// services and then cannot say what for.
func TestUpRefusesWhatItCannotDo(t *testing.T) {
	for _, tc := range []struct {
		name string
		args []string
		want string
	}{
		{"two readings of the terminal", []string{"up", "--tui", "--no-tui"}, "opposite"},
		// The API over TCP is one address for the machine, and -a is several
		// supervisors: each checkout answers on its own unix socket either way,
		// so what is refused is the one thing that cannot be several.
		{"a TCP listener over a span", []string{"up", "-a", "--api", "--api-token", "x"}, "one checkout over TCP"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cmd := buildTree(t)
			cmd.SetArgs(tc.args)
			err := cmd.Execute()
			if err == nil {
				t.Fatalf("%v was accepted", tc.args)
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Errorf("error = %v, want it to mention %q", err, tc.want)
			}
		})
	}
}

// TestUpSpansEveryCheckoutWhenAskedForAll pins the reading of -a that up has:
// the same one every other verb has. It is a span, not a search — the names are
// looked for in every registered namespace and each one that has them is
// supervised, with its own lock, its own state rows and its own log directory,
// which is what one supervisor per checkout means.
func TestUpSpansEveryCheckoutWhenAskedForAll(t *testing.T) {
	up := findVerb(buildTree(t), "up")
	named := svc.Target{Namespace: svc.Namespace{Name: "alpha"}, Names: []string{"iam"}}
	unnamed := svc.Target{Namespace: svc.Namespace{Name: "beta"}}

	// A name one namespace defines is that namespace, and it keeps the name. The
	// namespace that received nothing is not what this run is about.
	got, err := upTargets(up, svc.Targets{named, unnamed}, true)
	if err != nil {
		t.Fatalf("-a with a name only one namespace defines was refused: %v", err)
	}
	if len(got) != 1 || got[0].Namespace.Name != "alpha" || !equalStrings(got[0].Names, []string{"iam"}) {
		t.Errorf("upTargets = %v, want just alpha [iam]", got)
	}

	// A name two namespaces define is both of them: that is what every
	// registered namespace means, and the board tells them apart by name.
	both, err := upTargets(up, svc.Targets{named, {Namespace: svc.Namespace{Name: "beta"}, Names: []string{"iam"}}}, true)
	if err != nil {
		t.Fatalf("-a up with a name in two namespaces was refused: %v", err)
	}
	if len(both) != 2 || both[0].Namespace.Name != "alpha" || both[1].Namespace.Name != "beta" {
		t.Errorf("upTargets = %v, want alpha and beta", both)
	}

	// With nothing named, every namespace that was resolved is supervised — the
	// run that means one supervisor per checkout. What resolving leaves here is
	// each namespace holding its whole catalog, which is what the loader does
	// with `-a` and no names; a target with an empty selection is one with
	// nothing to supervise and drops out.
	every, err := upTargets(up, svc.Targets{
		{Namespace: svc.Namespace{Name: "beta"}, Names: []string{"web"}},
		{Namespace: svc.Namespace{Name: "gamma"}, Names: []string{"db"}},
	}, true)
	if err != nil {
		t.Fatalf("-a up with no name was refused: %v", err)
	}
	if len(every) != 2 {
		t.Errorf("upTargets = %v, want both namespaces", every)
	}

	// A catalog that would not load is the run's answer rather than its
	// silence: a supervisor covering two of three checkouts says less than it
	// was asked to, and the board it draws cannot show the gap.
	broken := svc.Target{Namespace: svc.Namespace{Name: "delta"}, Err: errors.New("no catalog")}
	if _, err := upTargets(up, svc.Targets{named, broken}, true); err == nil {
		t.Error("-a up across a checkout whose catalog would not load was accepted")
	} else if !strings.Contains(err.Error(), "delta") {
		t.Errorf("the refusal does not name the checkout: %v", err)
	}

	// Without -a there is one checkout and nothing to narrow, and it passes
	// through — including when its catalog failed to load, whose error is the
	// useful answer and must not be replaced by "nothing to supervise".
	one, err := upTargets(up, svc.Targets{named}, false)
	if err != nil || len(one) != 1 || one[0].Namespace.Name != "alpha" {
		t.Errorf("upTargets without -a = %v, %v", one, err)
	}
}

// TestUpStaysOutOfMCP is the rule that keeps a model from wedging itself: up
// does not return until it is stopped, so a tool call to it would block the
// caller forever rather than fail.
func TestUpStaysOutOfMCP(t *testing.T) {
	up := findVerb(buildTree(t), "up")
	if up == nil {
		t.Fatal("there is no up verb")
	}
	if mcpVisible(up) {
		t.Error("up is reachable as an MCP tool; a call to it would never return")
	}
}

func TestAliasesDoNotCollide(t *testing.T) {
	parent := buildTree(t)
	seen := map[string]string{parent.Name(): "the command"}
	for _, alias := range parent.Aliases {
		if prev, dup := seen[alias]; dup {
			t.Errorf("alias %q is used by both %s and the compose command", alias, prev)
		}
		seen[alias] = "the compose command"
	}
	for _, c := range parent.Commands() {
		for _, name := range append([]string{c.Name()}, c.Aliases...) {
			if prev, dup := seen[name]; dup {
				t.Errorf("%q is both %s and %s", name, prev, c.Name())
			}
			seen[name] = c.Name()
		}
	}
}

func TestValidAction(t *testing.T) {
	for _, a := range actions {
		if !validAction(a) {
			t.Errorf("validAction(%q) = false", a)
		}
	}
	for _, a := range []string{"", "restartt", "STATUS", "all"} {
		if validAction(a) {
			t.Errorf("validAction(%q) = true, want false", a)
		}
	}
}
