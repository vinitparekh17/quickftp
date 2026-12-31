// Package transfer implements journaled, restart-aware FTP deployments.
package transfer

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"quickftp/internal/storage"
)

var ErrNotFound = errors.New("remote file not found")

type RemoteFile struct {
	Path      string     `json:"path"`
	Size      int64      `json:"size"`
	SizeKnown bool       `json:"sizeKnown"`
	IsDir     bool       `json:"isDir"`
	Modified  *time.Time `json:"modified,omitempty"`
}

// Client methods return errors when the server's outcome cannot be confirmed.
// The engine reconciles uncertain writes/deletes by inspecting remote state.
type Client interface {
	List(context.Context, string) ([]RemoteFile, error)
	Download(context.Context, string, io.Writer) error
	Upload(context.Context, string, io.Reader) error
	Rename(context.Context, string, string) error
	Delete(context.Context, string) error
}

type Artifact struct{ LocalPath, RelativePath string }

type BackupMode string

const (
	BackupEverything      BackupMode = "all"
	BackupWithoutExcluded BackupMode = "without_excluded"
	WithoutBackup         BackupMode = "none"
)

type Engine struct {
	DB                     *storage.DB
	StartedDeploymentID    int64
	Client                 Client
	RemoteRoot, BackupRoot string
	BackupMode             BackupMode
	// DeleteExtra removes server files that are not in the build, excluded or kept.
	// It is off unless the user asks for it, and never applies without a backup.
	DeleteExtra bool
	Excluded    func(relative string) (bool, error)
	// Keep protects server files from DeleteExtra. The build may still update them.
	Keep      func(relative string) (bool, error)
	OnPhase   func(string)
	OnStarted func(int64)
	OnLog     func(string, string)
	// A non-empty page opts into the ASP.NET Core on IIS offline-file lifecycle.
	IISOfflinePage   string
	IISShutdownDelay time.Duration
	Gate             *Gate
	ConnectionID     int64
	ConnectionName   string
	OnFileTransfer   func(deploymentID int64, connectionID int64, connectionName, remote, local string, total, bytes int64, status, detail string)
}

