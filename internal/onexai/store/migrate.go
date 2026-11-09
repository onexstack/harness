// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package store

import (
	"database/sql"
	"fmt"
	"path/filepath"
)

// migrate creates all tables and indexes idempotently. Statements are ordered
// so the schema evolves forward without needing a versioned migration runner.
func migrate(db *sql.DB) error {
	stmts := []string{
		// Auth tokens, keyed by server URL or by the `<gateway>#machine` realm.
		`CREATE TABLE IF NOT EXISTS auth_tokens (
			server     TEXT PRIMARY KEY,
			token      TEXT NOT NULL,
			user_id    TEXT NOT NULL,
			name       TEXT NOT NULL,
			expires_at INTEGER NOT NULL,
			updated_at INTEGER NOT NULL,
			refresh_at INTEGER NOT NULL DEFAULT 0,
			scheme     TEXT NOT NULL DEFAULT '',
			aksk_id    TEXT NOT NULL DEFAULT '',
			jkt        TEXT NOT NULL DEFAULT ''
		)`,

		// App config as a flat key/value store (server/backend/chat_cmds_dir).
		`CREATE TABLE IF NOT EXISTS app_config (
			key   TEXT PRIMARY KEY,
			value TEXT NOT NULL
		)`,

		// Chat input history. conv_id is empty for global history; the column is
		// reserved for future per-conversation recall.
		`CREATE TABLE IF NOT EXISTS chat_input_history (
			id         INTEGER PRIMARY KEY AUTOINCREMENT,
			conv_id    TEXT NOT NULL DEFAULT '',
			text       TEXT NOT NULL,
			created_at INTEGER NOT NULL
		)`,
		`CREATE INDEX IF NOT EXISTS idx_input_hist_conv ON chat_input_history(conv_id, id)`,

		// Per-conversation unsent drafts.
		`CREATE TABLE IF NOT EXISTS chat_drafts (
			conv_id    TEXT PRIMARY KEY,
			text       TEXT NOT NULL,
			updated_at INTEGER NOT NULL
		)`,

		// Shell command history.
		`CREATE TABLE IF NOT EXISTS shell_history (
			id         INTEGER PRIMARY KEY AUTOINCREMENT,
			cmd        TEXT NOT NULL,
			created_at INTEGER NOT NULL
		)`,

		// Coding sessions (schema preserved from the original codeStore).
		`CREATE TABLE IF NOT EXISTS code_sessions (
			id         INTEGER PRIMARY KEY AUTOINCREMENT,
			name       TEXT NOT NULL,
			created_at INTEGER NOT NULL
		)`,

		// Chat cache: conversations (incl. unread counts).
		`CREATE TABLE IF NOT EXISTS conversations_cache (
			id           TEXT PRIMARY KEY,
			type         TEXT NOT NULL,
			name         TEXT NOT NULL,
			backend      TEXT NOT NULL DEFAULT '',
			unread_count INTEGER NOT NULL DEFAULT 0,
			sort_order   INTEGER NOT NULL DEFAULT 0,
			updated_at   INTEGER NOT NULL
		)`,

		// Chat cache: message history.
		`CREATE TABLE IF NOT EXISTS messages_cache (
			id           TEXT PRIMARY KEY,
			conv_id      TEXT NOT NULL,
			sender_id    TEXT NOT NULL,
			sender_name  TEXT NOT NULL,
			content      TEXT NOT NULL,
			content_type TEXT NOT NULL DEFAULT 'text',
			create_time  INTEGER NOT NULL,
			is_bot       INTEGER NOT NULL DEFAULT 0
		)`,
		`CREATE INDEX IF NOT EXISTS idx_msg_cache_conv ON messages_cache(conv_id, create_time)`,

		// Chat cache: image bytes keyed by message id.
		`CREATE TABLE IF NOT EXISTS images_cache (
			msg_id       TEXT PRIMARY KEY,
			conv_id      TEXT NOT NULL DEFAULT '',
			content_type TEXT NOT NULL DEFAULT '',
			data         BLOB NOT NULL,
			size         INTEGER NOT NULL DEFAULT 0,
			created_at   INTEGER NOT NULL
		)`,

		// State of the local OneX backend services, one row per service per
		// namespace, written by `harness compose`'s start/stop, and read (never
		// written) by its list.
		//
		// proc_start_ms is the process start time, and it is load-bearing: a pid
		// alone cannot identify a process, because pids are reused. The pair
		// (pid, proc_start_ms) cannot be forged by reuse.
		//
		// namespace is the catalog root the service belongs to, absolute and
		// symlink-free. It is the key's other half because a name is not a
		// namespace: two checkouts that both run something called "agent" used to
		// share one row, and whichever wrote it last owned it.
		//
		// Adding a column to this table later must follow addAuthTokenColumns
		// below, not an edit here: CREATE TABLE IF NOT EXISTS is a no-op on a
		// database that already has the table, so an edit would reach only
		// machines that had never run this command. Changing the *key* cannot be
		// done with ALTER at all — see addLocalServiceNamespace.
		`CREATE TABLE IF NOT EXISTS local_services (
			namespace        TEXT    NOT NULL DEFAULT '',
			name             TEXT    NOT NULL,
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
			updated_at       INTEGER NOT NULL,
			PRIMARY KEY (namespace, name)
		)`,

		// The audit trail: what was done to a service, when, and whether it
		// worked. It is what makes "why is it in this state" answerable later.
		//
		// Its key stays the rowid, so a namespace column is a plain addition —
		// the index over it is created by addLocalServiceNamespace instead, and
		// not here: on a database that predates the column this statement would
		// run before the ALTER and fail the whole migration.
		`CREATE TABLE IF NOT EXISTS local_service_events (
			id          INTEGER PRIMARY KEY AUTOINCREMENT,
			namespace   TEXT    NOT NULL DEFAULT '',
			name        TEXT    NOT NULL,
			action      TEXT    NOT NULL,
			result      TEXT    NOT NULL,
			pid         INTEGER NOT NULL DEFAULT 0,
			detail      TEXT    NOT NULL DEFAULT '',
			duration_ms INTEGER NOT NULL DEFAULT 0,
			at          INTEGER NOT NULL
		)`,

		// What a supervisor observes and intends for a service, as opposed to
		// what the last one-shot command did to it (local_services above).
		//
		// # Why this is a second table and not more columns on local_services
		//
		// PutLocalService writes every column from a Go struct. A `harness compose
		// start` racing a running `harness compose up` would therefore zero out the
		// supervisor's own bookkeeping — generation, supervisor_pid, state — on
		// every write, and the supervisor would conclude it had never registered
		// the process. Two tables make that impossible to express.
		//
		// The split follows meaning rather than ownership: local_services answers
		// "what did the last start or stop do", this one answers "what is true of
		// it now". Only a supervisor writes the observed half; any stop writes the
		// intent half.
		//
		// stop_epoch is the load-bearing column. A stop has to be visible to a
		// restart that is already in flight, and that restart may be in another
		// process — so the count lives here rather than in memory, and every stop
		// increments it before signalling. A restarter that read epoch N may only
		// relaunch if it still reads epoch N (see the service engine).
		//
		// exit_code defaults to -1, meaning "no exit has been observed", because 0
		// is a perfectly ordinary exit code and cannot double as "unknown".
		`CREATE TABLE IF NOT EXISTS local_service_runtime (
			namespace          TEXT    NOT NULL DEFAULT '',
			name               TEXT    NOT NULL,
			desired_state      TEXT    NOT NULL DEFAULT '',
			stop_epoch         INTEGER NOT NULL DEFAULT 0,
			state              TEXT    NOT NULL DEFAULT '',
			ready              INTEGER NOT NULL DEFAULT 0,
			restart_count      INTEGER NOT NULL DEFAULT 0,
			generation         INTEGER NOT NULL DEFAULT 0,
			exit_code          INTEGER NOT NULL DEFAULT -1,
			exit_at            INTEGER NOT NULL DEFAULT 0,
			ready_at           INTEGER NOT NULL DEFAULT 0,
			supervisor_pid     INTEGER NOT NULL DEFAULT 0,
			supervisor_start_ms INTEGER NOT NULL DEFAULT 0,
			groups             TEXT    NOT NULL DEFAULT '',
			updated_at         INTEGER NOT NULL DEFAULT 0,
			PRIMARY KEY (namespace, name)
		)`,
	}

	for _, stmt := range stmts {
		if _, err := db.Exec(stmt); err != nil {
			return fmt.Errorf("migrate: %w", err)
		}
	}

	if err := addAuthTokenColumns(db); err != nil {
		return err
	}
	if err := pruneAuthTokens(db); err != nil {
		return err
	}
	if err := addCodeSessionColumns(db); err != nil {
		return err
	}
	return addLocalServiceNamespace(db)
}

