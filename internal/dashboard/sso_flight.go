package dashboard

import (
	"context"
	"sync"
)

// flightGroup runs one call at a time per key: callers that ask for a
// key already being fetched wait for that call and share its answer.
// The call runs on its own goroutine and is never tied to one caller's
// request, so a caller that gives up does not fail the others, and no
// lock is held while it runs.
type flightGroup[T any] struct {
	mu    sync.Mutex
	calls map[string]*flightCall[T]
}

type flightCall[T any] struct {
	done chan struct{}
	val  T
	err  error
}

// do returns the answer of fn for key, starting fn only when no call
// for key is under way. It returns early with ctx's error when the
// caller's own context ends.
func (g *flightGroup[T]) do(
	ctx context.Context, key string, fn func() (T, error),
) (T, error) {
	g.mu.Lock()
	if g.calls == nil {
		g.calls = make(map[string]*flightCall[T])
	}
	c, running := g.calls[key]
	if !running {
		c = &flightCall[T]{done: make(chan struct{})}
		g.calls[key] = c
		go func() {
			c.val, c.err = fn()
			g.mu.Lock()
			delete(g.calls, key)
			g.mu.Unlock()
			close(c.done)
		}()
	}
	g.mu.Unlock()
	select {
	case <-c.done:
		return c.val, c.err
	case <-ctx.Done():
		var zero T
		return zero, ctx.Err()
	}
}
