// Package transfer implements journaled, restart-aware FTP deployments.
package transfer

import (
	"bytes"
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

func (e *Engine) Deploy(ctx context.Context, projectID, connectionID int64, artifacts []Artifact) (deploymentID int64, retErr error) {
	if e.DB == nil || e.Client == nil {
		return 0, errors.New("deployment engine requires database and transfer client")
	}
	if len(artifacts) == 0 {
		return 0, errors.New("no deployment artifacts selected")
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
			cleanupErr := e.Client.Delete(cleanupCtx, markerPath)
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

	seen := make(map[string]bool, len(artifacts))
	files := make([]prepared, len(artifacts))
	var totalBytes int64
	for i, a := range artifacts {
		rel, err := safeRelative(a.RelativePath)
		if err != nil {
			return fail("planning", err)
		}
		if seen[rel] {
			return fail("planning", fmt.Errorf("duplicate artifact path %q", rel))
		}
		seen[rel] = true
		// Use Lstat so symlinks are rejected rather than followed outside the project root.
		info, err := os.Lstat(a.LocalPath)
		if err != nil {
			return fail("planning", fmt.Errorf("stat artifact %s: %w", rel, err))
		}
		if !info.Mode().IsRegular() {
			return fail("planning", fmt.Errorf("artifact %s is not a regular file", rel))
		}
		digest, size, err := hashFile(a.LocalPath)
		if err != nil {
			return fail("planning", err)
		}
		files[i] = prepared{Artifact: a, relative: rel, digest: digest, size: size}
		totalBytes += size
	}

	// Snapshot every currently deployed file before touching the remote tree.
	e.setPhase(id, "discover")
	remote, err := e.Client.List(ctx, e.RemoteRoot)
	if err != nil {
		return fail("backup", fmt.Errorf("list remote root: %w", err))
	}

	type remoteEntry struct {
		RemoteFile
		relative       string
		excluded, keep bool
	}
	remoteFiles := make([]remoteEntry, 0, len(remote))
	existing := make(map[string]bool, len(remote))
	backupTotal := 0
	for _, rf := range remote {
		if rf.IsDir {
			continue
		}
		rel, err := remoteRelative(e.RemoteRoot, rf.Path)
		if err != nil {
			return fail("discover", err)
		}
		excluded := false
		if e.Excluded != nil {
			excluded, err = e.Excluded(rel)
			if err != nil {
				return fail("discover", err)
			}
		}
		keep := false
		if e.Keep != nil {
			keep, err = e.Keep(rel)
			if err != nil {
				return fail("discover", err)
			}
		}
		remoteFiles = append(remoteFiles, remoteEntry{rf, rel, excluded, keep})
		existing[rel] = true
		if !skipBackup && !(excluded && e.BackupMode == BackupWithoutExcluded) {
			backupTotal++
		}
	}
	backed := make(map[string]bool, backupTotal)
	if skipBackup {
		e.log("stdout", "Backup skipped by request. Rollback will not be available.")
	} else {
		e.setPhase(id, "backup")
	}
	backupDone := 0
	for _, rf := range remoteFiles {
		if err := ctx.Err(); err != nil {
			return fail("backup", err)
		}
		if skipBackup || (rf.excluded && e.BackupMode == BackupWithoutExcluded) {
			continue
		}
		backupDone++
		rel := rf.relative
		dst, err := localJoin(backupDir, rel)
		if err != nil {
			return fail("backup", err)
		}
		if err = os.MkdirAll(filepath.Dir(dst), 0700); err != nil {
			return fail("backup", err)
		}
		if info, lstatErr := os.Lstat(dst); lstatErr == nil && !info.Mode().IsRegular() {
			return fail("backup", fmt.Errorf("refusing to overwrite non-regular backup path %s", rel))
		}
		f, err := os.OpenFile(dst, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0600)
		if err != nil {
			return fail("backup", err)
		}
		err = e.withGate(ctx, func() error {
			return e.Client.Download(ctx, rf.Path, f)
		})
		closeErr := f.Close()
		if err == nil {
			err = closeErr
		}
		if err != nil {
			_ = e.DB.JournalFile(id, rel, "backup", "failed", rf.Size, "", err.Error())
			return fail("backup", fmt.Errorf("backup %s: %w", rel, err))
		}
		e.setPhase(id, "verify_backup")
		backupHash, backupSize, hashErr := hashFile(dst)
		if hashErr != nil || (rf.SizeKnown && backupSize != rf.Size) {
			if hashErr == nil {
				hashErr = fmt.Errorf("backup size mismatch: expected %d bytes, got %d", rf.Size, backupSize)
			}
			return fail("backup", fmt.Errorf("verify backup %s: %w", rel, hashErr))
		}
		if err = e.DB.JournalFile(id, rel, "backup", "verified", backupSize, backupHash, ""); err != nil {
			return fail("backup", err)
		}
		e.log("stdout", fmt.Sprintf("Backup verified %s (%d/%d, %d bytes)", rel, backupDone, backupTotal, backupSize))
		backed[rel] = true
	}
	if err := ctx.Err(); err != nil {
		return fail("backup", err)
	}

	if e.IISOfflinePage != "" {
		if existing["app_offline.htm"] {
			return fail("backup", errors.New("remote app_offline.htm already exists; refusing to replace an existing offline marker"))
		}
		if err := e.DB.MarkRemoteWrite(id); err != nil {
			return fail("iis_offline", err)
		}
		markerArmed = true // Also clean up when STOR succeeds but its final reply is lost.
		markerHash := sha256.Sum256([]byte(e.IISOfflinePage))
		markerDigest := hex.EncodeToString(markerHash[:])
		markerLen := int64(len(e.IISOfflinePage))
		if err := e.DB.JournalFile(id, "app_offline.htm", "upload", "pending", markerLen, markerDigest, ""); err != nil {
			return fail("iis_offline", err)
		}
		uploadErr := e.withGate(ctx, func() error {
			return e.Client.Upload(ctx, markerPath, bytes.NewBufferString(e.IISOfflinePage))
		})
		if uploadErr != nil {
			_ = e.DB.JournalFile(id, "app_offline.htm", "upload", "failed", markerLen, markerDigest, uploadErr.Error())
			return fail("iis_offline", fmt.Errorf("activate IIS offline marker: %w", uploadErr))
		}
		if err := e.DB.JournalFile(id, "app_offline.htm", "upload", "completed", markerLen, markerDigest, ""); err != nil {
			return fail("iis_offline", err)
		}
		_ = e.DB.SetDeploymentPhase(id, "iis_offline")
		delay := e.IISShutdownDelay
		if delay <= 0 {
			delay = 1500 * time.Millisecond
		}
		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return fail("iis_offline", ctx.Err())
		case <-timer.C:
		}
	}

	// Upload each artifact to a unique staging name, verify it, then put it in place.
	e.setPhase(id, "upload")
	if err := e.DB.MarkRemoteWrite(id); err != nil {
		return fail("upload", err)
	}
	uploadBytes := int64(0)
	for i, f := range files {
		if err := ctx.Err(); err != nil {
			return fail("upload", err)
		}
		target := remoteJoin(e.RemoteRoot, f.relative)
		tmp := target + fmt.Sprintf(".quickftp-%d.tmp", id)
		if err := e.DB.JournalFile(id, f.relative, "upload", "pending", f.size, f.digest, ""); err != nil {
			return fail("upload", err)
		}
		e.log("stdout", fmt.Sprintf("Uploading %s (%d/%d, %d bytes)", f.relative, i+1, len(files), f.size))
		e.fileTransfer(id, target, f.LocalPath, f.size, 0, "Queued", "")

		if err := e.uploadStaged(ctx, id, f, target, tmp); err != nil {
			e.fileTransfer(id, target, f.LocalPath, f.size, 0, "Failed", err.Error())
			_ = e.DB.JournalFile(id, f.relative, "upload", "failed", f.size, f.digest, err.Error())
			return fail("upload", err)
		}

		// The previous version is backed up and the staged version verified. Remove
		// the old target first where there is a backup, because FTP servers do not
		// consistently support renaming over an existing file.
		if err := e.putInPlace(ctx, tmp, target, f.digest, backed[f.relative]); err != nil {
			e.fileTransfer(id, target, f.LocalPath, f.size, 0, "Failed", err.Error())
			if skipBackup && existing[f.relative] && ctx.Err() == nil {
				err = fmt.Errorf("could not replace %s without a backup: %w; the server must allow rename over an existing file. Retry with a backup enabled", f.relative, err)
			}
			return fail("upload", err)
		}
		e.setPhase(id, "verify_upload")
		ok, verifyErr := e.remoteMatches(ctx, target, f.digest)
		if verifyErr != nil || !ok {
			if verifyErr == nil {
				verifyErr = errors.New("remote checksum mismatch")
			}
			e.fileTransfer(id, target, f.LocalPath, f.size, 0, "Failed", verifyErr.Error())
			return fail("verify_upload", fmt.Errorf("verify %s: %w", f.relative, verifyErr))
		}

		if err = e.DB.JournalFile(id, f.relative, "upload", "verified", f.size, f.digest, ""); err != nil {
			e.fileTransfer(id, target, f.LocalPath, f.size, 0, "Failed", err.Error())
			return fail("upload", err)
		}
		uploadBytes += f.size
		e.log("success", fmt.Sprintf("Upload verified %s (%d/%d, %d/%d bytes)", f.relative, i+1, len(files), uploadBytes, totalBytes))
		e.fileTransfer(id, target, f.LocalPath, f.size, f.size, "Completed", "")
	}

	// Only delete files the user agreed to, that are in scope and have a verified backup.
	if deleteExtra {
		e.setPhase(id, "delete")
	}
	kept := 0
	for _, rf := range remoteFiles {
		if err := ctx.Err(); err != nil {
			return fail("delete", err)
		}
		rel := rf.relative
		if rf.excluded || seen[rel] {
			continue
		}
		if !deleteExtra {
			kept++
			continue
		}
		if rf.keep {
			e.log("stdout", "Kept protected server file "+rel)
			continue
		}
		if !backed[rel] {
			return fail("delete", fmt.Errorf("refusing to delete %s without a verified backup", rel))
		}
		e.log("stdout", "Removing stale remote file "+rel)
		if err = e.deleteAndConfirmGone(ctx, rf.Path); err != nil {
			_ = e.DB.JournalFile(id, rel, "delete", "failed", rf.Size, "", err.Error())
			return fail("delete", fmt.Errorf("delete %s outcome unresolved: %w", rel, err))
		}
		if err = e.DB.JournalFile(id, rel, "delete", "completed", rf.Size, "", ""); err != nil {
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
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := e.restoreFile(ctx, d.ID, f); err != nil {
			return err
		}
	}

	// Remove artifacts introduced by this run, plus known staging files left by a crash.
	uploads, err := e.DB.GetDeploymentFiles(d.ID, "upload")
	if err != nil {
		return err
	}
	seen := make(map[string]bool, len(uploads))
	for _, f := range uploads {
		if err := ctx.Err(); err != nil {
			return err
		}
		rel, err := safeRelative(f.RelativePath)
		if err != nil {
			return err
		}
		if seen[rel] {
			continue
		}
		seen[rel] = true
		target := remoteJoin(e.RemoteRoot, rel)
		if !backed[rel] {
			if err := e.deleteAndConfirmGone(ctx, target); err != nil {
				return fmt.Errorf("remove new artifact %s: %w", rel, err)
			}
		}
		_ = e.Client.Delete(ctx, target+fmt.Sprintf(".quickftp-%d.tmp", d.ID))
		_ = e.Client.Delete(ctx, target+fmt.Sprintf(".quickftp-rollback-%d.tmp", d.ID))
	}
	return nil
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
	err := e.withGate(ctx, func() error {
		return e.Client.Download(ctx, remote, h)
	})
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
