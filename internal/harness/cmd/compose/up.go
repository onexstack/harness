// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package compose

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/spf13/cobra"
	"golang.org/x/term"

	cmdutil "code.feizaonet.com/ai/harness/internal/harness/cmd/util"
	svc "code.feizaonet.com/ai/harness/internal/harness/service"
	"code.feizaonet.com/ai/harness/internal/harness/service/api"
	"code.feizaonet.com/ai/harness/internal/harness/service/engine"
	"code.feizaonet.com/ai/harness/internal/harness/store"
	"code.feizaonet.com/ai/harness/internal/harness/tui"
	"github.com/onexstack/onexai/pkg/lock"
)

const upLong = `Supervise OneX services in the foreground.

This is the difference between start and up. start brings services up and
returns; the supervisor it launched is the kernel, and the processes it left
behind are nobody's. up stays, and watches: a service that exits is restarted
according to its restart policy, a readiness probe that starts failing takes the
service down and brings it back, and what failed for good is reported instead of
disappearing.

Services are brought up in dependency order — whatever a service declared in
depends_on is started first, and waited for in the way the declaration asks for.
Nothing is started until what it needs is ready, so a service that comes up
before its database does is a failure that no longer happens.

Ctrl-C stops every service, in reverse dependency order, and exits. The whole
shutdown is bounded by --shutdown-timeout, after which it is reported rather
than waited on. --keep leaves the services running instead, which is what a
batch job that must outlive the terminal wants. They are unsupervised from that
moment on — the supervisor is the thing that was watching them, and it is gone —
so this is the one way up ends like a start, and it says so when it does.

The supervisor takes a lock on the checkout, so a second up for the same
checkout is refused rather than racing the first over the same processes.

-a/--all supervises every registered checkout at once. It is the one verb whose
scope is what it supervises, so -a here means what it means everywhere else —
the registry is the scope and the names narrow it — with the difference that
"every registered namespace" is several supervisors rather than several
selections: each checkout keeps its own lock, its own socket, its own log
directory and its own state rows, and the board is one screen looking at all of
them. Rows are named ns/service, since two checkouts can have an agent, and the
whole-project keys (R, B, Ctrl-C) act on every checkout. --api is refused: a
TCP listener is one address for the machine, and the unix socket each checkout
answers on is still there.

This is not a daemon and does not become one: it is still the foreground, Ctrl-C
still takes everything down, and when this process exits nothing is watching
those services any more.`

const upExample = `  # Everything, with a live board
  harness compose up

  # Every registered checkout, on one board
  harness compose up -a

  # The checkouts that define a service, wherever they are
  harness compose -a up iam

  # Without a terminal, printing one line per change
  harness compose up --no-tui

  # Start them up and leave them running
  harness compose up --keep

  # Only the services in a group
  harness compose up --groups core`

// upOptions are the flags only this verb has. They live here rather than on
// Options because nothing else takes them, and the parent — which is the MCP
// tool — must not appear to accept a flag that would block a model forever.
type upOptions struct {
	TUI             bool
	NoTUI           bool
	Keep            bool
	ShutdownTimeout time.Duration
	API             bool
	APIAddr         string
	APIToken        string
	APIInsecure     bool
	NoWatch         bool
	AllowEnvCmds    bool
	NoDeps          bool
	Scale           []string
}

// parseScale turns --scale flags into the counts they name.
//
// The syntax is docker compose's — name=N, repeated — because it is the one a
// person already knows, and the alternative (a second flag per service) does not
// exist. What is not docker's is that nothing is written down: this run has three
// workers, the catalog still says two, and the next run without the flag runs
// two. Changing how many of something there are is a change to the catalog.
func parseScale(specs []string) (map[string]int, error) {
	if len(specs) == 0 {
		return nil, nil
	}
	out := make(map[string]int, len(specs))
	for _, spec := range specs {
		name, count, ok := strings.Cut(spec, "=")
		if !ok || name == "" {
			return nil, fmt.Errorf("%q is not a scale: write name=N, e.g. --scale worker=3", spec)
		}
		n, err := strconv.Atoi(strings.TrimSpace(count))
		if err != nil {
			return nil, fmt.Errorf("--scale %s: %q is not a number", name, count)
		}
		if n < 1 {
			return nil, fmt.Errorf("--scale %s=%d: a run cannot have fewer than one copy", name, n)
		}
		out[name] = n
	}
	return out, nil
}

