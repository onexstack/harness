// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package compose

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	svc "code.feizaonet.com/ai/harness/internal/harness/service"
	"code.feizaonet.com/ai/harness/internal/harness/service/engine"
)

// This file is about the one thing up does that no other verb does: supervise
// more than one checkout at once. The parts of it that are worth pinning are the
// ones a reader sees — what a process is called when two checkouts have one, how
// many checkouts the run says it covers, and what it refuses — plus the two
// whole-run actions, which have to say which checkout did what.

// spanFixture builds two checkouts and the registry that lists them, and points
// the command at that HOME: `-a` is the registry, so a test of -a has to have
// one, and it must not be the one on this machine.
func spanFixture(t *testing.T) {
	t.Helper()
	home := t.TempDir()
	entries := []string{"version: 1", "namespaces:"}
	for _, ns := range []string{"alpha", "beta"} {
		repo := filepath.Join(home, ns)
		if err := os.MkdirAll(filepath.Join(repo, "configs"), 0o755); err != nil {
			t.Fatal(err)
		}
		body := "version: 2\nprocesses:\n  web:\n    port: none\n"
		if err := os.WriteFile(filepath.Join(repo, svc.CatalogFile), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		entries = append(entries, "    - name: "+ns, "      path: "+repo)
	}
	if err := os.MkdirAll(filepath.Join(home, ".harness"), 0o755); err != nil {
		t.Fatal(err)
	}
	reg := strings.Join(entries, "\n") + "\n"
	if err := os.WriteFile(filepath.Join(home, ".harness", "namespaces.yaml"), []byte(reg), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	t.Setenv("ONEX_REPO_ROOT", "")
	t.Chdir(home)
}

// TestUpRefusesATCPListenerOverASpan: the unix socket is per checkout and every
// checkout still answers on its own, but a TCP listener is one address for the
// machine — so the flag combination is refused rather than quietly serving one
// of the checkouts the run says it covers.
func TestUpRefusesATCPListenerOverASpan(t *testing.T) {
	spanFixture(t)

	for _, args := range [][]string{
		{"up", "-a", "--api", "--api-token", "x"},
		{"up", "-a", "--api-addr", "127.0.0.1:9999", "--api-token", "x"},
		{"up", "-a", "--api-token", "x"},
	} {
		cmd := buildTree(t)
		cmd.SetArgs(args)
		err := cmd.Execute()
		if err == nil {
			t.Fatalf("%v was accepted", args)
		}
		if !strings.Contains(err.Error(), "one checkout over TCP") {
			t.Errorf("%v: error = %v, want it to say TCP serves one checkout", args, err)
		}
	}

	// One checkout is not a span, and TCP is as available there as it has always
	// been: the refusal is about the combination. This is the predicate rather
	// than the command, because a run that gets past it would start services.
	one := &cobra.Command{}
	one.Flags().Bool("api", false, "")
	if err := one.Flags().Set("api", "true"); err != nil {
		t.Fatal(err)
	}
	if err := checkNoTCPOverASpan(one, 1); err != nil {
		t.Errorf("a TCP listener for one checkout was refused: %v", err)
	}
	if err := checkNoTCPOverASpan(one, 2); err == nil {
		t.Error("a TCP listener over a span of two was accepted")
	}
}

// TestOneCheckoutNamesItsProcessesPlainly: a label is what tells two things
// apart, and a run of one has nothing to tell apart — the same rule the
// NAMESPACE column and the `-o json` payload follow.
func TestOneCheckoutNamesItsProcessesPlainly(t *testing.T) {
	cfg := loadCatalog(t, `version: 2
processes:
  agent:
    port: none
`)
	states := []engine.ProcessState{{Name: "agent", State: engine.StateError}}

	alone := boardRows(states, cfg, nil, false, "onex")
	if len(alone) != 1 || alone[0].ID != "agent" {
		t.Errorf("a run of one named its process %q", alone[0].ID)
	}
	spanning := boardRows(states, cfg, nil, true, "onex")
	if len(spanning) != 1 || spanning[0].ID != "onex/agent" {
		t.Errorf("a run over several named its process %q", spanning[0].ID)
	}
}

// TestTheBoardTitleSaysWhatTheRunCovers: the title is the only place the split
// between checkouts can be said — the totals line is one line, and the rows are
// one list.
func TestTheBoardTitleSaysWhatTheRunCovers(t *testing.T) {
	mk := func(ns string, names ...string) *checkout {
		return &checkout{
			target: svc.Target{Namespace: svc.Namespace{Name: ns}},
			names:  names,
		}
	}

	alone := &upRun{checkouts: []*checkout{mk("onex", "agent", "chat")}}
	if got, want := boardTitle(alone), "harness compose up · onex"; got != want {
		t.Errorf("title = %q, want %q", got, want)
	}

	span := &upRun{
		multi:     true,
		checkouts: []*checkout{mk("onex", "agent", "chat"), mk("harness", "agent")},
	}
	if got, want := boardTitle(span), "harness compose up · 2 checkouts · 3 services"; got != want {
		t.Errorf("title = %q, want %q", got, want)
	}
}

// TestTheDependencyPaneIsOneGraphPerCheckout: an edge from one checkout's agent
// to the other's would be an edge that does not exist, so the names are
// qualified and each checkout gets a section — which is also what stops the
// fold state of two `agent`s from being one fold state.
func TestTheDependencyPaneIsOneGraphPerCheckout(t *testing.T) {
	cfg := loadCatalog(t, `version: 2
processes:
  db:
    port: none
  agent:
    port: none
    depends_on:
      db: {condition: process_started}
`)

	spanning := boardGraph(cfg, []string{"db", "agent"}, "onex", true)
	if len(spanning) != 2 {
		t.Fatalf("got %d nodes, want 2: %+v", len(spanning), spanning)
	}
	waits := map[string][]string{}
	for _, n := range spanning {
		waits[n.Name] = n.Waits
		if n.Group != "onex" {
			t.Errorf("node %s is in section %q, want onex", n.Name, n.Group)
		}
	}
	if got := waits["onex/agent"]; len(got) != 1 || got[0] != "onex/db" {
		t.Errorf("the edge is %v, want onex/db", got)
	}

	// A run of one gets no heading and no labels: the pane it has always drawn.
	alone := boardGraph(cfg, []string{"db", "agent"}, "onex", false)
	for _, n := range alone {
		if n.Group != "" || strings.Contains(n.Name, "/") {
			t.Errorf("a run of one drew %+v", n)
		}
	}
}

// TestAGroupThatMatchesNothingDropsTheCheckout: under -a a group is a question
// asked of every registry entry, and a checkout that declares none of it is a
// checkout this run is not about — while a group nothing anywhere declares is
// still the usage error it has always been.
func TestAGroupThatMatchesNothingDropsTheCheckout(t *testing.T) {
	with := loadCatalog(t, `version: 2
processes:
  web:
    port: none
    group: [core]
  job:
    port: none
`)
	without := loadCatalog(t, `version: 2
processes:
  web:
    port: none
`)

	if got := resolvedNames(svc.Target{Config: with, Names: []string{"web", "job"}}, []string{"core"}); len(got) != 1 || got[0] != "web" {
		t.Errorf("the group filter kept %v, want web", got)
	}
	if got := resolvedNames(svc.Target{Config: without, Names: []string{"web"}}, []string{"core"}); len(got) != 0 {
		t.Errorf("a checkout with no core service kept %v", got)
	}
	// Not an error from here: whether the run matched anywhere is decided for
	// the run as a whole, by the caller.
	if got := resolvedNames(svc.Target{Config: with, Names: []string{"job"}}, nil); len(got) != 1 {
		t.Errorf("no groups asked for kept %v", got)
	}
}

// TestUpRefusesAClassOfRunItCannotCover is the argument checking that is still
// up's: everything that would otherwise be a run that starts services and then
// cannot say what for.
func TestUpRefusesAClassOfRunItCannotCover(t *testing.T) {
	spanFixture(t)
	up := findVerb(buildTree(t), "up")

	// A scale for a name no catalog in scope knows: the run would otherwise
	// have the number of copies somebody asked for and no sign that it was not
	// the one they meant.
	alpha := svc.Target{Namespace: svc.Namespace{Name: "alpha"}, Config: mustConfig(t, "web")}
	if err := checkScale(map[string]int{"nosuch": 2}, svc.Targets{alpha}); err == nil {
		t.Error("a scale for a name no checkout defines was accepted")
	}
	if err := checkScale(map[string]int{"web": 2}, svc.Targets{alpha}); err != nil {
		t.Errorf("a scale for a service in scope was refused: %v", err)
	}

	// -a with nothing registered is nothing to supervise, said before any lock.
	empty := svc.Targets{}
	if _, err := upTargets(up, empty, true); err == nil {
		t.Error("-a up with no registered checkout was accepted")
	}
}

// mustConfig is a catalog with the named services, for the checks that only
// need one to ask questions of.
func mustConfig(t *testing.T, names ...string) *svc.Config {
	t.Helper()
	var b strings.Builder
	b.WriteString("version: 2\nprocesses:\n")
	for _, n := range names {
		b.WriteString("  " + n + ":\n    port: none\n")
	}
	return loadCatalog(t, b.String())
}

var _ = cobra.Command{} // the tree helpers live in compose_test.go

// TestARowIdComesBackAsWhatActsOnIt: the board hands ids back — a keystroke on
// a row, a pane asking for detail — and nothing parses one. What this pins is
// that the run keeps the mapping rather than taking an id apart, so an id may
// spell anything at all.
func TestARowIdComesBackAsWhatActsOnIt(t *testing.T) {
	alpha := &checkout{target: svc.Target{Namespace: svc.Namespace{Name: "alpha"}}, names: []string{"agent", "chat"}}
	beta := &checkout{target: svc.Target{Namespace: svc.Namespace{Name: "beta"}}, names: []string{"agent", "chat"}}
	r := &upRun{multi: true, checkouts: []*checkout{alpha, beta}, rows: map[string]rowRef{}}
	for _, co := range r.checkouts {
		for _, name := range []string{"agent", "chat"} {
			r.rows[r.id(co, name)] = rowRef{co: co, name: name}
		}
	}

	ref, ok := r.resolve("beta/agent")
	if !ok || ref.co != beta || ref.name != "agent" {
		t.Errorf("beta/agent resolved to %+v", ref)
	}
	// The service name the engine is asked for is the bare one: qualifying is
	// how the run shows a process, not how it talks to the supervisor that
	// owns it.
	if r.rows["beta/agent"].name != "agent" {
		t.Errorf("the row carries the name %q", r.rows["beta/agent"].name)
	}
	if _, ok := r.resolve("agent"); ok {
		t.Error("a bare name resolved in a run that names its rows by checkout")
	}
	if got := r.count(); got != 4 {
		t.Errorf("the run counts %d services, want 4", got)
	}
	if got := r.labels(); got != "alpha, beta" {
		t.Errorf("the run names its checkouts %q", got)
	}
}

// TestTheCheckoutsAreVisitedInTheLeaseOrder: jobserver's lease is one lock in a
// backend every checkout shares, so the checkouts holding one are started first
// and stopped last — the same reason the one-shot verbs use this order, applied
// one level up.
func TestTheCheckoutsAreVisitedInTheLeaseOrder(t *testing.T) {
	mk := func(ns string, names ...string) *checkout {
		return &checkout{
			target: svc.Target{
				Namespace: svc.Namespace{Name: ns},
				Config:    mustConfig(t, names...),
				Names:     names,
			},
		}
	}
	r := &upRun{checkouts: []*checkout{
		mk("plain", "agent"),
		mk("leased", "jobserver", "agent"),
	}}

	ns := func(cos []*checkout) string {
		out := make([]string, 0, len(cos))
		for _, co := range cos {
			out = append(out, co.target.Namespace.Name)
		}
		return strings.Join(out, " ")
	}
	// Starting, the jobserver goes last: its wait for the lease should not sit
	// in front of services that are ready to serve. Stopping, it goes first:
	// its window — the thing the lease is — should open as early as possible.
	if got := ns(r.inOrder(svc.ActionStart)); got != "plain leased" {
		t.Errorf("the start order is %q, want the leased checkout last", got)
	}
	if got := ns(r.inOrder(svc.ActionStop)); got != "leased plain" {
		t.Errorf("the stop order is %q, want the leased checkout first", got)
	}
}

// TestAnEventIsNamedTheWayTheRowsAre: the engines call a process by the name its
// catalog gives it, and a line from one of two checkouts that both have an
// `agent` has to say which one said it.
func TestAnEventIsNamedTheWayTheRowsAre(t *testing.T) {
	co := &checkout{target: svc.Target{Namespace: svc.Namespace{Name: "onex"}}}
	log := item{co: co, ev: engine.Event{Kind: engine.EventLog, Process: "agent", Line: "up"}}

	if got := log.event(false).Process; got != "agent" {
		t.Errorf("a run of one named the line's process %q", got)
	}
	if got := log.event(true).Process; got != "onex/agent" {
		t.Errorf("a run over several named the line's process %q", got)
	}

	// A note is about the run rather than about a process, and there is nothing
	// to qualify.
	note := item{co: co, ev: engine.Event{Kind: engine.EventNote, Detail: "building"}}
	if got := note.event(true).Process; got != "" {
		t.Errorf("a note was attributed to %q", got)
	}
}
