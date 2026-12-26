package main

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"quickftp/internal/deploy"
	"quickftp/internal/storage"
)

func appWithRun(t *testing.T, wroteToServer bool) (*App, int64) {
	t.Helper()
	db, err := storage.OpenDB(filepath.Join(t.TempDir(), "app.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := db.UpsertProject(&storage.Project{Name: "p", Type: "angular", LocalPath: ".", BuildCommand: "x", OutputRelPath: "dist"}); err != nil {
		t.Fatal(err)
	}
	// A name that is not in the frontend's sample data.
	c := &storage.Connection{Name: "Acme live", Host: "ftp.acme.test", Port: 21, Protocol: storage.ProtocolFTP, Username: "u", RemoteRoot: "/site", CredTargetKey: "k"}
	if err := db.CreateConnection(c); err != nil {
		t.Fatal(err)
	}
	id, err := db.StartDeployment(1, c.ID, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if wroteToServer {
		if err := db.MarkRemoteWrite(id); err != nil {
			t.Fatal(err)
		}
	}
	return &App{ctx: context.Background(), db: db, service: &deploy.Service{DB: db}}, id
}

func pending(t *testing.T, a *App) []DeploymentDTO {
	t.Helper()
	runs, err := a.GetPendingDeployments()
	if err != nil {
		t.Fatal(err)
	}
	return runs
}

func TestCrashedRunOffersRollback(t *testing.T) {
	a, id := appWithRun(t, true)
	runs := pending(t, a)
	if len(runs) != 1 || !runs[0].CanRollBack || !runs[0].TargetRecorded || runs[0].ConnectionHost != "ftp.acme.test" {
		t.Fatalf("crashed run cannot be recovered: %+v", runs)
	}

	// A run in progress is not a crashed one.
	a.activeRun.Store(id)
	if runs := pending(t, a); len(runs) != 0 {
		t.Fatalf("active run listed as interrupted: %+v", runs)
	}
	a.activeRun.Store(0)

	// Closing the warning keeps rollback available from the history.
	if err := a.CloseInterruptedDeployment(id); err != nil {
		t.Fatal(err)
	}
	run, err := a.GetDeployment(id)
	if err != nil || run.Status != "failed" || !run.CanRollBack || !strings.Contains(run.ErrorMessage, "mix of old and new") {
		t.Fatalf("closed run lost its rollback: %+v, %v", run, err)
	}
}

func TestCrashDuringBuildCanBeCleared(t *testing.T) {
	a, id := appWithRun(t, false)
	runs := pending(t, a)
	if len(runs) != 1 || runs[0].CanRollBack || runs[0].ChangedServer || runs[0].RollbackBlocked == "" {
		t.Fatalf("unexpected recovery offer: %+v", runs)
	}
	a.deployCancel = func() {}
	if err := a.CloseInterruptedDeployment(id); err == nil {
		t.Fatal("closed a run while another operation was active")
	}
	a.deployCancel = nil
	if err := a.CloseInterruptedDeployment(id); err != nil {
		t.Fatal(err)
	}
	if runs := pending(t, a); len(runs) != 0 {
		t.Fatalf("warning cannot be cleared: %+v", runs)
	}
}

func TestFailedRunOffersRollbackWhileWorkerWindsDown(t *testing.T) {
	a, id := appWithRun(t, true)
	if err := a.db.FinishDeployment(id, "failed", "lost connection"); err != nil {
		t.Fatal(err)
	}
	a.activeRun.Store(id)
	run, err := a.GetDeployment(id)
	if err != nil || !run.CanRollBack {
		t.Fatalf("rollback hidden: %+v, %v", run, err)
	}
}

func TestCloseWarning(t *testing.T) {
	a := &App{}
	if got := a.closeWarning(); got != "" {
		t.Fatalf("idle app warns: %q", got)
	}
	a.deployCancel = func() {}
	if got := a.closeWarning(); !strings.Contains(got, "deployment or rollback is running") {
		t.Fatalf("no warning during a deployment: %q", got)
	}
}

func TestRolledBackRunIsNotShownAsCancelled(t *testing.T) {
	a, id := appWithRun(t, true)
	if err := a.db.FinishDeployment(id, "failed", context.Canceled.Error()); err != nil {
		t.Fatal(err)
	}
	if run, err := a.GetDeployment(id); err != nil || !run.Cancelled {
		t.Fatalf("cancelled run not marked: %+v, %v", run, err)
	}
	attempt, err := a.db.StartRollback(id)
	if err != nil {
		t.Fatal(err)
	}
	if err := a.db.FinishRollback(attempt, nil); err != nil {
		t.Fatal(err)
	}
	run, err := a.GetDeployment(id)
	if err != nil || run.Cancelled || run.Status != "rolled_back" || run.ErrorMessage == "" {
		t.Fatalf("unexpected state after rollback: %+v, %v", run, err)
	}
}
