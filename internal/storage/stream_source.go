package storage

import (
	"errors"
	"sync"

	bolt "go.etcd.io/bbolt"
)

// ErrSourceClosed means the stream ended with its claim or its store.
var ErrSourceClosed = errors.New("store: change stream closed")

// Defaults of the in-memory backlog a standby resumes from.
const (
	defaultBacklogBytes   = 16 << 20
	defaultBacklogChanges = 4096
)

// StreamOptions bounds the backlog; zero takes the default.
type StreamOptions struct {
	BacklogBytes   int
	BacklogChanges int
}

// change is one committed transaction. It is never modified once made.
type change struct {
	number uint64
	ops    []op
	size   int
}

// Source numbers every committed write of one claim and serves it to
// standbys. The term is the claim's epoch.
//
// Writes that do not pass through it, and why that is right:
//   - Claim (epoch and encryption marks) starts a new term, which closes
//     the source; every standby then does a first sync.
//   - Reset, migration and the startup rewrite happen at Open or inside
//     Claim, before a source can exist.
//   - The online rewrite moves data and keeps content and sequences;
//     the sizes it records in meta describe this file only.
//
// Recrypt and the compactor write through update, so they are streamed.
type Source struct {
	store *Store
	term  uint64

	// order spans a commit and its publication, so that numbers follow
	// commit order. bbolt runs one writer at a time anyway. It also
	// guards sum, so a checksum read matches a number.
	order sync.Mutex
	sum   contentSum

	mu        sync.Mutex // guards the fields below
	backlog   []change
	head      uint64
	bytes     int
	limits    StreamOptions
	changed   chan struct{} // closed and replaced at each change
	closed    bool
	followers map[*session]struct{}
	acked     chan struct{} // closed and replaced at each confirmation
}

// NewSource attaches a change stream to the claimed handle, replacing
// any earlier one. It lives until the next claim or Close.
func (s *Store) NewSource(limits StreamOptions) (*Source, error) {
	if limits.BacklogBytes <= 0 {
		limits.BacklogBytes = defaultBacklogBytes
	}
	if limits.BacklogChanges <= 0 {
		limits.BacklogChanges = defaultBacklogChanges
	}
	s.gate.Lock()
	defer s.gate.Unlock()
	epoch := s.epoch.Load()
	if epoch == 0 {
		return nil, ErrNotClaimed
	}
	if s.abandoned.Load() {
		return nil, ErrFenced
	}
	src := &Source{store: s, term: epoch, limits: limits,
		changed: make(chan struct{}), acked: make(chan struct{}),
		followers: map[*session]struct{}{}}
	if old := s.source.Swap(src); old != nil {
		old.shut()
	}
	return src, nil
}

// Close detaches the source and ends its sessions.
func (src *Source) Close() {
	src.store.source.CompareAndSwap(src, nil)
	src.shut()
}

func (src *Source) shut() {
	src.mu.Lock()
	defer src.mu.Unlock()
	if src.closed {
		return
	}
	src.closed, src.backlog, src.bytes = true, nil, 0
	close(src.changed)
	src.wakeWaiters()
}

// Term is the term of every change of this source.
func (src *Source) Term() uint64 { return src.term }

// Head is the number of the newest change.
func (src *Source) Head() uint64 {
	src.mu.Lock()
	defer src.mu.Unlock()
	return src.head
}

// commit runs one write transaction, records it and publishes it.
func (src *Source) commit(
	db *bolt.DB, fn func(*bolt.Tx, *recorder) error,
) error {
	src.order.Lock()
	defer src.order.Unlock()
	rec := &recorder{sum: &src.sum}
	err := db.Update(func(tx *bolt.Tx) error { return fn(tx, rec) })
	if err != nil {
		return err
	}
	src.sum.total.add(rec.delta)
	src.publish(rec.ops)
	return nil
}

func (src *Source) publish(ops []op) {
	if len(ops) == 0 {
		return
	}
	size := 0
	for _, o := range ops {
		size += len(o.Bucket) + len(o.Key) + len(o.Value) + 16
	}
	src.mu.Lock()
	defer src.mu.Unlock()
	if src.closed {
		return
	}
	src.head++
	src.backlog = append(src.backlog, change{src.head, ops, size})
	src.bytes += size
	src.trim()
	close(src.changed)
	src.changed = make(chan struct{})
}

// trim drops the oldest changes past the bounds. The newest one stays
// even when it alone is larger, or no standby could ever get it.
func (src *Source) trim() {
	drop := 0
	for len(src.backlog)-drop > 1 && (src.bytes > src.limits.BacklogBytes ||
		len(src.backlog)-drop > src.limits.BacklogChanges) {
		src.bytes -= src.backlog[drop].size
		drop++
	}
	clear(src.backlog[:drop])
	src.backlog = src.backlog[drop:]
}

// pending is what a session has to send after number n.
type pending struct {
	changes []change
	head    uint64
	changed <-chan struct{}
	held    bool // false when the backlog no longer reaches back to n
	closed  bool
}

func (src *Source) since(n uint64) pending {
	src.mu.Lock()
	defer src.mu.Unlock()
	p := pending{head: src.head, changed: src.changed, closed: src.closed}
	floor := src.head - uint64(len(src.backlog))
	if p.held = n >= floor && n <= src.head; p.held {
		p.changes = append([]change(nil), src.backlog[n-floor:]...)
	}
	return p
}

// read is one short read of the primary's file.
func (src *Source) read(from position) (chunk, error) {
	var part chunk
	err := src.store.view(func(tx *bolt.Tx) error {
		part = readChunk(tx, from)
		return nil
	})
	return part, err
}

// checkpoint is the content at one number.
type checkpoint struct {
	number    uint64
	sum       digestSum
	sequences map[string]uint64
}

// checkpoint finishes the checksum if needed, one chunk per hold of the
// order lock so writes go on between, and returns it with its number.
func (src *Source) checkpoint() (checkpoint, error) {
	for {
		point, done, err := src.sumStep()
		if err != nil || done {
			return point, err
		}
	}
}

func (src *Source) sumStep() (checkpoint, bool, error) {
	src.order.Lock()
	defer src.order.Unlock()
	if !src.sum.done.done() {
		part, err := src.read(src.sum.done)
		if err != nil {
			return checkpoint{}, false, err
		}
		src.sum.count(part)
		return checkpoint{}, false, nil
	}
	point := checkpoint{number: src.Head(), sum: src.sum.total,
		sequences: map[string]uint64{}}
	err := src.store.view(func(tx *bolt.Tx) error {
		for _, name := range streamedBuckets {
			if b := tx.Bucket([]byte(name)); b != nil {
				point.sequences[name] = b.Sequence()
			}
		}
		return nil
	})
	return point, true, err
}
