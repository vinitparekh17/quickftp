package transfer

import (
	"container/list"
	"context"
	"sync"
)

// Gate is shared by manual transfers and deployment uploads. Whoever asks first
// gets the next free place. Limit changes affect subsequent acquisitions while
// already running work is allowed to finish.
type Gate struct {
	mu            sync.Mutex
	limit, active int
	waiting       list.List // of chan struct{}, closed when the place is given
}

func NewGate(limit int) *Gate { g := &Gate{}; g.SetLimit(limit); return g }

func (g *Gate) SetLimit(limit int) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.limit = min(max(limit, 1), maxTransferWorkers)
	g.grantLocked()
}

func (g *Gate) Limit() int { g.mu.Lock(); defer g.mu.Unlock(); return g.limit }

func (g *Gate) grantLocked() {
	for g.active < g.limit && g.waiting.Len() > 0 {
		g.active++
		close(g.waiting.Remove(g.waiting.Front()).(chan struct{}))
	}
}

func (g *Gate) release() {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.active--
	g.grantLocked()
}

func (g *Gate) Acquire(ctx context.Context) (func(), error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	turn := make(chan struct{})
	g.mu.Lock()
	element := g.waiting.PushBack(turn)
	g.grantLocked()
	g.mu.Unlock()
	select {
	case <-turn:
	case <-ctx.Done():
		g.mu.Lock()
		select {
		case <-turn:
			g.active--
			g.grantLocked()
		default:
			g.waiting.Remove(element)
		}
		g.mu.Unlock()
		return nil, ctx.Err()
	}
	return sync.OnceFunc(g.release), nil
}
