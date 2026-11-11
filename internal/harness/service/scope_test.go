// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package service

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// world is a machine with two checkouts registered under one home. They overlap
// on "agent" on purpose: that overlap is the whole reason -a has to be careful.
type world struct {
	home string
	// alpha has agent and jobserver; beta has agent and mqserver.
	alpha, beta string
	// elsewhere is a directory that is nobody's checkout.
	elsewhere string
}

func newWorld(t *testing.T) world {
	t.Helper()
	home := t.TempDir()
	w := world{
		home:      home,
		alpha:     filepath.Join(home, "src", "alpha"),
		beta:      filepath.Join(home, "src", "beta"),
		elsewhere: filepath.Join(home, "notes"),
	}
	writeFile(t, filepath.Join(w.alpha, CatalogFile), "version: 1\nservices:\n  - agent\n  - jobserver\n")
	writeFile(t, filepath.Join(w.beta, CatalogFile), "version: 1\nservices:\n  - agent\n  - mqserver\n")

	// The machine's own config directory lives off the real $HOME unless the
	// environment says otherwise, and Config.finalize reads that $HOME rather
	// than the one this test passes in. Pointing it at nothing leaves every port
	// to resolve out of the checkout's own configs/, which is what makes a test
	// about ports a test about the catalogs and not about this machine.
	t.Setenv("ONEX_CONFIG_DIR", filepath.Join(home, "no-machine-configs"))
	if err := os.MkdirAll(w.elsewhere, 0o755); err != nil {
		t.Fatal(err)
	}
	return w
}

// mustResolve resolves the scope as if the command had been typed in dir, and
// returns what it found beside everything it said on the way.
func mustResolve(t *testing.T, w world, dir string, o TargetOptions) (Targets, string) {
	t.Helper()
	o.HomeDir, o.WorkDir = w.home, dir
	var stderr bytes.Buffer
	o.Stderr = &stderr
	got, err := ResolveTargets(o)
	if err != nil {
		t.Fatalf("ResolveTargets: %v\n%s", err, stderr.String())
	}
	return got, stderr.String()
}

func namesOf(targets Targets) map[string][]string {
	out := map[string][]string{}
	for _, t := range targets {
		if t.Config != nil {
			out[t.Namespace.Name] = t.Names
		}
	}
	return out
}

func TestWithoutAllTheScopeIsTheDirectorysOneNamespace(t *testing.T) {
	// The default path is the one every command had before -a existed, so it is
	// asserted before anything else.
	w := newWorld(t)
	got, _ := mustResolve(t, w, w.alpha, TargetOptions{})

	if len(got) != 1 {
		t.Fatalf("resolved %d namespaces, want exactly the one this directory is in", len(got))
	}
	if got[0].Config.RepoRoot() != w.alpha {
		t.Errorf("repo root = %q, want %q", got[0].Config.RepoRoot(), w.alpha)
	}
	if want := []string{"agent", "jobserver"}; !slices.Equal(got[0].Names, want) {
		t.Errorf("names = %v, want %v", got[0].Names, want)
	}
}

func TestResolvingACheckoutRegistersItExactlyOnce(t *testing.T) {
	w := newWorld(t)

	mustResolve(t, w, w.alpha, TargetOptions{})

	// One entry, and its label is the directory's name — which is what -a will
	// show and what the ambiguity error will tell the user to type.
	reg, err := LoadRegistry(w.home)
	if err != nil {
		t.Fatal(err)
	}
	if len(reg.Namespaces) != 1 || reg.Namespaces[0].Name != "alpha" {
		t.Fatalf("after one command the registry holds %+v", reg.Namespaces)
	}

	// A second command is a read of the file, not a write to it.
	before, err := os.Stat(filepath.Join(w.home, RegistryFile))
	if err != nil {
		t.Fatal(err)
	}
	mustResolve(t, w, w.alpha, TargetOptions{})
	after, err := os.Stat(filepath.Join(w.home, RegistryFile))
	if err != nil {
		t.Fatal(err)
	}
	if !after.ModTime().Equal(before.ModTime()) {
		t.Error("a repeat command rewrote the registry")
	}
}

func TestAllCoversEveryRegisteredNamespace(t *testing.T) {
	w := newWorld(t)
	mustResolve(t, w, w.alpha, TargetOptions{})
	mustResolve(t, w, w.beta, TargetOptions{})

	// From a directory that is nobody's checkout — which is the point of -a.
	got, _ := mustResolve(t, w, w.elsewhere, TargetOptions{All: true})

	have := namesOf(got)
	if len(have) != 2 {
		t.Fatalf("covered %v, want both registered namespaces", have)
	}
	if !slices.Equal(have["alpha"], []string{"agent", "jobserver"}) {
		t.Errorf("alpha = %v", have["alpha"])
	}
	if !slices.Equal(have["beta"], []string{"agent", "mqserver"}) {
		t.Errorf("beta = %v", have["beta"])
	}
}

