package storage

import (
	"crypto/sha256"
	"slices"
	"sync"
	"sync/atomic"

	bolt "go.etcd.io/bbolt"
)

// digest identifies one stored value by its expiry and payload. The
// write time is left out, so saving an unchanged value is a no-op.
type digest [sha256.Size]byte

func digestOf(data []byte) digest {
	return sha256.Sum256(data[8:])
}

// Diff counts what one Mirror.Replace wrote.
type Diff struct {
	// Put counts keys written because they were new or changed.
	Put int
	// Deleted counts keys removed because items no longer named them.
	Deleted int
}

// Mirror keeps a keyed bucket equal to the latest complete snapshot a
// caller hands it, while writing only what changed. It remembers a
// digest of every value it wrote. A write by anyone else to the bucket
// (another view, or the compactor deleting expired values) bumps the
// bucket's write generation, and the next Replace re-reads the bucket
// before comparing. One Mirror must be the bucket's only snapshot
// writer; it is safe for concurrent use.
type Mirror[T any] struct {
	keyed Keyed[T]
	// batch is the most value bytes one write transaction carries; zero
	// writes a whole snapshot in one transaction.
	batch int

	mu      sync.Mutex
	written map[string]digest
	gen     uint64 // bucket write generation written matches
	known   bool   // false until written was read or written once
}

// NewMirror returns a mirror writing through keyed.
func NewMirror[T any](keyed Keyed[T]) *Mirror[T] {
	return &Mirror[T]{keyed: keyed}
}

// NewBatchedMirror returns a mirror that writes a snapshot in
// transactions of about batch bytes of values each, so a save holds
// about one batch of encoded values at a time. A failure or crash
// between two of them leaves part of the snapshot written, which suits
// values that stand alone, like one container's history each.
func NewBatchedMirror[T any](keyed Keyed[T], batch int) *Mirror[T] {
	return &Mirror[T]{keyed: keyed, batch: max(batch, 0)}
}

// Replace makes items the complete content of the bucket: changed and
// new keys are written, keys absent from items are deleted, and
// unchanged keys are not touched. It compares digests first and
// encodes a value again only to write it, so it never holds every
// encoded value at once. Nothing is written when one item is invalid
// or nothing changed. A plain Mirror writes in one transaction.
func (m *Mirror[T]) Replace(items map[string]Item[T]) (Diff, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	next, err := m.digests(items)
	if err != nil {
		return Diff{}, err
	}
	gen := m.keyed.store.generation(m.keyed.bucket)
	if m.known && gen.Load() == m.gen &&
		unchanged(m.written, next) {
		return Diff{}, nil
	}
	w := mirrorWrite[T]{m: m, items: items, next: next, gen: gen}
	diff, err := w.run()
	if err != nil {
		// Part of the snapshot may be on disk: read it next time.
		m.known = false
		return Diff{}, err
	}
	m.written, m.gen, m.known = next, w.after, !w.raced
	return diff, nil
}

// digests validates and encodes items and digests each value. The
// encoded values are dropped.
func (m *Mirror[T]) digests(
	items map[string]Item[T],
) (map[string]digest, error) {
	now := m.keyed.store.now()
	next := make(map[string]digest, len(items))
	for key, item := range items {
		if key == "" {
			return nil, ErrEmptyKey
		}
		plain, err := encode(item.Value, now, item.Expires)
		if err != nil {
			return nil, err
		}
		next[key] = digestOf(plain)
	}
	return next, nil
}

// mirrorWrite is one Replace that found a difference.
type mirrorWrite[T any] struct {
	m     *Mirror[T]
	items map[string]Item[T]
	next  map[string]digest
	gen   *atomic.Uint64
	puts  []string // keys left to write, in key order
	after uint64   // the generation after the last transaction
	raced bool     // someone else wrote between two transactions
	diff  Diff
}

