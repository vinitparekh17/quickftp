package storage

import (
	"database/sql"
	"errors"
	"fmt"
	"path"
	"strings"
	"time"
)

// RunTarget is the server and folder a deployment was sent to.
type RunTarget struct {
	Host       string
	Port       int
	Protocol   Protocol
	Username   string
	RemoteRoot string
	TLSVerify  bool
}

func (c *Connection) Target() RunTarget {
	return RunTarget{Host: c.Host, Port: c.Port, Protocol: c.Protocol, Username: c.Username, RemoteRoot: c.RemoteRoot, TLSVerify: c.TLSVerify}
}

func (t RunTarget) port() int {
	if t.Port == 0 {
		return 21
	}
	return t.Port
}

func (t RunTarget) root() string { return path.Clean("/" + strings.TrimSpace(t.RemoteRoot)) }

func (t RunTarget) sameServer(o RunTarget) bool {
	return strings.EqualFold(strings.TrimSpace(t.Host), strings.TrimSpace(o.Host)) && t.port() == o.port()
}

// SamePlace reports whether both targets reach the same folder. The user name
// counts, because many FTP servers give each user a different root folder.
// Encryption settings do not: they change how the server is reached, not which.
func (t RunTarget) SamePlace(o RunTarget) bool {
	return t.sameServer(o) && t.root() == o.root() && t.Username == o.Username
}

// overlaps reports whether a change to one target could touch files of the other.
// It ignores the user name, so it errs towards reporting an overlap.
func (t RunTarget) overlaps(o RunTarget) bool {
	if !t.sameServer(o) {
		return false
	}
	a, b := strings.TrimSuffix(t.root(), "/")+"/", strings.TrimSuffix(o.root(), "/")+"/"
	return strings.HasPrefix(a, b) || strings.HasPrefix(b, a)
}

func (t RunTarget) String() string {
	return fmt.Sprintf("%s:%d%s as %s", t.Host, t.port(), t.root(), t.Username)
}

// BlockingRun returns the newest later run that may have changed the same files,
// or 0. Undoing an older run would overwrite that run's files. Runs that never
// reached the server, or that were rolled back, do not block.
func (db *DB) BlockingRun(d *Deployment) (int64, error) {
	target := d.Target
	if target == nil {
		var err error
		if target, err = db.currentTarget(d.ConnectionID); err != nil {
			return 0, err
		}
	}
	later, err := scanDeployments(db.Conn.Query(`SELECT `+deploymentColumns+` FROM deployments d
		WHERE d.id > ? AND d.first_remote_write_at IS NOT NULL AND d.status <> 'rolled_back' ORDER BY d.id DESC`, d.ID))
	if err != nil {
		return 0, err
	}
	for _, other := range later {
		// Without a recorded target, the same profile is the best evidence there is.
		if (d.Target == nil || other.Target == nil) && other.ConnectionID == d.ConnectionID {
			return other.ID, nil
		}
		otherTarget := other.Target
		if otherTarget == nil {
			if otherTarget, err = db.currentTarget(other.ConnectionID); err != nil {
				return 0, err
			}
		}
		if target.overlaps(*otherTarget) {
			return other.ID, nil
		}
	}
	return 0, nil
}

func (db *DB) currentTarget(connectionID int64) (*RunTarget, error) {
	c, err := db.GetConnection(connectionID)
	if err != nil {
		return nil, err
	}
	t := c.Target()
	return &t, nil
}

// RollbackRecord is one attempt to undo a deployment.
type RollbackRecord struct {
	ID           int64
	DeploymentID int64
	Status       string
	ErrorMessage string
	StartedAt    time.Time
	FinishedAt   sql.NullTime
}

func (db *DB) StartRollback(deploymentID int64) (int64, error) {
	res, err := db.Conn.Exec(`INSERT INTO rollbacks(deployment_id, status) VALUES(?, 'running')`, deploymentID)
	if err != nil {
		return 0, fmt.Errorf("record rollback: %w", err)
	}
	return res.LastInsertId()
}

// FinishRollback stores the result. Success also marks the deployment as rolled
// back; the reason why the deployment itself failed is kept.
func (db *DB) FinishRollback(id int64, cause error) error {
	tx, err := db.Conn.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if cause != nil {
		_, err = tx.Exec(`UPDATE rollbacks SET status='failed', error_message=?, finished_at=CURRENT_TIMESTAMP WHERE id=?`, cause.Error(), id)
	} else {
		_, err = tx.Exec(`UPDATE rollbacks SET status='completed', finished_at=CURRENT_TIMESTAMP WHERE id=?`, id)
		if err == nil {
			_, err = tx.Exec(`UPDATE deployments SET status='rolled_back', finished_at=COALESCE(finished_at, CURRENT_TIMESTAMP) WHERE id=(SELECT deployment_id FROM rollbacks WHERE id=?)`, id)
		}
	}
	if err != nil {
		return err
	}
	return tx.Commit()
}

// LastRollback returns the newest attempt for a deployment, or nil.
func (db *DB) LastRollback(deploymentID int64) (*RollbackRecord, error) {
	var r RollbackRecord
	var msg sql.NullString
	err := db.Conn.QueryRow(`SELECT id, deployment_id, status, error_message, started_at, finished_at FROM rollbacks WHERE deployment_id=? ORDER BY id DESC LIMIT 1`, deploymentID).
		Scan(&r.ID, &r.DeploymentID, &r.Status, &msg, &r.StartedAt, &r.FinishedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	r.ErrorMessage = msg.String
	return &r, nil
}

// FailInterruptedRollbacks marks attempts left running by a crash. Call it at
// startup only, before any rollback can be running.
func (db *DB) FailInterruptedRollbacks() error {
	_, err := db.Conn.Exec(`UPDATE rollbacks SET status='failed', error_message='QuickFTP stopped before the rollback finished. Run it again.', finished_at=CURRENT_TIMESTAMP WHERE status='running'`)
	return err
}

// CloseInterrupted settles a run that a crash left unfinished, without touching
// the server. The detail must say what is known about the server.
func (db *DB) CloseInterrupted(id int64, detail string) error {
	res, err := db.Conn.Exec(`UPDATE deployments SET status='failed', error_message=COALESCE(error_message, ?), finished_at=CURRENT_TIMESTAMP WHERE id=? AND status='running'`, detail, id)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil || n != 1 {
		return fmt.Errorf("deployment %d is not unfinished", id)
	}
	return nil
}