func newCmdUp(o *Options) *cobra.Command {
	u := &upOptions{ShutdownTimeout: 30 * time.Second}
	cmd := &cobra.Command{
		Use:          "up [service...]",
		Short:        "Supervise services in the foreground, restarting what fails",
		Long:         upLong,
		Example:      upExample,
		Args:         cobra.ArbitraryArgs,
		SilenceUsage: true,
		Annotations:  verbAnnotations("Supervise OneX services in the foreground"),
		RunE: func(cmd *cobra.Command, args []string) error {
			o.Services = args
			return runUp(cmd, o, u)
		},
	}
	addServiceConfigFlag(cmd, o)
	cmd.Flags().BoolVar(&u.TUI, "tui", false, "Draw the live board (the default when both stdin and stderr are terminals)")
	cmd.Flags().BoolVar(&u.NoTUI, "no-tui", false, "Print one line per change instead of drawing a board")
	cmd.Flags().BoolVar(&u.Keep, "keep", false, "Leave the services running unsupervised when this exits")
	addGroupsFlag(cmd, o)
	cmd.Flags().DurationVar(&u.ShutdownTimeout, "shutdown-timeout", 30*time.Second,
		"How long the whole shutdown may take before it is abandoned")
	cmd.Flags().BoolVar(&u.API, "api", false, "Also listen on TCP, for callers that cannot reach the socket")
	cmd.Flags().StringVar(&u.APIAddr, "api-addr", api.DefaultTCPAddr, "Where the TCP listener binds")
	cmd.Flags().StringVar(&u.APIToken, "api-token", "", "Bearer token the TCP listener requires")
	cmd.Flags().BoolVar(&u.APIInsecure, "api-insecure", false,
		"Serve TCP with no token, having understood what that exposes")
	cmd.Flags().BoolVar(&u.NoWatch, "no-watch", false,
		"Ignore the file watching the catalog asks for")
	cmd.Flags().BoolVar(&u.AllowEnvCmds, "allow-env-cmds", false,
		"Run the commands the catalog declares in env_cmds (they are code from a file, so they are off by default)")
	cmd.Flags().BoolVar(&u.NoDeps, "no-deps", false,
		"Start the named services without waiting for what they depend on (which must already be running)")
	cmd.Flags().StringArrayVar(&u.Scale, "scale", nil,
		"Run this many copies of a service for this run: --scale name=N (the catalog is not changed)")
	return cmd
}

func runUp(cmd *cobra.Command, o *Options, u *upOptions) error {
	if u.TUI && u.NoTUI {
		return cmdutil.UsageErrorf(cmd, "--tui and --no-tui say opposite things")
	}

	scale, err := parseScale(u.Scale)
	if err != nil {
		return cmdutil.UsageErrorf(cmd, "%v", err)
	}

	scope, err := svc.ResolveTargets(svc.TargetOptions{
		All:       o.All,
		Namespace: o.Namespace,
		Explicit:  o.ServiceConfig,
		Names:     o.Services,
		Scale:     scale,
		// Only under -a, where "every registered namespace" is the whole of what
		// was asked for: two checkouts that both define `agent` are both wanted,
		// not a question to be asked. Every other verb keeps the refusal.
		AllowSharedNames: o.All,
		Stderr:           o.streams.ErrOut,
	})
	if err != nil {
		return cmdutil.UsageErrorf(cmd, "%v", err)
	}
	targets, err := upTargets(cmd, scope, o.All)
	if err != nil {
		return err
	}
	if err := checkScale(scale, targets); err != nil {
		return cmdutil.UsageErrorf(cmd, "%v", err)
	}

	if err := checkNoTCPOverASpan(cmd, len(targets)); err != nil {
		return err
	}

	// The run is opened before anything is supervised: a checkout whose catalog
	// would not load is named here rather than discovered later, because a board
	// quietly missing a checkout is the lie unavailableResult exists to prevent.
	r, err := openRun(cmd, targets, o, u)
	if err != nil {
		return err
	}
	defer r.close()

	ctx := cmd.Context()
	if ctx == nil {
		ctx = context.Background()
	}
	// The board reads Ctrl-C as a key, because it has the terminal in raw mode.
	// Every other way of running this does not, so the signal has to become the
	// same cancellation — otherwise the only way to stop a headless supervisor
	// would be to kill it. One signal stops every checkout: they are one run.
	ctx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()

	// Three cases, and the middle one is why this is not a single condition: a
	// board needs a terminal to draw on, so asking for one without a terminal
	// is a usage error rather than a silent fallback — the run would otherwise
	// block forever waiting for keys that cannot arrive.
	hasTTY := term.IsTerminal(int(os.Stdin.Fd())) && term.IsTerminal(int(os.Stderr.Fd()))
	var err2 error
	switch {
	case u.NoTUI:
		err2 = runHeadless(ctx, r, o, u)
	case u.TUI && !hasTTY:
		return cmdutil.UsageErrorf(cmd,
			"--tui needs a terminal on stdin and stderr, and this run has neither; drop it for --no-tui")
	case u.TUI || hasTTY:
		err2 = runBoard(ctx, r, o, u)
	default:
		err2 = runHeadless(ctx, r, o, u)
	}

	// --keep is the one way this command ends with processes it is no longer
	// watching, so it is the one place up owes the reader the same line a start
	// owes. supervise returns nil on that path and only on it: the other clean
	// exit is Ctrl-C, which takes the services down instead (see stopAndReport).
	if err2 == nil && u.Keep {
		fmt.Fprint(o.streams.ErrOut, keepAdvice)
	}

	if errors.Is(err2, context.Canceled) {
		// Ctrl-C is how this command is stopped. Reporting it as an error would
		// make the one documented way to use it look like a failure, and give a
		// script a non-zero status for doing exactly what it was told.
		return nil
	}
	return err2
}

