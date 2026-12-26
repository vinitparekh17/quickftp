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
}

const insertConnection = `INSERT INTO connections (name, host, port, protocol, username, remote_root, tls_verify, cred_target_key)
VALUES (?, ?, ?, ?, ?, ?, ?, ?)`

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
		cred_target_key = excluded.cred_target_key`, c)
}

func (db *DB) writeConnection(query string, c *Connection) error {
	return db.Conn.QueryRow(query+` RETURNING id, created_at`,
		c.Name, c.Host, c.Port, string(c.Protocol), c.Username, c.RemoteRoot, c.TLSVerify, c.CredTargetKey,
	).Scan(&c.ID, &c.CreatedAt)
}

const connectionColumns = `id, name, host, port, protocol, username, remote_root, tls_verify, cred_target_key, created_at`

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

func scanConnection(row *sql.Row) (*Connection, error) {
	var c Connection
	var protocol string
	var tlsVerify int
	if err := row.Scan(&c.ID, &c.Name, &c.Host, &c.Port, &protocol, &c.Username, &c.RemoteRoot, &tlsVerify, &c.CredTargetKey, &c.CreatedAt); err != nil {
		return nil, err
	}
	c.Protocol = Protocol(protocol)
	c.TLSVerify = tlsVerify == 1
	return &c, nil
}

// UpdateConnection preserves the profile ID and its deployment history on rename.
func (db *DB) UpdateConnection(c *Connection) error {
	return db.Conn.QueryRow(`UPDATE connections SET name=?, host=?, port=?, protocol=?, username=?, remote_root=?, tls_verify=?, cred_target_key=? WHERE id=? RETURNING created_at`,
		c.Name, c.Host, c.Port, string(c.Protocol), c.Username, c.RemoteRoot, c.TLSVerify, c.CredTargetKey, c.ID).Scan(&c.CreatedAt)
}