// addCodeSessionColumns binds a coding entry to a Claude Code session.
//
// A column rather than an edit to the CREATE TABLE above, for the reason spelled
// out in addAuthTokenColumns: CREATE TABLE IF NOT EXISTS is a no-op on a machine
// that already has the table, which is every machine that has opened the 编码
// (coding) tab. The rows that predate these columns keep empty values; the TUI reads an
// empty session_id as "no session yet" and starts a fresh one on first open.
func addCodeSessionColumns(db *sql.DB) error {
	existing, err := tableColumns(db, "code_sessions")
	if err != nil {
		return err
	}

	additions := []struct {
		name string
		ddl  string
	}{
		{"session_id", `ALTER TABLE code_sessions ADD COLUMN session_id TEXT NOT NULL DEFAULT ''`},
		// The project directory Claude Code records the session under. Resume
		// resolves ids per project, so it has to be replayed with the session id.
		{"workdir", `ALTER TABLE code_sessions ADD COLUMN workdir TEXT NOT NULL DEFAULT ''`},
	}

	for _, a := range additions {
		if existing[a.name] {
			continue
		}
		if _, err := db.Exec(a.ddl); err != nil {
			return fmt.Errorf("migrate: add code_sessions.%s: %w", a.name, err)
		}
	}
	return nil
}