// upTargets is what this run supervises.
//
// Without -a it is the one checkout this directory resolves to — the ordinary
// run, and the only one that needs no explaining.
//
// With -a it is every registered checkout that received a name, which is every
// registered checkout when no names were given. That is the same reading -a has
// everywhere else in this command group: the registry is the scope and the
// positional names narrow it (see selectAcross, which hands a name several
// checkouts define to all of them when the caller allows it). up is the one
// verb whose scope is also what it takes locks on and supervises, so it is the
// one verb where -a means several supervisors rather than several selections.
func upTargets(cmd *cobra.Command, scope svc.Targets, all bool) (svc.Targets, error) {
	if !all {
		switch {
		case len(scope) == 0:
			return nil, cmdutil.UsageErrorf(cmd, "nothing to supervise: no checkout was resolved")
		case len(scope) > 1:
			// Unreachable without -a — one directory resolves to one checkout —
			// and kept because "several" is a mistake worth a sentence rather
			// than a silent pick of the first.
			return nil, cmdutil.UsageErrorf(cmd,
				"up supervises one checkout, and the names given live in %d (%s); pick one with --namespace",
				len(scope), scope.Labels())
		}
		return scope, nil
	}

	// A catalog that would not load is the run's answer rather than its silence,
	// and it is checked before the narrowing: a checkout whose catalog is
	// missing cannot say whether it is one of the ones that hold the names that
	// were asked for. The one-shot verbs report it as a failed row and carry on
	// with the rest; a supervisor cannot, because the board it draws is the
	// whole of what it has to say, and a checkout missing from it is a run that
	// covered less than it was asked to without ever being able to show it.
	for _, t := range scope {
		if t.Err != nil {
			return nil, fmt.Errorf("%s: %w", t.Namespace.Name, t.Err)
		}
	}

	if len(scope) > 1 {
		// The checkouts that received no name are not what this run is about:
		// they are the ones -a resolved and the names did not reach.
		scope = scope.Named()
	}
	if len(scope) == 0 {
		return nil, cmdutil.UsageErrorf(cmd,
			"-a/--all found no registered checkout to supervise")
	}
	return scope, nil
}

