package transfer

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sort"
	"strings"
)

// Change says what a deployment does with a file.
type Change string

const (
	ChangeNew      Change = "new"
	ChangeReplaced Change = "replaced"
	// ChangeExtra is a server file that is not in the build. It is deleted if the
	// user asks for that and nothing protects it.
	ChangeExtra Change = "extra"
)

// Protection says why an extra server file is never deleted.
type Protection string

const (
	ProtectedByRule Protection = "keep"     // a rule of the project keeps it
	NeverPublished  Protection = "excluded" // the project never publishes it
	// SameNameInBuild differs from a build file only in upper and lower case. On a
	// Windows server both are one file, so deleting it would delete the new one.
	SameNameInBuild Protection = "same_name"
)

type PlannedFile struct {
	Path     string
	Change   Change
	Size     int64 // in the build; 0 for extra files
	OnServer *RemoteFile
	// Protected is only set for extra files.
	Protected Protection
}

// Review is what a deployment will do, worked out without changing anything.
// Deploy does exactly this or stops.
type Review struct {
	Files  []PlannedFile // sorted by path
	files  []prepared
	remote []RemoteFile
}

// Deletable tells whether the file is deleted if the user asks to delete extra files.
func (f PlannedFile) Deletable() bool { return f.Change == ChangeExtra && f.Protected == "" }

// Counts returns how many files the deployment adds, replaces, deletes and keeps.
func (r *Review) Counts(deleteExtra bool) (added, replaced, deleted, kept int) {
	for _, f := range r.Files {
		switch {
		case f.Change == ChangeNew:
			added++
		case f.Change == ChangeReplaced:
			replaced++
		case deleteExtra && f.Deletable():
			deleted++
		default:
			kept++
		}
	}
	return
}

// Prepare reads the build and the server. It never writes to the server.
func (e *Engine) Prepare(ctx context.Context, artifacts []Artifact) (*Review, error) {
	if e.Client == nil {
		return nil, errors.New("deployment engine requires a transfer client")
	}
	if len(artifacts) == 0 {
		return nil, errors.New("no deployment artifacts selected")
	}
	e.phase("planning")
	files := make([]prepared, len(artifacts))
	seen := make(map[string]bool, len(artifacts))
	for i, a := range artifacts {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		rel, err := safeRelative(a.RelativePath)
		if err != nil {
			return nil, err
		}
		if seen[rel] {
			return nil, fmt.Errorf("duplicate artifact path %q", rel)
		}
		seen[rel] = true
		digest, size, err := hashArtifact(a, rel)
		if err != nil {
			return nil, err
		}
		files[i] = prepared{Artifact: a, relative: rel, digest: digest, size: size}
	}
	e.phase("discover")
	return e.compare(ctx, files)
}

func hashArtifact(a Artifact, rel string) (string, int64, error) {
	// Use Lstat so symlinks are rejected rather than followed outside the project root.
	info, err := os.Lstat(a.LocalPath)
	if err != nil {
		return "", 0, fmt.Errorf("stat artifact %s: %w", rel, err)
	}
	if !info.Mode().IsRegular() {
		return "", 0, fmt.Errorf("artifact %s is not a regular file", rel)
	}
	return hashFile(a.LocalPath)
}

func (e *Engine) compare(ctx context.Context, files []prepared) (*Review, error) {
	listing, err := e.Client.List(ctx, e.RemoteRoot)
	if err != nil {
		return nil, fmt.Errorf("list remote root: %w", err)
	}
	r := &Review{files: files}
	build := make(map[string]int, len(files))
	folded := make(map[string]bool, len(files))
	for i, f := range files {
		build[f.relative] = i
		folded[strings.ToLower(f.relative)] = true
		r.Files = append(r.Files, PlannedFile{Path: f.relative, Change: ChangeNew, Size: f.size})
	}
	for _, rf := range listing {
		if rf.IsDir {
			continue
		}
		rel, err := remoteRelative(e.RemoteRoot, rf.Path)
		if err != nil {
			return nil, err
		}
		file := rf
		r.remote = append(r.remote, file)
		if i, ok := build[rel]; ok {
			r.Files[i].Change, r.Files[i].OnServer = ChangeReplaced, &file
			continue
		}
		extra := PlannedFile{Path: rel, Change: ChangeExtra, OnServer: &file}
		switch excluded, keep, err := e.rules(rel); {
		case err != nil:
			return nil, err
		case excluded:
			extra.Protected = NeverPublished
		case folded[strings.ToLower(rel)]:
			extra.Protected = SameNameInBuild
		case keep:
			extra.Protected = ProtectedByRule
		}
		r.Files = append(r.Files, extra)
	}
	sort.Slice(r.Files, func(i, j int) bool { return r.Files[i].Path < r.Files[j].Path })
	return r, nil
}

