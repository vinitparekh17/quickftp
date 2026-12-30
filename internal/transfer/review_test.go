package transfer

import (
	"context"
	"io"
	"os"
	"slices"
	"strings"
	"testing"
	"time"
)

func site() map[string][]byte {
	return map[string][]byte{
		"/site/index.html": []byte("old"), "/site/old.js": []byte("stale"), "/site/web.config": []byte("settings"),
		"/site/logs/today.log": []byte("1"), "/site/INDEX.HTML": []byte("other case"),
	}
}

func reviewEngine(t *testing.T) (*Engine, *memoryFTP, *Review) {
	t.Helper()
	e, ftp, _, _ := testEngine(t, site())
	e.Keep = func(rel string) (bool, error) { return strings.HasSuffix(rel, ".config"), nil }
	e.Excluded = func(rel string) (bool, error) { return strings.HasPrefix(rel, "logs/"), nil }
	r, err := e.Prepare(context.Background(), []Artifact{artifact(t, "index.html", "new"), artifact(t, "app.js", "app")})
	if err != nil {
		t.Fatal(err)
	}
	return e, ftp, r
}

func TestPrepareListsEveryFileAndWritesNothing(t *testing.T) {
	_, ftp, r := reviewEngine(t)
	if len(ftp.events) != 0 {
		t.Fatalf("preparing changed the server: %v", ftp.events)
	}
	got := []string{}
	for _, f := range r.Files {
		got = append(got, f.Path+" "+string(f.Change)+" "+string(f.Protected))
	}
	want := []string{"INDEX.HTML extra same_name", "app.js new ", "index.html replaced ", "logs/today.log extra excluded", "old.js extra ", "web.config extra keep"}
	if !slices.Equal(got, want) {
		t.Fatalf("got %q", got)
	}
	for deleteExtra, want := range map[bool][4]int{false: {1, 1, 0, 4}, true: {1, 1, 1, 3}} {
		added, replaced, deleted, kept := r.Counts(deleteExtra)
		if got := [4]int{added, replaced, deleted, kept}; got != want {
			t.Fatalf("delete %v: %v", deleteExtra, got)
		}
	}
}

func TestRecheckReportsWhatMatters(t *testing.T) {
	for name, tc := range map[string]struct {
		change      func(map[string][]byte)
		deleteExtra bool
		want        string
	}{
		"nothing":                         {func(map[string][]byte) {}, true, ""},
		"added file":                      {func(f map[string][]byte) { f["/site/x.js"] = nil }, false, "x.js was added"},
		"added where the build writes":    {func(f map[string][]byte) { f["/site/app.js"] = nil }, false, "app.js was added"},
		"replaced file changed":           {func(f map[string][]byte) { f["/site/index.html"] = []byte("hand edit") }, false, "index.html was changed"},
		"replaced file gone":              {func(f map[string][]byte) { delete(f, "/site/index.html") }, false, "index.html was removed"},
		"extra file gone":                 {func(f map[string][]byte) { delete(f, "/site/old.js") }, false, "old.js was removed"},
		"file to delete changed":          {func(f map[string][]byte) { f["/site/old.js"] = []byte("in use again") }, true, "old.js was changed"},
		"kept file changed":               {func(f map[string][]byte) { f["/site/old.js"] = []byte("in use again") }, false, ""},
		"files that rules protect change": {func(f map[string][]byte) { f["/site/logs/b.log"] = nil; f["/site/a.config"] = nil }, true, ""},
	} {
		t.Run(name, func(t *testing.T) {
			e, ftp, r := reviewEngine(t)
			e.DeleteExtra = tc.deleteExtra
			tc.change(ftp.files)
			now, changes, err := e.Recheck(context.Background(), r)
			if err != nil || strings.Join(changes, ", ") != tc.want {
				t.Fatalf("got %q, %v", changes, err)
			}
			if len(ftp.events) != 0 {
				t.Fatalf("checking changed the server: %v", ftp.events)
			}
			if _, again, err := e.Recheck(context.Background(), now); err != nil || len(again) != 0 {
				t.Fatalf("the new review is not current: %v, %v", again, err)
			}
		})
	}
}

func TestRecheckComparesTimes(t *testing.T) {
	noon := time.Date(2026, 1, 2, 12, 0, 0, 0, time.UTC)
	later := noon.Add(time.Minute)
	if !differs(RemoteFile{Size: 1, Modified: &noon}, RemoteFile{Size: 1, Modified: &later}) {
		t.Fatal("a newer file of the same size was missed")
	}
	if differs(RemoteFile{Size: 1, Modified: &noon}, RemoteFile{Size: 1}) {
		t.Fatal("a server that leaves the time out changed nothing")
	}
}

func TestRecheckRefusesAnotherBuild(t *testing.T) {
	e, _, r := reviewEngine(t)
	if err := os.WriteFile(r.files[0].LocalPath, []byte("built again"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := e.Recheck(context.Background(), r); err == nil || !strings.Contains(err.Error(), "the build changed after the review") {
		t.Fatalf("got %v", err)
	}
}

// busyFTP changes the site while a backup is being made.
type busyFTP struct {
	*memoryFTP
	during func()
}

func (b *busyFTP) Download(ctx context.Context, p string, w io.Writer) error {
	err := b.memoryFTP.Download(ctx, p, w)
	if b.during != nil {
		b.during()
	}
	return err
}

func TestChangeDuringBackupStopsBeforeTheFirstWrite(t *testing.T) {
	for name, tc := range map[string]struct {
		change func(map[string][]byte)
		stops  string
	}{
		"file to replace": {func(f map[string][]byte) { f["/site/index.html"] = []byte("hand edit") }, "index.html was changed"},
		"file to delete":  {func(f map[string][]byte) { f["/site/old.js"] = []byte("hand edit") }, "old.js was changed"},
		"new upload":      {func(f map[string][]byte) { f["/site/photo.jpg"] = nil }, ""},
	} {
		t.Run(name, func(t *testing.T) {
			e, ftp, r := reviewEngine(t)
			e.DeleteExtra = true
			e.Client = &busyFTP{ftp, func() { tc.change(ftp.files) }}
			id, err := e.Deploy(context.Background(), 1, 1, r)
			if tc.stops == "" {
				if err != nil {
					t.Fatal(err)
				}
				if _, ok := ftp.files["/site/photo.jpg"]; !ok {
					t.Fatal("a file that was never reviewed was deleted")
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.stops) {
				t.Fatalf("got %v", err)
			}
			if len(ftp.events) != 0 {
				t.Fatalf("the server was changed: %v", ftp.events)
			}
			if d, err := e.DB.GetDeployment(id); err != nil || d.Status != "failed" || d.FirstRemoteWriteAt.Valid {
				t.Fatalf("wrong record: %+v, %v", d, err)
			}
		})
	}
}

func TestDeployKeepsSameNameInOtherLetters(t *testing.T) {
	e, ftp, r := reviewEngine(t)
	e.DeleteExtra = true
	if _, err := e.Deploy(context.Background(), 1, 1, r); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]bool{"INDEX.HTML": true, "web.config": true, "logs/today.log": true, "old.js": false} {
		if _, ok := ftp.files["/site/"+name]; ok != want {
			t.Errorf("%s on the server: %v", name, ok)
		}
	}
}

func TestDeployNeedsAReview(t *testing.T) {
	e, ftp, _ := reviewEngine(t)
	if _, err := e.Deploy(context.Background(), 1, 1, nil); err == nil || len(ftp.events) != 0 {
		t.Fatalf("deployed without a review: %v", err)
	}
}