// checkNoTCPOverASpan refuses a TCP listener for a run that supervises more than
// one checkout.
//
// Without --api the surfaces are unix sockets, which are one per checkout by
// construction — every checkout still answers on its own, and `compose ls -a`
// or `compose stop -a` still reach all of it. TCP is one address for the whole
// machine, so a run over several checkouts cannot have it: the honest answer is
// to say so rather than to serve one of them and call it done.
//
// The trigger is any of the flags that turn TCP on, not just --api: --api-addr
// and --api-token do it too (see serveSurface), and a run that only set one of
// those would otherwise fail later with "address already in use".
func checkNoTCPOverASpan(cmd *cobra.Command, checkouts int) error {
	if checkouts <= 1 {
		return nil
	}
	for _, flag := range []string{"api", "api-addr", "api-token", "api-insecure"} {
		if cmd.Flags().Changed(flag) {
			return cmdutil.UsageErrorf(cmd,
				"--%s serves one checkout over TCP, and -a spans %d; drop it for the unix socket each checkout already answers on",
				flag, checkouts)
		}
	}
	return nil
}

// checkScale refuses a --scale for a name no catalog in scope knows.
//
// Said rather than ignored: the run would otherwise have the number of copies
// somebody asked for and no sign that it was not the one they meant. Under -a
// the name only has to exist somewhere: a scale for a service of one checkout
// is not a typo because another checkout does not have it.
func checkScale(scale map[string]int, targets svc.Targets) error {
	for name := range scale {
		known := false
		for _, t := range targets {
			if t.Config != nil && len(t.Config.ReplicasOf(name)) > 0 {
				known = true
				break
			}
		}
		if !known {
			return fmt.Errorf("--scale %s: no such service in %s", name, targets.Labels())
		}
	}
	return nil
}

// resolvedNames is what one checkout of this run supervises: its names,
// narrowed by the group filter, or nothing at all when the filter matches none
// of them.
//
// "Nothing" is not an error the way it is for a single checkout: under -a a
// group is a question asked of every registry entry, and a checkout that
// declares none of it is a checkout this run is not about. The error is for the
// run that matched nothing anywhere (see openRun), which is the one that was
// asked for something that does not exist.
func resolvedNames(t svc.Target, groups []string) []string {
	names := t.Names
	if len(names) == 0 {
		names = t.Config.Names()
	}
	out, err := filterGroups(t.Config, names, groups)
	if err != nil {
		// Not this run's checkout. An empty selection is an error for a run of
		// one and an ordinary outcome for a run of several, and that difference
		// is decided once, for the whole run (see openRun).
		return nil
	}
	return out
}

// filterGroups narrows a selection to the services carrying one of the labels.
func filterGroups(cfg *svc.Config, names, groups []string) ([]string, error) {
	if len(groups) == 0 {
		return names, nil
	}
	var out []string
	for _, n := range names {
		if cfg.InGroups(n, groups) {
			out = append(out, n)
		}
	}
	if len(out) == 0 {
		known := strings.Join(cfg.Groups(), " ")
		if known == "" {
			known = "none are declared"
		}
		return nil, fmt.Errorf("no service is in %s (groups here: %s)",
			strings.Join(groups, ","), known)
	}
	return out, nil
}

// acquireUpLocks takes every checkout's single-supervisor lock, or none of them.
//
// The granularity is one supervisor per checkout rather than one per machine:
// two checkouts each supervised is the ordinary arrangement — the registry
// lists them side by side — and a machine-wide lock would refuse the second.
// That is also why this takes a set rather than one: a run over several
// checkouts is several supervisors, and half of them holding a lock with the
// other half refused would be a run that supervises less than it says.
//
// The paths are taken in a fixed order so that two runs racing for the same two
// checkouts have a deterministic loser. lock.Acquire does not block, so a lock
// order cannot deadlock — what it decides is who is told what.
func acquireUpLocks(targets svc.Targets) ([]*lock.Lock, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}

	type pending struct {
		ns   string
		path string
	}
	want := make([]pending, 0, len(targets))
	for _, t := range targets {
		sum := sha256.Sum256([]byte(store.NamespaceKey(t.Config.RepoRoot())))
		want = append(want, pending{
			ns:   t.Namespace.Name,
			path: filepath.Join(home, ".harness", "locks", "compose-"+hex.EncodeToString(sum[:8])+".lock"),
		})
	}
	sort.Slice(want, func(i, j int) bool { return want[i].path < want[j].path })

	held := make([]*lock.Lock, 0, len(want))
	for _, w := range want {
		l, err := lock.Acquire(w.path, fmt.Sprintf("harness compose up for %s", w.ns))
		if err != nil {
			for _, h := range held {
				_ = h.Release()
			}
			// The checkout is named rather than the path: the path is a hash,
			// and what a reader needs to know is which one is already taken.
			return nil, fmt.Errorf("%s: %w", w.ns, err)
		}
		held = append(held, l)
	}
	return held, nil
}

