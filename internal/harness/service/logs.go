// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package service

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"code.feizaonet.com/ai/harness/internal/harness/store"
)

// ---------------------------------------------------------------------------
// logs
// ---------------------------------------------------------------------------

// ShowLog writes what a query asks for out of a service's log.
func (r *Runtime) ShowLog(name string, opts LogOptions, w io.Writer) error {
	path, legacy := r.readLogPath(name)
	if _, err := os.Stat(path); err != nil {
		return fmt.Errorf("no log for %s at %s", name, path)
	}
	if legacy {
		r.legacyLogNote(name, path)
	}
	return TailFiltered(path, opts, w)
}

// FollowLog streams what a query asks for out of a service's log, as it is
// written, until ctx is done.
func (r *Runtime) FollowLog(ctx context.Context, name string, opts LogOptions, w io.Writer) error {
	path, legacy := r.readLogPath(name)
	if legacy {
		r.legacyLogNote(name, path)
	}
	return FollowFiltered(ctx, path, opts, w)
}

// LogPath is where a service's log lives.
func (r *Runtime) LogPath(name string) string { return r.logPath(name) }

// readLogPath returns the file to read a service's log from, and whether it is
// the pre-namespace location.
//
// # Why there is a fallback at all
//
// The path gained a namespace directory, so a machine that has run this command
// before has logs sitting at the old one. Reading them when the new path is
// absent costs a stat and keeps a log the user is looking at readable. The
// ordering matters: the new path wins whenever it exists, even when it is
// empty — falling back on "the new file has no content" would re-create exactly
// the confusion (whose log is this?) that the namespace directory removed.
//
// # Why the old path is not simply read
//
// <log_dir>/<name>.log is the path every namespace shared, so its existence
// says nothing about whose log it is. Reading it for whoever asks would print
// one service's log under another's name — under -a, once per namespace that
// defines the name — which is the failure the namespace dimension exists to
// prevent. What settles it is this namespace's state row, which records the
// path its own start wrote: the file is read when the row says the row's
// namespace put a log there, and left alone otherwise. A service nobody has a
// row for — one started by hand — has no log this command can claim, and saying
// so is better than showing it someone else's.
func (r *Runtime) readLogPath(name string) (path string, legacy bool) {
	path = r.logPath(name)
	if _, err := os.Stat(path); err == nil {
		return path, false
	}

	old := filepath.Join(r.cfg.LogDir, name+".log")
	if _, err := os.Stat(old); err != nil || !r.legacyLogIsOurs(name, old) {
		return path, false
	}
	return old, true
}

// legacyLogIsOurs reports whether the pre-namespace file is this namespace's to
// read: the row says this namespace started the service, and it says the log it
// wrote is that file.
//
// A row is the answer rather than a hint because it was written by the start
// that made the file, in the namespace that ran it — the same evidence, and the
// same shape of evidence, as rowIsOurs uses to tell two checkouts' processes
// apart. The rows a namespace upgrade had to re-key carry their original
// log_path with them, so the logs a machine already had stay readable.
func (r *Runtime) legacyLogIsOurs(name, old string) bool {
	row, err := r.getRow(name)
	return err == nil && row != nil && row.LogPath == old
}

// legacyLogNote says which file was read, so a log the user is looking at does
// not silently appear to come from somewhere it did not.
func (r *Runtime) legacyLogNote(name, path string) {
	r.errf("%s: reading the log this namespace wrote before logs were split by namespace (%s); the next start writes %s",
		name, path, r.logPath(name))
}

// Events returns the most recent recorded actions for a service, newest first.
func (r *Runtime) Events(name string, limit int) ([]store.ServiceEvent, error) {
	if r.store == nil {
		return nil, nil
	}
	return r.store.ListServiceEvents(name, limit)
}
