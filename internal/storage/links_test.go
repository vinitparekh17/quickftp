package storage

import (
	"slices"
	"testing"
)

func TestProjectConnectionLinks(t *testing.T) {
	db := openSeeded(t)
	linked := func(want ...int64) {
		t.Helper()
		projects, err := db.ListProjects()
		if err != nil || !slices.Equal(projects[0].ConnectionIDs, want) {
			t.Fatalf("links = %+v, want %v: %v", projects, want, err)
		}
	}
	linked()
	for _, id := range []int64{3, 1, 1} { // Linking twice changes nothing.
		if err := db.LinkConnection(1, id, true); err != nil {
			t.Fatal(err)
		}
	}
	linked(1, 3)
	if err := db.LinkConnection(1, 99, true); err == nil {
		t.Fatal("linked a connection that does not exist")
	}
	if err := db.LinkConnection(1, 1, false); err != nil {
		t.Fatal(err)
	}
	linked(3)
	if _, err := db.StartDeployment(1, 2, "/b"); err != nil {
		t.Fatal(err)
	}
	linked(2, 3)
	// A link never keeps a connection from being deleted; a deployment does.
	if err := db.DeleteConnection(3); err != nil {
		t.Fatal(err)
	}
	linked(2)
	if err := db.DeleteConnection(2); err == nil {
		t.Fatal("deleted a connection with deployments")
	}
}