// serveSurface opens the control surface a running supervisor answers on.
//
// The unix socket is always opened: it is this user's file, mode 0600, and it
// is how `compose ls` and `compose stop` reach a supervisor rather than the rows on
// disk. TCP is the opt-in half, and it needs a token — refusing to open a port
// without one is the difference between a decision and an accident.
func serveSurface(cmd *cobra.Command, eng *engine.Engine, u *upOptions, o *Options) (*api.Server, error) {
	opts := api.Options{Engine: eng, Stderr: o.streams.ErrOut}

	if u.API || u.APIAddr != api.DefaultTCPAddr || u.APIToken != "" {
		opts.Network = "tcp"
		opts.Addr = u.APIAddr
		opts.Token = u.APIToken
		if opts.Token == "" {
			opts.Token = os.Getenv("HARNESS_COMPOSE_TOKEN")
		}
		if opts.Token == "" && !u.APIInsecure {
			return nil, cmdutil.UsageErrorf(cmd,
				"a TCP listener needs --api-token (or HARNESS_COMPOSE_TOKEN); add --api-insecure to serve it to anyone who can reach the port")
		}
	}

	srv, err := api.New(opts)
	if err != nil {
		return nil, err
	}
	srv.Start()
	return srv, nil
}

// item is one engine event together with the checkout it came from. The engines
// have no idea they are one of several — each is the whole world to its own
// processes — so the checkout is attached here, where the fan-in happens.
type item struct {
	co *checkout
	ev engine.Event
}

// checkout is one checkout this run supervises: the engine that owns its
// processes, the lock that makes this the only supervisor for it, the control
// surface it answers on, and the services it was asked to run.
type checkout struct {
	target svc.Target
	names  []string
	eng    *engine.Engine
	lock   *lock.Lock
	surf   *api.Server
}

// upRun is everything one invocation of up supervises: the checkouts, and the
// mapping a board row needs to get back to the engine that owns it.
type upRun struct {
	checkouts []*checkout
	// multi is whether this run spans several checkouts. Everything that names
	// a process goes through it, and a run of one names its services plainly:
	// that is what keeps the board it draws the board it always drew.
	multi bool
	// rows maps a board row id to the checkout and the bare service name behind
	// it. Both are settled once the catalogs are read, so this is built once.
	rows map[string]rowRef
}

// rowRef is what a board row id resolves to.
type rowRef struct {
	co   *checkout
	name string
}

// id is how this run names one service on its front ends.
func (r *upRun) id(co *checkout, name string) string {
	return qual(r.multi, co.target.Namespace.Name, name)
}

// resolve turns a board row id back into what acts on it. Nothing parses an id:
// it is an identity, and this map is what knows what it identifies.
func (r *upRun) resolve(id string) (rowRef, bool) {
	ref, ok := r.rows[id]
	return ref, ok
}

// inOrder is the checkouts in the order an action should visit them (see
// Targets.Ordered, whose reason is the shared jobserver lease). The board keeps
// the order the catalogs were resolved in: it is a reading of what is running
// rather than a plan for starting it.
func (r *upRun) inOrder(action string) []*checkout {
	targets := make(svc.Targets, 0, len(r.checkouts))
	byNS := make(map[string]*checkout, len(r.checkouts))
	for _, co := range r.checkouts {
		targets = append(targets, co.target)
		byNS[co.target.Namespace.Name] = co
	}
	out := make([]*checkout, 0, len(r.checkouts))
	for _, t := range targets.Ordered(action) {
		out = append(out, byNS[t.Namespace.Name])
	}
	return out
}

// labels names the checkouts, for a line that has to say what a run covers.
func (r *upRun) labels() string {
	out := make([]string, 0, len(r.checkouts))
	for _, co := range r.checkouts {
		out = append(out, co.target.Namespace.Name)
	}
	return strings.Join(out, ", ")
}

// count is how many services this run supervises, across every checkout.
func (r *upRun) count() int {
	n := 0
	for _, co := range r.checkouts {
		n += len(co.names)
	}
	return n
}

