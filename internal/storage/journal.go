package storage

import (
	"database/sql"
	"fmt"
	"time"
)

type Deployment struct {
	ID           int64
	ProjectID    int64
	ConnectionID int64
	Status       string
	CurrentPhase string
	BackupDir    string
	ErrorMessage sql.NullString
	StartedAt    time.Time
	FinishedAt   sql.NullTime
	// Target is the server this run was sent to. It is nil for runs made before
	// targets were recorded.
	Target      *RunTarget
	ProjectName string
	BackupMode  string
	// DeleteExtra is not valid for older runs.
	DeleteExtra sql.NullBool
	// FirstRemoteWriteAt is set before the first change to the server, so a run
	// without it is known to have changed nothing.
	FirstRemoteWriteAt sql.NullTime
	// Reviewed is nil for runs without an approved list of files.
	Reviewed *ReviewedFiles
	Source   SourceCommit
	// Exceptions says why rules for production did not stop this run.
	Exceptions string
}

// ReviewedFiles counts the files on the list that was approved before the run.
type ReviewedFiles struct{ New, Replaced, Deleted, Kept int }

// SourceCommit is the git commit a run was built from. Hash is empty if unknown.
type SourceCommit struct {
	Hash, Branch, Subject string
	Dirty                 bool // there were changes that are not in the commit
}

const deploymentColumns = `d.id, d.project_id, d.connection_id, d.status, d.current_phase, d.backup_dir, d.error_message, d.started_at, d.finished_at,
	d.host, d.port, d.protocol, d.username, d.remote_root, d.tls_verify, d.project_name, d.backup_mode, d.delete_extra, d.first_remote_write_at,
	d.files_new, d.files_replaced, d.files_deleted, d.files_kept, d.git_commit, d.git_branch, d.git_subject, d.git_dirty, d.exceptions`

func scanDeployment(row interface{ Scan(...any) error }) (Deployment, error) {
	var d Deployment
	var host, protocol, username, root, projectName, backupMode sql.NullString
	var port sql.NullInt64
	var tlsVerify sql.NullBool
	var added, replaced, deleted, kept sql.NullInt64
	err := row.Scan(&d.ID, &d.ProjectID, &d.ConnectionID, &d.Status, &d.CurrentPhase, &d.BackupDir, &d.ErrorMessage, &d.StartedAt, &d.FinishedAt,
		&host, &port, &protocol, &username, &root, &tlsVerify, &projectName, &backupMode, &d.DeleteExtra, &d.FirstRemoteWriteAt,
		&added, &replaced, &deleted, &kept, &d.Source.Hash, &d.Source.Branch, &d.Source.Subject, &d.Source.Dirty, &d.Exceptions)
	if err != nil {
		return d, err
	}
	d.ProjectName, d.BackupMode = projectName.String, backupMode.String
	if host.Valid {
		d.Target = &RunTarget{Host: host.String, Port: int(port.Int64), Protocol: Protocol(protocol.String), Username: username.String, RemoteRoot: root.String, TLSVerify: tlsVerify.Bool}
	}
	if added.Valid {
		d.Reviewed = &ReviewedFiles{New: int(added.Int64), Replaced: int(replaced.Int64), Deleted: int(deleted.Int64), Kept: int(kept.Int64)}
	}
	return d, nil
}

