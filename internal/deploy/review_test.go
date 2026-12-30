package deploy

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/textproto"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"quickftp/internal/storage"
	"quickftp/internal/transfer"
)

// memoryServer is a server that counts what is written to it.
type memoryServer struct {
	files  map[string]string
	writes int
	refuse error
}

func (m *memoryServer) List(context.Context, string) ([]transfer.RemoteFile, error) {
	var out []transfer.RemoteFile
	for name, content := range m.files {
		out = append(out, transfer.RemoteFile{Path: name, Size: int64(len(content))})
	}
	return out, nil
}
func (m *memoryServer) Download(_ context.Context, name string, w io.Writer) error {
	content, ok := m.files[name]
	if !ok {
		return transfer.ErrNotFound
	}
	_, err := io.WriteString(w, content)
	return err
}
func (m *memoryServer) Upload(_ context.Context, name string, r io.Reader) error {
	m.writes++
	if m.refuse != nil {
		return m.refuse
	}
	content, err := io.ReadAll(r)
	m.files[name] = string(content)
	return err
}
func (m *memoryServer) Rename(_ context.Context, from, to string) error {
	m.writes++
	m.files[to] = m.files[from]
	delete(m.files, from)
	return nil
}
func (m *memoryServer) Delete(_ context.Context, name string) error {
	m.writes++
	delete(m.files, name)
	return nil
}

type world struct {
	*Service
	server     *memoryServer
	connection *storage.Connection
	project    *storage.Project
}