// close releases everything this run acquired, in the order it took it: the
// surfaces, the engines, the locks. It is safe on a run that was only partly
// opened, which is the point of it — see openRun.
func (r *upRun) close() {
	for _, co := range r.checkouts {
		if co.surf != nil {
			_ = co.surf.Close()
		}
		if co.eng != nil {
			co.eng.Close()
		}
		if co.lock != nil {
			_ = co.lock.Release()
		}
	}
}

// boardTitle is what the board is looking at: the one checkout it supervises,
// or how many checkouts and how many services — which is the only place the
// per-checkout split can be said, the totals line being one line.
func boardTitle(r *upRun) string {
	if len(r.checkouts) == 1 {
		return fmt.Sprintf("harness compose up · %s", r.checkouts[0].target.Namespace.Name)
	}
	return fmt.Sprintf("harness compose up · %d checkouts · %d services", len(r.checkouts), r.count())
}

// openRun acquires every checkout this run supervises and builds its engine.
//
// It is all or nothing. A run that could only open some of its checkouts would
// be a supervisor covering less than it was asked to, and the place to say so is
// before the first lock rather than on a board that is quietly missing a row.
func openRun(cmd *cobra.Command, targets svc.Targets, o *Options, u *upOptions) (*upRun, error) {
	type planned struct {
		target svc.Target
		names  []string
	}
	var want []planned
	for _, t := range targets {
		names := resolvedNames(t, o.Groups)
		if len(names) == 0 {
			if len(targets) == 1 {
				// A run of one has to be told which groups this catalog does
				// declare: there is no other checkout that might have them.
				_, err := filterGroups(t.Config, t.Config.Names(), o.Groups)
				return nil, err
			}
			// A checkout that declares none of the groups asked for is a
			// checkout this run is not about. Whether *somewhere* had them is
			// decided below.
			continue
		}
		want = append(want, planned{target: t, names: names})
	}
	if len(want) == 0 {
		return nil, cmdutil.UsageErrorf(cmd, "no service is in %s in %s",
			strings.Join(o.Groups, ","), targets.Labels())
	}

	scoped := make(svc.Targets, 0, len(want))
	for _, p := range want {
		scoped = append(scoped, p.target)
	}
	locks, err := acquireUpLocks(scoped)
	if err != nil {
		return nil, err
	}

	r := &upRun{multi: len(want) > 1, rows: make(map[string]rowRef)}
	for i, p := range want {
		// The lease is deliberately the unscoped store's: the lock it describes
		// lives in a backend every checkout shares, so a forced stop in one is a
		// reason for a start in another to wait.
		var co *checkout
		var lease svc.Lease
		var store0 *store.CheckoutStore
		if s := o.factory.Session().Store; s != nil {
			store0 = s.ForCheckout(store.NamespaceKey(p.target.Config.RepoRoot()))
			lease = s
		}
		eng, err := engine.New(engine.Options{
			Config:       p.target.Config,
			Store:        store0,
			Lease:        lease,
			Namespace:    p.target.Namespace.Name,
			NoWatch:      u.NoWatch,
			AllowEnvCmds: u.AllowEnvCmds,
			NoDeps:       u.NoDeps,
			Stderr:       o.streams.ErrOut,
		})
		if err != nil {
			for _, l := range locks[i:] {
				_ = l.Release()
			}
			r.close()
			return nil, err
		}
		co = &checkout{target: p.target, names: p.names, eng: eng, lock: locks[i]}
		r.checkouts = append(r.checkouts, co)
		for _, name := range p.names {
			r.rows[r.id(co, name)] = rowRef{co: co, name: name}
		}
	}

	for _, co := range r.checkouts {
		surf, err := serveSurface(cmd, co.eng, u, o)
		if err != nil {
			r.close()
			return nil, err
		}
		co.surf = surf
	}
	return r, nil
}

// event is the event as this front end shows it: the process named the way this
// run names it, which for a run over several checkouts carries its checkout.
func (it item) event(multi bool) engine.Event {
	it.ev.Process = qual(multi, it.co.target.Namespace.Name, it.ev.Process)
	return it.ev
}