// Deploy carries out a review made by Prepare or Recheck. The caller has shown it
// to the user, except in tests.
func (e *Engine) Deploy(ctx context.Context, projectID, connectionID int64, review *Review) (deploymentID int64, retErr error) {
	if e.DB == nil || e.Client == nil {
		return 0, errors.New("deployment engine requires database and transfer client")
	}
	if review == nil || len(review.files) == 0 {
		return 0, errors.New("a deployment needs a review of its files")
	}
	switch e.BackupMode {
	case "", BackupEverything, BackupWithoutExcluded, WithoutBackup:
	default:
		return 0, fmt.Errorf("unknown backup mode %q", e.BackupMode)
	}
	skipBackup := e.BackupMode == WithoutBackup
	backupMode := e.BackupMode
	if backupMode == "" {
		backupMode = BackupEverything
	}
	deleteExtra := e.DeleteExtra && !skipBackup
	id := e.StartedDeploymentID
	if id == 0 {
		var err error
		id, err = e.DB.StartDeployment(projectID, connectionID, "")
		if err != nil {
			return 0, err
		}
	} else {
		existing, err := e.DB.GetDeployment(id)
		if err != nil {
			return id, err
		}
		if existing.Status != "running" || existing.ProjectID != projectID || existing.ConnectionID != connectionID {
			return id, errors.New("deployment record does not match this execution")
		}
	}
	var err error
	if e.OnStarted != nil {
		e.OnStarted(id)
	}
	backupDir := ""
	if !skipBackup {
		backupDir = filepath.Join(e.BackupRoot, fmt.Sprintf("deployment-%d", id))
		if err = os.MkdirAll(backupDir, 0700); err != nil {
			_ = e.DB.FinishDeployment(id, "failed", err.Error())
			return id, fmt.Errorf("create deployment backup directory: %w", err)
		}
	}
	if err = e.DB.SetDeploymentOptions(id, string(backupMode), deleteExtra); err == nil {
		err = e.DB.SetDeploymentBackupDir(id, backupDir)
	}
	if err != nil {
		_ = e.DB.FinishDeployment(id, "failed", err.Error())
		return id, err
	}
	markerPath := remoteJoin(e.RemoteRoot, "app_offline.htm")
	markerArmed := false
	defer func() {
		if markerArmed {
			cleanupCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			cleanupErr := e.once(cleanupCtx, func(ctx context.Context, e *Engine) error { return e.Client.Delete(ctx, markerPath) })
			if cleanupErr != nil && !errors.Is(cleanupErr, ErrNotFound) {
				if retErr == nil {
					retErr = fmt.Errorf("remove IIS offline marker: %w", cleanupErr)
				}
				_ = e.DB.FinishDeployment(id, "failed", retErr.Error())
			}
		}
	}()
	fail := func(phase string, cause error) (int64, error) {
		e.setPhase(id, phase)
		// Keep cancelled runs in the recoverable failed state so rollback remains available.
		_ = e.DB.FinishDeployment(id, "failed", cause.Error())
		return id, cause
	}

	files := review.files
	seen := make(map[string]bool, len(files))
	for _, f := range files {
		seen[f.relative] = true
	}
	planned := make(map[string]PlannedFile, len(review.Files))
	for _, f := range review.Files {
		planned[f.Path] = f
	}
	type remoteEntry struct {
		RemoteFile
		relative string
		excluded bool
	}
	remoteFiles := make([]remoteEntry, 0, len(review.remote))
	existing := make(map[string]bool, len(review.remote))
	var copies []remoteEntry
	for _, rf := range review.remote {
		rel, err := remoteRelative(e.RemoteRoot, rf.Path)
		if err != nil {
			return fail("discover", err)
		}
		excluded, _, err := e.rules(rel)
		if err != nil {
			return fail("discover", err)
		}
		entry := remoteEntry{rf, rel, excluded}
		remoteFiles = append(remoteFiles, entry)
		existing[rel] = true
		if !skipBackup && !(excluded && e.BackupMode == BackupWithoutExcluded) {
			copies = append(copies, entry)
		}
	}
	backed := make(map[string]string, len(copies)) // SHA-256 of what the server had
	if skipBackup {
		e.log("stdout", "Backup skipped by request. Rollback will not be available.")
	} else {
		e.setPhase(id, "backup")
		digests := make([]string, len(copies))
		var done tally
		err := e.each(ctx, len(copies), func(ctx context.Context, e *Engine, i int) error {
			rf := copies[i]
			digest, size, err := e.backUp(ctx, id, backupDir, rf.relative, rf.RemoteFile)
			if err != nil {
				return err
			}
			digests[i] = digest
			done.add(size, func(files int, _ int64) {
				e.log("stdout", fmt.Sprintf("Backup verified %s (%d/%d, %d bytes)", rf.relative, files, len(copies), size))
			})
			return nil
		})
		if err != nil {
			return fail("backup", err)
		}
		for i, rf := range copies {
			backed[rf.relative] = digests[i]
		}
	}
	if err := ctx.Err(); err != nil {
		return fail("backup", err)
	}
	// A backup can take minutes. Without one, the listing is only seconds old.
	checking := "discover"
	if !skipBackup {
		checking = "verify_backup"
		e.setPhase(id, "verify_backup")
		if err := e.once(ctx, func(ctx context.Context, e *Engine) error { return e.checkAfterBackup(ctx, review, deleteExtra) }); err != nil {
			return fail(checking, err)
		}
	}
	if e.IISOfflinePage != "" && existing["app_offline.htm"] {
		return fail(checking, errors.New("remote app_offline.htm already exists; refusing to replace an existing offline marker"))
	}

	// Only delete files the user agreed to, that are in scope and have a verified backup.
	var extra []remoteEntry
	kept := 0
	for _, rf := range remoteFiles {
		switch {
		case rf.excluded || seen[rf.relative]:
		case !deleteExtra:
			kept++
		case !planned[rf.relative].Deletable():
			e.log("stdout", "Kept protected server file "+rf.relative)
		case backed[rf.relative] == "":
			return fail(checking, fmt.Errorf("refusing to delete %s without a verified backup", rf.relative))
		default:
			extra = append(extra, rf)
		}
	}

	// The backup has just read every file that would be replaced. What is already
	// the same is not sent again.
	var pages, todo []*stagedFile
	var todoBytes int64
	for _, f := range files {
		if backed[f.relative] == f.digest {
			if err := e.DB.JournalFile(id, f.relative, "upload", "verified", f.size, f.digest, ""); err != nil {
				return fail(checking, err)
			}
			continue
		}
		target := remoteJoin(e.RemoteRoot, f.relative)
		staged := &stagedFile{prepared: f, target: target, name: target + fmt.Sprintf(".quickftp-%d.tmp", id)}
		todoBytes += f.size
		if ext := strings.ToLower(path.Ext(f.relative)); ext == ".html" || ext == ".htm" {
			pages = append(pages, staged)
		} else {
			todo = append(todo, staged)
		}
	}
	// Pages come last, so that they never ask for scripts that are not there yet.
	scripts := len(todo)
	todo = append(todo, pages...)
	if same := len(files) - len(todo); same > 0 {
		e.log("stdout", fmt.Sprintf("%d file(s) are already the same on the server and are not sent", same))
	}

	if len(todo)+len(extra) > 0 {
		if err := e.DB.MarkRemoteWrite(id); err != nil {
			return fail("upload", err)
		}
	}
	defer func() {
		if retErr != nil {
			e.dropStaged(id, todo)
		}
	}()
	// First everything is uploaded under other names and read back. The site does
	// not change in this long step, whatever happens.
	if len(todo) > 0 {
		e.setPhase(id, "upload")
		e.log("stdout", fmt.Sprintf("Uploading %d file(s) under temporary names", len(todo)))
		var done tally
		err := e.each(ctx, len(todo), func(ctx context.Context, e *Engine, i int) error {
			f := todo[i]
			if err := e.stage(ctx, id, f); err != nil {
				return err
			}
			done.add(f.size, func(files int, bytes int64) {
				e.log("stdout", fmt.Sprintf("Upload checked %s (%d/%d, %d/%d bytes)", f.relative, files, len(todo), bytes, todoBytes))
			})
			return nil
		})
		if err != nil {
			return fail("upload", err)
		}
	}

	if e.IISOfflinePage != "" && len(todo)+len(extra) > 0 {
		markerArmed = true // Also clean up when STOR succeeds but its final reply is lost.
		if err := e.once(ctx, func(ctx context.Context, e *Engine) error { return e.takeOffline(ctx, id, markerPath) }); err != nil {
			return fail("iis_offline", err)
		}
	}

	// Then the new files take the place of the old ones, as quickly as possible.
	if len(todo) > 0 {
		e.setPhase(id, "verify_upload")
		e.log("stdout", fmt.Sprintf("Replacing %d file(s)", len(todo)))
		var done tally
		for _, part := range [][]*stagedFile{todo[:scripts], todo[scripts:]} {
			err := e.each(ctx, len(part), func(ctx context.Context, e *Engine, i int) error {
				f := part[i]
				if err := e.promote(ctx, id, f, backed[f.relative] != "", skipBackup && existing[f.relative]); err != nil {
					return err
				}
				done.add(f.size, func(files int, bytes int64) {
					e.log("success", fmt.Sprintf("Upload verified %s (%d/%d, %d/%d bytes)", f.relative, files, len(todo), bytes, todoBytes))
				})
				return nil
			})
			if err != nil {
				return fail("verify_upload", err)
			}
		}
	}

	if len(extra) > 0 {
		e.setPhase(id, "delete")
		err := e.each(ctx, len(extra), func(ctx context.Context, e *Engine, i int) error {
			rf := extra[i]
			e.log("stdout", "Removing stale remote file "+rf.relative)
			if err := e.deleteAndConfirmGone(ctx, rf.Path); err != nil {
				_ = e.DB.JournalFile(id, rf.relative, "delete", "failed", rf.Size, "", err.Error())
				return fmt.Errorf("delete %s outcome unresolved: %w", rf.relative, err)
			}
			return e.DB.JournalFile(id, rf.relative, "delete", "completed", rf.Size, "", "")
		})
		if err != nil {
			return fail("delete", err)
		}
	}
	if kept > 0 {
		e.log("stdout", fmt.Sprintf("Kept %d server file(s) that are not in this build", kept))
	}
	e.setPhase(id, "complete")
	if err = e.DB.FinishDeployment(id, "completed", ""); err != nil {
		return id, err
	}
	return id, nil
}

