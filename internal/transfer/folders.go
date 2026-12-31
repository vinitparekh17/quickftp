package transfer

import (
	"path"
	"sync"
	"time"
)

// folderFresh is how long a folder counts as existing after it was seen. Asking
// again costs several round trips for every file.
const folderFresh = 30 * time.Second

// folders are the remote folders that a client and its lanes have seen lately.
type folders struct {
	mu   sync.Mutex
	seen map[string]time.Time
}

func (c *FTPClient) folders() *folders {
	if c.main != nil {
		return &c.main.known
	}
	return &c.known
}

func (f *folders) has(dir string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	at, ok := f.seen[dir]
	return ok && time.Since(at) < folderFresh
}

// confirm records a folder that exists; the folders above it exist as well.
func (f *folders) confirm(dir string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.seen == nil || len(f.seen) > 10000 {
		f.seen = make(map[string]time.Time)
	}
	for now := time.Now(); dir != "/" && dir != "." && dir != ""; dir = path.Dir(dir) {
		f.seen[dir] = now
	}
}

// forget is called when a file or folder was moved or deleted.
func (f *folders) forget(target string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for dir := range f.seen {
		if dir == target || isBelow(dir, target) {
			delete(f.seen, dir)
		}
	}
}