// runBoard draws the live board while every checkout is supervised.
func runBoard(ctx context.Context, r *upRun, o *Options, u *upOptions) error {
	raw := tui.NewLogView(0)
	stats := newStatsSampler(r.checkouts)
	defer stats.stop()

	// What a whole-project action runs under. It is the run's context and not
	// the board's, and it is cancelled when this function returns — which is
	// what happens when the reader quits the board or Ctrl-Cs out of it, and
	// what stops a build in its tracks rather than leaving a make behind to
	// rewrite the binaries this run is about to stop.
	action, cancelAction := context.WithCancel(ctx)
	defer cancelAction()

	// progress is the one voice on the board that is this side's own; the rest
	// of it is the engines' event streams. A channel rather than a call into an
	// engine, because a run over several checkouts has several engines and none
	// of them speaks for the others.
	progress := make(chan string, 256)
	say := func(line string) {
		select {
		case progress <- line:
		default:
			// A full channel is a board that is not keeping up. A build must
			// not be held up by one, and this is progress rather than a result,
			// so dropping the line is the lesser of the two losses.
		}
	}

	// One project-wide action at a time: a build is minutes, and a second
	// restart asked for while the first is still bringing services back is a
	// second set of restarts racing the first.
	var busy atomic.Bool

	return tui.RunServiceBoard(raw, tui.BoardOptions{
		Title: boardTitle(r),
		Refresh: func() []tui.BoardRow {
			var rows []tui.BoardRow
			for _, co := range r.checkouts {
				rows = append(rows, boardRows(co.eng.Snapshot(), co.target.Config, co.eng,
					r.multi, co.target.Namespace.Name)...)
			}
			return rows
		},
		Info: func(id string) []tui.InfoLine {
			ref, ok := r.resolve(id)
			if !ok {
				return nil
			}
			return boardInfo(ref.co.target.Config, ref.co.target.Namespace.Name, ref.name)
		},
		Dependents: func() []tui.GraphNode {
			var nodes []tui.GraphNode
			for _, co := range r.checkouts {
				nodes = append(nodes, boardGraph(co.target.Config, co.names,
					co.target.Namespace.Name, r.multi)...)
			}
			return nodes
		},
		Signals: boardSignals(),
		OnCommand: func(id, verb string) {
			// Off the UI goroutine: a supervisor takes a moment to act, and the
			// board must keep drawing while it does. The outcome needs no
			// channel back — the engines publish it as events, which is the
			// same path everything else reaches the board by.
			if isProjectVerb(verb) {
				if !busy.CompareAndSwap(false, true) {
					say("上一个动作还没结束，等它跑完")
					return
				}
				go func() {
					defer busy.Store(false)
					boardAction(verb, r, say).run(action)
				}()
				return
			}
			ref, ok := r.resolve(id)
			if !ok {
				return
			}
			go func() {
				switch {
				case verb == "restart":
					_ = ref.co.eng.Restart(ref.name) //nolint:errcheck // reported on the event stream
				case verb == "stop":
					_ = ref.co.eng.StopOne(ref.name) //nolint:errcheck // reported on the event stream
				case verb == "pause":
					_ = ref.co.eng.Pause(ref.name) //nolint:errcheck // reported on the event stream
				case verb == "unpause":
					_ = ref.co.eng.Unpause(ref.name) //nolint:errcheck // reported on the event stream
				case strings.HasPrefix(verb, "signal:"):
					_ = ref.co.eng.Signal(ref.name, strings.TrimPrefix(verb, "signal:")) //nolint:errcheck
				}
			}()
		},
	}, func(ctx context.Context, send func(tui.BoardMessage)) error {
		stopStats := stats.start(ctx, send)
		defer stopStats()
		go drainNotes(ctx, progress, send)
		return supervise(ctx, r, u, func(it item) {
			if message, ok := toBoard(it.event(r.multi)); ok {
				send(message)
			}
		})
	})
}

// drainNotes puts the run's own lines on the board, where the processes' are.
func drainNotes(ctx context.Context, in <-chan string, send func(tui.BoardMessage)) {
	for {
		select {
		case line := <-in:
			send(tui.BoardMessage{Kind: "note", Line: line})
		case <-ctx.Done():
			return
		}
	}
}

