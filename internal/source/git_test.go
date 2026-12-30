package source

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func run(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=t", "-c", "user.email=t@example.invalid", "-c", "commit.gpgsign=false"}, args...)...)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func write(t *testing.T, name, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(name), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(name, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
}

func TestRead(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	ctx, repo := context.Background(), t.TempDir()
	app := filepath.Join(repo, "app")
	write(t, filepath.Join(app, "main.ts"), "1")
	write(t, filepath.Join(repo, "shared", "lib.ts"), "1")
	if _, err := Read(ctx, app, "dist", false); !errors.Is(err, ErrNoCommit) {
		t.Fatalf("folder without a repository: %v", err)
	}
	run(t, repo, "init", "-q", "-b", "main")
	if _, err := Read(ctx, app, "dist", false); !errors.Is(err, ErrNoCommit) {
		t.Fatalf("repository without a commit: %v", err)
	}
	run(t, repo, "add", ".")
	run(t, repo, "commit", "-qm", "First version")

	dirty := func(want, trackedOnly bool, why string) Commit {
		t.Helper()
		c, err := Read(ctx, app, "dist", trackedOnly)
		if err != nil {
			t.Fatal(err)
		}
		if c.Dirty != want || len(c.Hash) != 40 || c.Branch != "main" || c.Subject != "First version" {
			t.Fatalf("%s: %+v", why, c)
		}
		return c
	}
	first := dirty(false, false, "clean")
	write(t, filepath.Join(app, "dist", "main.js"), "built")
	dirty(false, false, "build output does not count")
	write(t, filepath.Join(app, "new.ts"), "1")
	dirty(true, false, "a new source file counts")
	dirty(false, true, "after the build a new file may be its product")
	if err := os.Remove(filepath.Join(app, "new.ts")); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(repo, "shared", "lib.ts"), "2")
	changed := dirty(true, true, "a change elsewhere in the repository counts")

	if c, err := Around(first, changed); err != nil || !c.Dirty {
		t.Fatalf("a change during the build was missed: %+v, %v", c, err)
	}
	run(t, repo, "commit", "-qam", "Second")
	run(t, repo, "checkout", "-q", "--detach")
	second, err := Read(ctx, app, "dist", false)
	if err != nil || second.Branch != "" || second.Subject != "Second" {
		t.Fatalf("detached: %+v, %v", second, err)
	}
	if _, err := Around(first, second); err == nil {
		t.Fatal("another commit during the build was accepted")
	}
}
