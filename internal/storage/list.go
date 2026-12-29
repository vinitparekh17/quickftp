package storage

import (
	"fmt"
	"strings"
)

// ListConnections returns all saved connection profiles ordered by name.
func (db *DB) ListConnections() ([]Connection, error) {
	rows, err := db.Conn.Query(`SELECT ` + connectionColumns + ` FROM connections ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Connection
	for rows.Next() {
		c, err := scanConnection(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *c)
	}
	return out, rows.Err()
}

// DeleteConnection removes a connection profile by id.
func (db *DB) DeleteConnection(id int64) error {
	res, err := db.Conn.Exec(`DELETE FROM connections WHERE id = ?`, id)
	if err != nil {
		return keptForHistory("connection", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return fmt.Errorf("connection %d not found", id)
	}
	return nil
}

// ListProjects returns all saved project profiles ordered by name.
func (db *DB) ListProjects() ([]Project, error) {
	rows, err := db.Conn.Query(`SELECT id, name, project_type, local_path, build_cmd, output_rel_path, artifact_rules_json FROM projects ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Project
	for rows.Next() {
		var p Project
		if err := rows.Scan(&p.ID, &p.Name, &p.Type, &p.LocalPath, &p.BuildCommand, &p.OutputRelPath, &p.ArtifactRulesJSON); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, db.addLinks(out)
}

func (db *DB) addLinks(projects []Project) error {
	rows, err := db.Conn.Query(`SELECT project_id, connection_id FROM project_connections`)
	if err != nil {
		return err
	}
	defer rows.Close()
	links := map[int64][]int64{}
	for rows.Next() {
		var project, connection int64
		if err := rows.Scan(&project, &connection); err != nil {
			return err
		}
		links[project] = append(links[project], connection)
	}
	for i := range projects {
		projects[i].ConnectionIDs = links[projects[i].ID]
	}
	return rows.Err()
}

// DeleteProject removes a project profile by id.
func (db *DB) DeleteProject(id int64) error {
	res, err := db.Conn.Exec(`DELETE FROM projects WHERE id = ?`, id)
	if err != nil {
		return keptForHistory("project", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return fmt.Errorf("project %d not found", id)
	}
	return nil
}

// ListDeployments returns all deployments regardless of status, newest first, up to limit rows.
func (db *DB) ListDeployments(limit int, projectIDs ...int64) ([]Deployment, error) {
	query := `SELECT ` + deploymentColumns + ` FROM deployments d`
	args := []any{}
	if len(projectIDs) > 0 {
		query += ` WHERE d.project_id=?`
		args = append(args, projectIDs[0])
	}
	query += ` ORDER BY d.id DESC LIMIT ?`
	args = append(args, limit)
	return scanDeployments(db.Conn.Query(query, args...))
}

// keptForHistory explains why a profile with deployments cannot be deleted.
func keptForHistory(kind string, err error) error {
	if strings.Contains(err.Error(), "FOREIGN KEY constraint failed") {
		return fmt.Errorf("this %s has deployment history, which is needed for rollback, so it is kept", kind)
	}
	return err
}
