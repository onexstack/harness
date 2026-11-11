// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package store

import (
	"database/sql"
	"errors"
	"path/filepath"
	"testing"
)

func openTestStore(t *testing.T) *Store {
	t.Helper()
	st, err := Open(filepath.Join(t.TempDir(), "harness.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	return st
}

// ns is the scoped view the lifecycle actually holds. Every test goes through
// it rather than through the Store, because that is the only door the rest of
// the CLI has.
func ns(t *testing.T, st *Store, namespace string) *CheckoutStore {
	t.Helper()
	return st.ForCheckout(namespace)
}

func TestLocalServiceRoundTrip(t *testing.T) {
	st := ns(t, openTestStore(t), "/repo/harness")

	if _, err := st.GetLocalService("iam"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Get on an empty table = %v, want ErrNotFound", err)
	}

	in := &LocalService{
		Name:        "iam",
		Bin:         "ox-iam-apiserver",
		BinPath:     "/repo/_output/platforms/darwin/arm64/ox-iam-apiserver",
		BinMtime:    1700000000,
		ConfigPath:  "/home/u/.onex/ox-iam-apiserver.yaml",
		LogPath:     "/tmp/onex-logs/harness/iam.log",
		Port:        8180,
		Pid:         41231,
		Pgid:        41231,
		ProcStartMS: 1700000000123,
		StartedAt:   1700000000,
		LastAction:  "start",
	}
	if err := st.PutLocalService(in); err != nil {
		t.Fatalf("Put: %v", err)
	}

	out, err := st.GetLocalService("iam")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if out.Pid != in.Pid || out.Pgid != in.Pgid || out.ProcStartMS != in.ProcStartMS {
		t.Errorf("identity round-trip lost: got pid=%d pgid=%d start=%d",
			out.Pid, out.Pgid, out.ProcStartMS)
	}
	if out.BinPath != in.BinPath || out.Port != in.Port || out.LogPath != in.LogPath {
		t.Errorf("paths round-trip lost: %+v", out)
	}
	if out.UpdatedAt == 0 {
		t.Error("updated_at was not stamped")
	}
	if out.Namespace != "/repo/harness" {
		t.Errorf("namespace = %q, want the view's", out.Namespace)
	}
}

func TestLastStopForcedSurvivesTheRow(t *testing.T) {
	st := ns(t, openTestStore(t), "/repo/onex")

	// The flag is what a *later* `start jobserver` reads in order to wait out
	// the public.locks lease, so it has to outlive the process that set it.
	if err := st.PutLocalService(&LocalService{Name: "jobserver", Pid: 7, Pgid: 7, LastStopForced: true}); err != nil {
		t.Fatalf("Put: %v", err)
	}
	got, err := st.GetLocalService("jobserver")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if !got.LastStopForced {
		t.Error("last_stop_forced did not survive the round trip")
	}

	// Clearing the pid (what a stop leaves) must not clear the flag.
	if err := st.PutLocalService(&LocalService{Name: "jobserver", LastStopForced: true}); err != nil {
		t.Fatal(err)
	}
	got, _ = st.GetLocalService("jobserver")
	if got.Pid != 0 || !got.LastStopForced {
		t.Errorf("after a stop: pid=%d forced=%v, want pid=0 forced=true", got.Pid, got.LastStopForced)
	}
}

func TestLocalServiceUpsertReplacesTheRow(t *testing.T) {
	st := ns(t, openTestStore(t), "/repo/onex")

	if err := st.PutLocalService(&LocalService{Name: "iam", Pid: 1, Pgid: 1, Port: 8180}); err != nil {
		t.Fatal(err)
	}
	if err := st.PutLocalService(&LocalService{Name: "iam", Pid: 2, Pgid: 2, Port: 8180}); err != nil {
		t.Fatal(err)
	}

	rows, err := st.ListLocalServices()
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(rows) != 1 {
		t.Fatalf("List returned %d rows, want 1", len(rows))
	}
	if rows["iam"].Pid != 2 {
		t.Errorf("pid = %d, want the second write's 2", rows["iam"].Pid)
	}
}

func TestListLocalServicesReturnsEveryRow(t *testing.T) {
	st := ns(t, openTestStore(t), "/repo/onex")
	for _, n := range []string{"iam", "content", "agent"} {
		if err := st.PutLocalService(&LocalService{Name: n}); err != nil {
			t.Fatal(err)
		}
	}
	rows, err := st.ListLocalServices()
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(rows) != 3 {
		t.Errorf("List returned %d rows, want 3", len(rows))
	}
}

// TestTwoNamespacesDoNotShareARow is the guarantee the name-only key could not
// make: two checkouts that both run something called "agent" are two services,
// and each keeps its own process.
func TestTwoNamespacesDoNotShareARow(t *testing.T) {
	base := openTestStore(t)
	theirs := ns(t, base, "/repo/onex")
	ours := ns(t, base, "/repo/harness")

	if err := theirs.PutLocalService(&LocalService{Name: "agent", Pid: 11, Pgid: 11, Port: 8188}); err != nil {
		t.Fatal(err)
	}
	if err := ours.PutLocalService(&LocalService{Name: "agent", Pid: 22, Pgid: 22, Port: 6688}); err != nil {
		t.Fatal(err)
	}

	// Each namespace still sees exactly one row, and it is its own.
	for _, tc := range []struct {
		view   *CheckoutStore
		wantPi int
	}{{theirs, 11}, {ours, 22}} {
		got, err := tc.view.GetLocalService("agent")
		if err != nil {
			t.Fatalf("Get in %s: %v", tc.view.Namespace(), err)
		}
		if got.Pid != tc.wantPi {
			t.Errorf("%s sees pid %d, want %d", tc.view.Namespace(), got.Pid, tc.wantPi)
		}
	}

	// A namespace that has nothing sees nothing — not the other one's row.
	if _, err := ns(t, base, "/repo/third").GetLocalService("agent"); !errors.Is(err, ErrNotFound) {
		t.Errorf("an unrelated namespace resolved a row: %v", err)
	}
}

// TestPutCannotWriteIntoAnotherNamespace pins the belt to the braces: the view
// stamps the namespace, so a caller that fills the field in wrong cannot write
// over someone else's service by getting it wrong.
func TestPutCannotWriteIntoAnotherNamespace(t *testing.T) {
	base := openTestStore(t)
	if err := ns(t, base, "/repo/harness").PutLocalService(
		&LocalService{Namespace: "/repo/onex", Name: "agent", Pid: 99}); err != nil {
		t.Fatal(err)
	}

	if _, err := ns(t, base, "/repo/onex").GetLocalService("agent"); !errors.Is(err, ErrNotFound) {
		t.Error("the row landed in the namespace the row itself named")
	}
	got, err := ns(t, base, "/repo/harness").GetLocalService("agent")
	if err != nil || got.Pid != 99 {
		t.Errorf("the row did not land in the view's namespace: %+v, %v", got, err)
	}
}

func TestServiceEventsAreRecordedNewestFirst(t *testing.T) {
	st := ns(t, openTestStore(t), "/repo/onex")

	for i, action := range []string{"start", "stop", "start"} {
		if err := st.AppendServiceEvent(&ServiceEvent{
			Name: "iam", Action: action, Result: "ok", Pid: i + 1, DurationMS: 10,
		}); err != nil {
			t.Fatalf("AppendServiceEvent: %v", err)
		}
	}
	// A different service's events must not leak into the listing.
	if err := st.AppendServiceEvent(&ServiceEvent{Name: "content", Action: "start", Result: "ok"}); err != nil {
		t.Fatal(err)
	}

	events, err := st.ListServiceEvents("iam", 10)
	if err != nil {
		t.Fatalf("ListServiceEvents: %v", err)
	}
	if len(events) != 3 {
		t.Fatalf("got %d events, want 3", len(events))
	}
	if events[0].Action != "start" || events[0].Pid != 3 {
		t.Errorf("newest first expected; got %+v", events[0])
	}
	if events[0].At == 0 {
		t.Error("an event was stored without a timestamp")
	}

	limited, err := st.ListServiceEvents("iam", 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(limited) != 2 {
		t.Errorf("limit was ignored: got %d events", len(limited))
	}
}

// TestHistoriesOfTwoNamespacesDoNotMix is the event log's half of
// TestTwoNamespacesDoNotShareARow. History is what a user reads to find out why
// a service is in the state it is in, so reading the other checkout's actions
// under this one's name would be worse than reading nothing.
func TestHistoriesOfTwoNamespacesDoNotMix(t *testing.T) {
	base := openTestStore(t)
	theirs := ns(t, base, "/repo/onex")
	ours := ns(t, base, "/repo/harness")

	if err := theirs.AppendServiceEvent(&ServiceEvent{Name: "agent", Action: "stop", Result: "failed"}); err != nil {
		t.Fatal(err)
	}
	if err := ours.AppendServiceEvent(&ServiceEvent{Name: "agent", Action: "start", Result: "ok"}); err != nil {
		t.Fatal(err)
	}

	events, err := ours.ListServiceEvents("agent", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 1 || events[0].Action != "start" {
		t.Errorf("the history mixes namespaces: %+v", events)
	}
}

// TestLastForcedStopIsNotScoped pins the one question that is deliberately
// answered across namespaces: jobserver's public.locks lease belongs to the
// machine, so a forced stop in one checkout is a reason for a start in another
// to wait. Scoped, that start would read a row nobody wrote and skip the wait.
func TestLastForcedStopIsNotScoped(t *testing.T) {
	base := openTestStore(t)

	if forced, _ := base.LastForcedStop("jobserver"); forced {
		t.Error("nothing has been forced yet")
	}
	if err := ns(t, base, "/repo/onex").PutLocalService(
		&LocalService{Name: "jobserver", LastStopForced: true, StoppedAt: 1700}); err != nil {
		t.Fatal(err)
	}

	forced, stoppedAt := base.LastForcedStop("jobserver")
	if !forced || stoppedAt != 1700 {
		t.Errorf("a forced stop in another namespace = (%v, %d), want (true, 1700)", forced, stoppedAt)
	}
}

func TestLocalServiceMethodsTolerateANilStore(t *testing.T) {
	// A machine whose home is not writable still runs: the database is a cache,
	// not the source of truth, so every method has to survive its absence.
	var s *Store
	st := s.ForCheckout("/repo/onex")

	if _, err := st.GetLocalService("iam"); !errors.Is(err, ErrNotFound) {
		t.Errorf("Get on a nil store = %v, want ErrNotFound", err)
	}
	rows, err := st.ListLocalServices()
	if err != nil || len(rows) != 0 {
		t.Errorf("List on a nil store = %v, %v; want an empty map", rows, err)
	}
	if err := st.AppendServiceEvent(&ServiceEvent{Name: "iam"}); err != nil {
		t.Errorf("AppendServiceEvent on a nil store = %v, want nil", err)
	}
	events, err := st.ListServiceEvents("iam", 5)
	if err != nil || events != nil {
		t.Errorf("ListServiceEvents on a nil store = %v, %v; want nil, nil", events, err)
	}
	if forced, _ := s.LastForcedStop("jobserver"); forced {
		t.Error("LastForcedStop on a nil store claimed a forced stop")
	}
	if err := s.Close(); err != nil {
		t.Errorf("Close on a nil store = %v, want nil", err)
	}
}

// oldLocalServices is the shape local_services had before the namespace became
// part of its key. It is spelled out rather than derived, because the point of
// the migration test is that a database an older binary wrote is upgraded in
// place — and the only way to have one of those is to write one.
const oldLocalServices = `CREATE TABLE local_services (
	name             TEXT PRIMARY KEY,
	bin              TEXT    NOT NULL DEFAULT '',
	bin_path         TEXT    NOT NULL DEFAULT '',
	bin_mtime        INTEGER NOT NULL DEFAULT 0,
	config_path      TEXT    NOT NULL DEFAULT '',
	log_path         TEXT    NOT NULL DEFAULT '',
	port             INTEGER NOT NULL DEFAULT 0,
	pid              INTEGER NOT NULL DEFAULT 0,
	pgid             INTEGER NOT NULL DEFAULT 0,
	proc_start_ms    INTEGER NOT NULL DEFAULT 0,
	last_action      TEXT    NOT NULL DEFAULT '',
	last_error       TEXT    NOT NULL DEFAULT '',
	last_stop_forced INTEGER NOT NULL DEFAULT 0,
	started_at       INTEGER NOT NULL DEFAULT 0,
	stopped_at       INTEGER NOT NULL DEFAULT 0,
	updated_at       INTEGER NOT NULL
)`

func writeOldDatabase(t *testing.T, path string) {
	t.Helper()

	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatalf("open the old database: %v", err)
	}
	defer func() { _ = db.Close() }()

	stmts := []string{
		oldLocalServices,
		`INSERT INTO local_services (name, bin, pid, port, updated_at)
			VALUES ('iam', 'ox-iam-apiserver', 11, 8180, 1700000000)`,
		`INSERT INTO local_services (name, bin, pid, port, updated_at)
			VALUES ('agent', 'ox-agent-apiserver', 22, 8188, 1700000000)`,
	}
	for _, s := range stmts {
		if _, err := db.Exec(s); err != nil {
			t.Fatalf("seed the old database: %v", err)
		}
	}
}

// TestTheRebuildKeepsOldRowsAndKeysThemByNamespace covers the one migration in
// this package that cannot be an ALTER.
func TestTheRebuildKeepsOldRowsAndKeysThemByNamespace(t *testing.T) {
	path := filepath.Join(t.TempDir(), "harness.db")
	writeOldDatabase(t, path)

	st, err := Open(path)
	if err != nil {
		t.Fatalf("Open over an old database: %v", err)
	}
	defer func() { _ = st.Close() }()

	// Nothing is lost. The rows are inert — no namespace is '' — but a user who
	// has just upgraded is owed the history they had.
	rows, err := st.ForCheckout("").ListLocalServices()
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(rows) != 2 {
		t.Fatalf("the rebuild kept %d of 2 rows", len(rows))
	}
	if got := rows["iam"]; got.Pid != 11 || got.Port != 8180 || got.Bin != "ox-iam-apiserver" {
		t.Errorf("a row lost its columns in the rebuild: %+v", got)
	}

	pk, err := primaryKeyColumns(st.db, "local_services")
	if err != nil {
		t.Fatal(err)
	}
	if len(pk) != 2 || pk[0] != "namespace" || pk[1] != "name" {
		t.Fatalf("primary key after the rebuild = %v, want [namespace name]", pk)
	}

	// And the new key is live: the same name can now exist twice.
	if err := st.ForCheckout("/repo/harness").PutLocalService(&LocalService{Name: "iam", Pid: 33}); err != nil {
		t.Fatalf("Put after the rebuild: %v", err)
	}
	got, err := st.ForCheckout("/repo/harness").GetLocalService("iam")
	if err != nil || got.Pid != 33 {
		t.Errorf("the rebuilt table does not hold two namespaces: %+v, %v", got, err)
	}
}

// TestTheRebuildRunsOnce: a second Open must not rebuild again, and — the
// failure this guard exists for — must not mistake a half-done rebuild for a
// finished one. Asking the primary key is what makes the two the same question.
func TestTheRebuildRunsOnce(t *testing.T) {
	path := filepath.Join(t.TempDir(), "harness.db")
	writeOldDatabase(t, path)

	for i := range 3 {
		st, err := Open(path)
		if err != nil {
			t.Fatalf("Open #%d: %v", i+1, err)
		}
		rows, err := st.ForCheckout("").ListLocalServices()
		if err != nil || len(rows) != 2 {
			t.Fatalf("Open #%d left %d rows: %v", i+1, len(rows), err)
		}
		_ = st.Close()
	}
}

// TestTheEventIndexFollowsTheColumn: the old index is dropped, not left beside
// the new one, and the new one exists after a fresh Open.
func TestTheEventIndexFollowsTheColumn(t *testing.T) {
	st := openTestStore(t)

	for _, name := range []string{"idx_local_service_events_namespace_name", "idx_local_service_events_name"} {
		var got string
		err := st.db.QueryRow(`SELECT name FROM sqlite_master WHERE type = 'index' AND name = ?`, name).Scan(&got)
		switch {
		case name == "idx_local_service_events_namespace_name" && errors.Is(err, sql.ErrNoRows):
			t.Error("the (namespace, name, id) index was not created")
		case name == "idx_local_service_events_name" && err == nil:
			t.Error("the old name-only index is still there")
		}
	}
}

// oldRow is one row to put in a pre-namespace database.
type oldRow struct {
	name    string
	bin     string
	binPath string
	events  []string
}

// seedOldDatabase writes a database in the shape that preceded the namespace
// column, with the rows given.
func seedOldDatabase(t *testing.T, path string, rows []oldRow) {
	t.Helper()

	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatalf("open the old database: %v", err)
	}
	defer func() { _ = db.Close() }()

	ddl := []string{
		oldLocalServices,
		`CREATE TABLE local_service_events (
			id          INTEGER PRIMARY KEY AUTOINCREMENT,
			name        TEXT    NOT NULL,
			action      TEXT    NOT NULL,
			result      TEXT    NOT NULL,
			pid         INTEGER NOT NULL DEFAULT 0,
			detail      TEXT    NOT NULL DEFAULT '',
			duration_ms INTEGER NOT NULL DEFAULT 0,
			at          INTEGER NOT NULL
		)`,
	}
	for _, s := range ddl {
		if _, err := db.Exec(s); err != nil {
			t.Fatalf("seed the old schema: %v", err)
		}
	}

	for _, r := range rows {
		if _, err := db.Exec(
			`INSERT INTO local_services (name, bin, bin_path, pid, updated_at) VALUES (?, ?, ?, 4242, 1700000000)`,
			r.name, r.bin, r.binPath); err != nil {
			t.Fatalf("seed local_services: %v", err)
		}
		for _, action := range r.events {
			if _, err := db.Exec(
				`INSERT INTO local_service_events (name, action, result, at) VALUES (?, ?, 'ok', 1700000000)`,
				r.name, action); err != nil {
				t.Fatalf("seed local_service_events: %v", err)
			}
		}
	}
}

func TestNamespaceFromBinPath(t *testing.T) {
	for _, tc := range []struct {
		in    string
		want  string
		found bool
	}{
		{"/repo/onex/_output/platforms/darwin/arm64/ox-iam-apiserver", "/repo/onex", true},
		{"/repo/_output/platforms/linux/amd64/bin", "/repo", true},
		// A bin_dir somebody set: the path no longer says which checkout the
		// binary belongs to, so nothing is claimed.
		{"/opt/onex/bin/ox-iam-apiserver", "", false},
		{"", "", false},
		{"/", "", false},
	} {
		got, ok := namespaceFromBinPath(tc.in)
		if ok != tc.found || (ok && got != tc.want) {
			t.Errorf("namespaceFromBinPath(%q) = (%q, %v), want (%q, %v)", tc.in, got, ok, tc.want, tc.found)
		}
	}
}

// TestRowsWithADerivableBinaryAreAdopted is the upgrade path: a machine that has
// services running from before the namespace column must not be told they are
// somebody else's the moment it upgrades.
func TestRowsWithADerivableBinaryAreAdopted(t *testing.T) {
	path := filepath.Join(t.TempDir(), "harness.db")
	seedOldDatabase(t, path, []oldRow{
		{name: "agent", bin: "oai-agent-apiserver",
			binPath: "/repo/harness/_output/platforms/darwin/arm64/oai-agent-apiserver",
			events:  []string{"start", "stop"}},
		{name: "iam", bin: "ox-iam-apiserver",
			binPath: "/repo/onex/_output/platforms/darwin/arm64/ox-iam-apiserver"},
	})

	st, err := Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer func() { _ = st.Close() }()

	got, err := st.ForCheckout("/repo/harness").GetLocalService("agent")
	if err != nil {
		t.Fatalf("the adopted row is not visible to its namespace: %v", err)
	}
	if got.Pid != 4242 || got.Namespace != "/repo/harness" {
		t.Errorf("adopted row = %+v", got)
	}
	if _, err := st.ForCheckout("/repo/onex").GetLocalService("iam"); err != nil {
		t.Errorf("the second namespace's row was not adopted: %v", err)
	}
	// Adopting one namespace's rows must not hand them to another.
	if _, err := st.ForCheckout("/repo/onex").GetLocalService("agent"); !errors.Is(err, ErrNotFound) {
		t.Error("a row was adopted into a namespace its binary does not belong to")
	}

	// The audit trail comes along, joined by name.
	events, err := st.ForCheckout("/repo/harness").ListServiceEvents("agent", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 2 {
		t.Errorf("the history was left behind: %+v", events)
	}
}

// TestRowsWithoutADerivableBinaryStayOrphaned: "we cannot tell" is a state, and
// acting on a guess would be worse than reporting the service as unmanaged.
func TestRowsWithoutADerivableBinaryStayOrphaned(t *testing.T) {
	path := filepath.Join(t.TempDir(), "harness.db")
	seedOldDatabase(t, path, []oldRow{
		{name: "agent", bin: "agent", binPath: "/opt/bin/agent"},
	})

	st, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st.Close() }()

	if _, err := st.ForCheckout("/opt").GetLocalService("agent"); !errors.Is(err, ErrNotFound) {
		t.Error("a row with an unreadable bin_path was adopted anyway")
	}
	orphans, err := st.ForCheckout("").ListLocalServices()
	if err != nil {
		t.Fatal(err)
	}
	if len(orphans) != 1 || orphans["agent"].Namespace != "" {
		t.Errorf("the row did not stay where it was: %+v", orphans)
	}
}

// TestAdoptionDoesNotOverwriteANewerRow: the orphan is the older statement of
// the same fact, and the row a command has since written wins.
func TestAdoptionDoesNotOverwriteANewerRow(t *testing.T) {
	path := filepath.Join(t.TempDir(), "harness.db")
	seedOldDatabase(t, path, []oldRow{
		{name: "agent", bin: "oai-agent-apiserver",
			binPath: "/repo/harness/_output/platforms/darwin/arm64/oai-agent-apiserver"},
	})

	st, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	scoped := st.ForCheckout("/repo/harness")
	if err := scoped.PutLocalService(&LocalService{Name: "agent", Pid: 9999}); err != nil {
		t.Fatal(err)
	}
	// And an orphan that derives to the same place is added behind it.
	if _, err := st.db.Exec(
		`INSERT INTO local_services (namespace, name, bin, bin_path, pid, updated_at)
		 VALUES ('', 'agent', 'oai-agent-apiserver',
		         '/repo/harness/_output/platforms/darwin/arm64/oai-agent-apiserver', 1111, 1)`); err != nil {
		t.Fatal(err)
	}
	_ = st.Close()

	again, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = again.Close() }()

	got, err := again.ForCheckout("/repo/harness").GetLocalService("agent")
	if err != nil {
		t.Fatal(err)
	}
	if got.Pid != 9999 {
		t.Errorf("the orphan overwrote the newer row: %+v", got)
	}
}

// TestAdoptionLeavesAmbiguousHistoryAlone: two namespaces can both define
// "agent", and an event that does not say which one it was must not be shown as
// either. Showing one checkout's actions under the other's name would be a lie
// about why a row reads the way it does, in the one feature whose job is
// answering that.
func TestAdoptionLeavesAmbiguousHistoryAlone(t *testing.T) {
	path := filepath.Join(t.TempDir(), "harness.db")

	// The ambiguity cannot exist in a pre-namespace database — its key is the
	// name — so it is built the other way round: a current database, two
	// namespaces with the same service, and one event that predates them both.
	st, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, namespace := range []string{"/repo/harness", "/repo/onex"} {
		if err := st.ForCheckout(namespace).PutLocalService(&LocalService{Name: "agent"}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := st.db.Exec(
		`INSERT INTO local_service_events (namespace, name, action, result, at)
		 VALUES ('', 'agent', 'start', 'ok', 1700000000)`); err != nil {
		t.Fatal(err)
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}

	again, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = again.Close() }()

	for _, namespace := range []string{"/repo/harness", "/repo/onex"} {
		events, err := again.ForCheckout(namespace).ListServiceEvents("agent", 10)
		if err != nil {
			t.Fatal(err)
		}
		if len(events) != 0 {
			t.Errorf("%s was given history that does not say it was theirs: %+v", namespace, events)
		}
	}

	var pending int
	if err := again.db.QueryRow(
		`SELECT COUNT(*) FROM local_service_events WHERE namespace = ''`).Scan(&pending); err != nil {
		t.Fatal(err)
	}
	if pending != 1 {
		t.Errorf("%d events are still unadopted, want the one that cannot be attributed", pending)
	}
}

// TestHistoryOfAServiceThatNoLongerHasARowStaysOrphaned: the join has nothing to
// follow, and an invented namespace would be worse than silence.
func TestHistoryOfAServiceThatNoLongerHasARowStaysOrphaned(t *testing.T) {
	path := filepath.Join(t.TempDir(), "harness.db")

	st, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.db.Exec(
		`INSERT INTO local_service_events (namespace, name, action, result, at)
		 VALUES ('', 'gone', 'stop', 'ok', 1700000000)`); err != nil {
		t.Fatal(err)
	}
	_ = st.Close()

	again, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = again.Close() }()

	events, err := again.ForCheckout("/repo/harness").ListServiceEvents("gone", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 0 {
		t.Errorf("history with no service behind it was attributed to a namespace: %+v", events)
	}
}