// backUp copies one server file to the backup folder and returns its checksum.
func (e *Engine) backUp(ctx context.Context, id int64, dir, rel string, rf RemoteFile) (string, int64, error) {
	dst, err := localJoin(dir, rel)
	if err != nil {
		return "", 0, err
	}
	if err = os.MkdirAll(filepath.Dir(dst), 0700); err != nil {
		return "", 0, err
	}
	if info, lstatErr := os.Lstat(dst); lstatErr == nil && !info.Mode().IsRegular() {
		return "", 0, fmt.Errorf("refusing to overwrite non-regular backup path %s", rel)
	}
	f, err := os.OpenFile(dst, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0600)
	if err != nil {
		return "", 0, err
	}
	err = e.download(ctx, rf.Path, func() (io.Writer, error) {
		if err := f.Truncate(0); err != nil {
			return nil, err
		}
		_, err := f.Seek(0, io.SeekStart)
		return f, err
	})
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		_ = e.DB.JournalFile(id, rel, "backup", "failed", rf.Size, "", err.Error())
		return "", 0, fmt.Errorf("backup %s: %w", rel, err)
	}
	digest, size, err := hashFile(dst)
	if err == nil && rf.SizeKnown && size != rf.Size {
		err = fmt.Errorf("backup size mismatch: expected %d bytes, got %d", rf.Size, size)
	}
	if err != nil {
		return "", 0, fmt.Errorf("verify backup %s: %w", rel, err)
	}
	return digest, size, e.DB.JournalFile(id, rel, "backup", "verified", size, digest, "")
}

