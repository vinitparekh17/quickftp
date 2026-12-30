package storage

import (
	"database/sql"
	"errors"
	"fmt"
	"time"
)

type Protocol string

const (
	ProtocolFTP          Protocol = "ftp"
	ProtocolFTPSExplicit Protocol = "ftps_explicit"
)

type Connection struct {
	ID            int64
	Name          string
	Host          string
	Port          int
	Protocol      Protocol
	Username      string
	RemoteRoot    string
	TLSVerify     bool
	CredTargetKey string
	CreatedAt     time.Time
	// Environment is dev, test, prod, or empty if the user has not chosen.
	Environment string
	// LastCheckAt is the last login test of exactly these server details.
	LastCheckAt     sql.NullTime
	LastCheckResult string // error of that test, empty if the login worked
}

func ValidEnvironment(name string) bool {
	return name == "" || name == "dev" || name == "test" || name == "prod"
}

const insertConnection = `INSERT INTO connections (name, host, port, protocol, username, remote_root, tls_verify, cred_target_key, environment)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`

func (db *DB) CreateConnection(c *Connection) error {
	return db.writeConnection(insertConnection, c)
}

func (db *DB) UpsertConnection(c *Connection) error {
	return db.writeConnection(insertConnection+`
	ON CONFLICT(name) DO UPDATE SET
		host = excluded.host,
		port = excluded.port,
		protocol = excluded.protocol,
		username = excluded.username,
		remote_root = excluded.remote_root,
		tls_verify = excluded.tls_verify,
		cred_target_key = excluded.cred_target_key,
		environment = excluded.environment`, c)
}

func (db *DB) writeConnection(query string, c *Connection) error {
	return db.Conn.QueryRow(query+` RETURNING id, created_at`,
		c.Name, c.Host, c.Port, string(c.Protocol), c.Username, c.RemoteRoot, c.TLSVerify, c.CredTargetKey, c.Environment,
	).Scan(&c.ID, &c.CreatedAt)
}

const connectionColumns = `id, name, host, port, protocol, username, remote_root, tls_verify, cred_target_key, created_at, environment, last_check_at, last_check_result`

func (db *DB) GetConnectionByName(name string) (*Connection, error) {
	c, err := scanConnection(db.Conn.QueryRow(`SELECT `+connectionColumns+` FROM connections WHERE name = ?`, name))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("connection %q not found", name)
	}
	return c, err
}

func (db *DB) GetConnection(id int64) (*Connection, error) {
	c, err := scanConnection(db.Conn.QueryRow(`SELECT `+connectionColumns+` FROM connections WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("connection %d not found", id)
	}
	return c, err
}

func scanConnection(row interface{ Scan(...any) error }) (*Connection, error) {
	var c Connection
	var protocol string
	var tlsVerify int
	if err := row.Scan(&c.ID, &c.Name, &c.Host, &c.Port, &protocol, &c.Username, &c.RemoteRoot, &tlsVerify, &c.CredTargetKey, &c.CreatedAt, &c.Environment, &c.LastCheckAt, &c.LastCheckResult); err != nil {
		return nil, err
	}
	c.Protocol = Protocol(protocol)
	c.TLSVerify = tlsVerify == 1
	return &c, nil
}

// UpdateConnection preserves the profile ID and its deployment history on rename.
// A login test says nothing about other server details, so changing them clears it.
func (db *DB) UpdateConnection(c *Connection) error {
	return db.Conn.QueryRow(`UPDATE connections SET
		last_check_at = CASE WHEN host=?2 AND port=?3 AND protocol=?4 AND username=?5 AND tls_verify=?7 THEN last_check_at END,
		last_check_result = CASE WHEN host=?2 AND port=?3 AND protocol=?4 AND username=?5 AND tls_verify=?7 THEN last_check_result ELSE '' END,
		name=?1, host=?2, port=?3, protocol=?4, username=?5, remote_root=?6, tls_verify=?7, cred_target_key=?8, environment=?9
		WHERE id=?10 RETURNING created_at`,
		c.Name, c.Host, c.Port, string(c.Protocol), c.Username, c.RemoteRoot, c.TLSVerify, c.CredTargetKey, c.Environment, c.ID).Scan(&c.CreatedAt)
}

// RecordCheck stores a login test. It is ignored unless the tested details are
// the saved ones, because the form can test details before they are saved.
func (db *DB) RecordCheck(tested *Connection, cause error) error {
	result := ""
	if cause != nil {
		result = cause.Error()
	}
	_, err := db.Conn.Exec(`UPDATE connections SET last_check_at=CURRENT_TIMESTAMP, last_check_result=?
		WHERE id=? AND host=? AND port=? AND protocol=? AND username=? AND tls_verify=?`,
		result, tested.ID, tested.Host, tested.Port, string(tested.Protocol), tested.Username, tested.TLSVerify)
	return err
}

// ClearCheck forgets the last login test, for example after a password change.
func (db *DB) ClearCheck(id int64) error {
	_, err := db.Conn.Exec(`UPDATE connections SET last_check_at=NULL, last_check_result='' WHERE id=?`, id)
	return err
}
