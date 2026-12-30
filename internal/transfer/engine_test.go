package transfer

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
	"testing"

	"quickftp/internal/storage"
)

type memoryFTP struct {
	files                 map[string][]byte
	events                []string
	failUpload            bool
	failUploadAfterWrite  bool
	rejectRenameOverwrite bool
}

func (m *memoryFTP) List(_ context.Context, root string) ([]RemoteFile, error) {
	var out []RemoteFile
	for p, b := range m.files {
		if p != root && len(p) > len(root) && p[:len(root)+1] == root+"/" {
			out = append(out, RemoteFile{Path: p, Size: int64(len(b))})
		}
	}
	return out, nil
}
func (m *memoryFTP) Download(_ context.Context, p string, w io.Writer) error {
	b, ok := m.files[p]
	if !ok {
		return ErrNotFound
	}
	_, err := w.Write(b)
	return err
}
func (m *memoryFTP) Upload(_ context.Context, p string, r io.Reader) error {
	m.events = append(m.events, "upload:"+p)
	if m.failUpload && !m.failUploadAfterWrite {
		return io.ErrUnexpectedEOF
	}
	b, err := io.ReadAll(r)
	if err == nil {
		m.files[p] = b
	}
	if m.failUpload {
		return io.ErrUnexpectedEOF
	}
	return err
}
func (m *memoryFTP) Rename(_ context.Context, a, b string) error {
	m.events = append(m.events, "rename:"+a)
	v, ok := m.files[a]
	if !ok {
		return ErrNotFound
	}
	if _, exists := m.files[b]; exists && m.rejectRenameOverwrite {
		return errors.New("server refuses rename over existing file")
	}
	m.files[b] = v
	delete(m.files, a)
	return nil
}
func (m *memoryFTP) Delete(_ context.Context, p string) error {
	m.events = append(m.events, "delete:"+p)
	if _, ok := m.files[p]; !ok {
		return ErrNotFound
	}
	delete(m.files, p)
	return nil
}

