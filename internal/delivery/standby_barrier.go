package delivery

import (
	"context"
	"time"

	"github.com/abahmed/kwatch/internal/metrics"
)

// standbyWait is the longest a send waits for a standby to have its
// outbox record. After it the message goes out anyway.
const standbyWait = time.Second

// Barrier is asked before a send. Needed reports whether a standby is
// connected; Confirm waits until one has everything written so far, and
// reports false when ctx ended first.
type Barrier interface {
	Needed() bool
	Confirm(ctx context.Context) bool
}

// SetBarrier makes sends wait for a standby to know of them, so a
// standby that takes over never misses a message nobody sent. Call it
// before Start; without one nothing waits.
func (m *Manager) SetBarrier(b Barrier) { m.barrier = b }

// awaitStandby holds a job until its record is on this disk and on a
// standby's.
func (m *Manager) awaitStandby(ctx context.Context, job deliverJob) {
	if m.barrier == nil || job.outboxID == "" || !m.barrier.Needed() {
		return
	}
	wait, cancel := context.WithTimeout(ctx, standbyWait)
	defer cancel()
	if !m.outbox.Load().written(wait, job.outboxID) ||
		!m.barrier.Confirm(wait) {
		metrics.DefaultRegistry().Delivery.SentUnconfirmed.Add(1)
	}
}

// written waits until the record of id is on disk. It is also true for a
// record that is gone.
func (o *outbox) written(ctx context.Context, id string) bool {
	if o == nil {
		return true
	}
	for {
		o.mu.Lock()
		_, waits := o.puts[id]
		_, moving := o.moving[id]
		if o.flushed == nil {
			o.flushed = make(chan struct{})
		}
		flushed := o.flushed
		o.mu.Unlock()
		if !waits && !moving {
			return true
		}
		select {
		case <-flushed:
		case <-ctx.Done():
			return false
		}
	}
}

// batchEndsLocked tells written that the batch being written is over. The
// caller holds o.mu.
func (o *outbox) batchEndsLocked() {
	o.moving = nil
	if o.flushed != nil {
		close(o.flushed)
		o.flushed = nil
	}
}
