package transfer

import (
	"context"
	"errors"
	"fmt"
	"net/textproto"
	"path"
	"sync"
	"time"
)

const (
	// A server that refused another connection is asked again after this time.
	laneLimitExpires = 10 * time.Minute
	// Transfers that wait behind a refused login fail with the same answer
	// instead of sending it again, which can lock the account.
	refusedLoginExpires = 30 * time.Second
	listingExpires      = 15 * time.Second
)

var errServerLimit = errors.New("the server allows no further connection")

// lanes are the extra connections of one FTPClient. A control connection moves
// one file at a time, so simultaneous transfers need one connection each.
type lanes struct {
	mu        sync.Mutex
	opening   sync.Mutex
	places    *Gate
	idle      []*FTPClient
	busy      int
	limitedAt time.Time
	useMain   bool
	mainBusy  bool
	refused   error
	refusedAt time.Time
	closed    bool
	listings  map[string]*recentListing
}

type recentListing struct {
	mu    sync.Mutex
	at    time.Time
	names map[string]struct{}
}

// Lane lends a connection to one transfer. It stays open for a while after its
// return. A server that allows fewer connections gets fewer; the rest waits.
func (c *FTPClient) Lane(ctx context.Context) (*FTPClient, func(), error) {
	l := &c.lanes
	l.mu.Lock()
	if l.places == nil {
		l.places = NewGate(maxTransferWorkers)
		l.useMain = c.Config.LendMain
	}
	if !l.limitedAt.IsZero() && time.Since(l.limitedAt) > laneLimitExpires {
		l.limitedAt, l.useMain = time.Time{}, c.Config.LendMain
		l.places.SetLimit(maxTransferWorkers)
	}
	l.mu.Unlock()
	for {
		release, err := l.places.Acquire(ctx)
		if err != nil {
			return nil, nil, err
		}
		lane, err := c.openLane(ctx)
		if err == nil {
			return lane, sync.OnceFunc(func() { c.returnLane(lane); release() }), nil
		}
		release()
		if !errors.Is(err, errServerLimit) {
			return nil, nil, err
		}
	}
}

func (c *FTPClient) idleLane() *FTPClient {
	l := &c.lanes
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.useMain && !l.mainBusy && c.live.Load() {
		l.mainBusy = true
		l.busy++
		return c
	}
	for len(l.idle) > 0 {
		lane := l.idle[len(l.idle)-1]
		l.idle = l.idle[:len(l.idle)-1]
		if lane.live.Load() {
			l.busy++
			return lane
		}
	}
	return nil
}

func (c *FTPClient) openLane(ctx context.Context) (*FTPClient, error) {
	if lane := c.idleLane(); lane != nil {
		return lane, nil
	}
	l := &c.lanes
	l.opening.Lock()
	defer l.opening.Unlock()
	if lane := c.idleLane(); lane != nil {
		return lane, nil
	}
	l.mu.Lock()
	refused := l.refused
	if time.Since(l.refusedAt) > refusedLoginExpires {
		refused = nil
	}
	l.mu.Unlock()
	if refused != nil {
		return nil, refused
	}

	lane := &FTPClient{Config: c.Config, main: c}
	lane.Config.ReuseConnection = true
	err := lane.Test(ctx)
	if ctx.Err() != nil {
		_ = lane.Close()
		return nil, ctx.Err()
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if err == nil {
		l.busy++
		return lane, nil
	}
	others := l.busy
	for _, lane := range l.idle {
		if lane.live.Load() {
			others++
		}
	}
	if others == 0 && c.live.Load() && !l.useMain {
		// The connection of the file browser is the only one allowed.
		l.useMain, others = true, 1
	}
	if others > 0 {
		// The same login works on another connection, so this is about their number.
		l.limitedAt = time.Now()
		l.places.SetLimit(others)
		if c.OnNotice != nil {
			c.OnNotice(fmt.Sprintf("The server refused another connection, so at most %d file(s) are transferred at the same time: %v", others, err))
		}
		return nil, errServerLimit
	}
	var reply *textproto.Error
	if errors.As(err, &reply) && reply.Code >= 500 {
		l.refused, l.refusedAt = err, time.Now()
	}
	return nil, err
}

func (c *FTPClient) returnLane(lane *FTPClient) {
	l := &c.lanes
	l.mu.Lock()
	l.busy--
	closed := l.closed
	if lane == c {
		l.mainBusy = false
	}
	if lane != c && !closed {
		l.idle = append(l.idle, lane)
	}
	l.mu.Unlock()
	if lane != c && closed {
		_ = lane.Close()
	}
}

func (c *FTPClient) closeLanes() {
	l := &c.lanes
	l.mu.Lock()
	l.closed = true
	idle := l.idle
	l.idle = nil
	l.mu.Unlock()
	for _, lane := range idle {
		_ = lane.Close()
	}
}

// Occupied reports whether a remote file exists. Listing the whole folder for
// every file of a folder upload is slow, so the server is asked for the size of
// this file. SIZE also fails for other reasons than a missing file; that is why
// a recent listing must agree before a file counts as missing.
func (c *FTPClient) Occupied(ctx context.Context, name string) (bool, error) {
	_, sizeErr := c.FileSize(ctx, name)
	if sizeErr == nil {
		return true, nil
	}
	if ctx.Err() != nil {
		return false, ctx.Err()
	}
	var reply *textproto.Error
	missing := errors.Is(sizeErr, ErrNotFound) || errors.As(sizeErr, &reply) && reply.Code == 550

	main := c
	if c.main != nil {
		main = c.main
	}
	dir := path.Dir(name)
	l := &main.lanes
	l.mu.Lock()
	if l.listings == nil || len(l.listings) > 1000 {
		l.listings = make(map[string]*recentListing)
	}
	recent := l.listings[dir]
	if recent == nil {
		recent = &recentListing{}
		l.listings[dir] = recent
	}
	l.mu.Unlock()

	recent.mu.Lock()
	defer recent.mu.Unlock()
	if missing && time.Since(recent.at) < listingExpires {
		if _, listed := recent.names[name]; !listed {
			return false, nil
		}
	}
	files, err := c.ListDirectory(ctx, dir)
	if err != nil && !errors.Is(err, ErrNotFound) {
		return false, err
	}
	recent.names = make(map[string]struct{}, len(files))
	for _, f := range files {
		recent.names[f.Path] = struct{}{}
	}
	recent.at = time.Now()
	_, listed := recent.names[name]
	return listed, nil
}