// addLocalServiceNamespace brings local_services to a (namespace, name) key and
// adds the same dimension to the event log.
//
// # Why the key change is a rebuild and not an ALTER
//
// SQLite cannot change a primary key with ALTER TABLE, and CREATE TABLE IF NOT
// EXISTS is a no-op on a database that already has the table. So an edit to the
// statement above reaches only machines that have never run `harness compose` —
// exactly the set that does not have the problem. Everyone else keeps a key
// that lets two checkouts' "agent" share one row.
//
// # Why the guard reads the primary key and not the column set
//
// A database half-way through this change — the column added, the key still
// name-only — is a state a column check would call "done" and leave broken.
// Asking pragma_table_info for the pk is the same question the readers ask, so
// the answer cannot disagree with them; and it makes the second run a no-op for
// the ordinary reason rather than by accident.
func addLocalServiceNamespace(db *sql.DB) error {
	pk, err := primaryKeyColumns(db, "local_services")
	if err != nil {
		return err
	}
	if len(pk) != 2 || pk[0] != "namespace" || pk[1] != "name" {
		if err := rebuildLocalServices(db); err != nil {
			return err
		}
	}
	if err := addServiceEventNamespace(db); err != nil {
		return err
	}
	return adoptOrphanRows(db)
}

// primaryKeyColumns returns a table's primary key, in key order.
func primaryKeyColumns(db *sql.DB, table string) ([]string, error) {
	rows, err := db.Query(
		`SELECT name FROM pragma_table_info(?) WHERE pk > 0 ORDER BY pk`, table)
	if err != nil {
		return nil, fmt.Errorf("migrate: read %s primary key: %w", table, err)
	}
	defer rows.Close()

	var out []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, fmt.Errorf("migrate: read %s primary key: %w", table, err)
		}
		out = append(out, name)
	}
	return out, rows.Err()
}