// stagedFile is a build file on its way to the server. Only one goroutine works
// on it at a time.
type stagedFile struct {
	prepared
	target, name string // the live name and the temporary one
	state        stageState
}

type stageState int

const (
	stageNone    stageState = iota
	stageWaiting            // the temporary file may exist and the live one is untouched
	stageFailed             // like stageWaiting, and the failure is recorded
	stageSettled            // replacing the live file has started
)

const stoppedWithRun = "The run stopped before this file was put in place"

func (e *Engine) failFile(id int64, f *stagedFile, cause error) {
	detail := cause.Error()
	if errors.Is(cause, context.Canceled) {
		detail = stoppedWithRun
	}
	e.fileTransfer(id, f.target, f.LocalPath, f.size, 0, "Failed", detail)
	_ = e.DB.JournalFile(id, f.relative, "upload", "failed", f.size, f.digest, detail)
}

// stage uploads a file under its temporary name and compares what arrived.
func (e *Engine) stage(ctx context.Context, id int64, f *stagedFile) error {
	if err := e.DB.JournalFile(id, f.relative, "upload", "pending", f.size, f.digest, ""); err != nil {
		return err
	}
	f.state = stageWaiting
	e.log("stdout", fmt.Sprintf("Uploading %s (%d bytes)", f.relative, f.size))
	e.fileTransfer(id, f.target, f.LocalPath, f.size, 0, "Queued", "")
	if err := e.uploadStaged(ctx, id, f.prepared, f.target, f.name); err != nil {
		f.state = stageFailed
		e.failFile(id, f, err)
		return err
	}
	e.fileTransfer(id, f.target, f.LocalPath, f.size, f.size, "Running", "")
	return nil
}

