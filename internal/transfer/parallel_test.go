package transfer

import (
	"bufio"
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net"
	"slices"
	"strings"
	"testing"
	"time"

	"quickftp/internal/storage"
)

func TestFilesThatAreAlreadyThereAreNotSent(t *testing.T) {
	e, ftp, p, c := testEngine(t, map[string][]byte{"/site/a.js": []byte("same"), "/site/b.js": []byte("old")})
	id, err := deployNow(context.Background(), e, p, c, []Artifact{artifact(t, "a.js", "same"), artifact(t, "b.js", "new")})
	if err != nil || string(ftp.files["/site/b.js"]) != "new" {
		t.Fatalf("not deployed: %q, %v", ftp.files, err)
	}
	if strings.Contains(strings.Join(ftp.events, " "), "a.js") {
		t.Fatalf("an unchanged file was touched: %v", ftp.events)
	}
	files, err := e.DB.GetDeploymentFiles(id, "upload")
	if err != nil || !slices.ContainsFunc(files, func(f storage.DeploymentFile) bool { return f.RelativePath == "a.js" && f.Status == "verified" }) {
		t.Fatalf("the unchanged file is not in the record: %+v, %v", files, err)
	}

	ftp.events = nil
	id, err = deployNow(context.Background(), e, p, c, []Artifact{artifact(t, "a.js", "same"), artifact(t, "b.js", "new")})
	if err != nil || len(ftp.events) != 0 {
		t.Fatalf("a build that is already live changed the server: %v, %v", ftp.events, err)
	}
	if d, err := e.DB.GetDeployment(id); err != nil || d.Status != "completed" || d.FirstRemoteWriteAt.Valid {
		t.Fatalf("wrong record: %+v, %v", d, err)
	}
}

// refusingFTP refuses to take one file.
type refusingFTP struct {
	*memoryFTP
	refuse string
}

func (r *refusingFTP) Upload(ctx context.Context, p string, src io.Reader) error {
	if strings.Contains(p, r.refuse) {
		return errors.New("552 disk full")
	}
	return r.memoryFTP.Upload(ctx, p, src)
}

func TestLiveFilesStayUntilEverythingIsUploaded(t *testing.T) {
	e, ftp, p, c := testEngine(t, map[string][]byte{"/site/a.js": []byte("old a"), "/site/b.js": []byte("old b")})
	e.Client = &refusingFTP{ftp, "b.js"}
	status := map[string]string{}
	e.OnFileTransfer = func(_, _ int64, _, remote, _ string, _, _ int64, state, _ string) { status[remote] = state }
	id, err := deployNow(context.Background(), e, p, c, []Artifact{artifact(t, "a.js", "new a"), artifact(t, "b.js", "new b")})
	if err == nil {
		t.Fatal("expected a failed run")
	}
	if len(ftp.files) != 2 || string(ftp.files["/site/a.js"]) != "old a" || string(ftp.files["/site/b.js"]) != "old b" {
		t.Fatalf("a failed upload left traces: %q", ftp.files)
	}
	if slices.ContainsFunc(ftp.events, func(s string) bool { return strings.HasPrefix(s, "rename:") || s == "delete:/site/a.js" }) {
		t.Fatalf("a live file was touched: %v", ftp.events)
	}
	if status["/site/a.js"] != "Failed" || status["/site/b.js"] != "Failed" {
		t.Fatalf("files still look active: %v", status)
	}
	if err := e.Rollback(context.Background(), id); err != nil {
		t.Fatal(err)
	}
}

func TestPagesComeLastAndTheSiteIsOfflineOnlyWhileReplacing(t *testing.T) {
	e, ftp, p, c := testEngine(t, map[string][]byte{})
	e.IISOfflinePage, e.IISShutdownDelay = "back soon", time.Millisecond
	if _, err := deployNow(context.Background(), e, p, c, []Artifact{artifact(t, "index.html", "page"), artifact(t, "z.js", "script")}); err != nil {
		t.Fatal(err)
	}
	want := []string{"upload:/site/z.js.quickftp-1.tmp", "upload:/site/index.html.quickftp-1.tmp", "upload:/site/app_offline.htm",
		"rename:/site/z.js.quickftp-1.tmp", "rename:/site/index.html.quickftp-1.tmp", "delete:/site/app_offline.htm"}
	if !slices.Equal(ftp.events, want) {
		t.Fatalf("got  %v\nwant %v", ftp.events, want)
	}
}

func TestDeploymentAndRollbackUseSeveralConnections(t *testing.T) {
	for _, allowed := range []int{0, 1, 2} {
		t.Run(fmt.Sprintf("server allows %d", allowed), func(t *testing.T) {
			server := &fakeFTP{delay: 5 * time.Millisecond, maxConnections: allowed, files: map[string][]byte{"/site/stale.js": []byte("stale")}}
			e, _, p, c := testEngine(t, nil)
			client := startFakeFTP(t, server)
			client.Config.LendMain = true
			e.Client, e.Gate, e.DeleteExtra = client, NewGate(4), true
			var build []Artifact
			for i := range 12 {
				name := fmt.Sprintf("f%d.js", i)
				server.files["/site/"+name] = []byte("old " + name)
				build = append(build, artifact(t, name, "new "+name))
			}
			id, err := deployNow(context.Background(), e, p, c, build)
			if err != nil {
				t.Fatal(err)
			}
			check := func(want string, count int) {
				t.Helper()
				server.mu.Lock()
				defer server.mu.Unlock()
				if len(server.files) != count {
					t.Fatalf("%d files on the server: %q", len(server.files), server.files)
				}
				for i := range 12 {
					name := fmt.Sprintf("f%d.js", i)
					if got := string(server.files["/site/"+name]); got != want+name {
						t.Fatalf("%s holds %q", name, got)
					}
				}
			}
			check("new ", 12)
			server.mu.Lock()
			most := server.mostMoving
			server.mu.Unlock()
			if want := map[int]int{0: 4, 1: 1, 2: 2}[allowed]; most > want || want > 1 && most < 2 {
				t.Fatalf("%d files moved at once, at most %d are allowed", most, want)
			}
			if _, err := e.DB.Conn.Exec(`UPDATE deployments SET status='failed' WHERE id=?`, id); err != nil {
				t.Fatal(err)
			}
			if err := e.Rollback(context.Background(), id); err != nil {
				t.Fatal(err)
			}
			check("old ", 13)
		})
	}
}