// rebuildLocalServices copies local_services into the (namespace, name) shape.
//
// The old rows keep every column they had and take an empty namespace. That is
// "which checkout this is has not been decided yet", not a value:
// adoptOrphanRows runs immediately afterwards and decides it from bin_path for
// every row whose binary is where a default build puts it. A row it declines
// stays empty and stays invisible to a scoped reader, which is the honest
// outcome for one whose binary is not where this code would have put it, since
// nothing else in the row names a checkout. Nothing is deleted either way; the
// next start or stop in that namespace writes a row that replaces it.
func rebuildLocalServices(db *sql.DB) error {
	tx, err := db.Begin()
	if err != nil {
		return fmt.Errorf("migrate: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	// Both sides of the copy name their columns: `SELECT *` would depend on the
	// old table's column order, which is the one thing this migration exists to
	// change.
	const cols = `name, bin, bin_path, bin_mtime, config_path, log_path, port,
		pid, pgid, proc_start_ms, last_action, last_error, last_stop_forced,
		started_at, stopped_at, updated_at`

	stmts := []string{
		// A previous run that died between the CREATE and the RENAME leaves the
		// scratch table behind; a rebuild is cheap and it holds nothing worth
		// keeping (the rename is the commit point).
		`DROP TABLE IF EXISTS local_services_new`,
		`CREATE TABLE local_services_new (
			namespace        TEXT    NOT NULL DEFAULT '',
			name             TEXT    NOT NULL,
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
			updated_at       INTEGER NOT NULL,
			PRIMARY KEY (namespace, name)
		)`,
		`INSERT INTO local_services_new (namespace, ` + cols + `)
			SELECT '', ` + cols + ` FROM local_services`,
		`DROP TABLE local_services`,
		`ALTER TABLE local_services_new RENAME TO local_services`,
	}
	for _, s := range stmts {
		if _, err := tx.Exec(s); err != nil {
			return fmt.Errorf("migrate: rebuild local_services: %w", err)
		}
	}
	return tx.Commit()
}

// addServiceEventNamespace adds the event log's namespace column, and the index
// that makes "this namespace's history of a name" one seek.
//
// A plain ALTER, not a rebuild: the events table is keyed by its rowid, so the
// column is the whole change. The old (name, id) index is dropped here rather
// than left in place, and the new one is created here rather than in the
// statement list — on a database that predates the column, a CREATE INDEX over
// it in that list would run before the ALTER and fail the whole migration.
func addServiceEventNamespace(db *sql.DB) error {
	cols, err := tableColumns(db, "local_service_events")
	if err != nil {
		return err
	}
	if !cols["namespace"] {
		if _, err := db.Exec(`ALTER TABLE local_service_events
			ADD COLUMN namespace TEXT NOT NULL DEFAULT ''`); err != nil {
			return fmt.Errorf("migrate: add local_service_events.namespace: %w", err)
		}
	}

	for _, s := range []string{
		`CREATE INDEX IF NOT EXISTS idx_local_service_events_namespace_name
			ON local_service_events(namespace, name, id)`,
		`DROP INDEX IF EXISTS idx_local_service_events_name`,
	} {
		if _, err := db.Exec(s); err != nil {
			return fmt.Errorf("migrate: %w", err)
		}
	}
	return nil
}

// adoptOrphanRows gives a namespace to the rows that were written before the
// column existed.
//
// # Why they are not simply left alone
//
// A row with no namespace is invisible to every reader: the view the lifecycle
// holds is scoped to one namespace and a namespace is never empty. Leaving them
// alone would therefore turn every service the user had already started into
// "unmanaged" the moment they upgraded — a downgrade nobody asked for, on the
// one screen they look at to find out what is running.
//
// # Why this is not a guess
//
// A row's bin_path names the checkout its binary was built in, and comparing a
// binary's path against the expected one is exactly how the reader decided
// ownership before this column existed. Adopting on the same evidence is not a
// new opinion about the row; it is the old one, written down once instead of
// recomputed on every read.
//
// # What it refuses
//
// A bin_path that is not laid out the way a default build lays it out is left
// where it is. bin_dir is configurable, and a binary that lives somewhere else
// cannot say which checkout it came from — so "unmanaged" is the honest word for
// it, and the next start or stop in that checkout writes a row that replaces it.
//
// # Why it is not behind a guard
//
// It costs one indexed query on a database with nothing to adopt, which is what
// makes it safe to run on every open. A guard on "the column is absent" would
// run once and be done; this runs until there is nothing left to adopt, so a
// database this change half-updated — including one from an earlier build of
// this change — is finished by the next command rather than by hand.
func adoptOrphanRows(db *sql.DB) error {
	rows, err := db.Query(`SELECT name, bin_path FROM local_services WHERE namespace = ''`)
	if err != nil {
		return fmt.Errorf("migrate: read local_services without a namespace: %w", err)
	}
	type orphan struct{ name, binPath string }
	var orphans []orphan
	for rows.Next() {
		var o orphan
		if err := rows.Scan(&o.name, &o.binPath); err != nil {
			_ = rows.Close()
			return fmt.Errorf("migrate: read local_services without a namespace: %w", err)
		}
		orphans = append(orphans, o)
	}
	if err := rows.Close(); err != nil {
		return fmt.Errorf("migrate: read local_services without a namespace: %w", err)
	}

	for _, o := range orphans {
		namespace, ok := namespaceFromBinPath(o.binPath)
		if !ok {
			continue
		}
		// OR IGNORE: a database that already has this namespace's row for the
		// name keeps it. The orphan is the older statement of the same fact, and
		// the newer one wins.
		if _, err := db.Exec(
			`UPDATE OR IGNORE local_services SET namespace = ? WHERE namespace = '' AND name = ?`,
			namespace, o.name); err != nil {
			return fmt.Errorf("migrate: adopt local_services row %s: %w", o.name, err)
		}
	}
	return adoptOrphanEvents(db)
}

// adoptOrphanEvents gives the audit trail the same treatment, one join away.
//
// An event carries no bin_path of its own, so it inherits a namespace from the
// service row that has one — and only when exactly one namespace has that
// service name. Two checkouts that both define "agent" therefore leave their
// older events unadopted, which is what "we cannot tell which of the two this
// was" looks like: showing one checkout's actions under the other's name would
// be worse than showing nothing, in the one feature whose job is to answer why.
func adoptOrphanEvents(db *sql.DB) error {
	const stmt = `
		UPDATE OR IGNORE local_service_events
		   SET namespace = (SELECT l.namespace FROM local_services l
		                     WHERE l.name = local_service_events.name AND l.namespace <> '')
		 WHERE namespace = ''
		   AND (SELECT COUNT(DISTINCT l.namespace) FROM local_services l
		         WHERE l.name = local_service_events.name AND l.namespace <> '') = 1`
	if _, err := db.Exec(stmt); err != nil {
		return fmt.Errorf("migrate: adopt local_service_events: %w", err)
	}
	return nil
}

// namespaceFromBinPath recovers the checkout a binary was built in, and reports
// whether its path says.
//
// The layout is <root>/_output/platforms/<goos>/<goarch>/<bin> — the default
// Config.BinDir. Anything else is refused rather than approximated: a bin_dir
// somebody set is a thing this cannot see the reason for, and a namespace
// invented for it would be a row attributed to a checkout that does not exist.
func namespaceFromBinPath(binPath string) (string, bool) {
	if binPath == "" {
		return "", false
	}
	platforms := filepath.Dir(filepath.Dir(filepath.Dir(binPath)))
	output := filepath.Dir(platforms)
	root := filepath.Dir(output)

	if filepath.Base(platforms) != "platforms" || filepath.Base(output) != "_output" {
		return "", false
	}
	if root == "" || root == "." || root == string(filepath.Separator) {
		return "", false
	}
	return NamespaceKey(root), true
}

// addAuthTokenColumns brings an existing auth_tokens table up to the shape the
// OneX credential cache needs.
//
// # Why ALTER and not a new CREATE TABLE
//
// CREATE TABLE IF NOT EXISTS is a no-op on a database that already has the
// table, so widening auth_tokens by editing the statement above would work on a
// fresh machine and leave every existing one — which is every machine that has
// ever run this CLI — with the old shape. The symptom would be a token that
// saves and reads back without its refresh half, i.e. one that silently stops
// being refreshable.
//
// # Why the presence check rather than ignoring the error
//
// SQLite has no `ADD COLUMN IF NOT EXISTS`, so the second run of this migration
// fails with "duplicate column name". Ignoring the error would make a genuinely
// broken ALTER — a bad type, a locked database — indistinguishable from the
// ordinary second run. Reading the current schema first is what makes the
// difference visible.
func addAuthTokenColumns(db *sql.DB) error {
	existing, err := tableColumns(db, "auth_tokens")
	if err != nil {
		return err
	}

	additions := []struct {
		name string
		ddl  string
	}{
		// When the holder decided to replace this token, from the lifetime the
		// issuer reported. It cannot be recomputed on read: "how much life is
		// left" needs the lifetime the token started with.
		{"refresh_at", `ALTER TABLE auth_tokens ADD COLUMN refresh_at INTEGER NOT NULL DEFAULT 0`},
		// The Authorization scheme: "Bearer" for chat, "DPoP" for a machine
		// token. It cannot be derived from the token without parsing it, and a
		// machine token presented as Bearer is refused for a reason that reads
		// like a broken key.
		{"scheme", `ALTER TABLE auth_tokens ADD COLUMN scheme TEXT NOT NULL DEFAULT ''`},
		// Which access key bought a machine token, and the thumbprint of the
		// client key it is bound to. Both are display-only — they are what makes
		// "is this machine still the one the console shows as bound" answerable.
		{"aksk_id", `ALTER TABLE auth_tokens ADD COLUMN aksk_id TEXT NOT NULL DEFAULT ''`},
		{"jkt", `ALTER TABLE auth_tokens ADD COLUMN jkt TEXT NOT NULL DEFAULT ''`},
	}

	for _, a := range additions {
		if existing[a.name] {
			continue
		}
		if _, err := db.Exec(a.ddl); err != nil {
			return fmt.Errorf("migrate: add auth_tokens.%s: %w", a.name, err)
		}
	}
	return nil
}

// pruneAuthTokens removes what the removed session credential left behind.
//
// # What "removed" means
//
// OneX authentication is AK/SK only; the username/password session credential
// is gone, along with its refresh half and its "kind" marker. An existing
// database still has the session rows and the two columns, and leaving them
// would make a table whose shape is a lie about the code that reads it — a
// minted token could be stored with a refresh half nothing will ever use.
//
// # Why a rebuild and not two DROP COLUMNs
//
// DROP COLUMN needs SQLite 3.35+, cannot run on a column used by an index, and
// would still leave the row deletion as a second, separate statement. Rebuilding
// does all three in one transaction, and leaves a table whose declared shape and
// actual shape agree.
//
// Rows are kept by key: `<gateway>#session` is dropped; a machine token and a
// chat server's own token are not.
func pruneAuthTokens(db *sql.DB) error {
	existing, err := tableColumns(db, "auth_tokens")
	if err != nil {
		return err
	}

	const dropSessions = `DELETE FROM auth_tokens WHERE server LIKE '%#session'`

	// A database created by this version already has the final shape: only the
	// rows need pruning, and the delete is idempotent.
	if !existing["refresh_token"] && !existing["kind"] {
		if _, err := db.Exec(dropSessions); err != nil {
			return fmt.Errorf("migrate: delete session tokens: %w", err)
		}
		return nil
	}

	tx, err := db.Begin()
	if err != nil {
		return fmt.Errorf("migrate: rebuild auth_tokens: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	stmts := []string{
		`DROP TABLE IF EXISTS auth_tokens_new`,
		`CREATE TABLE auth_tokens_new (
			server     TEXT PRIMARY KEY,
			token      TEXT NOT NULL,
			user_id    TEXT NOT NULL,
			name       TEXT NOT NULL,
			expires_at INTEGER NOT NULL,
			updated_at INTEGER NOT NULL,
			refresh_at INTEGER NOT NULL DEFAULT 0,
			scheme     TEXT NOT NULL DEFAULT '',
			aksk_id    TEXT NOT NULL DEFAULT '',
			jkt        TEXT NOT NULL DEFAULT ''
		)`,
		`INSERT INTO auth_tokens_new
			(server, token, user_id, name, expires_at, updated_at, refresh_at, scheme, aksk_id, jkt)
		 SELECT server, token, user_id, name, expires_at, updated_at, refresh_at, scheme, aksk_id, jkt
		   FROM auth_tokens
		  WHERE server NOT LIKE '%#session'`,
		`DROP TABLE auth_tokens`,
		`ALTER TABLE auth_tokens_new RENAME TO auth_tokens`,
	}
	for _, stmt := range stmts {
		if _, err := tx.Exec(stmt); err != nil {
			return fmt.Errorf("migrate: rebuild auth_tokens: %w", err)
		}
	}
	return tx.Commit()
}

// tableColumns returns the set of column names on table.
func tableColumns(db *sql.DB, table string) (map[string]bool, error) {
	rows, err := db.Query(`SELECT name FROM pragma_table_info(?)`, table)
	if err != nil {
		return nil, fmt.Errorf("migrate: read %s schema: %w", table, err)
	}
	defer rows.Close()

	columns := map[string]bool{}
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, fmt.Errorf("migrate: read %s schema: %w", table, err)
		}
		columns[name] = true
	}
	return columns, rows.Err()
}