// promote puts a staged file in place and reads the live file. With removeOld the
// old file is deleted first, because FTP servers do not consistently support
// renaming over an existing file. That needs its backup.
func (e *Engine) promote(ctx context.Context, id int64, f *stagedFile, removeOld, unprotected bool) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	f.state = stageSettled
	err := e.putInPlace(ctx, f.name, f.target, f.digest, removeOld)
	if err != nil && unprotected && ctx.Err() == nil {
		err = fmt.Errorf("could not replace %s without a backup: %w; the server must allow rename over an existing file. Retry with a backup enabled", f.relative, err)
	}
	if err == nil {
		var ok bool
		if ok, err = e.remoteMatches(ctx, f.target, f.digest); err == nil && !ok {
			err = errors.New("remote checksum mismatch")
		}
		if err != nil {
			err = fmt.Errorf("verify %s: %w", f.relative, err)
		}
	}
	if err == nil {
		err = e.DB.JournalFile(id, f.relative, "upload", "verified", f.size, f.digest, "")
	}
	if err != nil {
		e.fileTransfer(id, f.target, f.LocalPath, f.size, 0, "Failed", err.Error())
		_ = e.DB.JournalFile(id, f.relative, "upload", "failed", f.size, f.digest, err.Error())
		return err
	}
	e.fileTransfer(id, f.target, f.LocalPath, f.size, f.size, "Completed", "")
	return nil
}

// dropStaged removes the temporary files of a run that stopped, as far as the
// server still answers. A file whose replacement has started is left alone: its
// temporary file can be the only new copy. A rollback removes the rest.
func (e *Engine) dropStaged(id int64, files []*stagedFile) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	var left []*stagedFile
	for _, f := range files {
		if f.state == stageWaiting {
			e.failFile(id, f, context.Canceled)
		}
		if f.state == stageWaiting || f.state == stageFailed {
			left = append(left, f)
		}
	}
	_ = e.each(ctx, len(left), func(ctx context.Context, e *Engine, i int) error {
		_ = e.Client.Delete(ctx, left[i].name)
		return ctx.Err()
	})
}

func (e *Engine) takeOffline(ctx context.Context, id int64, marker string) error {
	e.setPhase(id, "iis_offline")
	sum := sha256.Sum256([]byte(e.IISOfflinePage))
	digest, size := hex.EncodeToString(sum[:]), int64(len(e.IISOfflinePage))
	if err := e.DB.JournalFile(id, "app_offline.htm", "upload", "pending", size, digest, ""); err != nil {
		return err
	}
	if err := e.Client.Upload(ctx, marker, strings.NewReader(e.IISOfflinePage)); err != nil {
		_ = e.DB.JournalFile(id, "app_offline.htm", "upload", "failed", size, digest, err.Error())
		return fmt.Errorf("activate IIS offline marker: %w", err)
	}
	if err := e.DB.JournalFile(id, "app_offline.htm", "upload", "completed", size, digest, ""); err != nil {
		return err
	}
	delay := e.IISShutdownDelay
	if delay <= 0 {
		delay = 1500 * time.Millisecond
	}
	return sleepWithContext(ctx, delay)
}

func (e *Engine) withGate(ctx context.Context, fn func() error) error {
	if e.Gate == nil {
		return fn()
	}
	release, err := e.Gate.Acquire(ctx)
	if err != nil {
		return err
	}
	defer release()
	return fn()
}

// swapTimeout bounds putInPlace once it can no longer be cancelled.
const swapTimeout = 2 * time.Minute

// putInPlace renames a verified staged file to its live name. With removeOld it
// deletes the live file first, which leaves a moment without one. Cancelling in
// that moment would leave the file missing, so cancellation is honoured before
// the first step and then ignored until the rename is settled.
func (e *Engine) putInPlace(ctx context.Context, staged, target, digest string, removeOld bool) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), swapTimeout)
	defer cancel()
	if removeOld {
		if err := e.deleteAndConfirmGone(ctx, target); err != nil {
			return fmt.Errorf("remove the old version of %s, outcome unresolved: %w", target, err)
		}
	}
	if err := e.Client.Rename(ctx, staged, target); err != nil {
		// The server may have renamed the file although its reply was lost.
		if ok, checkErr := e.remoteMatches(ctx, target, digest); checkErr != nil || !ok {
			return fmt.Errorf("rename %s into place, outcome unresolved: %w", target, err)
		}
	}
	return nil
}

