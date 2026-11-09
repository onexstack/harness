// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package service

import (
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
)

// Target is one namespace and the services selected inside it.
//
// A Config that is nil is a namespace that could not be loaded. It is kept in
// the list rather than dropped so the run can say so and fail: `-a start` that
// quietly skipped a checkout would exit 0 having done less than it was asked to.
type Target struct {
	Namespace Namespace
	Config    *Config
	Names     []string
	// Err is why Config is nil.
	Err error
}

// Targets is everything one command was asked to act on.
type Targets []Target

// Multi reports whether the run spans more than one namespace. It is what the
// output layer uses to decide whether naming the namespace on every line earns
// its width — one namespace needs no label, and that is the common case.
func (t Targets) Multi() bool { return len(t) > 1 }

// Labels names the namespaces, in the order they were resolved, for an error
// message that tells the user what they could have typed instead.
func (t Targets) Labels() string { return t.labels(nil) }

// Named is the namespaces a positional name actually landed in.
//
// Under -a every registered namespace is resolved, but only the ones that
// define a name the user typed receive it (see selectAcross); the rest keep an
// empty selection, which is what "everything, everywhere" means and is not a
// selection at all. This is the narrowing for a run that has to land somewhere:
// `-a start iam` is every namespace searched, and the ones that have it.
func (t Targets) Named() Targets {
	out := make(Targets, 0, len(t))
	for _, x := range t {
		if len(x.Names) > 0 {
			out = append(out, x)
		}
	}
	return out
}

// TargetOptions is everything the command line can say about where to look.
type TargetOptions struct {
	// All is -a/--all: every namespace registered on this machine, instead of
	// the one this directory resolves to.
	All bool
	// Namespace is -n/--namespace: a registered namespace by name, or the
	// directory of one written as a path. A bare word is a name, so a directory
	// has to be spelled `./onex` or `/abs/onex` — see locateRepo for why the
	// other order, which this used to use, made `-n onex` mean a Helm chart.
	Namespace string
	// Explicit is --service-config: one catalog file, which is one namespace's.
	Explicit string
	// Names is the positional service list; empty means every service in scope.
	Names []string
	// Scale overrides replica counts while the catalog is read; see
	// LoadOptions.Scale. It reaches the loader through here because the loader is
	// what spends a replica count.
	Scale map[string]int
	// AllowSharedNames lets a name that several namespaces define be given to
	// all of them instead of refused. It is for a verb that acts on the whole
	// scope rather than on one thing — `compose -a up agent` supervises both
	// checkouts' agent, which is what "every registered namespace" means. Every
	// other verb wants the refusal: `stop agent` that stopped the other
	// checkout's agent is the bug the namespace key on the store was added to
	// end, and a verb that has to pick one is better off asking.
	AllowSharedNames bool
	HomeDir          string
	WorkDir          string
	Stderr           io.Writer
}

// ResolveTargets turns the command line into the namespaces and services to act
// on, and registers the namespace it found as a side effect.
//
// # Why the registration happens here
//
// Resolving a catalog is the evidence that this machine cares about that
// checkout, and doing it here means nobody has to run a command to declare one.
// It writes the registry only when the checkout is new to it (see
// Registry.Upsert), so on a machine that has seen the checkout before this is a
// read — which is what keeps the read-only verbs read-only in the ordinary case.
func ResolveTargets(o TargetOptions) (Targets, error) {
	if o.WorkDir == "" {
		o.WorkDir, _ = os.Getwd()
	}
	if o.HomeDir == "" {
		o.HomeDir = homeDir()
	}
	if o.Stderr == nil {
		o.Stderr = os.Stderr
	}
	var out Targets
	var err error
	if o.All {
		out, err = resolveEvery(o)
	} else {
		out, err = resolveOne(o)
	}
	if err != nil {
		return nil, err
	}

	return out, nil
}

// resolveOne is the default scope: the single namespace this directory resolves
// to, exactly as every invocation behaved before -a existed.
func resolveOne(o TargetOptions) (Targets, error) {
	cfg, err := Load(LoadOptions{
		Repo:     o.Namespace,
		Explicit: o.Explicit,
		HomeDir:  o.HomeDir,
		WorkDir:  o.WorkDir,
		Stderr:   o.Stderr,
		Scale:    o.Scale,
	})
	if err != nil {
		return nil, err
	}
	names, err := cfg.Resolve(o.Names)
	if err != nil {
		return nil, err
	}
	ns := Register(o.HomeDir, cfg.RepoRoot(), o.Stderr)
	return Targets{{Namespace: ns, Config: cfg, Names: names}}, nil
}

