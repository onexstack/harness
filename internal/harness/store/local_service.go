// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package store

import (
	"database/sql"
	"errors"
	"time"
)

// LocalService is the persisted state of one local OneX backend service.
//
// # What this row is, and is not
//
// It records what the last start or stop *did*: the process we launched, the
// binary it came from, the port it was configured to use. It is not the answer
// to "is it running now" — a pid outlives nothing, and a recycled one would
// make a stale row look alive. Readers re-verify the process itself (see
// internal/harness/service.Verify) and treat a row that fails verification as a
// service that died outside our knowledge.
type LocalService struct {
	// Namespace is the catalog root the service belongs to, absolute and
	// symlink-free, and the row's key together with Name.
	//
	// It exists because a name is not a namespace: two checkouts that both run
	// something called "agent" are two services, and keying by name alone made
	// them share a row — whichever of them wrote it last owned it, so `stop
	// agent` here could signal their agent while ours kept running. It is
	// overwritten by the writing view (see CheckoutStore.PutLocalService) rather
	// than read from the caller, so a caller cannot write into someone else's
	// namespace by forgetting to set it.
	Namespace string

	Name       string
	Bin        string
	BinPath    string
	BinMtime   int64
	ConfigPath string
	LogPath    string
	Port       int

	Pid         int
	Pgid        int
	ProcStartMS int64

	LastAction string
	LastError  string

	// LastStopForced records that the last stop needed SIGKILL. It is persisted
	// rather than remembered in memory because the consequence outlives the
	// process that caused it: a killed ox-jobserver leaves its public.locks
	// lease held for up to lockTimeout, and a `start jobserver` run by a later
	// command has to wait that window out or it comes up healthy and syncing
	// nothing (onex docs/fix.md #143).
	//
	// It is deliberately the machine's fact and not a namespace's: the lease
	// lives in a shared backend, so a stop in one namespace is a reason for a
	// start in another to wait. See Store.LastForcedStop.
	LastStopForced bool

	StartedAt int64
	StoppedAt int64
	UpdatedAt int64
}

// ServiceEvent is one recorded lifecycle action.
type ServiceEvent struct {
	ID int64
	// Namespace is the catalog root the action happened in; see
	// LocalService.Namespace.
	Namespace  string
	Name       string
	Action     string
	Result     string
	Pid        int
	Detail     string
	DurationMS int64
	At         int64
}

const localServiceColumns = `namespace, name, bin, bin_path, bin_mtime, config_path, log_path, port,
	pid, pgid, proc_start_ms, last_action, last_error, last_stop_forced,
	started_at, stopped_at, updated_at`

func scanLocalService(row interface{ Scan(...any) error }) (*LocalService, error) {
	var s LocalService
	var forced int
	err := row.Scan(&s.Namespace, &s.Name, &s.Bin, &s.BinPath, &s.BinMtime, &s.ConfigPath, &s.LogPath, &s.Port,
		&s.Pid, &s.Pgid, &s.ProcStartMS, &s.LastAction, &s.LastError, &forced,
		&s.StartedAt, &s.StoppedAt, &s.UpdatedAt)
	if err != nil {
		return nil, err
	}
	s.LastStopForced = forced != 0
	return &s, nil
}

// CheckoutStore is one namespace's view of the local service state: the same
// rows, read and written under the (namespace, name) key instead of by name
// alone.
//
// # Why a view and not a namespace argument on every method
//
// The service lifecycle should not have to remember which namespace it is in at
// every call site, and the one that forgot would be the one that overwrote
// another namespace's row. Scoping the handle instead makes that forgetfulness
// impossible to express: *Store deliberately does not implement
// service.StateStore, so a caller holding the unscoped handle does not compile.
type CheckoutStore struct {
	s        *Store
	checkout string
}

// ForCheckout scopes s to one namespace. The namespace is its absolute,
// symlink-free path — a name would be a second identity that an edit to the
// machine's registry file could move out from under the rows.
func (s *Store) ForCheckout(namespace string) *CheckoutStore {
	return &CheckoutStore{s: s, checkout: namespace}
}

// Namespace reports the namespace this view is scoped to.
func (c *CheckoutStore) Namespace() string { return c.checkout }

