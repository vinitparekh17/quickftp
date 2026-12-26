package deploy

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"quickftp/internal/storage"
)

func failedRun(t *testing.T) (*Service, *storage.Connection, int64) {
	t.Helper()
	db, err := storage.OpenDB(filepath.Join(t.TempDir(), "service.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := db.UpsertProject(&storage.Project{Name: "p", Type: "angular", LocalPath: t.TempDir(), BuildCommand: "exit 1", OutputRelPath: "dist"}); err != nil {
		t.Fatal(err)
	}
	// Port 1 refuses connections at once, so reaching the network shows up as an error.
	c := &storage.Connection{Name: "live", Host: "127.0.0.1", Port: 1, Protocol: storage.ProtocolFTP, Username: "u", RemoteRoot: "/site", CredTargetKey: "k"}
	if err := db.CreateConnection(c); err != nil {
		t.Fatal(err)
	}
	id, err := db.StartDeployment(1, c.ID, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := db.MarkRemoteWrite(id); err != nil {
		t.Fatal(err)
	}
	if err := db.FinishDeployment(id, "failed", "lost connection"); err != nil {
		t.Fatal(err)
	}
	return &Service{DB: db, Credentials: testCredentials{}, BackupRoot: t.TempDir()}, c, id
}

func plan(t *testing.T, s *Service, id int64) (*RollbackPlan, error) {
	t.Helper()
	d, err := s.DB.GetDeployment(id)
	if err != nil {
		t.Fatal(err)
	}
	return s.PlanRollback(d)
}

func TestRollbackRefusesConnectionThatPointsElsewhere(t *testing.T) {
	for name, edit := range map[string]func(*storage.Connection){
		"host": func(c *storage.Connection) { c.Host = "other.example" },
		"port": func(c *storage.Connection) { c.Port = 2 },
		"root": func(c *storage.Connection) { c.RemoteRoot = "/other" },
		"user": func(c *storage.Connection) { c.Username = "someone" },
	} {
		t.Run(name, func(t *testing.T) {
			s, c, id := failedRun(t)
			edit(c)
			if err := s.DB.UpdateConnection(c); err != nil {
				t.Fatal(err)
			}
			err := s.Rollback(context.Background(), id, c.Host)
			if err == nil || !strings.Contains(err.Error(), "now points to") {
				t.Fatalf("rollback was not refused: %v", err)
			}
			if attempt, _ := s.DB.LastRollback(id); attempt != nil {
				t.Fatal("rollback was started")
			}
		})
	}
	t.Run("renaming or encrypting is not a different server", func(t *testing.T) {
		s, c, id := failedRun(t)
		c.Name, c.Protocol, c.RemoteRoot = "renamed", storage.ProtocolFTPSExplicit, "/site/"
		if err := s.DB.UpdateConnection(c); err != nil {
			t.Fatal(err)
		}
		if _, err := plan(t, s, id); err != nil {
			t.Fatal(err)
		}
	})
}

func TestLaterFailedBuildDoesNotBlockRollback(t *testing.T) {
	s, _, id := failedRun(t)
	later, err := s.DeployProject(context.Background(), "p", "live", Options{})
	if err == nil || later <= id {
		t.Fatalf("expected a later failed build: %d, %v", later, err)
	}
	if _, err := plan(t, s, id); err != nil {
		t.Fatalf("a build that never reached the server blocks rollback: %v", err)
	}
	if _, err := plan(t, s, later); err == nil || !strings.Contains(err.Error(), "changed nothing") {
		t.Fatalf("a failed build offers a rollback: %v", err)
	}
}

func TestRunWithoutRecordedServerNeedsConfirmation(t *testing.T) {
	s, _, id := failedRun(t)
	if _, err := s.DB.Conn.Exec(`UPDATE deployments SET host=NULL WHERE id=?`, id); err != nil {
		t.Fatal(err)
	}
	p, err := plan(t, s, id)
	if err != nil || !p.ConfirmsHost {
		t.Fatalf("no confirmation requested: %+v, %v", p, err)
	}
	for _, host := range []string{"", "other.example"} {
		if err := s.Rollback(context.Background(), id, host); err == nil || !strings.Contains(err.Error(), "confirm") {
			t.Fatalf("host %q was accepted: %v", host, err)
		}
	}
	// With no journaled files there is nothing to transfer, so agreeing succeeds.
	if err := s.Rollback(context.Background(), id, "127.0.0.1"); err != nil {
		t.Fatal(err)
	}
}
