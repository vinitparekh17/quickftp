package deploy

import (
	"context"
	"path/filepath"
	"quickftp/internal/storage"
	"testing"
)

type testCredentials struct{}

func (testCredentials) GetPassword(string) (string, error)        { return "test", nil }
func (testCredentials) SavePassword(string, string, string) error { return nil }
func (testCredentials) DeletePassword(string) error               { return nil }
func TestBuildFailureIsRecordedAsRun(t *testing.T) {
	db, err := storage.OpenDB(filepath.Join(t.TempDir(), "service.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	project := &storage.Project{Name: "p", Type: "angular", LocalPath: t.TempDir(), BuildCommand: "echo build-diagnostic && exit 1", OutputRelPath: "dist"}
	if err := db.SaveProject(project); err != nil {
		t.Fatal(err)
	}
	connection := &storage.Connection{Name: "c", Host: "unused.invalid", Port: 21, Protocol: storage.ProtocolFTP, Username: "test", RemoteRoot: "/", CredTargetKey: "test"}
	if err := db.UpsertConnection(connection); err != nil {
		t.Fatal(err)
	}
	var started int64
	var lines []string
	service := Service{DB: db, Credentials: testCredentials{}, BackupRoot: t.TempDir(), DeploymentStarted: func(id int64) { started = id }}
	service.BuildLog = func(_, line string) {
		if started != 0 {
			t.Error("a run was recorded before the build had failed")
		}
		lines = append(lines, line)
	}
	review, id, err := service.Prepare(context.Background(), "p", "c")
	if err == nil || review != nil || id == 0 || id != started {
		t.Fatalf("build failure missing run identity: %d, %d, %v", id, started, err)
	}
	record, err := db.GetDeployment(id)
	if err != nil || record.ProjectID != project.ID || record.Status != "failed" || record.CurrentPhase != "build" || record.BackupDir != "" || record.FirstRemoteWriteAt.Valid {
		t.Fatalf("invalid failed build record: %+v, %v", record, err)
	}
	if len(lines) == 0 {
		t.Fatal("build output was lost")
	}
}
