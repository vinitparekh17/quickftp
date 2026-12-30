package storage

import (
	"errors"
	"strings"
	"time"
)

// ProductionException allows one connection to break a rule for production.
type ProductionException struct {
	Rule      string
	Reason    string
	CreatedAt time.Time
}

const maxExceptionReason = 500

// AllowException records why a rule may be broken on the connection's server.
func (db *DB) AllowException(connectionID int64, rule, reason string) error {
	reason = strings.Join(strings.Fields(reason), " ")
	if reason == "" {
		return errors.New("enter the reason for the exception")
	}
	if len([]rune(reason)) > maxExceptionReason {
		return errors.New("the reason is too long")
	}
	res, err := db.Conn.Exec(`INSERT INTO production_exceptions(connection_id, rule, host, port, reason)
		SELECT id, ?, lower(trim(host)), port, ? FROM connections WHERE id=?
		ON CONFLICT(connection_id, rule) DO UPDATE SET host=excluded.host, port=excluded.port, reason=excluded.reason, created_at=CURRENT_TIMESTAMP`, rule, reason, connectionID)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil || n != 1 {
		return errors.New("this connection no longer exists")
	}
	return nil
}

func (db *DB) RemoveException(connectionID int64, rule string) error {
	_, err := db.Conn.Exec(`DELETE FROM production_exceptions WHERE connection_id=? AND rule=?`, connectionID, rule)
	return err
}

// Exceptions returns the exceptions for the server the connection points to now.
// One recorded for an earlier server of this connection does not count.
func (db *DB) Exceptions(connectionID int64) (map[string]ProductionException, error) {
	rows, err := db.Conn.Query(`SELECT e.rule, e.reason, e.created_at FROM production_exceptions e
		JOIN connections c ON c.id=e.connection_id AND lower(trim(c.host))=e.host AND c.port=e.port WHERE e.connection_id=?`, connectionID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]ProductionException{}
	for rows.Next() {
		var e ProductionException
		if err := rows.Scan(&e.Rule, &e.Reason, &e.CreatedAt); err != nil {
			return nil, err
		}
		out[e.Rule] = e
	}
	return out, rows.Err()
}