func newWorld(t *testing.T, change func(*storage.Connection)) *world {
	t.Helper()
	db, err := storage.OpenDB(filepath.Join(t.TempDir(), "service.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	w := &world{server: &memoryServer{files: map[string]string{"/site/index.html": "old", "/site/old.js": "stale"}}}
	w.project = &storage.Project{Name: "p", Type: "angular", LocalPath: t.TempDir(), OutputRelPath: "dist"}
	w.build(t, "new")
	if err := db.SaveProject(w.project); err != nil {
		t.Fatal(err)
	}
	c := &storage.Connection{Name: "Acme live", Host: "ftp.acme.example", Port: 21, Protocol: storage.ProtocolFTPSExplicit, TLSVerify: true, Username: "u", RemoteRoot: "/site", CredTargetKey: "k", Environment: "prod"}
	if change != nil {
		change(c)
	}
	if err := db.CreateConnection(c); err != nil {
		t.Fatal(err)
	}
	if w.connection, err = db.GetConnectionByName(c.Name); err != nil {
		t.Fatal(err)
	}
	w.Service = &Service{DB: db, Credentials: testCredentials{}, BackupRoot: t.TempDir(), connect: func(storage.RunTarget, string) transfer.Client { return w.server }}
	return w
}

func (w *world) build(t *testing.T, content string) {
	t.Helper()
	out := filepath.Join(w.project.LocalPath, "dist")
	if err := os.MkdirAll(out, 0700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"index.html", "app.js"} {
		if err := os.WriteFile(filepath.Join(out, name), []byte(content+name), 0600); err != nil {
			t.Fatal(err)
		}
	}
}

func (w *world) prepare(t *testing.T) *Review {
	t.Helper()
	r, id, err := w.Prepare(context.Background(), "p", "Acme live")
	if err != nil || id != 0 {
		t.Fatalf("prepare: run %d, %v", id, err)
	}
	return r
}

func (w *world) runs(t *testing.T) []storage.Deployment {
	t.Helper()
	runs, err := w.DB.ListDeployments(10)
	if err != nil {
		t.Fatal(err)
	}
	return runs
}

// refused checks that a deployment was stopped before anything was written.
func (w *world) refused(t *testing.T, r *Review, a Approval, want string) {
	t.Helper()
	id, err := w.Execute(context.Background(), r, a)
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("want %q, got %v", want, err)
	}
	if w.server.writes != 0 || id != 0 || len(w.runs(t)) != 0 {
		t.Fatalf("not stopped in time: %d writes, run %d", w.server.writes, id)
	}
}

var named = Approval{ConfirmedName: "acme LIVE "}

func TestFileAddedAfterTheReviewStopsTheRun(t *testing.T) {
	w := newWorld(t, nil)
	r := w.prepare(t)
	w.server.files["/site/hotfix.js"] = "added by hand"
	_, err := w.Execute(context.Background(), r, named)
	var changed *ChangedError
	if !errors.As(err, &changed) || len(changed.Changes) != 1 || changed.Changes[0] != "hotfix.js was added" {
		t.Fatalf("got %v", err)
	}
	if w.server.writes != 0 || len(w.runs(t)) != 0 {
		t.Fatalf("%d writes and %d runs", w.server.writes, len(w.runs(t)))
	}
	id, err := w.Execute(context.Background(), changed.Review, named)
	if err != nil {
		t.Fatalf("the new review was not accepted: %v", err)
	}
	run, err := w.DB.GetDeployment(id)
	if err != nil || run.Status != "completed" || run.Reviewed == nil || *run.Reviewed != (storage.ReviewedFiles{New: 1, Replaced: 1, Kept: 2}) {
		t.Fatalf("wrong record: %+v %+v, %v", run, run.Reviewed, err)
	}
	if w.server.files["/site/hotfix.js"] == "" || w.server.files["/site/index.html"] != "newindex.html" {
		t.Fatalf("wrong files on the server: %v", w.server.files)
	}
}

func TestProductionCannotStartUnreviewedOrUnconfirmed(t *testing.T) {
	w := newWorld(t, nil)
	w.refused(t, nil, named, "not reviewed")
	w.refused(t, &Review{Project: *w.project, Connection: *w.connection}, named, "not reviewed")
	r := w.prepare(t)
	w.refused(t, r, Approval{}, `type the name "Acme live"`)
	w.refused(t, r, Approval{ConfirmedName: "Acme test"}, `type the name "Acme live"`)
	w.refused(t, r, Approval{ConfirmedName: "Acme live", Options: Options{DeleteExtra: true}}, "would delete 1")
	if _, err := w.Execute(context.Background(), r, Approval{ConfirmedName: "Acme live", Options: Options{DeleteExtra: true}, Deletes: 1}); err != nil {
		t.Fatal(err)
	}
	if _, ok := w.server.files["/site/old.js"]; ok {
		t.Fatal("the approved file was not deleted")
	}
}

func TestProductionRulesNeedAnException(t *testing.T) {
	for _, tc := range []struct {
		rule, want string
		change     func(*storage.Connection)
		mode       transfer.BackupMode
	}{
		{RulePlainFTP, "plain FTP", func(c *storage.Connection) { c.Protocol = storage.ProtocolFTP }, ""},
		{RuleCertificate, "certificate", func(c *storage.Connection) { c.TLSVerify = false }, ""},
		{RuleNoBackup, "no backup", nil, transfer.WithoutBackup},
	} {
		t.Run(tc.rule, func(t *testing.T) {
			w := newWorld(t, tc.change)
			r, approval := w.prepare(t), named
			approval.BackupMode = tc.mode
			w.refused(t, r, approval, tc.want)
			if err := w.DB.AllowException(w.connection.ID, tc.rule, "  "); err == nil {
				t.Fatal("an exception without a reason was accepted")
			}
			if err := w.DB.AllowException(w.connection.ID, tc.rule, "the host offers\nnothing else"); err != nil {
				t.Fatal(err)
			}
			id, err := w.Execute(context.Background(), r, approval)
			if err != nil {
				t.Fatal(err)
			}
			if run, _ := w.DB.GetDeployment(id); !strings.Contains(run.Exceptions, "Reason: the host offers nothing else") {
				t.Fatalf("the exception was not recorded: %q", run.Exceptions)
			}
			// Another server needs its own decision.
			w.connection.Host = "new.acme.example"
			if err := w.DB.UpdateConnection(w.connection); err != nil {
				t.Fatal(err)
			}
			if rules, err := w.brokenRules(w.connection, tc.mode); err != nil || len(rules) != 1 || rules[0].Exception != nil {
				t.Fatalf("the exception moved to another server: %+v, %v", rules, err)
			}
		})
	}
	t.Run("other environments", func(t *testing.T) {
		w := newWorld(t, func(c *storage.Connection) { c.Environment, c.Protocol = "test", storage.ProtocolFTP })
		if _, err := w.Execute(context.Background(), w.prepare(t), Approval{Options: Options{BackupMode: transfer.WithoutBackup}}); err != nil {
			t.Fatal(err)
		}
	})
}

func TestEditsAfterTheReviewStopTheRun(t *testing.T) {
	t.Run("connection", func(t *testing.T) {
		w := newWorld(t, nil)
		r := w.prepare(t)
		w.connection.RemoteRoot = "/elsewhere"
		if err := w.DB.UpdateConnection(w.connection); err != nil {
			t.Fatal(err)
		}
		w.refused(t, r, named, "connection was changed")
	})
	t.Run("project", func(t *testing.T) {
		w := newWorld(t, nil)
		r := w.prepare(t)
		w.project.ID, w.project.ArtifactRulesJSON = r.Project.ID, `{"keep":[]}`
		if err := w.DB.SaveProject(w.project); err != nil {
			t.Fatal(err)
		}
		w.refused(t, r, named, "project was changed")
	})
	t.Run("build", func(t *testing.T) {
		w := newWorld(t, nil)
		r := w.prepare(t)
		w.build(t, "newer")
		id, err := w.Execute(context.Background(), r, named)
		if err == nil || !strings.Contains(err.Error(), "the build changed") || w.server.writes != 0 {
			t.Fatalf("got %v after %d writes", err, w.server.writes)
		}
		if run, err := w.DB.GetDeployment(id); err != nil || run.Status != "failed" || run.FirstRemoteWriteAt.Valid {
			t.Fatalf("wrong record: %+v, %v", run, err)
		}
	})
}

func TestCancelledPreparationLeavesNoRun(t *testing.T) {
	w := newWorld(t, nil)
	ctx, cancel := context.WithCancel(context.Background())
	w.PhaseLog = func(phase string) {
		if phase == "planning" {
			cancel()
		}
	}
	if r, id, err := w.Prepare(ctx, "p", "Acme live"); !errors.Is(err, context.Canceled) || r != nil || id != 0 {
		t.Fatalf("got %v, run %d, %v", r, id, err)
	}
	if len(w.runs(t)) != 0 {
		t.Fatal("a cancelled preparation is in the history")
	}
}

func TestCommitIsRecorded(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	w := newWorld(t, nil)
	if r := w.prepare(t); r.Source.Hash != "" || !strings.Contains(r.SourceNote, "not in a git repository") {
		t.Fatalf("got %+v, %q", r.Source, r.SourceNote)
	}
	git := func(args ...string) string {
		out, err := exec.Command("git", append([]string{"-C", w.project.LocalPath, "-c", "user.name=t", "-c", "user.email=t@example.invalid", "-c", "commit.gpgsign=false"}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	git("init", "-q", "-b", "main")
	git("commit", "-q", "--allow-empty", "-m", "Ship it")
	id, err := w.Execute(context.Background(), w.prepare(t), named)
	if err != nil {
		t.Fatal(err)
	}
	want := storage.SourceCommit{Hash: git("rev-parse", "HEAD"), Branch: "main", Subject: "Ship it"}
	if run, err := w.DB.GetDeployment(id); err != nil || run.Source != want {
		t.Fatalf("got %+v, %v", run.Source, err)
	}
}

func TestAppServiceRefusalIsExplained(t *testing.T) {
	refused := &textproto.Error{Code: 550, Msg: "Access is denied"}
	for host, want := range map[string]bool{"waws-prod-am2-001.ftp.azurewebsites.windows.net": true, "ftp.acme.example": false, "azurewebsites.net.acme.example": false} {
		t.Run(host, func(t *testing.T) {
			w := newWorld(t, func(c *storage.Connection) { c.Host = host })
			w.server.refuse = refused
			id, err := w.Execute(context.Background(), w.prepare(t), named)
			if !errors.Is(err, refused) || strings.Contains(err.Error(), "read-only package") != want {
				t.Fatalf("got %v", err)
			}
			if run, _ := w.DB.GetDeployment(id); run.ErrorMessage.String != err.Error() {
				t.Fatalf("stored %q", run.ErrorMessage.String)
			}
		})
	}
	login := explainRefusal("a.azurewebsites.net", false, fmt.Errorf("FTP login: %w", &textproto.Error{Code: 530, Msg: "User cannot log in"}))
	if !strings.Contains(login.Error(), "FTP publishing is switched off") {
		t.Fatalf("got %v", login)
	}
}