// GetLocalService returns this namespace's row for a service, or ErrNotFound.
func (c *CheckoutStore) GetLocalService(name string) (*LocalService, error) {
	if c == nil || c.s == nil {
		return nil, ErrNotFound
	}
	row := c.s.db.QueryRow(`SELECT `+localServiceColumns+
		` FROM local_services WHERE namespace = ? AND name = ?`, c.checkout, name)
	got, err := scanLocalService(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return got, err
}

// ListLocalServices returns this namespace's rows, keyed by name, in one query.
//
// A name is unique within one namespace — which is exactly what the old
// name-only key could not promise, and why two checkouts quietly sharing a row
// was invisible.
func (c *CheckoutStore) ListLocalServices() (map[string]*LocalService, error) {
	if c == nil || c.s == nil {
		return map[string]*LocalService{}, nil
	}
	rows, err := c.s.db.Query(`SELECT `+localServiceColumns+
		` FROM local_services WHERE namespace = ?`, c.checkout)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := map[string]*LocalService{}
	for rows.Next() {
		got, err := scanLocalService(rows)
		if err != nil {
			return nil, err
		}
		out[got.Name] = got
	}
	return out, rows.Err()
}

// PutLocalService upserts a service's state row into this namespace.
func (c *CheckoutStore) PutLocalService(svc *LocalService) error {
	if c == nil || c.s == nil {
		return errors.New("store is unavailable")
	}
	// The view decides the namespace, not the caller: a row that names someone
	// else's namespace would be a write into it.
	svc.Namespace = c.checkout

	forced := 0
	if svc.LastStopForced {
		forced = 1
	}
	_, err := c.s.db.Exec(`INSERT INTO local_services
			(namespace, name, bin, bin_path, bin_mtime, config_path, log_path, port,
			 pid, pgid, proc_start_ms, last_action, last_error, last_stop_forced,
			 started_at, stopped_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(namespace, name) DO UPDATE SET
			bin = excluded.bin,
			bin_path = excluded.bin_path,
			bin_mtime = excluded.bin_mtime,
			config_path = excluded.config_path,
			log_path = excluded.log_path,
			port = excluded.port,
			pid = excluded.pid,
			pgid = excluded.pgid,
			proc_start_ms = excluded.proc_start_ms,
			last_action = excluded.last_action,
			last_error = excluded.last_error,
			last_stop_forced = excluded.last_stop_forced,
			started_at = excluded.started_at,
			stopped_at = excluded.stopped_at,
			updated_at = excluded.updated_at`,
		svc.Namespace, svc.Name, svc.Bin, svc.BinPath, svc.BinMtime, svc.ConfigPath, svc.LogPath, svc.Port,
		svc.Pid, svc.Pgid, svc.ProcStartMS, svc.LastAction, svc.LastError, forced,
		svc.StartedAt, svc.StoppedAt, time.Now().Unix())
	return err
}

// MarkForcedStop records that a service had to be killed rather than asked to
// stop, and when.
//
// # Why this is not PutLocalService
//
// It is the machine's only record that a lock the service took may still be
// held: a SIGKILL gives the service no chance to release it, so the window has
// to be waited out or the next start comes up healthy and holding nothing. A
// supervisor is the party that knows a kill happened, and it does not own the
// rest of that row — writing it whole would mean fabricating a binary path and
// a config path it never looked at. So this touches the two columns that
// answer the question and leaves the others alone, creating the row if the
// service was never recorded here at all.
func (c *CheckoutStore) MarkForcedStop(name string) error {
	if c == nil || c.s == nil {
		return errors.New("store is unavailable")
	}
	now := time.Now().Unix()
	forced := 1
	_, err := c.s.db.Exec(`INSERT INTO local_services
			(namespace, name, last_stop_forced, stopped_at, updated_at)
		VALUES (?, ?, ?, ?, ?)
		ON CONFLICT(namespace, name) DO UPDATE SET
			last_stop_forced = excluded.last_stop_forced,
			stopped_at = excluded.stopped_at,
			updated_at = excluded.updated_at`,
		c.checkout, name, forced, now, now)
	return err
}

// AppendServiceEvent records one lifecycle action in this namespace.
func (c *CheckoutStore) AppendServiceEvent(ev *ServiceEvent) error {
	if c == nil || c.s == nil {
		return nil
	}
	ev.Namespace = c.checkout
	at := ev.At
	if at == 0 {
		at = time.Now().Unix()
	}
	_, err := c.s.db.Exec(`INSERT INTO local_service_events
			(namespace, name, action, result, pid, detail, duration_ms, at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		ev.Namespace, ev.Name, ev.Action, ev.Result, ev.Pid, ev.Detail, ev.DurationMS, at)
	return err
}

// ListServiceEvents returns this namespace's most recent events for a service,
// newest first.
func (c *CheckoutStore) ListServiceEvents(name string, limit int) ([]ServiceEvent, error) {
	if c == nil || c.s == nil {
		return nil, nil
	}
	if limit <= 0 {
		limit = 10
	}
	rows, err := c.s.db.Query(`SELECT id, namespace, name, action, result, pid, detail, duration_ms, at
		FROM local_service_events WHERE namespace = ? AND name = ? ORDER BY id DESC LIMIT ?`,
		c.checkout, name, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []ServiceEvent
	for rows.Next() {
		var ev ServiceEvent
		if err := rows.Scan(&ev.ID, &ev.Namespace, &ev.Name, &ev.Action, &ev.Result, &ev.Pid,
			&ev.Detail, &ev.DurationMS, &ev.At); err != nil {
			return nil, err
		}
		out = append(out, ev)
	}
	return out, rows.Err()
}

// LastForcedStop reports what this machine last recorded about a service having
// been SIGKILLed, across every namespace, and when.
//
// # Why this one is deliberately not scoped
//
// It answers a question about the machine, not about a namespace. The
// consequence it records — ox-jobserver's public.locks lease — lives in a
// backend shared by everything on this host, so a forced stop in one checkout
// is a reason for a start in another to wait. Scoped to the caller's own
// namespace it would read a row nobody wrote, and the start it was supposed to
// delay would go ahead and come up healthy while holding nothing, which is
// precisely the failure the flag exists to prevent (onex docs/fix.md #143).
func (s *Store) LastForcedStop(name string) (forced bool, stoppedAt int64) {
	if s == nil {
		return false, 0
	}
	var f int
	err := s.db.QueryRow(`SELECT last_stop_forced, stopped_at FROM local_services
		WHERE name = ? ORDER BY stopped_at DESC, rowid DESC LIMIT 1`, name).Scan(&f, &stoppedAt)
	if err != nil {
		return false, 0
	}
	return f != 0, stoppedAt
}