func TestAllPicksUpTheDirectoryItIsRunIn(t *testing.T) {
	// -a has to work the first time it is run in a checkout. Requiring an
	// earlier command in the same directory would be a rule with no reason a
	// user could see.
	w := newWorld(t)
	got, _ := mustResolve(t, w, w.alpha, TargetOptions{All: true})

	if _, ok := namesOf(got)["alpha"]; !ok {
		t.Fatalf("-a in alpha did not cover alpha: %v", namesOf(got))
	}
	reg, _ := LoadRegistry(w.home)
	if len(reg.Namespaces) != 1 {
		t.Errorf("-a did not register the directory it ran in: %+v", reg.Namespaces)
	}
}

func TestAllInAStrayDirectoryIsNotAnError(t *testing.T) {
	// This is the command you run from anywhere. A working directory that
	// resolves to no checkout is the ordinary case, not a failure.
	w := newWorld(t)
	mustResolve(t, w, w.alpha, TargetOptions{})

	got, stderr := mustResolve(t, w, w.elsewhere, TargetOptions{All: true})
	if len(got) != 1 {
		t.Errorf("resolved %d namespaces from a stray directory", len(got))
	}
	if strings.Contains(stderr, "cannot locate") {
		t.Errorf("a stray working directory was reported as a problem: %s", stderr)
	}
}

func TestAllWithoutANamespaceYetIsAnError(t *testing.T) {
	w := newWorld(t)
	_, err := ResolveTargets(TargetOptions{All: true, HomeDir: w.home, WorkDir: w.elsewhere, Stderr: io.Discard})
	if !errors.Is(err, ErrNoRepo) {
		t.Errorf("err = %v, want ErrNoRepo", err)
	}
}

func TestAllRefusesANameThatIsInTwoNamespaces(t *testing.T) {
	// Naming a service means the user has one in mind. Picking a namespace for
	// them would pick wrong half the time, and stopping the other checkout's
	// agent is exactly the bug the namespace key was added to end.
	w := newWorld(t)
	mustResolve(t, w, w.alpha, TargetOptions{})
	mustResolve(t, w, w.beta, TargetOptions{})

	_, err := ResolveTargets(TargetOptions{
		All: true, Names: []string{"agent"}, HomeDir: w.home, WorkDir: w.elsewhere, Stderr: io.Discard,
	})
	if !errors.Is(err, ErrBadCatalog) {
		t.Fatalf("err = %v, want ErrBadCatalog", err)
	}
	for _, want := range []string{"agent", "alpha", "beta", "--namespace"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("the error does not mention %q: %v", want, err)
		}
	}
}

func TestAllTakesANameOnlyOneNamespaceHas(t *testing.T) {
	w := newWorld(t)
	mustResolve(t, w, w.alpha, TargetOptions{})
	mustResolve(t, w, w.beta, TargetOptions{})

	got, _ := mustResolve(t, w, w.elsewhere, TargetOptions{All: true, Names: []string{"mqserver"}})
	have := namesOf(got)
	if !slices.Equal(have["beta"], []string{"mqserver"}) {
		t.Fatalf("mqserver resolved to %v", have)
	}
	if names, ok := have["alpha"]; ok && len(names) > 0 {
		t.Errorf("alpha was given %v for a service it does not define", names)
	}
}

func TestNamedIsTheNamespaceTheNameLandedIn(t *testing.T) {
	// -a with a name is a search: every namespace is resolved, and the one that
	// defines the name is what it found. up supervises that one.
	w := newWorld(t)
	mustResolve(t, w, w.alpha, TargetOptions{})
	mustResolve(t, w, w.beta, TargetOptions{})

	got, _ := mustResolve(t, w, w.elsewhere, TargetOptions{All: true, Names: []string{"mqserver"}})
	if len(got) != 2 {
		t.Fatalf("-a searched %d namespaces, want both", len(got))
	}
	named := got.Named()
	if !slices.Equal(orderedNames(named), []string{"beta"}) {
		t.Fatalf("Named() = %v, want only the namespace that defines mqserver", orderedNames(named))
	}
	if !slices.Equal(named[0].Names, []string{"mqserver"}) {
		t.Errorf("Named()[0].Names = %v, want [mqserver]", named[0].Names)
	}
	// It is a narrowing, not a filter applied in place: the scope it was asked
	// about still holds both.
	if len(got) != 2 {
		t.Errorf("Named() shrank the scope it was asked about to %d", len(got))
	}
}

