package transfer

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"net"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"quickftp/internal/storage"
)

// fakeFTP is a small FTP server that counts what matters for speed and safety.
type fakeFTP struct {
	mu             sync.Mutex
	files          map[string][]byte
	password       string
	maxConnections int
	noSize         bool
	delay          time.Duration // while a file is moving

	connections, moving, mostMoving int
	logins, lists                   int
}

func startFakeFTP(t *testing.T, f *fakeFTP) *FTPClient {
	t.Helper()
	if f.files == nil {
		f.files = map[string][]byte{}
	}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	go func() {
		for {
			conn, err := l.Accept()
			if err != nil {
				return
			}
			go f.serve(conn)
		}
	}()
	client := &FTPClient{Config: FTPConfig{Host: "127.0.0.1", Port: l.Addr().(*net.TCPAddr).Port, Protocol: storage.ProtocolFTP, Username: "u", Password: "right", ReuseConnection: true, ForceListHidden: true}}
	t.Cleanup(func() { client.Close() })
	return client
}

func (f *fakeFTP) serve(conn net.Conn) {
	defer conn.Close()
	f.mu.Lock()
	f.connections++
	f.mu.Unlock()
	defer func() { f.mu.Lock(); f.connections--; f.mu.Unlock() }()
	say := func(format string, args ...any) { fmt.Fprintf(conn, format+"\r\n", args...) }
	say("220 ready")
	var data net.Listener
	move := func(run func(net.Conn)) {
		say("150 go")
		c, err := data.Accept()
		data.Close()
		if err != nil {
			return
		}
		run(c)
		c.Close()
		say("226 done")
	}
	in := bufio.NewScanner(conn)
	from := ""
	for in.Scan() {
		cmd, arg, _ := strings.Cut(in.Text(), " ")
		f.mu.Lock()
		content, exists := f.files[arg]
		f.mu.Unlock()
		switch cmd {
		case "USER":
			say("331 password")
		case "PASS":
			f.mu.Lock()
			f.logins++
			full := f.maxConnections > 0 && f.connections > f.maxConnections
			wrong := f.password != "" && arg != f.password
			f.mu.Unlock()
			if full {
				say("530 too many connections")
			} else if wrong {
				say("530 login incorrect")
			} else {
				say("230 in")
			}
		case "EPSV":
			data, _ = net.Listen("tcp", "127.0.0.1:0")
			say("229 ok (|||%d|)", data.Addr().(*net.TCPAddr).Port)
		case "MKD", "PWD":
			say("257 \"/site\"")
		case "SIZE":
			if f.noSize {
				say("502 not implemented")
			} else if exists {
				say("213 %d", len(content))
			} else {
				say("550 Could not get file size.")
			}
		case "LIST":
			dir := strings.TrimPrefix(arg, "-a ")
			move(func(c net.Conn) {
				f.mu.Lock()
				defer f.mu.Unlock()
				f.lists++
				for name, b := range f.files {
					if path.Dir(name) == dir {
						fmt.Fprintf(c, "-rw-r--r-- 1 u u %d Jan 01 2026 %s\r\n", len(b), path.Base(name))
					}
				}
			})
		case "STOR", "RETR":
			f.mu.Lock()
			f.moving++
			f.mostMoving = max(f.mostMoving, f.moving)
			f.mu.Unlock()
			move(func(c net.Conn) {
				time.Sleep(f.delay)
				if cmd == "RETR" {
					c.Write(content)
				} else {
					b, _ := io.ReadAll(c)
					f.mu.Lock()
					f.files[arg] = b
					f.mu.Unlock()
				}
				f.mu.Lock()
				f.moving--
				f.mu.Unlock()
			})
		case "RNFR":
			from = arg
			say("350 to?")
		case "DELE", "RNTO":
			f.mu.Lock()
			if cmd == "RNTO" {
				f.files[arg] = f.files[from]
				arg = from
			}
			delete(f.files, arg)
			f.mu.Unlock()
			say("250 done")
		case "QUIT":
			say("221 bye")
			return
		default:
			say("200 ok")
		}
	}
}

