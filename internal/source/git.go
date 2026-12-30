// Package source reads which git commit a build comes from.
package source

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// ErrNoCommit means that the folder is not in a git repository with a commit.
var ErrNoCommit = errors.New("the project folder is not in a git repository with a commit")

const readTimeout = 20 * time.Second

// Commit describes the source of a build.
type Commit struct {
	Hash, Branch, Subject string
	// Dirty means that the source also had changes that are not in the commit.
	Dirty bool
}

// Read returns the commit checked out in dir. Files below output are ignored,
// because the build writes them. With trackedOnly, new files do not count as a
// change: after a build they may be its products.
func Read(ctx context.Context, dir, output string, trackedOnly bool) (Commit, error) {
	ctx, cancel := context.WithTimeout(ctx, readTimeout)
	defer cancel()
	var c Commit
	head, err := git(ctx, dir, "log", "-1", "--no-show-signature", "--format=%H%n%s", "HEAD")
	if err != nil {
		if ctx.Err() != nil {
			return c, ctx.Err()
		}
		// git explains a repository of another owner; everything else means none.
		if strings.Contains(err.Error(), "dubious ownership") {
			return c, errors.New("git refuses to read this repository, because the folder belongs to another user")
		}
		return c, ErrNoCommit
	}
	c.Hash, c.Subject, _ = strings.Cut(head, "\n")
	if subject := []rune(c.Subject); len(subject) > 200 {
		c.Subject = string(subject[:200])
	}
	// Empty when no branch is checked out.
	c.Branch, _ = git(ctx, dir, "symbolic-ref", "--short", "-q", "HEAD")

	args := []string{"status", "--porcelain", "--untracked-files=normal"}
	if trackedOnly {
		args[2] = "--untracked-files=no"
	}
	args = append(args, "--", ":/")
	if inside := filepath.ToSlash(filepath.Clean(output)); output != "" && inside != "." && filepath.IsLocal(output) {
		args = append(args, ":(exclude,literal)"+inside)
	}
	changes, err := git(ctx, dir, args...)
	if err != nil {
		return Commit{}, fmt.Errorf("read uncommitted changes: %w", err)
	}
	c.Dirty = changes != ""
	return c, nil
}

// Around combines what was read before and after a build. A commit that changed
// in between says nothing certain about the build.
func Around(before, after Commit) (Commit, error) {
	if before.Hash != after.Hash {
		return Commit{}, errors.New("another commit was checked out during the build")
	}
	before.Dirty = before.Dirty || after.Dirty
	return before, nil
}

func git(ctx context.Context, dir string, args ...string) (string, error) {
	// Without fsmonitor, git starts no other program that a repository configures.
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", dir, "-c", "core.fsmonitor=false"}, args...)...)
	cmd.Env = append(os.Environ(), "GIT_OPTIONAL_LOCKS=0", "LC_ALL=C")
	cmd.WaitDelay = time.Second
	hideWindow(cmd)
	var out, problem bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &problem
	if err := cmd.Run(); err != nil {
		if text := strings.TrimSpace(problem.String()); text != "" {
			return "", errors.New(text)
		}
		return "", err
	}
	return strings.TrimSpace(out.String()), nil
}