func TestNamedWithoutANameKeepsEveryNamespace(t *testing.T) {
	// With no name every namespace selects everything, and none of them was
	// found by a search. That is exactly why up refuses -a without a name: the
	// narrowing has nothing to narrow by.
	w := newWorld(t)
	mustResolve(t, w, w.alpha, TargetOptions{})
	mustResolve(t, w, w.beta, TargetOptions{})

	got, _ := mustResolve(t, w, w.elsewhere, TargetOptions{All: true})
	if named := got.Named(); len(named) != len(got) {
		t.Errorf("Named() kept %d of %d namespaces with no name to narrow by", len(named), len(got))
	}
}

func TestNamedDropsANamespaceThatWillNotLoad(t *testing.T) {
	// A namespace whose catalog cannot be read never received a name, so it is
	// not what the search found — and one broken checkout must not block
	// `-a up <name>` for every other one.
	w := newWorld(t)
	mustResolve(t, w, w.alpha, TargetOptions{})
	mustResolve(t, w, w.beta, TargetOptions{})
	writeFile(t, filepath.Join(w.beta, CatalogFile), "version: 1\nservices: [\n")

	got, _ := mustResolve(t, w, w.elsewhere, TargetOptions{All: true, Names: []string{"jobserver"}})
	if named := got.Named(); !slices.Equal(orderedNames(named), []string{"alpha"}) {
		t.Fatalf("Named() = %v, want only alpha", orderedNames(named))
	}
}

func TestAllNarrowsToANamespaceByLabelAndByPath(t *testing.T) {
	// This is what makes the ambiguity error's advice something a person can
	// actually type: a label, not a ninety-character path.
	w := newWorld(t)
	mustResolve(t, w, w.alpha, TargetOptions{})
	mustResolve(t, w, w.beta, TargetOptions{})

	for _, repo := range []string{"alpha", w.alpha} {
		got, _ := mustResolve(t, w, w.elsewhere, TargetOptions{All: true, Namespace: repo, Names: []string{"agent"}})
		have := namesOf(got)
		if len(have) != 1 || !slices.Equal(have["alpha"], []string{"agent"}) {
			t.Errorf("--namespace %q resolved to %v", repo, have)
		}
	}
	// And an absolute path is a path: written as one it does not go through the
	// registry at all, which is how a second working copy of a checkout is
	// addressed by where it is rather than by the name it registered under.
	got, _ := mustResolve(t, w, w.elsewhere, TargetOptions{All: true, Namespace: w.beta})
	if have := namesOf(got); len(have) != 1 || !slices.Equal(have["beta"], []string{"agent", "mqserver"}) {
		t.Errorf("--namespace <path> resolved to %v", have)
	}

	if _, err := ResolveTargets(TargetOptions{
		All: true, Namespace: "nosuch", HomeDir: w.home, WorkDir: w.elsewhere, Stderr: io.Discard,
	}); !errors.Is(err, ErrNoRepo) {
		t.Errorf("--namespace nosuch = %v, want ErrNoRepo", err)
	}
}

func TestANamespaceNameIsNotADirectoryOfTheSameName(t *testing.T) {
	// The failure this rule was changed for, in one test: standing in a directory
	// that happens to hold a subdirectory called alpha, `-n alpha` names the
	// registered alpha — the checkout — and the run says which of the two it used
	// instead of quietly taking the one underfoot.
	w := newWorld(t)
	mustResolve(t, w, w.alpha, TargetOptions{})

	trap := filepath.Join(w.elsewhere, "alpha")
	writeFile(t, filepath.Join(trap, "Chart.yaml"), "apiVersion: v2\n")

	got, said := mustResolve(t, w, w.elsewhere, TargetOptions{Namespace: "alpha"})
	if len(got) != 1 {
		t.Fatalf("resolved %d namespaces, want one", len(got))
	}
	if root := got[0].Config.RepoRoot(); !sameDir(root, w.alpha) {
		t.Fatalf("-n alpha resolved to %s, want the registered %s", root, w.alpha)
	}
	if !strings.Contains(said, trap) {
		t.Errorf("-n alpha took the name and not the directory underfoot without saying so:\n%s", said)
	}

	// The directory is still reachable — written as a path, which is what it is.
	// It holds no checkout, so it is not registered and it says which defaults it
	// is running: a chart is exactly what must not become a namespace.
	got, said = mustResolve(t, w, w.elsewhere, TargetOptions{Namespace: "./alpha"})
	if len(got) != 1 || !sameDir(got[0].Config.RepoRoot(), trap) {
		t.Fatalf("-n ./alpha resolved to %v, want the directory %s", got, trap)
	}
	if !strings.Contains(said, "built-in defaults") {
		t.Errorf("./alpha holds no catalog and said nothing about it:\n%s", said)
	}
	reg, err := LoadRegistry(w.home)
	if err != nil {
		t.Fatal(err)
	}
	for _, ns := range reg.Namespaces {
		if ns.Path == trap {
			t.Errorf("a directory with no checkout in it was registered as %s", ns.Name)
		}
	}
}