func uploadFolder(t *testing.T, m *ActivityManager, client ActivityClient, count int, policy string) []Activity {
	t.Helper()
	dir := t.TempDir()
	var requests []UploadRequest
	for i := range count {
		local := filepath.Join(dir, fmt.Sprintf("%02d", i))
		if err := os.WriteFile(local, []byte("content"), 0600); err != nil {
			t.Fatal(err)
		}
		requests = append(requests, UploadRequest{RemotePath: fmt.Sprintf("/site/%02d", i), LocalPath: local})
	}
	jobs, err := m.AddUploads(1, "test", requests, policy, client, NewTransferBatch("folder"))
	if err != nil {
		t.Fatal(err)
	}
	return jobs
}

func TestSimultaneousTransfersUseTheirOwnConnections(t *testing.T) {
	server := &fakeFTP{delay: 30 * time.Millisecond}
	client := startFakeFTP(t, server)
	m := OpenActivityManager("", NewGate(3))
	defer m.Close()
	for _, job := range uploadFolder(t, m, client, 12, "Ask") {
		waitStatus(t, m, job.ID, "Completed")
	}
	server.mu.Lock()
	defer server.mu.Unlock()
	if server.mostMoving != 3 || server.logins != 3 {
		t.Fatalf("%d files moved at once over %d logins, want 3 and 3", server.mostMoving, server.logins)
	}
	if server.lists > 3 {
		t.Fatalf("the folder was listed %d times for 12 files", server.lists)
	}
}

func TestServerThatAllowsFewerConnectionsGetsFewer(t *testing.T) {
	for _, browsing := range []bool{false, true} {
		t.Run(fmt.Sprintf("browsing=%v", browsing), func(t *testing.T) {
			server := &fakeFTP{maxConnections: 1, delay: 5 * time.Millisecond}
			client := startFakeFTP(t, server)
			notices := 0
			client.OnNotice = func(string) { notices++ }
			if browsing {
				if _, err := client.ListDirectory(context.Background(), "/site"); err != nil {
					t.Fatal(err)
				}
			}
			m := OpenActivityManager("", NewGate(3))
			defer m.Close()
			for _, job := range uploadFolder(t, m, client, 8, "Ask") {
				waitStatus(t, m, job.ID, "Completed")
			}
			server.mu.Lock()
			defer server.mu.Unlock()
			if server.mostMoving != 1 || server.logins > 3 || notices == 0 {
				t.Fatalf("%d at once, %d logins, %d notices", server.mostMoving, server.logins, notices)
			}
		})
	}
}

func TestRefusedLoginIsNotSentForEveryFile(t *testing.T) {
	server := &fakeFTP{password: "other"}
	client := startFakeFTP(t, server)
	m := OpenActivityManager("", NewGate(5))
	defer m.Close()
	for _, job := range uploadFolder(t, m, client, 20, "Ask") {
		waitStatus(t, m, job.ID, "Failed")
	}
	server.mu.Lock()
	defer server.mu.Unlock()
	if server.logins != 1 {
		t.Fatalf("the refused password was sent %d times", server.logins)
	}
}

func TestExistingRemoteFileIsNeverOverwrittenUnasked(t *testing.T) {
	for _, noSize := range []bool{false, true} {
		t.Run(fmt.Sprintf("noSize=%v", noSize), func(t *testing.T) {
			server := &fakeFTP{noSize: noSize, files: map[string][]byte{"/site/01": []byte("theirs")}}
			client := startFakeFTP(t, server)
			m := OpenActivityManager("", NewGate(2))
			defer m.Close()
			jobs := uploadFolder(t, m, client, 3, "Ask")
			waitStatus(t, m, jobs[0].ID, "Completed")
			waitStatus(t, m, jobs[2].ID, "Completed")
			waitStatus(t, m, jobs[1].ID, "Waiting")
			// The folder was just listed; a file that appears now must still be noticed.
			server.mu.Lock()
			server.files["/site/02"] = []byte("just added")
			server.mu.Unlock()
			again := uploadFolder(t, m, client, 3, "Rename")
			waitStatus(t, m, again[2].ID, "Completed")
			if err := m.ResolveConflict(jobs[1].ID, "Skip"); err != nil {
				t.Fatal(err)
			}
			waitStatus(t, m, jobs[1].ID, "Skipped")
			server.mu.Lock()
			defer server.mu.Unlock()
			if string(server.files["/site/01"]) != "theirs" || string(server.files["/site/02"]) != "just added" || string(server.files["/site/02 (1)"]) != "content" {
				t.Fatalf("remote files: %q", server.files)
			}
		})
	}
}