func (e *Engine) rules(rel string) (excluded, keep bool, err error) {
	if e.Excluded != nil {
		if excluded, err = e.Excluded(rel); err != nil {
			return
		}
	}
	if e.Keep != nil {
		keep, err = e.Keep(rel)
	}
	return
}

// Recheck reads the build files and the server again. It returns the current
// state and what is different from the review; nothing may be written if that
// list is not empty.
func (e *Engine) Recheck(ctx context.Context, r *Review) (*Review, []string, error) {
	e.phase("planning")
	for _, f := range r.files {
		if err := ctx.Err(); err != nil {
			return nil, nil, err
		}
		digest, size, err := hashArtifact(f.Artifact, f.relative)
		if err != nil {
			return nil, nil, fmt.Errorf("the build changed after the review, so prepare the deployment again: %w", err)
		}
		if digest != f.digest || size != f.size {
			return nil, nil, fmt.Errorf("the build changed after the review, so prepare the deployment again: %s is different", f.relative)
		}
	}
	e.phase("discover")
	now, err := e.compare(ctx, r.files)
	if err != nil {
		return nil, nil, err
	}
	return now, r.changes(now, e.DeleteExtra, true), nil
}

// changes lists what is different on the server now. Files that this deployment
// cannot touch because of a rule never count. Other files it keeps only count
// when they come or go, because a running site writes to its own files. Without
// everything, only the files that will be replaced or deleted count.
func (r *Review) changes(now *Review, deleteExtra, everything bool) []string {
	before := make(map[string]PlannedFile, len(r.Files))
	for _, f := range r.Files {
		before[f.Path] = f
	}
	touched := func(f PlannedFile) bool { return f.Change != ChangeExtra || deleteExtra && f.Deletable() }
	var out []string
	for _, f := range now.Files {
		old, known := before[f.Path]
		delete(before, f.Path)
		switch {
		case f.Protected != "":
		case !known:
			if everything {
				out = append(out, f.Path+" was added")
			}
		case old.OnServer == nil && f.OnServer != nil:
			out = append(out, f.Path+" was added")
		case old.OnServer != nil && f.OnServer == nil:
			out = append(out, f.Path+" was removed")
		case touched(f) && old.OnServer != nil && differs(*old.OnServer, *f.OnServer):
			out = append(out, f.Path+" was changed")
		}
	}
	for _, f := range before {
		if f.Protected == "" && (everything || touched(f)) {
			out = append(out, f.Path+" was removed")
		}
	}
	sort.Strings(out)
	return out
}

func differs(a, b RemoteFile) bool {
	return a.Size != b.Size || (a.Modified != nil && b.Modified != nil && !a.Modified.Equal(*b.Modified))
}

func summarize(changes []string) string {
	const shown = 5
	if len(changes) <= shown {
		return strings.Join(changes, ", ")
	}
	return fmt.Sprintf("%s and %d more", strings.Join(changes[:shown], ", "), len(changes)-shown)
}

// checkAfterBackup stops a run if a file it is about to replace or delete is no
// longer the one that was reviewed and backed up.
func (e *Engine) checkAfterBackup(ctx context.Context, r *Review, deleteExtra bool) error {
	now, err := e.compare(ctx, r.files)
	if err != nil {
		return fmt.Errorf("check the server before the first change: %w", err)
	}
	if changes := r.changes(now, deleteExtra, false); len(changes) > 0 {
		return fmt.Errorf("the server changed while the backup was made: %s. Nothing was changed by this run; review the deployment again", summarize(changes))
	}
	return nil
}

func (e *Engine) phase(name string) {
	if e.OnPhase != nil {
		e.OnPhase(name)
	}
}
