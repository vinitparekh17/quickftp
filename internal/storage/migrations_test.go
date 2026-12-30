package storage

import (
	"database/sql"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func seed(t *testing.T, db *sql.DB) {
	t.Helper()
	for _, q := range []string{
		`INSERT INTO projects(name,project_type,local_path,build_cmd,output_rel_path) VALUES('p','angular','.','','dist')`,
		`INSERT INTO connections(name,host,port,protocol,username,remote_root,cred_target_key) VALUES('live','ftp.one',21,'ftp','u','/site','k1')`,
		`INSERT INTO connections(name,host,port,protocol,username,remote_root,cred_target_key) VALUES('other','FTP.ONE',21,'ftps_explicit','u2','/site/app','k2')`,
		`INSERT INTO connections(name,host,port,protocol,username,remote_root,cred_target_key) VALUES('far','ftp.two',21,'ftp','u','/site','k3')`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
}

func openSeeded(t *testing.T) *DB {
	t.Helper()
	db, err := OpenDB(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	seed(t, db.Conn)
	return db
}

func TestUpgradeKeepsDataFromBeforeVersioning(t *testing.T) {
	file := filepath.Join(t.TempDir(), "old.db")
	old, err := sql.Open("sqlite", "file:"+file)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := old.Exec(migrations[0]); err != nil {
		t.Fatal(err)
	}
	seed(t, old)
	for _, q := range []string{
		`INSERT INTO deployments(project_id,connection_id,status,current_phase,backup_dir,error_message) VALUES(1,1,'failed','build','','build failed')`,
		`INSERT INTO deployments(project_id,connection_id,status,current_phase,backup_dir,error_message) VALUES(1,1,'failed','upload','/b/2','lost connection')`,
		`INSERT INTO deployment_files(deployment_id,relative_path,stage,status) VALUES(2,'a.js','backup','verified'),(2,'a.js','upload','pending')`,
		`INSERT INTO deployment_logs(deployment_id,stream,line) VALUES(2,'stdout','hello')`,
	} {
		if _, err := old.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	if err := old.Close(); err != nil {
		t.Fatal(err)
	}

	for range 2 { // The second open must not repeat a step.
		db, err := OpenDB(file)
		if err != nil {
			t.Fatal(err)
		}
		runs, err := db.ListDeployments(10)
		if err != nil || len(runs) != 2 {
			t.Fatalf("runs lost: %+v, %v", runs, err)
		}
		uploaded, built := runs[0], runs[1]
		if uploaded.ErrorMessage.String != "lost connection" || uploaded.BackupDir != "/b/2" || !uploaded.FirstRemoteWriteAt.Valid {
			t.Fatalf("run with uploads misread: %+v", uploaded)
		}
		if built.FirstRemoteWriteAt.Valid {
			t.Fatal("a failed build was marked as having changed the server")
		}
		if uploaded.Target != nil || uploaded.DeleteExtra.Valid {
			t.Fatal("an older run claims to know its server or options")
		}
		files, err := db.GetDeploymentFiles(2, "")
		logs, logErr := db.DeploymentLogs(2, 0, 10)
		conns, connErr := db.ListConnections()
		if err != nil || logErr != nil || connErr != nil || len(files) != 2 || logs.Total != 1 || len(conns) != 3 {
			t.Fatalf("related data lost: %d files, %d logs, %d connections (%v %v %v)", len(files), logs.Total, len(conns), err, logErr, connErr)
		}
		projects, err := db.ListProjects()
		if err != nil || !slices.Equal(projects[0].ConnectionIDs, []int64{1}) {
			t.Fatalf("the project is not linked to the connection it was deployed to: %+v, %v", projects, err)
		}
		if err := db.Close(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestOpenRefusesDatabaseFromNewerVersion(t *testing.T) {
	file := filepath.Join(t.TempDir(), "new.db")
	db, err := OpenDB(file)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Conn.Exec(fmt.Sprintf(`PRAGMA user_version = %d`, len(migrations)+1)); err != nil {
		t.Fatal(err)
	}
	_ = db.Close()
	if db, err = OpenDB(file); err == nil {
		_ = db.Close()
		t.Fatal("opened a database it does not understand")
	} else if !strings.Contains(err.Error(), "newer QuickFTP") {
		t.Fatal(err)
	}
}

func TestRunKeepsItsTargetWhenConnectionIsEdited(t *testing.T) {
	db := openSeeded(t)
	id, err := db.StartDeployment(1, 1, "")
	if err != nil {
		t.Fatal(err)
	}
	c, err := db.GetConnection(1)
	if err != nil {
		t.Fatal(err)
	}
	before := c.Target()
	c.Host, c.RemoteRoot = "ftp.elsewhere", "/new"
	if err := db.UpdateConnection(c); err != nil {
		t.Fatal(err)
	}
	run, err := db.GetDeployment(id)
	if err != nil || run.Target == nil || *run.Target != before || run.ProjectName != "p" {
		t.Fatalf("target changed with the profile: %+v, %v", run, err)
	}
	if run.Target.SamePlace(c.Target()) {
		t.Fatal("different servers reported as the same place")
	}
	if _, err := db.StartDeployment(1, 99, ""); err == nil {
		t.Fatal("started a run for a connection that does not exist")
	}
}

func TestBlockingRun(t *testing.T) {
	for _, tc := range []struct {
		name       string
		connection int64
		wrote      bool
		status     string
		legacy     bool
		blocks     bool
	}{
		{"later failed build", 1, false, "failed", false, false},
		{"later run on the same server", 1, true, "completed", false, true},
		{"later run that was rolled back", 1, true, "rolled_back", false, false},
		{"another connection to a folder inside", 2, true, "completed", false, true},
		{"another server", 3, true, "completed", false, false},
		{"older record on the same connection", 1, true, "completed", true, true},
		{"older record on another server", 3, true, "completed", true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db := openSeeded(t)
			first, err := db.StartDeployment(1, 1, "/b")
			if err != nil {
				t.Fatal(err)
			}
			later, err := db.StartDeployment(1, tc.connection, "")
			if err != nil {
				t.Fatal(err)
			}
			if tc.wrote {
				if err := db.MarkRemoteWrite(later); err != nil {
					t.Fatal(err)
				}
			}
			if err := db.FinishDeployment(later, tc.status, ""); err != nil {
				t.Fatal(err)
			}
			if tc.legacy {
				if _, err := db.Conn.Exec(`UPDATE deployments SET host=NULL WHERE id=?`, later); err != nil {
					t.Fatal(err)
				}
			}
			run, err := db.GetDeployment(first)
			if err != nil {
				t.Fatal(err)
			}
			got, err := db.BlockingRun(run)
			if err != nil || (got == later) != tc.blocks {
				t.Fatalf("blocking run = %d, want blocked %v: %v", got, tc.blocks, err)
			}
		})
	}
}

func TestInterruptedRollbackAndRunCanBeSettled(t *testing.T) {
	db := openSeeded(t)
	id, err := db.StartDeployment(1, 1, "/b")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.StartRollback(id); err != nil {
		t.Fatal(err)
	}
	if err := db.FailInterruptedRollbacks(); err != nil {
		t.Fatal(err)
	}
	last, err := db.LastRollback(id)
	if err != nil || last.Status != "failed" || last.ErrorMessage == "" {
		t.Fatalf("interrupted rollback still looks active: %+v, %v", last, err)
	}
	if err := db.FinishRollback(last.ID, errors.New("refused")); err != nil {
		t.Fatal(err)
	}
	if err := db.CloseInterrupted(id, "closed"); err != nil {
		t.Fatal(err)
	}
	if pending, err := db.PendingDeployments(); err != nil || len(pending) != 0 {
		t.Fatalf("closed run is still pending: %+v, %v", pending, err)
	}
	if err := db.CloseInterrupted(id, "again"); err == nil {
		t.Fatal("closed a run that was already settled")
	}
}