// deleteAndConfirmGone deletes a remote file and reconciles uncertain errors.
// It uses a single-directory listing when supported by the client to avoid
// triggering a full recursive walk on parent directories.
func (e *Engine) deleteAndConfirmGone(ctx context.Context, target string) error {
	err := e.Client.Delete(ctx, target)
	if err == nil || errors.Is(err, ErrNotFound) {
		return nil
	}
	type dirLister interface {
		ListDirectory(context.Context, string) ([]RemoteFile, error)
	}
	var (
		listing []RemoteFile
		listErr error
	)
	if dl, ok := e.Client.(dirLister); ok {
		listing, listErr = dl.ListDirectory(ctx, path.Dir(target))
	} else {
		listing, listErr = e.Client.List(ctx, path.Dir(target))
	}
	if listErr != nil {
		return err
	}
	for _, item := range listing {
		if item.Path == target {
			return err
		}
	}
	return nil
}

func (e *Engine) fileTransfer(id int64, remote, local string, total, bytes int64, status, detail string) {
	if e.OnFileTransfer != nil {
		e.OnFileTransfer(id, e.ConnectionID, e.ConnectionName, remote, local, total, bytes, status, detail)
	}
}

type engineProgressReader struct {
	r       io.Reader
	onBytes func(int64)
	n, last int64
}

func (r *engineProgressReader) Read(p []byte) (int, error) {
	n, e := r.r.Read(p)
	if n > 0 {
		r.n += int64(n)
		if r.n-r.last >= 512*1024 {
			r.last = r.n
			r.onBytes(r.n)
		}
	}
	return n, e
}

func (e *Engine) setPhase(id int64, phase string) {
	_ = e.DB.SetDeploymentPhase(id, phase)
	if e.OnPhase != nil {
		e.OnPhase(phase)
	}
}

func (e *Engine) log(stream, line string) {
	if e.OnLog != nil {
		e.OnLog(stream, line)
	}
}

// CheckRollback returns why a deployment cannot be rolled back, or nil.
func CheckRollback(db *storage.DB, d *storage.Deployment) error {
	switch d.Status {
	case "failed", "running":
	case "rolled_back":
		return errors.New("this run was already rolled back")
	default:
		return errors.New("only failed, cancelled or interrupted runs can be rolled back")
	}
	if !d.FirstRemoteWriteAt.Valid {
		return errors.New("this run changed nothing on the server, so there is nothing to undo")
	}
	if d.BackupDir == "" {
		return errors.New("this run has no backup")
	}
	blocking, err := db.BlockingRun(d)
	if err != nil {
		return fmt.Errorf("check later deployments: %w", err)
	}
	if blocking != 0 {
		return fmt.Errorf("run #%d changed the same server folder later, and undoing this run would overwrite it", blocking)
	}
	return nil
}

type verifiedBackup struct{ relative, local, digest string }

// Rollback restores the last verified remote snapshot for a failed or interrupted deployment.
// It intentionally requires an explicit deployment ID so recovery never guesses which run to undo.
// The client must be connected to the target recorded for the run.
func (e *Engine) Rollback(ctx context.Context, deploymentID int64) error {
	if e.DB == nil || e.Client == nil {
		return errors.New("deployment engine requires database and transfer client")
	}
	d, err := e.DB.GetDeployment(deploymentID)
	if err != nil {
		return err
	}
	if err := CheckRollback(e.DB, d); err != nil {
		return fmt.Errorf("deployment %d cannot be rolled back: %w", deploymentID, err)
	}
	attempt, err := e.DB.StartRollback(deploymentID)
	if err != nil {
		return err
	}
	cause := e.restore(ctx, d)
	if err := e.DB.FinishRollback(attempt, cause); err != nil && cause == nil {
		return fmt.Errorf("the server was restored, but the result could not be saved: %w", err)
	}
	return cause
}

