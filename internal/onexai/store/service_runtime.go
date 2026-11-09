// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package store

import (
	"database/sql"
	"errors"
	"strings"
	"time"
)

// The two values DesiredState can hold. Intent is a word rather than a bool
// because the table also has to survive being read by a command that knows
// nothing about this schema, and an empty string has to stay distinguishable
// from "wanted down" — a row written before this table existed means neither.
const (
	// DesiredRunning is the intent that a service should be up.
	DesiredRunning = "running"

	// DesiredStopped is the intent that a service should be down. It is what
	// stands a restart down: a supervisor that is between incarnations when a
	// stop arrives must not relaunch, and this is the half of that decision the
	// stop can make on its own.
	DesiredStopped = "stopped"
)

// ServiceRuntime is the supervisor-visible half of a service's state: what is
// wanted of it, and what was last seen of it.
//
// # Why it is not LocalService
//
// LocalService records what the last one-shot command did. This records what is
// true now. They are written by different paths — one by `compose start`/`compose stop`,
// this one by a running supervisor and by the stop that has to reach it — and
// keeping them apart is what stops one path's full-row write from erasing the
// other's bookkeeping (see the table's comment in migrate.go).
type ServiceRuntime struct {
	// Namespace is the catalog root the service belongs to, absolute and
	// symlink-free, and the row's key together with Name. See
	// LocalService.Namespace for why a name is not a namespace.
	Namespace string
	Name      string

	// DesiredState is DesiredRunning or DesiredStopped.
	DesiredState string

	// StopEpoch counts the stops this service has been asked for. A restarter
	// remembers the value it read before backing off and refuses to relaunch
	// unless the value is unchanged, which is what makes a stop that lands
	// inside a restart window take effect instead of being undone by it.
	//
	// It is persisted rather than remembered because the stop is usually a
	// different process from the restarter.
	StopEpoch int64

	State        string
	Ready        bool
	RestartCount int64

	// Generation increments on every launch. Events and decisions carry the
	// generation they were made under so that a notice about the previous
	// incarnation can be discarded instead of acted on.
	Generation int64

	// ExitCode is -1 until an exit has been observed.
	ExitCode int
	ExitAt   int64
	ReadyAt  int64

	// SupervisorPid and SupervisorStartMS identify the process that is
	// supervising this service, and are a pair for the same reason LocalService
	// stores (Pid, ProcStartMS) as one: a pid alone is reused.
	SupervisorPid     int
	SupervisorStartMS int64

	// Groups are the runtime group labels the service is in, as declared by the
	// catalog's `group:` list. Not to be confused with the namespace, which is
	// the checkout and scopes the row itself.
	Groups []string

	UpdatedAt int64
}

const serviceRuntimeColumns = `namespace, name, desired_state, stop_epoch, state, ready,
	restart_count, generation, exit_code, exit_at, ready_at,
	supervisor_pid, supervisor_start_ms, groups, updated_at`

func scanServiceRuntime(row interface{ Scan(...any) error }) (*ServiceRuntime, error) {
	var (
		rt     ServiceRuntime
		ready  int
		groups string
	)
	err := row.Scan(&rt.Namespace, &rt.Name, &rt.DesiredState, &rt.StopEpoch, &rt.State, &ready,
		&rt.RestartCount, &rt.Generation, &rt.ExitCode, &rt.ExitAt, &rt.ReadyAt,
		&rt.SupervisorPid, &rt.SupervisorStartMS, &groups, &rt.UpdatedAt)
	if err != nil {
		return nil, err
	}
	rt.Ready = ready != 0
	// The column stores the comma-separated form; an empty column is no groups
	// rather than one empty group.
	if groups != "" {
		rt.Groups = strings.Split(groups, ",")
	}
	return &rt, nil
}

