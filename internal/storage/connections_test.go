package storage

import (
	"errors"
	"path/filepath"
	"testing"
)

func openTestDB(t *testing.T) *DB {
	t.Helper()
	db, err := OpenDB(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

func TestLoginTestBelongsToTheTestedDetails(t *testing.T) {
	db := openTestDB(t)
	c := &Connection{Name: "live", Host: "a.example", Port: 21, Protocol: ProtocolFTP, Username: "u", RemoteRoot: "/", CredTargetKey: "k", Environment: "prod"}
	if err := db.CreateConnection(c); err != nil {
		t.Fatal(err)
	}
	unsaved := *c
	unsaved.Host = "b.example"
	if err := db.RecordCheck(&unsaved, nil); err != nil {
		t.Fatal(err)
	}
	if got, _ := db.GetConnection(c.ID); got.LastCheckAt.Valid {
		t.Fatal("a test of unsaved details was recorded for the saved connection")
	}
	if err := db.RecordCheck(c, errors.New("530 login incorrect")); err != nil {
		t.Fatal(err)
	}
	c.Name, c.Environment, c.RemoteRoot = "renamed", "test", "/site"
	if err := db.UpdateConnection(c); err != nil {
		t.Fatal(err)
	}
	got, err := db.GetConnection(c.ID)
	if err != nil || !got.LastCheckAt.Valid || got.LastCheckResult != "530 login incorrect" || got.Environment != "test" {
		t.Fatalf("renaming lost the test result: %+v, %v", got, err)
	}
	c.Host = "b.example"
	if err := db.UpdateConnection(c); err != nil {
		t.Fatal(err)
	}
	if got, _ := db.GetConnection(c.ID); got.LastCheckAt.Valid || got.LastCheckResult != "" {
		t.Fatalf("old test result kept for a new server: %+v", got)
	}
	c.Environment = "live"
	if err := db.UpdateConnection(c); err == nil {
		t.Fatal("unknown environment accepted")
	}
}

func TestSaveProjectNeverReplacesAnotherProject(t *testing.T) {
	db := openTestDB(t)
	one := &Project{Name: "one", Type: "angular", LocalPath: "/1", BuildCommand: "x", OutputRelPath: "dist"}
	two := &Project{Name: "two", Type: "angular", LocalPath: "/2", BuildCommand: "x", OutputRelPath: "dist"}
	for _, p := range []*Project{one, two} {
		if err := db.SaveProject(p); err != nil {
			t.Fatal(err)
		}
	}
	if err := db.SaveProject(&Project{Name: "one", Type: "dotnet", LocalPath: "/3", BuildCommand: "x", OutputRelPath: "auto"}); err == nil {
		t.Fatal("a new project replaced an existing one")
	}
	two.Name = "one"
	if err := db.SaveProject(two); err == nil {
		t.Fatal("renaming to a taken name was accepted")
	}
	two.Name = "renamed"
	if err := db.SaveProject(two); err != nil {
		t.Fatal(err)
	}
	all, err := db.ListProjects()
	if err != nil || len(all) != 2 {
		t.Fatalf("renaming changed the number of projects: %+v, %v", all, err)
	}
	if got, err := db.GetProjectByName("one"); err != nil || got.LocalPath != "/1" {
		t.Fatalf("project one was changed: %+v, %v", got, err)
	}
}