func (e *Engine) restore(ctx context.Context, d *storage.Deployment) error {
	// Read every backup before the first change, so a damaged one cannot stop the
	// rollback half way.
	backups, err := e.verifyBackups(ctx, d)
	if err != nil {
		return fmt.Errorf("nothing was changed on the server: %w", err)
	}
	backed := make(map[string]bool, len(backups))
	for _, f := range backups {
		backed[f.relative] = true
	}
	if err := e.each(ctx, len(backups), func(ctx context.Context, e *Engine, i int) error {
		return e.restoreFile(ctx, d.ID, backups[i])
	}); err != nil {
		return err
	}

	// Remove artifacts introduced by this run, plus known staging files left by a crash.
	uploads, err := e.DB.GetDeploymentFiles(d.ID, "upload")
	if err != nil {
		return err
	}
	seen := make(map[string]bool, len(uploads))
	var sent []string
	for _, f := range uploads {
		rel, err := safeRelative(f.RelativePath)
		if err != nil {
			return err
		}
		if !seen[rel] {
			seen[rel] = true
			sent = append(sent, rel)
		}
	}
	return e.each(ctx, len(sent), func(ctx context.Context, e *Engine, i int) error {
		target := remoteJoin(e.RemoteRoot, sent[i])
		if !backed[sent[i]] {
			if err := e.deleteAndConfirmGone(ctx, target); err != nil {
				return fmt.Errorf("remove new artifact %s: %w", sent[i], err)
			}
		}
		_ = e.Client.Delete(ctx, target+fmt.Sprintf(".quickftp-%d.tmp", d.ID))
		_ = e.Client.Delete(ctx, target+fmt.Sprintf(".quickftp-rollback-%d.tmp", d.ID))
		return ctx.Err()
	})
}

func (e *Engine) verifyBackups(ctx context.Context, d *storage.Deployment) ([]verifiedBackup, error) {
	records, err := e.DB.GetDeploymentFiles(d.ID, "backup")
	if err != nil {
		return nil, err
	}
	var out []verifiedBackup
	for _, f := range records {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if f.Status != "verified" {
			continue
		}
		rel, err := safeRelative(f.RelativePath)
		if err != nil {
			return nil, err
		}
		local, err := localJoin(d.BackupDir, rel)
		if err != nil {
			return nil, err
		}
		info, err := os.Lstat(local)
		if err != nil {
			return nil, fmt.Errorf("stat backup %s: %w", rel, err)
		}
		if !info.Mode().IsRegular() {
			return nil, fmt.Errorf("backup %s is not a regular file", rel)
		}
		digest, size, err := hashFile(local)
		if err != nil {
			return nil, fmt.Errorf("read backup %s: %w", rel, err)
		}
		if f.SHA256Local.Valid && digest != f.SHA256Local.String {
			return nil, fmt.Errorf("backup %s checksum changed", rel)
		}
		if f.SizeBytes != size {
			return nil, fmt.Errorf("backup %s size changed", rel)
		}
		out = append(out, verifiedBackup{relative: rel, local: local, digest: digest})
	}
	return out, nil
}

func (e *Engine) restoreFile(ctx context.Context, deploymentID int64, f verifiedBackup) error {
	target := remoteJoin(e.RemoteRoot, f.relative)
	// Most files were not changed by the run. Reading one is quicker than sending it.
	if same, err := e.remoteMatches(ctx, target, f.digest); same && err == nil {
		return nil
	}
	tmp := target + fmt.Sprintf(".quickftp-rollback-%d.tmp", deploymentID)
	src, err := os.Open(f.local)
	if err != nil {
		return err
	}
	uploadErr := e.withGate(ctx, func() error {
		return e.Client.Upload(ctx, tmp, src)
	})
	_ = src.Close()
	if ok, verifyErr := e.remoteMatches(ctx, tmp, f.digest); verifyErr != nil || !ok {
		if uploadErr != nil {
			return fmt.Errorf("restore upload %s unresolved: %w", f.relative, uploadErr)
		}
		if verifyErr == nil {
			verifyErr = errors.New("restored staging checksum mismatch")
		}
		return fmt.Errorf("verify restore %s: %w", f.relative, verifyErr)
	}
	if err := e.putInPlace(ctx, tmp, target, f.digest, true); err != nil {
		return fmt.Errorf("restore %s: %w", f.relative, err)
	}
	return nil
}

