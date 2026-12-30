package storage

import (
	"context"
	"fmt"
)

// migrations are applied in order, once each. SQLite's user_version records how
// many have run. Never edit or reorder a released step; append a new one.
var migrations = []string{
	// 1: the schema of every release before versioning. IF NOT EXISTS makes it a
	// no-op for those databases, which still report user_version 0.
	`
	CREATE TABLE IF NOT EXISTS connections (
		id              INTEGER PRIMARY KEY AUTOINCREMENT,
		name            TEXT NOT NULL UNIQUE,
		host            TEXT NOT NULL,
		port            INTEGER NOT NULL DEFAULT 21,
		protocol        TEXT NOT NULL CHECK(protocol IN ('ftp', 'ftps_explicit')),
		username        TEXT NOT NULL,
		remote_root     TEXT NOT NULL DEFAULT '/',
		tls_verify      INTEGER NOT NULL DEFAULT 1,
		cred_target_key TEXT NOT NULL UNIQUE,
		created_at      DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
	);

	CREATE TABLE IF NOT EXISTS projects (
		id                  INTEGER PRIMARY KEY AUTOINCREMENT,
		name                TEXT NOT NULL UNIQUE,
		project_type        TEXT NOT NULL CHECK(project_type IN ('angular', 'dotnet')),
		local_path          TEXT NOT NULL,
		build_cmd           TEXT NOT NULL,
		output_rel_path     TEXT NOT NULL,
		artifact_rules_json TEXT NOT NULL DEFAULT '{}',
		created_at          DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
	);

	CREATE TABLE IF NOT EXISTS deployments (
		id              INTEGER PRIMARY KEY AUTOINCREMENT,
		project_id      INTEGER NOT NULL REFERENCES projects(id) ON DELETE RESTRICT,
		connection_id   INTEGER NOT NULL REFERENCES connections(id) ON DELETE RESTRICT,
		status          TEXT NOT NULL CHECK(status IN ('running', 'completed', 'failed', 'rolled_back')),
		current_phase   TEXT NOT NULL,
		backup_dir      TEXT NOT NULL,
		error_message   TEXT,
		started_at      DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
		finished_at     DATETIME
	);

	CREATE TABLE IF NOT EXISTS deployment_files (
		id              INTEGER PRIMARY KEY AUTOINCREMENT,
		deployment_id   INTEGER NOT NULL REFERENCES deployments(id) ON DELETE CASCADE,
		relative_path   TEXT NOT NULL,
		stage           TEXT NOT NULL CHECK(stage IN ('backup', 'delete', 'upload')),
		status          TEXT NOT NULL CHECK(status IN ('pending', 'completed', 'verified', 'failed')),
		size_bytes      INTEGER NOT NULL DEFAULT 0,
		sha256_local    TEXT,
		error_detail    TEXT,
		updated_at      DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
	);

 CREATE TABLE IF NOT EXISTS deployment_logs (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  deployment_id INTEGER NOT NULL REFERENCES deployments(id) ON DELETE CASCADE,
  stream TEXT NOT NULL,
  line TEXT NOT NULL,
  created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
 );
 CREATE INDEX IF NOT EXISTS idx_deployment_logs_run ON deployment_logs(deployment_id, id);
	CREATE INDEX IF NOT EXISTS idx_deployment_files_deployment ON deployment_files(deployment_id);
	`,

	// 2: each run records the exact server it was sent to and when it first
	// touched it, and rollbacks keep their own result. host is NULL for runs made
	// before this step, because the profile may have been edited since.
	// Uploads were always journaled before their first byte was sent, so those rows
	// tell which older runs may have changed the server.
	`
	ALTER TABLE deployments ADD COLUMN host TEXT;
	ALTER TABLE deployments ADD COLUMN port INTEGER;
	ALTER TABLE deployments ADD COLUMN protocol TEXT;
	ALTER TABLE deployments ADD COLUMN username TEXT;
	ALTER TABLE deployments ADD COLUMN remote_root TEXT;
	ALTER TABLE deployments ADD COLUMN tls_verify INTEGER;
	ALTER TABLE deployments ADD COLUMN project_name TEXT;
	ALTER TABLE deployments ADD COLUMN backup_mode TEXT;
	ALTER TABLE deployments ADD COLUMN delete_extra INTEGER;
	ALTER TABLE deployments ADD COLUMN first_remote_write_at DATETIME;

	UPDATE deployments SET first_remote_write_at = (
		SELECT MIN(updated_at) FROM deployment_files
		WHERE deployment_id = deployments.id AND stage IN ('upload', 'delete')
	);

	CREATE TABLE rollbacks (
		id              INTEGER PRIMARY KEY AUTOINCREMENT,
		deployment_id   INTEGER NOT NULL REFERENCES deployments(id) ON DELETE CASCADE,
		status          TEXT NOT NULL CHECK(status IN ('running', 'completed', 'failed')),
		error_message   TEXT,
		started_at      DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
		finished_at     DATETIME
	);
	CREATE INDEX idx_rollbacks_deployment ON rollbacks(deployment_id, id);
	`,

	// 3: what a connection is used for, and the result of its last login test.
	// environment is empty until the user chooses one. last_check_result holds the
	// error, or an empty text if the login worked.
	`
	ALTER TABLE connections ADD COLUMN environment TEXT NOT NULL DEFAULT '' CHECK(environment IN ('', 'dev', 'test', 'prod'));
	ALTER TABLE connections ADD COLUMN last_check_at DATETIME;
	ALTER TABLE connections ADD COLUMN last_check_result TEXT NOT NULL DEFAULT '';
	`,

	// 4: which connections a project is published to. The first links come from the
	// deployments made so far.
	`
	CREATE TABLE project_connections (
		project_id    INTEGER NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
		connection_id INTEGER NOT NULL REFERENCES connections(id) ON DELETE CASCADE,
		PRIMARY KEY (project_id, connection_id)
	) WITHOUT ROWID;
	INSERT INTO project_connections SELECT DISTINCT project_id, connection_id FROM deployments;
	`,

	// 5: what was reviewed before a run, the commit it was built from, and the
	// exceptions from the rules for production. An exception belongs to one server.
	`
	ALTER TABLE deployments ADD COLUMN files_new INTEGER;
	ALTER TABLE deployments ADD COLUMN files_replaced INTEGER;
	ALTER TABLE deployments ADD COLUMN files_deleted INTEGER;
	ALTER TABLE deployments ADD COLUMN files_kept INTEGER;
	ALTER TABLE deployments ADD COLUMN git_commit TEXT NOT NULL DEFAULT '';
	ALTER TABLE deployments ADD COLUMN git_branch TEXT NOT NULL DEFAULT '';
	ALTER TABLE deployments ADD COLUMN git_subject TEXT NOT NULL DEFAULT '';
	ALTER TABLE deployments ADD COLUMN git_dirty BOOLEAN NOT NULL DEFAULT 0;
	ALTER TABLE deployments ADD COLUMN exceptions TEXT NOT NULL DEFAULT '';
	CREATE TABLE production_exceptions (
		connection_id INTEGER NOT NULL REFERENCES connections(id) ON DELETE CASCADE,
		rule          TEXT NOT NULL CHECK(rule IN ('no_backup', 'plain_ftp', 'unchecked_certificate')),
		host          TEXT NOT NULL,
		port          INTEGER NOT NULL,
		reason        TEXT NOT NULL CHECK(reason <> ''),
		created_at    DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
		PRIMARY KEY (connection_id, rule)
	);
	`,
}

func (db *DB) migrate() error {
	ctx := context.Background()
	var version int
	if err := db.Conn.QueryRowContext(ctx, `PRAGMA user_version`).Scan(&version); err != nil {
		return fmt.Errorf("read schema version: %w", err)
	}
	if version > len(migrations) {
		return fmt.Errorf("this database was created by a newer QuickFTP (schema %d, this version supports %d); update QuickFTP to open it", version, len(migrations))
	}
	for step := version + 1; step <= len(migrations); step++ {
		if err := db.applyMigration(ctx, step); err != nil {
			return fmt.Errorf("schema step %d: %w", step, err)
		}
	}
	return nil
}

// applyMigration commits a step together with its version, so an interrupted
// upgrade leaves the previous schema intact and is repeated on the next start.
func (db *DB) applyMigration(ctx context.Context, step int) error {
	tx, err := db.Conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, migrations[step-1]); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, fmt.Sprintf(`PRAGMA user_version = %d`, step)); err != nil {
		return err
	}
	return tx.Commit()
}