func TestAllReportsANamespaceThatWillNotLoad(t *testing.T) {
	// A run that could not cover part of its scope must say so, and must not
	// exit zero. What it must not do is drop the namespace silently.
	w := newWorld(t)
	mustResolve(t, w, w.alpha, TargetOptions{})
	mustResolve(t, w, w.beta, TargetOptions{})

	writeFile(t, filepath.Join(w.beta, CatalogFile), "this is: [not\n  a catalog\n")

	got, _ := mustResolve(t, w, w.elsewhere, TargetOptions{All: true})
	var unavailable []string
	for _, x := range got {
		if x.Config == nil {
			if x.Err == nil {
				t.Errorf("%s has no config and no reason", x.Namespace.Name)
			}
			unavailable = append(unavailable, x.Namespace.Name)
		}
	}
	if !slices.Equal(unavailable, []string{"beta"}) {
		t.Errorf("unavailable = %v, want [beta]", unavailable)
	}
	if have := namesOf(got); !slices.Equal(have["alpha"], []string{"agent", "jobserver"}) {
		t.Errorf("the namespace that still loads was dropped: %v", have)
	}
}

func TestAllRefusesServiceConfig(t *testing.T) {
	w := newWorld(t)
	_, err := ResolveTargets(TargetOptions{
		All: true, Explicit: filepath.Join(w.alpha, CatalogFile),
		HomeDir: w.home, WorkDir: w.elsewhere, Stderr: io.Discard,
	})
	if err == nil {
		t.Fatal("-a with --service-config was accepted")
	}
	if !strings.Contains(err.Error(), "one namespace") {
		t.Errorf("the refusal does not explain itself: %v", err)
	}
}

func TestWithoutAllThereIsNowhereToLookAndThatIsAnError(t *testing.T) {
	// The old behaviour, kept: no -a, no checkout anywhere up the tree, and the
	// command says what to do rather than acting on the built-in defaults.
	w := newWorld(t)
	_, err := ResolveTargets(TargetOptions{HomeDir: w.home, WorkDir: w.elsewhere, Stderr: io.Discard})
	if !errors.Is(err, ErrNoRepo) {
		t.Errorf("err = %v, want ErrNoRepo", err)
	}
}

// TestOrderedPutsJobserverLastToStartFirstToStop: within a namespace the
// catalog already knows this, and across namespaces the same reason applies one
// level up — the lock is single and shared, and a lease wait must not sit in
// front of a service that is ready to serve.
func TestOrderedPutsJobserverLastToStartFirstToStop(t *testing.T) {
	// Only alpha has a jobserver, and it is registered second, so the eager
	// order is visible.
	w := newWorld(t)
	mustResolve(t, w, w.beta, TargetOptions{})
	mustResolve(t, w, w.alpha, TargetOptions{})

	got, _ := mustResolve(t, w, w.elsewhere, TargetOptions{All: true})
	if order := orderedNames(got); !slices.Equal(order, []string{"beta", "alpha"}) {
		t.Fatalf("registration order = %v, want [beta alpha]", order)
	}

	if order := orderedNames(got.Ordered(ActionStart)); !slices.Equal(order, []string{"beta", "alpha"}) {
		t.Errorf("start order = %v, want the jobserver namespace last", order)
	}
	if order := orderedNames(got.Ordered(ActionStop)); !slices.Equal(order, []string{"alpha", "beta"}) {
		t.Errorf("stop order = %v, want the jobserver namespace first", order)
	}
	// Actions with no lease behind them keep the registration order.
	for _, action := range []string{ActionList, ActionLogs, ActionBuild} {
		if order := orderedNames(got.Ordered(action)); !slices.Equal(order, []string{"beta", "alpha"}) {
			t.Errorf("%s order = %v, want the registration order", action, order)
		}
	}
}

func orderedNames(t Targets) []string {
	out := make([]string, 0, len(t))
	for _, x := range t {
		out = append(out, x.Namespace.Name)
	}
	return out
}

func TestOrderedIsStableWhenEveryNamespaceHasAJobserver(t *testing.T) {
	w := newWorld(t)
	writeFile(t, filepath.Join(w.beta, CatalogFile), "version: 1\nservices:\n  - agent\n  - jobserver\n")
	mustResolve(t, w, w.alpha, TargetOptions{})
	mustResolve(t, w, w.beta, TargetOptions{})

	got, _ := mustResolve(t, w, w.elsewhere, TargetOptions{All: true})
	for _, action := range []string{ActionStart, ActionStop} {
		if order := orderedNames(got.Ordered(action)); !slices.Equal(order, orderedNames(got)) {
			t.Errorf("%s reordered namespaces that all have a jobserver: %v", action, order)
		}
	}
}