func scanDeployments(rows *sql.Rows, err error) ([]Deployment, error) {
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Deployment
	for rows.Next() {
		d, err := scanDeployment(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

type DeploymentFile struct {
	ID           int64
	DeploymentID int64
	RelativePath string
	Stage        string
	Status       string
	SizeBytes    int64
	SHA256Local  sql.NullString
	ErrorDetail  sql.NullString
	UpdatedAt    time.Time
}

// StartDeployment writes the durable deployment record before any remote changes.
// It copies the target from the connection profile, which can be edited later.
func (db *DB) StartDeployment(projectID, connectionID int64, backupDir string) (int64, error) {
	res, err := db.Conn.Exec(`INSERT INTO deployments(project_id, connection_id, status, current_phase, backup_dir, host, port, protocol, username, remote_root, tls_verify, project_name)
		SELECT p.id, c.id, 'running', 'planning', ?, c.host, c.port, c.protocol, c.username, c.remote_root, c.tls_verify, p.name
		FROM connections c, projects p WHERE c.id=? AND p.id=?`, backupDir, connectionID, projectID)
	if err != nil {
		return 0, fmt.Errorf("start deployment: %w", err)
	}
	if n, err := res.RowsAffected(); err != nil || n != 1 {
		return 0, fmt.Errorf("start deployment: project %d or connection %d no longer exists", projectID, connectionID)
	}
	// Whatever was deployed together stays together. The run does not depend on it.
	_ = db.LinkConnection(projectID, connectionID, true)
	return res.LastInsertId()
}

// SetDeploymentSource records the commit a run was built from.
func (db *DB) SetDeploymentSource(id int64, c SourceCommit) error {
	_, err := db.Conn.Exec(`UPDATE deployments SET git_commit=?, git_branch=?, git_subject=?, git_dirty=? WHERE id=?`, c.Hash, c.Branch, c.Subject, c.Dirty, id)
	return err
}

// SetDeploymentReview records the approved list and the exceptions that were used.
func (db *DB) SetDeploymentReview(id int64, files ReviewedFiles, exceptions string) error {
	_, err := db.Conn.Exec(`UPDATE deployments SET files_new=?, files_replaced=?, files_deleted=?, files_kept=?, exceptions=? WHERE id=? AND status='running'`,
		files.New, files.Replaced, files.Deleted, files.Kept, exceptions, id)
	return err
}

// SetDeploymentOptions records what the run was allowed to do.
func (db *DB) SetDeploymentOptions(id int64, backupMode string, deleteExtra bool) error {
	_, err := db.Conn.Exec(`UPDATE deployments SET backup_mode=?, delete_extra=? WHERE id=? AND status='running'`, backupMode, deleteExtra, id)
	return err
}

// MarkRemoteWrite must succeed before a run changes the server for the first time.
func (db *DB) MarkRemoteWrite(id int64) error {
	res, err := db.Conn.Exec(`UPDATE deployments SET first_remote_write_at=COALESCE(first_remote_write_at, CURRENT_TIMESTAMP) WHERE id=?`, id)
	if err != nil {
		return fmt.Errorf("record first server change: %w", err)
	}
	if n, err := res.RowsAffected(); err != nil || n != 1 {
		return fmt.Errorf("record first server change: deployment %d not found", id)
	}
	return nil
}

func (db *DB) SetDeploymentPhase(id int64, phase string) error {
	_, err := db.Conn.Exec(`UPDATE deployments SET current_phase=? WHERE id=? AND status='running'`, phase, id)
	return err
}

func (db *DB) SetDeploymentBackupDir(id int64, dir string) error {
	_, err := db.Conn.Exec(`UPDATE deployments SET backup_dir=? WHERE id=? AND status='running'`, dir, id)
	return err
}

func (db *DB) FinishDeployment(id int64, status, detail string) error {
	if status != "completed" && status != "failed" && status != "rolled_back" {
		return fmt.Errorf("invalid deployment status %q", status)
	}
	var msg any
	if detail != "" {
		msg = detail
	}
	_, err := db.Conn.Exec(`UPDATE deployments SET status=?, error_message=?, finished_at=CURRENT_TIMESTAMP WHERE id=?`, status, msg, id)
	return err
}

func (db *DB) JournalFile(deploymentID int64, path, stage, status string, size int64, sha, detail string) error {
	if stage != "backup" && stage != "delete" && stage != "upload" {
		return fmt.Errorf("invalid journal stage %q", stage)
	}
	if status != "pending" && status != "completed" && status != "verified" && status != "failed" {
		return fmt.Errorf("invalid journal status %q", status)
	}
	var shaValue, detailValue any
	if sha != "" {
		shaValue = sha
	}
	if detail != "" {
		detailValue = detail
	}
	_, err := db.Conn.Exec(`INSERT INTO deployment_files(deployment_id, relative_path, stage, status, size_bytes, sha256_local, error_detail) VALUES(?, ?, ?, ?, ?, ?, ?)`, deploymentID, path, stage, status, size, shaValue, detailValue)
	return err
}

func (db *DB) PendingDeployments() ([]Deployment, error) {
	return scanDeployments(db.Conn.Query(`SELECT ` + deploymentColumns + ` FROM deployments d WHERE d.status='running' ORDER BY d.id`))
}

// LatestDeployments returns the newest run of every project on every connection.
func (db *DB) LatestDeployments() ([]Deployment, error) {
	return scanDeployments(db.Conn.Query(`SELECT ` + deploymentColumns + ` FROM deployments d
		WHERE d.id IN (SELECT MAX(id) FROM deployments GROUP BY project_id, connection_id) ORDER BY d.id DESC`))
}

func (db *DB) GetDeployment(id int64) (*Deployment, error) {
	d, err := scanDeployment(db.Conn.QueryRow(`SELECT `+deploymentColumns+` FROM deployments d WHERE d.id=?`, id))
	if err != nil {
		return nil, err
	}
	return &d, nil
}

func (db *DB) GetDeploymentFiles(id int64, stage string) ([]DeploymentFile, error) {
	var rows *sql.Rows
	var err error
	if stage != "" {
		rows, err = db.Conn.Query(`SELECT id, deployment_id, relative_path, stage, status, size_bytes, sha256_local, error_detail, updated_at FROM deployment_files WHERE deployment_id=? AND stage=? ORDER BY id`, id, stage)
	} else {
		rows, err = db.Conn.Query(`SELECT id, deployment_id, relative_path, stage, status, size_bytes, sha256_local, error_detail, updated_at FROM deployment_files WHERE deployment_id=? ORDER BY id`, id)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var files []DeploymentFile
	for rows.Next() {
		var f DeploymentFile
		if err := rows.Scan(&f.ID, &f.DeploymentID, &f.RelativePath, &f.Stage, &f.Status, &f.SizeBytes, &f.SHA256Local, &f.ErrorDetail, &f.UpdatedAt); err != nil {
			return nil, err
		}
		files = append(files, f)
	}
	return files, rows.Err()
}