// GetServiceRuntime returns this namespace's runtime row for a service, or
// ErrNotFound. A service that has a LocalService row but no runtime row has
// simply never been supervised.
func (c *CheckoutStore) GetServiceRuntime(name string) (*ServiceRuntime, error) {
	if c == nil || c.s == nil {
		return nil, ErrNotFound
	}
	row := c.s.db.QueryRow(`SELECT `+serviceRuntimeColumns+
		` FROM local_service_runtime WHERE namespace = ? AND name = ?`, c.checkout, name)
	got, err := scanServiceRuntime(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return got, err
}

// ListServiceRuntimes returns this namespace's runtime rows, keyed by name, in
// one query.
func (c *CheckoutStore) ListServiceRuntimes() (map[string]*ServiceRuntime, error) {
	if c == nil || c.s == nil {
		return map[string]*ServiceRuntime{}, nil
	}
	rows, err := c.s.db.Query(`SELECT `+serviceRuntimeColumns+
		` FROM local_service_runtime WHERE namespace = ?`, c.checkout)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := map[string]*ServiceRuntime{}
	for rows.Next() {
		got, err := scanServiceRuntime(rows)
		if err != nil {
			return nil, err
		}
		out[got.Name] = got
	}
	return out, rows.Err()
}

// PutServiceRuntime upserts what a supervisor observes of a service.
//
// # It deliberately does not write the intent columns
//
// desired_state and stop_epoch are absent from the update below, so a
// supervisor that writes back a snapshot it read a moment ago cannot revert a
// stop that arrived in between. That is the same failure this table exists to
// make impossible, one level down: the supervisor's view of a row is by
// definition stale, and intent is the one half of it that staleness must never
// be allowed to undo. Intent is written only by MarkDesired and BumpStopEpoch,
// and only in the direction the writer actually intends.
//
// A new row has no intent to preserve, so the insert seeds it from the caller.
func (c *CheckoutStore) PutServiceRuntime(rt *ServiceRuntime) error {
	if c == nil || c.s == nil {
		return errors.New("store is unavailable")
	}
	// The view decides the namespace, not the caller, for the same reason
	// CheckoutStore.PutLocalService does.
	rt.Namespace = c.checkout

	ready := 0
	if rt.Ready {
		ready = 1
	}
	_, err := c.s.db.Exec(`INSERT INTO local_service_runtime
			(namespace, name, desired_state, stop_epoch, state, ready,
			 restart_count, generation, exit_code, exit_at, ready_at,
			 supervisor_pid, supervisor_start_ms, groups, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(namespace, name) DO UPDATE SET
			state = excluded.state,
			ready = excluded.ready,
			restart_count = excluded.restart_count,
			generation = excluded.generation,
			exit_code = excluded.exit_code,
			exit_at = excluded.exit_at,
			ready_at = excluded.ready_at,
			supervisor_pid = excluded.supervisor_pid,
			supervisor_start_ms = excluded.supervisor_start_ms,
			groups = excluded.groups,
			updated_at = excluded.updated_at`,
		rt.Namespace, rt.Name, rt.DesiredState, rt.StopEpoch, rt.State, ready,
		rt.RestartCount, rt.Generation, rt.ExitCode, rt.ExitAt, rt.ReadyAt,
		rt.SupervisorPid, rt.SupervisorStartMS, strings.Join(rt.Groups, ","), time.Now().Unix())
	return err
}

// BumpStopEpoch records the intent to stop a service and increments its stop
// epoch, returning the new epoch. It is the only correct way to stop a service
// that a supervisor might be restarting.
//
// # Why the increment and not just the word
//
// A restarter in another process may already be part-way through a restart when
// the stop arrives: it has killed the old incarnation and is waiting out a
// backoff. The stop sees nothing to signal, so it cannot signal anything — the
// only thing it can do is leave a mark the restarter will read when the backoff
// expires. Incrementing rather than setting is what makes a *second* stop
// distinguishable from the first, so a restarter cannot mistake a stop it has
// already honoured for one that arrived after its last read.
//
// The row is created if it does not exist: a stop of a service that was never
// supervised still has to be visible to a supervisor that starts a moment later.
func (c *CheckoutStore) BumpStopEpoch(name string) (int64, error) {
	if c == nil || c.s == nil {
		return 0, errors.New("store is unavailable")
	}
	now := time.Now().Unix()
	_, err := c.s.db.Exec(`INSERT INTO local_service_runtime
			(namespace, name, desired_state, stop_epoch, exit_code, updated_at)
		VALUES (?, ?, ?, 1, -1, ?)
		ON CONFLICT(namespace, name) DO UPDATE SET
			desired_state = ?,
			stop_epoch = local_service_runtime.stop_epoch + 1,
			updated_at = excluded.updated_at`,
		c.checkout, name, DesiredStopped, now, DesiredStopped)
	if err != nil {
		return 0, err
	}
	return c.stopEpoch(name)
}

// stopEpoch reads back the epoch BumpStopEpoch just wrote. Reading it back
// rather than computing it keeps a single source of truth for the value: the
// database's, which is the only one another process is guaranteed to see.
func (c *CheckoutStore) stopEpoch(name string) (int64, error) {
	var epoch int64
	err := c.s.db.QueryRow(`SELECT stop_epoch FROM local_service_runtime
		WHERE namespace = ? AND name = ?`, c.checkout, name).Scan(&epoch)
	return epoch, err
}

// MarkDesired records intent without touching anything a supervisor observes,
// and without bumping the epoch. It is what a start uses to say "wanted up".
func (c *CheckoutStore) MarkDesired(name, desired string) error {
	if c == nil || c.s == nil {
		return errors.New("store is unavailable")
	}
	now := time.Now().Unix()
	_, err := c.s.db.Exec(`INSERT INTO local_service_runtime
			(namespace, name, desired_state, exit_code, updated_at)
		VALUES (?, ?, ?, -1, ?)
		ON CONFLICT(namespace, name) DO UPDATE SET
			desired_state = excluded.desired_state,
			updated_at = excluded.updated_at`,
		c.checkout, name, desired, now)
	return err
}
