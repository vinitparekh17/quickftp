package transfer

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// hookedFTP honours cancellation like the real client and can act during a call.
type hookedFTP struct {
	*memoryFTP
	afterDelete func(string)
	failRename  string
}

func (h *hookedFTP) Download(ctx context.Context, p string, w io.Writer) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return h.memoryFTP.Download(ctx, p, w)
}
func (h *hookedFTP) Delete(ctx context.Context, p string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	err := h.memoryFTP.Delete(ctx, p)
	if h.afterDelete != nil {
		h.afterDelete(p)
	}
	return err
}
func (h *hookedFTP) Rename(ctx context.Context, a, b string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if h.failRename != "" && b == h.failRename {
		return errors.New("550 rename refused")
	}
	return h.memoryFTP.Rename(ctx, a, b)
}

func artifact(t *testing.T, rel, content string) Artifact {
	t.Helper()
	local := filepath.Join(t.TempDir(), filepath.Base(rel))
	if err := os.WriteFile(local, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	return Artifact{LocalPath: local, RelativePath: rel}
}

func TestDeployKeepsServerFilesUnlessDeletionIsRequested(t *testing.T) {
	e, ftp, project, conn := testEngine(t, map[string][]byte{
		"/site/index.html":        []byte("old"),
		"/site/web.config":        []byte("secret settings"),
		"/site/uploads/photo.jpg": []byte("customer file"),
	})
	var logs []string
	e.OnLog = func(_, line string) { logs = append(logs, line) }
	id, err := deployNow(context.Background(), e, project, conn, []Artifact{artifact(t, "index.html", "new")})
	if err != nil {
		t.Fatal(err)
	}
	if string(ftp.files["/site/web.config"]) != "secret settings" || string(ftp.files["/site/uploads/photo.jpg"]) != "customer file" {
		t.Fatalf("files outside the build were removed: %v", ftp.files)
	}
	if !strings.Contains(strings.Join(logs, "\n"), "Kept 2 server file(s)") {
		t.Fatalf("kept files were not reported: %v", logs)
	}
	run, err := e.DB.GetDeployment(id)
	if err != nil || !run.DeleteExtra.Valid || run.DeleteExtra.Bool || run.BackupMode != "all" {
		t.Fatalf("options were not recorded: %+v, %v", run, err)
	}
}

func TestCancelDuringReplacementNeverLeavesFileMissing(t *testing.T) {
	e, ftp, project, conn := testEngine(t, map[string][]byte{"/site/a.js": []byte("old a"), "/site/b.js": []byte("old b")})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	e.Client = &hookedFTP{memoryFTP: ftp, afterDelete: func(p string) {
		if p == "/site/a.js" {
			cancel()
		}
	}}
	id, err := deployNow(ctx, e, project, conn, []Artifact{artifact(t, "a.js", "new a"), artifact(t, "b.js", "new b")})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("deployment did not stop: %v", err)
	}
	if string(ftp.files["/site/a.js"]) != "new a" || string(ftp.files["/site/b.js"]) != "old b" {
		t.Fatalf("cancelling left the site incomplete: %q", ftp.files)
	}
	if err := e.Rollback(context.Background(), id); err != nil {
		t.Fatal(err)
	}
	if string(ftp.files["/site/a.js"]) != "old a" || len(ftp.files) != 2 {
		t.Fatalf("rollback did not restore the site: %q", ftp.files)
	}
}

func TestRollbackRecoversRunLeftRunningByCrash(t *testing.T) {
	e, ftp, project, conn := testEngine(t, map[string][]byte{"/site/a.js": []byte("old a"), "/site/b.js": []byte("old b")})
	e.Client = &hookedFTP{memoryFTP: ftp, failRename: "/site/b.js"}
	id, err := deployNow(context.Background(), e, project, conn, []Artifact{artifact(t, "a.js", "new a"), artifact(t, "b.js", "new b"), artifact(t, "c.js", "new c")})
	if err == nil {
		t.Fatal("expected the refused rename to stop the run")
	}
	// A killed process never records its end.
	if _, err := e.DB.Conn.Exec(`UPDATE deployments SET status='running', error_message=NULL, finished_at=NULL WHERE id=?`, id); err != nil {
		t.Fatal(err)
	}
	e.Client = ftp
	if err := e.Rollback(context.Background(), id); err != nil {
		t.Fatal(err)
	}
	if string(ftp.files["/site/a.js"]) != "old a" || string(ftp.files["/site/b.js"]) != "old b" || len(ftp.files) != 2 {
		t.Fatalf("site not restored: %q", ftp.files)
	}
}

func TestRollbackChecksAllBackupsBeforeChangingAnything(t *testing.T) {
	e, ftp, project, conn := testEngine(t, map[string][]byte{"/site/a.js": []byte("old a"), "/site/b.js": []byte("old b")})
	e.Client = &hookedFTP{memoryFTP: ftp, failRename: "/site/b.js"}
	id, deployErr := deployNow(context.Background(), e, project, conn, []Artifact{artifact(t, "a.js", "new a"), artifact(t, "b.js", "new b")})
	if deployErr == nil {
		t.Fatal("expected a failed run")
	}
	run, err := e.DB.GetDeployment(id)
	if err != nil {
		t.Fatal(err)
	}
	damaged := filepath.Join(run.BackupDir, "b.js")
	if err := os.WriteFile(damaged, []byte("xxx"), 0600); err != nil {
		t.Fatal(err)
	}
	ftp.events = nil
	e.Client = ftp
	if err := e.Rollback(context.Background(), id); err == nil || !strings.Contains(err.Error(), "nothing was changed on the server") {
		t.Fatalf("damaged backup was accepted: %v", err)
	}
	if len(ftp.events) != 0 {
		t.Fatalf("server was changed before all backups were checked: %v", ftp.events)
	}
	attempt, err := e.DB.LastRollback(id)
	if err != nil || attempt == nil || attempt.Status != "failed" {
		t.Fatalf("failed attempt was not recorded: %+v, %v", attempt, err)
	}

	// Once the backup is good again, the same run can be undone, and the reason
	// for the original failure survives.
	if err := os.WriteFile(damaged, []byte("old b"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := e.Rollback(context.Background(), id); err != nil {
		t.Fatal(err)
	}
	run, err = e.DB.GetDeployment(id)
	if err != nil || run.Status != "rolled_back" || run.ErrorMessage.String != deployErr.Error() {
		t.Fatalf("original failure was lost: %+v, %v", run, err)
	}
}
