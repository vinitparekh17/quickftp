package transfer

import (
	"context"
	"errors"
	"io"
	"sync"
	"time"
)

// each does work for every index from 0 to count-1, several at the same time if
// the client can lend connections. A distant server makes this decisive: a small
// file costs a dozen round trips and hardly any bandwidth. The engine given to
// work has its own connection and holds a place in the gate.
//
// The first failure stops work that has not started, cancels the rest and is
// returned after all of it has ended.
func (e *Engine) each(ctx context.Context, count int, work func(ctx context.Context, e *Engine, i int) error) error {
	lender, _ := e.Client.(interface {
		Lane(context.Context) (*FTPClient, func(), error)
	})
	workers := 1
	if lender != nil {
		workers = min(maxTransferWorkers, count)
	}
	one := func(ctx context.Context, i int) error {
		return e.withGate(ctx, func() error {
			own := *e
			own.Gate = nil
			if lender != nil {
				lane, giveBack, err := lender.Lane(ctx)
				if err != nil {
					return err
				}
				defer giveBack()
				own.Client = lane
			}
			return work(ctx, &own, i)
		})
	}

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	var (
		wg    sync.WaitGroup
		mu    sync.Mutex
		next  int
		first error
	)
	for range workers {
		wg.Go(func() {
			for {
				mu.Lock()
				if first == nil && next < count {
					first = ctx.Err()
				}
				i := next
				next++
				stop := first != nil || i >= count
				mu.Unlock()
				if stop {
					return
				}
				if err := one(ctx, i); err != nil {
					mu.Lock()
					if first == nil {
						first = err
						cancel()
					}
					mu.Unlock()
					return
				}
			}
		})
	}
	wg.Wait()
	return first
}

// once runs a single step like each does. Its connections may be all that the
// server allows, so nothing may open another one next to them.
func (e *Engine) once(ctx context.Context, work func(context.Context, *Engine) error) error {
	return e.each(ctx, 1, func(ctx context.Context, e *Engine, _ int) error { return work(ctx, e) })
}

// tally counts finished files. Its reports come in the order of the numbers.
type tally struct {
	mu    sync.Mutex
	files int
	bytes int64
}

func (t *tally) add(bytes int64, report func(files int, bytes int64)) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.files++
	t.bytes += bytes
	report(t.files, t.bytes)
}

// download reads a remote file and starts again if the connection breaks. That
// is safe, because reading changes nothing. restart returns an empty target.
func (e *Engine) download(ctx context.Context, remote string, restart func() (io.Writer, error)) error {
	const attempts = 3
	for attempt := 1; ; attempt++ {
		w, err := restart()
		if err != nil {
			return err
		}
		err = e.withGate(ctx, func() error { return e.Client.Download(ctx, remote, w) })
		if err == nil || attempt == attempts || ctx.Err() != nil || errors.Is(err, ErrNotFound) || !transientUploadError(err) {
			return err
		}
		if err := sleepWithContext(ctx, time.Duration(attempt)*500*time.Millisecond); err != nil {
			return err
		}
	}
}