func TestQueueRunsInTheOrderItIsShown(t *testing.T) {
	gate := NewGate(1)
	hold, err := gate.Acquire(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	m := OpenActivityManager("", gate)
	defer m.Close()
	var mu sync.Mutex
	var started []string
	m.OnChange = func(a Activity) {
		if a.Status == "Running" && a.Bytes == 0 {
			mu.Lock()
			started = append(started, a.ID)
			mu.Unlock()
		}
	}
	client := &activityMock{files: map[string][]byte{"/site/03": []byte("exists"), "/d": []byte("abc")}}
	jobs := uploadFolder(t, m, client, 8, "Ask")
	down, err := m.AddDownload(1, "test", "/d", filepath.Join(t.TempDir(), "d"), 3, "Ask", client)
	if err != nil {
		t.Fatal(err)
	}
	hold()
	waitStatus(t, m, jobs[3].ID, "Waiting")
	waitStatus(t, m, down.ID, "Completed")

	hold, _ = gate.Acquire(context.Background())
	later := uploadFolder(t, m, &activityMock{files: map[string][]byte{}}, 3, "Ask")
	if err := m.ResolveConflict(jobs[3].ID, "Overwrite"); err != nil {
		t.Fatal(err)
	}
	hold()
	waitStatus(t, m, later[2].ID, "Completed")
	want := []string{}
	for _, a := range slices.Concat(jobs[:3], jobs[4:], []Activity{down}, jobs[3:4], later) {
		want = append(want, a.ID)
	}
	mu.Lock()
	defer mu.Unlock()
	if !slices.Equal(started, want) {
		t.Fatalf("started\n%v\nwant\n%v", started, want)
	}
}

func TestGateServesInOrderAndForgetsCancelledWaiters(t *testing.T) {
	g := NewGate(1)
	hold, _ := g.Acquire(context.Background())
	var mu sync.Mutex
	var order bytes.Buffer
	var wg sync.WaitGroup
	queue := func(name string, ctx context.Context) {
		before := func() int { g.mu.Lock(); defer g.mu.Unlock(); return g.waiting.Len() }
		n := before()
		wg.Go(func() {
			release, err := g.Acquire(ctx)
			if err != nil {
				return
			}
			mu.Lock()
			order.WriteString(name)
			mu.Unlock()
			release()
		})
		for before() == n {
			time.Sleep(time.Millisecond)
		}
	}
	cancelled, cancel := context.WithCancel(context.Background())
	queue("a", context.Background())
	queue("x", cancelled)
	queue("b", context.Background())
	queue("c", context.Background())
	cancel()
	time.Sleep(10 * time.Millisecond)
	hold()
	wg.Wait()
	if order.String() != "abc" || g.active != 0 {
		t.Fatalf("order %q, %d active", order.String(), g.active)
	}
}

func TestProgressSurvivesACrashSoonAfter(t *testing.T) {
	file := filepath.Join(t.TempDir(), "queue.json")
	m := OpenActivityManager(file, NewGate(1))
	defer m.Close()
	client := &activityMock{files: map[string][]byte{}}
	for _, job := range uploadFolder(t, m, client, 3, "Ask") {
		waitStatus(t, m, job.ID, "Completed")
	}
	time.Sleep(700 * time.Millisecond)
	// Another start without Close, as after a crash.
	if left := OpenActivityManager(file, NewGate(1)).List(); len(left) != 0 {
		t.Fatalf("finished files are reported as interrupted: %+v", left)
	}
}