// resolveEvery is -a: every namespace this machine knows about.
func resolveEvery(o TargetOptions) (Targets, error) {
	if o.Explicit != "" {
		return nil, fmt.Errorf("%w: --service-config names one catalog, which is one namespace; -a would not know what to do with it", ErrBadCatalog)
	}

	// The directory you are standing in counts even before anything has
	// recorded it. Without this, `-a` would do nothing at all the first time it
	// is run in a checkout, and "run some other command here first" is a rule
	// with no reason a user could see.
	//
	// It resolving to nothing, on the other hand, is the ordinary case — this is
	// the command you run from anywhere — so no error is reported for it.
	if root := walkUpForRepo(o.WorkDir); root != "" {
		Register(o.HomeDir, root, o.Stderr)
	}

	reg, err := LoadRegistry(o.HomeDir)
	if err != nil {
		return nil, err
	}

	entries := reg.Namespaces
	if o.Namespace != "" {
		ns, ok := reg.Lookup(o.Namespace)
		if !ok {
			return nil, fmt.Errorf("%w: %q is neither a directory nor a registered namespace (registered: %s)",
				ErrNoRepo, o.Namespace, reg.labels())
		}
		entries = []Namespace{ns}
	}
	if len(entries) == 0 {
		return nil, fmt.Errorf("%w: no namespace is registered yet; run a command in one, or add it to %s",
			ErrNoRepo, RegistryFile)
	}

	out := make(Targets, 0, len(entries))
	for _, ns := range entries {
		t := Target{Namespace: ns}
		cfg, err := Load(LoadOptions{
			Repo: ns.Path, HomeDir: o.HomeDir, WorkDir: o.WorkDir, Stderr: o.Stderr, Scale: o.Scale,
		})
		if err != nil {
			t.Err = fmt.Errorf("namespace %s: %w", ns.Name, err)
			out = append(out, t)
			continue
		}
		t.Config = cfg
		if len(o.Names) == 0 {
			t.Names = cfg.Names()
		}
		out = append(out, t)
	}

	if len(o.Names) > 0 {
		if err := selectAcross(out, o.Names, o.AllowSharedNames); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// selectAcross fills in each target's share of the positional name list.
//
// A name is only allowed to be ambiguous when it was not asked for by name: with
// no names the run means "everything, everywhere", and two namespaces can
// honestly both have an "agent". Naming one, on the other hand, means the user
// has one service in mind, and picking a namespace for them would pick wrong
// half the time — `stop agent` that stops the other checkout's agent is exactly
// the bug the store's namespace key was added to end. shared names say the
// opposite for the one verb that acts on the whole scope: there, both checkouts'
// agent is the answer rather than a question.
func selectAcross(out Targets, names []string, shared bool) error {
	owners := map[string][]int{}
	for i, t := range out {
		if t.Config == nil {
			continue
		}
		for _, n := range names {
			if t.Config.Has(n) {
				owners[n] = append(owners[n], i)
			}
		}
	}

	for _, n := range names {
		switch {
		case len(owners[n]) == 0:
			return fmt.Errorf("%w: no registered namespace has a service %q", ErrBadCatalog, n)
		case len(owners[n]) == 1, shared:
			for _, i := range owners[n] {
				if !slices.Contains(out[i].Names, n) {
					out[i].Names = append(out[i].Names, n)
				}
			}
		default:
			return fmt.Errorf("%w: %q is in %d namespaces (%s); narrow with --namespace",
				ErrBadCatalog, n, len(owners[n]), out.labels(owners[n]))
		}
	}
	return nil
}

// labels returns the registered labels of the given targets, in order, for an
// error message that tells the user what to type.
func (t Targets) labels(indexes []int) string {
	if indexes == nil {
		out := make([]string, 0, len(t))
		for _, x := range t {
			out = append(out, x.Namespace.Name)
		}
		return strings.Join(out, ", ")
	}
	out := make([]string, 0, len(indexes))
	for _, i := range indexes {
		out = append(out, t[i].Namespace.Name)
	}
	return strings.Join(out, ", ")
}

// labels returns the registered namespace labels, for an error message that
// tells the user what they could have typed instead.
func (r *Registry) labels() string {
	if len(r.Namespaces) == 0 {
		return "none"
	}
	out := make([]string, 0, len(r.Namespaces))
	for _, ns := range r.Namespaces {
		out = append(out, ns.Name)
	}
	return strings.Join(out, ", ")
}

// Ordered returns the targets in the order an action should visit them.
//
// Within one namespace the catalog already decides the order, and the reason is
// jobserver's lease. Across namespaces there was nothing to decide until -a
// existed, and the same reason now applies one level up: the lease is a single
// lock in a backend every namespace shares, so a jobserver coming up in one
// place and a jobserver going down in another are one lock being taken and
// released, and the point of the order is that the two do not overlap.
//
// A namespace whose selection does not include jobserver is unaffected and keeps
// its registration order. So does a run where every namespace has one — moving
// them all to one end of the list changes nothing.
func (t Targets) Ordered(action string) Targets {
	switch action {
	case ActionStart, ActionRestart:
		return t.withJobserver(false)
	case ActionStop:
		return t.withJobserver(true)
	default:
		return t
	}
}

func (t Targets) withJobserver(first bool) Targets {
	has := func(x Target) bool {
		return x.Config != nil && slices.Contains(x.Names, Jobserver)
	}
	out := make(Targets, 0, len(t))
	if first {
		for _, x := range t {
			if has(x) {
				out = append(out, x)
			}
		}
	}
	for _, x := range t {
		if !has(x) {
			out = append(out, x)
		}
	}
	if !first {
		for _, x := range t {
			if has(x) {
				out = append(out, x)
			}
		}
	}
	return out
}