func testEngine(t *testing.T, remote map[string][]byte) (*Engine, *memoryFTP, int64, int64) {
	t.Helper()
	db, err := storage.OpenDB(filepath.Join(t.TempDir(), "journal.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	_, err = db.Conn.Exec(`INSERT INTO projects(name,project_type,local_path,build_cmd,output_rel_path) VALUES('test','angular','.','','dist')`)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Conn.Exec(`INSERT INTO connections(name,host,port,protocol,username,remote_root,cred_target_key) VALUES('test','localhost',21,'ftp','u','/site','test')`)
	if err != nil {
		t.Fatal(err)
	}
	ftp := &memoryFTP{files: remote}
	return &Engine{DB: db, Client: ftp, RemoteRoot: "/site", BackupRoot: filepath.Join(t.TempDir(), "backups")}, ftp, 1, 1
}

// deployNow stands for a user who approves the review at once.
func deployNow(ctx context.Context, e *Engine, project, connection int64, artifacts []Artifact) (int64, error) {
	review, err := e.Prepare(ctx, artifacts)
	if err != nil {
		return 0, err
	}
	return e.Deploy(ctx, project, connection, review)
}

func TestDeployBacksUpBeforeReplacingAndRemovesStaleFiles(t *testing.T) {
	engine, ftp, project, connection := testEngine(t, map[string][]byte{"/site/index.html": []byte("old"), "/site/obsolete.js": []byte("stale")})
	engine.DeleteExtra = true
	var reportedID int64
	engine.OnStarted = func(id int64) {
		reportedID = id
		if _, err := engine.DB.GetDeployment(id); err != nil {
			t.Errorf("run ID announced before persistence: %v", err)
		}
	}

	local := filepath.Join(t.TempDir(), "index.html")
	if err := os.WriteFile(local, []byte("new"), 0600); err != nil {
		t.Fatal(err)
	}
	id, err := deployNow(context.Background(), engine, project, connection, []Artifact{{LocalPath: local, RelativePath: "index.html"}})
	if err != nil {
		t.Fatal(err)
	}
	if reportedID != id {
		t.Fatalf("announced run %d, deployed run %d", reportedID, id)
	}

	if id == 0 {
		t.Fatal("expected deployment id")
	}
	if string(ftp.files["/site/index.html"]) != "new" {
		t.Fatal("new artifact was not deployed")
	}
	if _, ok := ftp.files["/site/obsolete.js"]; ok {
		t.Fatal("stale file was not deleted")
	}
	backup, err := os.ReadFile(filepath.Join(engine.BackupRoot, fmt.Sprintf("deployment-%d", id), "index.html"))
	if err != nil || string(backup) != "old" {
		t.Fatalf("backup=%q err=%v", backup, err)
	}
	if len(ftp.events) < 4 || !bytes.Contains([]byte(ftp.events[0]), []byte("upload:")) || !bytes.Contains([]byte(ftp.events[len(ftp.events)-1]), []byte("delete:/site/obsolete.js")) {
		t.Fatalf("unexpected operation order: %v", ftp.events)
	}
}

func TestDeployDoesNotDeleteRemoteFilesWhenUploadFails(t *testing.T) {
	engine, ftp, p, c := testEngine(t, map[string][]byte{"/site/old.txt": []byte("old")})
	ftp.failUpload = true
	local := filepath.Join(t.TempDir(), "new.txt")
	_ = os.WriteFile(local, []byte("new"), 0600)
	_, err := deployNow(context.Background(), engine, p, c, []Artifact{{LocalPath: local, RelativePath: "new.txt"}})
	if err == nil {
		t.Fatal("expected upload failure")
	}
	if string(ftp.files["/site/old.txt"]) != "old" {
		t.Fatal("remote file changed before upload succeeded")
	}
}

func TestDeployReconcilesUploadWhoseReplyWasLost(t *testing.T) {
	engine, ftp, p, c := testEngine(t, map[string][]byte{})
	ftp.failUpload, ftp.failUploadAfterWrite = true, true
	local := filepath.Join(t.TempDir(), "new.txt")
	_ = os.WriteFile(local, []byte("new"), 0600)
	if _, err := deployNow(context.Background(), engine, p, c, []Artifact{{LocalPath: local, RelativePath: "new.txt"}}); err != nil {
		t.Fatalf("successful upload should be reconciled: %v", err)
	}
	if string(ftp.files["/site/new.txt"]) != "new" {
		t.Fatal("artifact was not promoted")
	}
}

func TestIISOfflineMarkerIsRemovedAfterDeployment(t *testing.T) {
	engine, ftp, p, c := testEngine(t, map[string][]byte{})
	engine.IISOfflinePage = "maintenance"
	local := filepath.Join(t.TempDir(), "index.html")
	_ = os.WriteFile(local, []byte("ok"), 0600)
	if _, err := deployNow(context.Background(), engine, p, c, []Artifact{{LocalPath: local, RelativePath: "index.html"}}); err != nil {
		t.Fatal(err)
	}
	if _, ok := ftp.files["/site/app_offline.htm"]; ok {
		t.Fatal("IIS offline marker remained after deployment")
	}
}

func TestRollbackRestoresBackupsAndRemovesNewArtifacts(t *testing.T) {
	engine, ftp, _, _ := testEngine(t, map[string][]byte{"/site/index.html": []byte("deployed"), "/site/new.js": []byte("new")})
	id, err := engine.DB.StartDeployment(1, 1, "")
	if err != nil {
		t.Fatal(err)
	}
	backupDir := filepath.Join(engine.BackupRoot, fmt.Sprintf("deployment-%d", id))
	if err = os.MkdirAll(backupDir, 0700); err != nil {
		t.Fatal(err)
	}
	backup := filepath.Join(backupDir, "index.html")
	if err = os.WriteFile(backup, []byte("previous"), 0600); err != nil {
		t.Fatal(err)
	}
	digest, size, err := hashFile(backup)
	if err != nil {
		t.Fatal(err)
	}
	if err = engine.DB.SetDeploymentBackupDir(id, backupDir); err != nil {
		t.Fatal(err)
	}
	if err = engine.DB.JournalFile(id, "index.html", "backup", "verified", size, digest, ""); err != nil {
		t.Fatal(err)
	}
	if err = engine.DB.MarkRemoteWrite(id); err != nil {
		t.Fatal(err)
	}
	if err = engine.DB.JournalFile(id, "index.html", "upload", "verified", 8, "", ""); err != nil {
		t.Fatal(err)
	}
	if err = engine.DB.JournalFile(id, "new.js", "upload", "failed", 3, "", "interrupted"); err != nil {
		t.Fatal(err)
	}
	if err = engine.DB.FinishDeployment(id, "failed", "simulated interruption"); err != nil {
		t.Fatal(err)
	}
	if err = engine.Rollback(context.Background(), id); err != nil {
		t.Fatal(err)
	}
	if string(ftp.files["/site/index.html"]) != "previous" {
		t.Fatalf("previous file not restored: %q", ftp.files["/site/index.html"])
	}
	if _, ok := ftp.files["/site/new.js"]; ok {
		t.Fatal("new file remained after rollback")
	}
}

func TestSafeRelativeRejectsTraversal(t *testing.T) {
	for _, s := range []string{"../secret", "/rooted", "C:\\temp", "."} {
		if _, err := safeRelative(s); err == nil {
			t.Errorf("safeRelative(%q) succeeded", s)
		}
	}
	if got, err := safeRelative("assets/app.js"); err != nil || got != path.Clean("assets/app.js") {
		t.Fatalf("got %q, %v", got, err)
	}
}

func TestDeploymentBackupModesProtectExcludedFiles(t *testing.T) {
	for _, tc := range []struct {
		name        string
		mode        BackupMode
		wantBackups int
		keepStale   bool
	}{
		{"default backs up excluded paths", "", 4, false},
		{"omits excluded backups", BackupWithoutExcluded, 2, false},
		{"no snapshot or stale deletes", WithoutBackup, 0, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e, ftp, project, conn := testEngine(t, map[string][]byte{
				"/site/index.html":            []byte("old index"),
				"/site/assets/icons/logo.png": []byte("keep me"),
				"/site/media/upload.jpg":      []byte("keep image"),
				"/site/stale.js":              []byte("stale"),
			})
			e.BackupMode = tc.mode
			e.DeleteExtra = true
			e.Excluded = func(rel string) (bool, error) {
				return strings.HasPrefix(rel, "media/") || strings.HasPrefix(rel, "assets/"), nil
			}
			local := filepath.Join(t.TempDir(), "index.html")
			if err := os.WriteFile(local, []byte("new index"), 0600); err != nil {
				t.Fatal(err)
			}
			id, err := deployNow(context.Background(), e, project, conn, []Artifact{{LocalPath: local, RelativePath: "index.html"}})
			if err != nil {
				t.Fatal(err)
			}
			if string(ftp.files["/site/assets/icons/logo.png"]) != "keep me" || string(ftp.files["/site/media/upload.jpg"]) != "keep image" {
				t.Fatal("deployment modified excluded files")
			}
			if string(ftp.files["/site/index.html"]) != "new index" {
				t.Fatal("index was not deployed")
			}
			if _, ok := ftp.files["/site/stale.js"]; ok != tc.keepStale {
				t.Fatal("unexpected stale-file handling")
			}
			files, err := e.DB.GetDeploymentFiles(id, "backup")
			if err != nil || len(files) != tc.wantBackups {
				t.Fatalf("got %d backups, want %d: %v", len(files), tc.wantBackups, err)
			}
			run, err := e.DB.GetDeployment(id)
			if err != nil || (run.BackupDir == "") != tc.keepStale {
				t.Fatalf("unexpected backup directory: %+v, %v", run, err)
			}
		})
	}
}

func TestWithoutBackupKeepsOriginalIfServerRejectsOverwrite(t *testing.T) {
	e, ftp, project, conn := testEngine(t, map[string][]byte{"/site/index.html": []byte("old index")})
	e.BackupMode = WithoutBackup
	ftp.rejectRenameOverwrite = true
	local := filepath.Join(t.TempDir(), "index.html")
	if err := os.WriteFile(local, []byte("new index"), 0600); err != nil {
		t.Fatal(err)
	}
	id, err := deployNow(context.Background(), e, project, conn, []Artifact{{LocalPath: local, RelativePath: "index.html"}})
	if err == nil || !strings.Contains(err.Error(), "server must allow rename") {
		t.Fatalf("expected an actionable overwrite error: %v", err)
	}
	if string(ftp.files["/site/index.html"]) != "old index" {
		t.Fatal("original file was changed")
	}
	if err := e.Rollback(context.Background(), id); err == nil || !strings.Contains(err.Error(), "no backup") {
		t.Fatalf("rollback was not blocked: %v", err)
	}
	if string(ftp.files["/site/index.html"]) != "old index" {
		t.Fatal("rollback removed the original")
	}
}

func TestDeleteExtraKeepsProtectedFilesButUpdatesThem(t *testing.T) {
	engine, ftp, project, connection := testEngine(t, map[string][]byte{"/site/web.config": []byte("old"), "/site/license.config": []byte("key"), "/site/stale.dll": []byte("stale")})
	engine.DeleteExtra = true
	engine.Keep = func(rel string) (bool, error) { return strings.HasSuffix(rel, ".config"), nil }
	local := filepath.Join(t.TempDir(), "web.config")
	if err := os.WriteFile(local, []byte("new"), 0600); err != nil {
		t.Fatal(err)
	}
	id, err := deployNow(context.Background(), engine, project, connection, []Artifact{{LocalPath: local, RelativePath: "web.config"}})
	if err != nil {
		t.Fatal(err)
	}
	if string(ftp.files["/site/license.config"]) != "key" || string(ftp.files["/site/web.config"]) != "new" {
		t.Fatalf("protected file lost or build file not updated: %v", ftp.files)
	}
	if _, ok := ftp.files["/site/stale.dll"]; ok {
		t.Fatal("stale file was not deleted")
	}
	if _, err := os.Stat(filepath.Join(engine.BackupRoot, fmt.Sprintf("deployment-%d", id), "license.config")); err != nil {
		t.Fatalf("protected file is not in the backup: %v", err)
	}
}