type prepared struct {
	Artifact
	relative, digest string
	size             int64
}

func (e *Engine) remoteMatches(ctx context.Context, remote, want string) (bool, error) {
	h := sha256.New()
	err := e.download(ctx, remote, func() (io.Writer, error) { h.Reset(); return h, nil })
	if err != nil {
		return false, err
	}
	return hex.EncodeToString(h.Sum(nil)) == want, nil
}

func hashFile(name string) (string, int64, error) {
	f, err := os.Open(name)
	if err != nil {
		return "", 0, err
	}
	defer f.Close()
	h := sha256.New()
	n, err := io.Copy(h, f)
	return hex.EncodeToString(h.Sum(nil)), n, err
}

func safeRelative(s string) (string, error) {
	if strings.ContainsRune(s, 0) {
		return "", fmt.Errorf("unsafe relative path %q", s)
	}
	s = strings.ReplaceAll(s, "\\", "/")
	clean := path.Clean(s)
	if clean == "." || clean == ".." || strings.HasPrefix(clean, "../") || strings.HasPrefix(clean, "/") || strings.Contains(clean, ":") {
		return "", fmt.Errorf("unsafe relative path %q", s)
	}
	for _, seg := range strings.Split(clean, "/") {
		if seg == "" || seg == "." || seg == ".." {
			return "", fmt.Errorf("unsafe relative path %q", s)
		}
		if strings.TrimRight(seg, ". ") != seg || strings.ContainsAny(seg, `<>"|?*`) || strings.ContainsFunc(seg, func(r rune) bool { return r < 32 }) {
			return "", fmt.Errorf("invalid path segment %q in %q", seg, s)
		}
		if isWindowsReservedName(seg) {
			return "", fmt.Errorf("reserved path segment %q in %q", seg, s)
		}
	}
	return clean, nil
}

func isWindowsReservedName(seg string) bool {
	trimmed := strings.TrimRight(seg, ". ")
	if trimmed == "" {
		return true
	}
	base := trimmed
	if dot := strings.IndexByte(base, '.'); dot >= 0 {
		base = strings.TrimRight(base[:dot], " ")
	}
	switch strings.ToUpper(base) {
	case "CON", "PRN", "AUX", "NUL",
		"COM1", "COM2", "COM3", "COM4", "COM5", "COM6", "COM7", "COM8", "COM9",
		"COM¹", "COM²", "COM³", "LPT¹", "LPT²", "LPT³",
		"LPT1", "LPT2", "LPT3", "LPT4", "LPT5", "LPT6", "LPT7", "LPT8", "LPT9":
		return true
	}
	return false
}

func remoteJoin(root, rel string) string { return path.Join(root, rel) }

func remoteRelative(root, p string) (string, error) {
	root = path.Clean(root)
	p = path.Clean(p)
	if p == root {
		return "", fmt.Errorf("remote path %q is the root directory", p)
	}
	prefix := strings.TrimSuffix(root, "/") + "/"
	if !strings.HasPrefix(p, prefix) {
		return "", fmt.Errorf("remote path %q is outside root %q", p, root)
	}
	return safeRelative(strings.TrimPrefix(p, prefix))
}

func localJoin(root, rel string) (string, error) {
	rel, err := safeRelative(rel)
	if err != nil {
		return "", err
	}
	base, err := filepath.Abs(root)
	if err != nil {
		return "", err
	}
	target := filepath.Join(base, filepath.FromSlash(rel))
	relCheck, err := filepath.Rel(base, target)
	if err != nil || relCheck == ".." || strings.HasPrefix(relCheck, ".."+string(os.PathSeparator)) {
		return "", fmt.Errorf("local path %q escapes root", rel)
	}
	return target, nil
}