// flakyFTP breaks off every first download half way.
type flakyFTP struct {
	*memoryFTP
	calls int
}

func (f *flakyFTP) Download(ctx context.Context, p string, w io.Writer) error {
	if f.calls++; f.calls%2 == 1 {
		_, _ = w.Write([]byte("half"))
		return io.ErrUnexpectedEOF
	}
	return f.memoryFTP.Download(ctx, p, w)
}

func TestInterruptedReadingStartsAgain(t *testing.T) {
	e, ftp, p, c := testEngine(t, map[string][]byte{"/site/a.js": []byte("old")})
	e.Client = &flakyFTP{memoryFTP: ftp}
	if _, err := deployNow(context.Background(), e, p, c, []Artifact{artifact(t, "a.js", "new")}); err != nil {
		t.Fatal(err)
	}
}

// The server takes the end of the TLS stream as no end, like some Windows servers.
func TestUploadDoesNotWaitForAServerThatWaits(t *testing.T) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{SerialNumber: big.NewInt(1), NotAfter: time.Now().Add(time.Hour)}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	config := &tls.Config{Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: key}}}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	got := make(chan []byte, 1)
	go func() {
		raw, err := l.Accept()
		if err != nil {
			return
		}
		defer raw.Close()
		fmt.Fprint(raw, "220 ready\r\n")
		_, _ = raw.Read(make([]byte, 100))
		fmt.Fprint(raw, "234 go\r\n")
		conn := tls.Server(raw, config)
		var data net.Listener
		for in := bufio.NewScanner(conn); in.Scan(); {
			switch cmd, _, _ := strings.Cut(in.Text(), " "); cmd {
			case "PASS":
				fmt.Fprint(conn, "230 in\r\n")
			case "USER":
				fmt.Fprint(conn, "331 password\r\n")
			case "EPSV":
				data, _ = net.Listen("tcp", "127.0.0.1:0")
				fmt.Fprintf(conn, "229 ok (|||%d|)\r\n", data.Addr().(*net.TCPAddr).Port)
			case "MKD":
				fmt.Fprint(conn, "257 made\r\n")
			case "STOR":
				fmt.Fprint(conn, "150 go\r\n")
				c, err := data.Accept()
				if err != nil {
					return
				}
				b, _ := io.ReadAll(tls.Server(c, config))
				_, _ = io.Copy(io.Discard, c)
				c.Close()
				got <- b
				fmt.Fprint(conn, "226 done\r\n")
			default:
				fmt.Fprint(conn, "200 ok\r\n")
			}
		}
	}()
	client := &FTPClient{Config: FTPConfig{Host: "127.0.0.1", Port: l.Addr().(*net.TCPAddr).Port, Protocol: storage.ProtocolFTPSExplicit, Username: "u", Password: "p", ReuseConnection: true}}
	defer client.Close()
	content := bytes.Repeat([]byte("content "), 5000)
	start := time.Now()
	if err := client.Upload(context.Background(), "/site/a.js", bytes.NewReader(content)); err != nil {
		t.Fatal(err)
	}
	if took := time.Since(start); took > 2*time.Second {
		t.Fatalf("the upload took %v", took)
	}
	if !bytes.Equal(<-got, content) {
		t.Fatal("the file arrived incomplete")
	}
}

// After a failed rename the live file is gone, and its temporary file is the only
// new copy. Files whose turn had not come leave nothing behind.
func TestStoppedReplacementKeepsItsOnlyNewCopy(t *testing.T) {
	e, ftp, p, c := testEngine(t, map[string][]byte{"/site/a.js": []byte("old a"), "/site/b.js": []byte("old b")})
	e.Client = &hookedFTP{memoryFTP: ftp, failRename: "/site/a.js"}
	id, err := deployNow(context.Background(), e, p, c, []Artifact{artifact(t, "a.js", "new a"), artifact(t, "b.js", "new b")})
	if err == nil {
		t.Fatal("expected a failed run")
	}
	if string(ftp.files["/site/a.js.quickftp-1.tmp"]) != "new a" || string(ftp.files["/site/b.js"]) != "old b" || len(ftp.files) != 2 {
		t.Fatalf("wrong files on the server: %q", ftp.files)
	}
	e.Client = ftp
	if err := e.Rollback(context.Background(), id); err != nil {
		t.Fatal(err)
	}
	if string(ftp.files["/site/a.js"]) != "old a" || len(ftp.files) != 2 {
		t.Fatalf("not restored: %q", ftp.files)
	}
}
