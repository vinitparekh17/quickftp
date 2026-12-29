package storage

import (
	"database/sql"
	"errors"
	"fmt"
)

type Project struct {
	ID                int64
	Name              string
	Type              string
	LocalPath         string
	BuildCommand      string
	OutputRelPath     string
	ArtifactRulesJSON string
	// ConnectionIDs are the linked connections. Only ListProjects fills them, and
	// only LinkConnection changes them.
	ConnectionIDs []int64
}

// LinkConnection adds or removes a connection a project is published to.
func (db *DB) LinkConnection(projectID, connectionID int64, linked bool) error {
	query := `INSERT INTO project_connections(project_id, connection_id) VALUES(?, ?) ON CONFLICT DO NOTHING`
	if !linked {
		query = `DELETE FROM project_connections WHERE project_id=? AND connection_id=?`
	}
	if _, err := db.Conn.Exec(query, projectID, connectionID); err != nil {
		return fmt.Errorf("the project or the connection no longer exists: %w", err)
	}
	return nil
}

// SaveProject creates the project, or updates it if it has an ID. Names are
// unique; a name that is taken is refused instead of replacing the other project.
func (db *DB) SaveProject(p *Project) error {
	if p.ArtifactRulesJSON == "" {
		p.ArtifactRulesJSON = "{}"
	}
	var other int64
	err := db.Conn.QueryRow(`SELECT id FROM projects WHERE name=? AND id<>?`, p.Name, p.ID).Scan(&other)
	if err == nil {
		return fmt.Errorf("a project named %q already exists", p.Name)
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if p.ID == 0 {
		return db.Conn.QueryRow(`INSERT INTO projects(name, project_type, local_path, build_cmd, output_rel_path, artifact_rules_json) VALUES(?, ?, ?, ?, ?, ?) RETURNING id`,
			p.Name, p.Type, p.LocalPath, p.BuildCommand, p.OutputRelPath, p.ArtifactRulesJSON).Scan(&p.ID)
	}
	err = db.Conn.QueryRow(`UPDATE projects SET name=?, project_type=?, local_path=?, build_cmd=?, output_rel_path=?, artifact_rules_json=? WHERE id=? RETURNING id`,
		p.Name, p.Type, p.LocalPath, p.BuildCommand, p.OutputRelPath, p.ArtifactRulesJSON, p.ID).Scan(&p.ID)
	if errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("project %d no longer exists", p.ID)
	}
	return err
}

func (db *DB) GetProjectByName(name string) (*Project, error) {
	var p Project
	err := db.Conn.QueryRow(`SELECT id,name,project_type,local_path,build_cmd,output_rel_path,artifact_rules_json FROM projects WHERE name=?`, name).Scan(&p.ID, &p.Name, &p.Type, &p.LocalPath, &p.BuildCommand, &p.OutputRelPath, &p.ArtifactRulesJSON)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("project %q not found", name)
	}
	if err != nil {
		return nil, err
	}
	return &p, nil
}