// runHeadless prints one line per change.
func runHeadless(ctx context.Context, r *upRun, o *Options, u *upOptions) error {
	// What -a resolved to is said once, here: from this point on every line
	// carries the checkout it belongs to. A run of one has nothing to say — its
	// lines are the ones they have always been.
	if r.multi {
		fmt.Fprintf(o.streams.ErrOut, "harness: -a/--all is supervising %d checkouts (%s)\n",
			len(r.checkouts), r.labels())
	}
	h := &headless{w: o.streams.ErrOut, paint: colorizer(colorEnabledOn(o.streams.ErrOut)), multi: r.multi}
	return supervise(ctx, r, u, func(it item) {
		ns := it.co.target.Namespace.Name
		h.fit(it.co.eng.Snapshot(), ns)
		h.line(it.event(r.multi))
	})
}

// supervise is the run loop both front ends share: bring every checkout up, hand
// every event to report, and take them down again when the context ends.
//
// The subscriptions are taken before the first process is launched, because both
// fronts are showing why things happen: a board that subscribed afterwards would
// open on a run already in progress and would have to guess. All of them, before
// any of them, for the same reason.
func supervise(ctx context.Context, r *upRun, u *upOptions, report func(item)) error {
	subs := make(map[*checkout]*engine.Subscription, len(r.checkouts))
	for _, co := range r.checkouts {
		subs[co] = co.eng.Subscribe(1024)
	}
	defer func() {
		for _, sub := range subs {
			sub.Close()
		}
	}()

	items := make(chan item, 1024)
	for _, co := range r.checkouts {
		go func(co *checkout, sub *engine.Subscription) {
			for {
				select {
				case ev := <-sub.C:
					// A subscription is never closed by the engine, so the
					// context is what ends this goroutine — and it is selected on
					// at the send as well as here, or a reader who leaves the
					// board leaks one of these per checkout.
					select {
					case items <- item{co: co, ev: ev}:
					case <-ctx.Done():
						return
					}
				case <-ctx.Done():
					return
				}
			}
		}(co, subs[co])
	}

	// The checkouts start in the order the shared jobserver lease asks for (see
	// Targets.Ordered): what a process waits for is inside its own checkout, and
	// the order between checkouts is about one lock in a backend they share. It
	// is an order and not a serialization — two jobservers still meet at the
	// lease itself, which is what the lease is for.
	started := make([]*checkout, 0, len(r.checkouts))
	for _, co := range r.inOrder(svc.ActionStart) {
		if err := co.eng.Start(ctx, co.names); err != nil {
			// What is already up is this run's and nobody else's: there is no
			// single engine whose Close would catch it, so it is taken down the
			// way a Ctrl-C takes it down — visibly.
			stopCheckouts(started, items, u, report)
			return err
		}
		started = append(started, co)
	}

	// The loop ends when the caller's context does — the Ctrl-C the board turns
	// into a cancel, or the signal the headless path installs.
	for {
		select {
		case it := <-items:
			report(it)
		case <-ctx.Done():
			if u.Keep {
				// The services outlive the supervisor on purpose, so it has to
				// leave without touching them: closing it alone would kill
				// everything it was watching, which is exactly what --keep
				// asks it not to do.
				for _, co := range r.checkouts {
					co.eng.Detach()
				}
				return nil
			}
			return stopCheckouts(r.checkouts, items, u, report)
		}
	}
}

// stopCheckouts takes the given checkouts down while still reporting what
// happens, because a shutdown is exactly when a reader wants to watch.
//
// They go down together rather than one after another: checkouts are independent
// by construction — that is what a checkout is — and two stacks should not take
// twice as long to come down. The timeout is the whole shutdown's, not each
// one's.
func stopCheckouts(cos []*checkout, items <-chan item, u *upOptions, report func(item)) error {
	ctx, cancel := context.WithTimeout(context.Background(), u.ShutdownTimeout)
	defer cancel()

	done := make(chan error, len(cos))
	for _, co := range cos {
		go func(co *checkout) { done <- co.eng.Stop(ctx) }(co)
	}

	// The last error is the one this returns: it describes the state the run
	// ended in, and there is one exit status to give.
	var last error
	for stopped := 0; stopped < len(cos); {
		select {
		case it := <-items:
			report(it)
		case err := <-done:
			last = err
			stopped++
		case <-ctx.Done():
			return fmt.Errorf("the shutdown did not finish in %s", u.ShutdownTimeout)
		}
	}
	// Whatever is still queued belongs on the screen too, so it is drained
	// rather than dropped.
	for {
		select {
		case it := <-items:
			report(it)
		default:
			return last
		}
	}
}