// run writes the difference in as many transactions as the batch size
// needs; the first one also reads the bucket and deletes.
func (w *mirrorWrite[T]) run() (Diff, error) {
	for first := true; first || len(w.puts) > 0; first = false {
		err := w.m.keyed.store.update(func(tx writeTx) error {
			bucket := tx.Bucket([]byte(w.m.keyed.bucket))
			if first {
				if err := w.plan(bucket); err != nil {
					return err
				}
			} else if w.gen.Load() != w.after {
				w.raced = true
			}
			err := w.putBatch(bucket)
			w.after = w.gen.Add(1)
			return err
		})
		if err != nil {
			return Diff{}, err
		}
	}
	return w.diff, nil
}

// plan deletes the keys next does not hold and lists the keys whose
// value differs from the bucket's.
func (w *mirrorWrite[T]) plan(bucket writeBucket) error {
	m := w.m
	onDisk := m.written
	if !m.known || w.gen.Load() != m.gen {
		onDisk = m.keyed.store.digestsOf(bucket.b)
	}
	deleted, err := deleteMissing(bucket, onDisk, w.next)
	w.diff.Deleted = deleted
	if err != nil {
		return err
	}
	for key, d := range w.next {
		if old, ok := onDisk[key]; !ok || old != d {
			w.puts = append(w.puts, key)
		}
	}
	slices.Sort(w.puts)
	return nil
}

// putBatch encodes and writes the next keys of puts until the batch
// size is reached, or all of them without one.
func (w *mirrorWrite[T]) putBatch(bucket writeBucket) error {
	m := w.m
	now := m.keyed.store.now()
	size := 0
	for len(w.puts) > 0 && (m.batch == 0 || size < m.batch) {
		key := w.puts[0]
		item := w.items[key]
		plain, err := encode(item.Value, now, item.Expires)
		if err != nil {
			return err
		}
		data, err := m.keyed.store.sealFrame(plain)
		if err != nil {
			return err
		}
		if err := bucket.Put([]byte(key), data); err != nil {
			return err
		}
		w.next[key] = digestOf(plain)
		w.puts = w.puts[1:]
		w.diff.Put++
		size += len(data)
	}
	return nil
}

// unchanged reports whether next holds exactly the digests of written.
func unchanged(written, next map[string]digest) bool {
	if len(written) != len(next) {
		return false
	}
	for key, d := range next {
		if old, ok := written[key]; !ok || old != d {
			return false
		}
	}
	return true
}

// digestsOf reads the digest of every value in bucket.
func (f *file) digestsOf(bucket *bolt.Bucket) map[string]digest {
	out := map[string]digest{}
	cursor := bucket.Cursor()
	for k, v := cursor.First(); k != nil; k, v = cursor.Next() {
		// A short value is corrupt: keep its key with the zero digest so
		// Replace rewrites or deletes it instead of leaving it behind.
		plain, err := f.plainFrame(v)
		if len(v) >= headerSize && err == nil {
			out[string(k)] = digestOf(plain)
		} else {
			out[string(k)] = digest{}
		}
	}
	return out
}

// deleteMissing deletes the keys of onDisk that next does not hold.
func deleteMissing(
	bucket writeBucket, onDisk, next map[string]digest,
) (int, error) {
	deleted := 0
	for key := range onDisk {
		if _, keep := next[key]; keep {
			continue
		}
		if err := bucket.Delete([]byte(key)); err != nil {
			return deleted, err
		}
		deleted++
	}
	return deleted, nil
}

// generation returns the write counter of bucket b. Every keyed write
// transaction bumps it, so a Mirror can tell whether someone else wrote.
func (f *file) generation(b Bucket) *atomic.Uint64 {
	return f.writes[b]
}

// touch records a write to bucket b. Call it inside the transaction.
func (f *file) touch(b Bucket) {
	f.writes[b].Add(1)
}

func newGenerations() map[Bucket]*atomic.Uint64 {
	out := make(map[Bucket]*atomic.Uint64, len(specs))
	for _, sp := range specs {
		out[sp.name] = new(atomic.Uint64)
	}
	return out
}
