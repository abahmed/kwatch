package storage

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"

	bolt "go.etcd.io/bbolt"
)

// The content checksum is the sum of one hash per entry, so it does not
// depend on order and a write changes it without reading anything else.
// The primary builds it once, in short reads, and then keeps it up to
// date with every write: it never needs a long read transaction.

// digestSum is a sum of entry hashes.
type digestSum [4]uint64

func (d *digestSum) add(o digestSum) {
	for i := range d {
		d[i] += o[i]
	}
}

func (d *digestSum) sub(o digestSum) {
	for i := range d {
		d[i] -= o[i]
	}
}

func entryDigest(bucket string, key, value []byte) digestSum {
	h := sha256.New()
	var n [8]byte
	for _, part := range [][]byte{[]byte(bucket), key, value} {
		binary.BigEndian.PutUint64(n[:], uint64(len(part)))
		h.Write(n[:])
		h.Write(part)
	}
	sum := h.Sum(nil)
	var out digestSum
	for i := range out {
		out[i] = binary.BigEndian.Uint64(sum[i*8:])
	}
	return out
}

// streamedBuckets are the buckets a standby copies, in scan order. Of
// meta only the encryption marks are content: the schema version, the
// claim epoch and the rewrite sizes belong to each file.
var streamedBuckets = func() []string {
	names := []string{string(metaBucket)}
	for _, sp := range specs {
		names = append(names, string(sp.name))
	}
	return names
}()

func replicated(bucket string, key []byte) bool {
	if bucket != string(metaBucket) {
		return true
	}
	return bytes.Equal(key, encKeyIDKey) || bytes.Equal(key, encCompleteKey)
}

// position is a place in the scan order: every entry of an earlier
// bucket and every key up to key in this one are behind it.
type position struct {
	bucket int
	key    []byte // nil before the first key of the bucket
}

// pair is one stored entry.
type pair struct{ Key, Value []byte }

// Bounds of one short read.
const (
	chunkEntries = 500
	chunkBytes   = 1 << 20
)

// chunk is one short read of a single bucket.
type chunk struct {
	bucket   string
	pairs    []pair
	sequence uint64
	next     position
}

func (p position) done() bool { return p.bucket >= len(streamedBuckets) }

// readChunk copies the entries after from, in the bucket it names.
func readChunk(tx *bolt.Tx, from position) chunk {
	c := chunk{bucket: streamedBuckets[from.bucket],
		next: position{bucket: from.bucket + 1}}
	b := tx.Bucket([]byte(c.bucket))
	if b == nil {
		return c
	}
	c.sequence = b.Sequence()
	cur := b.Cursor()
	k, v := cur.First()
	if from.key != nil {
		if k, v = cur.Seek(from.key); bytes.Equal(k, from.key) {
			k, v = cur.Next()
		}
	}
	for size := 0; k != nil; k, v = cur.Next() {
		if len(c.pairs) >= chunkEntries || size >= chunkBytes {
			c.next = position{from.bucket, c.pairs[len(c.pairs)-1].Key}
			break
		}
		if !replicated(c.bucket, k) {
			continue
		}
		c.pairs = append(c.pairs, pair{bytes.Clone(k), bytes.Clone(v)})
		size += len(k) + len(v)
	}
	return c
}

// contentSum is the checksum of the entries behind done.
type contentSum struct {
	total digestSum
	done  position
}

// covers reports whether an entry is already counted, so that a write
// to it must change the total.
func (c *contentSum) covers(bucket string, key []byte) bool {
	if !replicated(bucket, key) {
		return false
	}
	for i, name := range streamedBuckets {
		if name != bucket {
			continue
		}
		return i < c.done.bucket || i == c.done.bucket &&
			c.done.key != nil && bytes.Compare(key, c.done.key) <= 0
	}
	return false
}

// count adds one chunk that was read at c.done.
func (c *contentSum) count(part chunk) {
	for _, p := range part.pairs {
		c.total.add(entryDigest(part.bucket, p.Key, p.Value))
	}
	c.done = part.next
}

// fileSum reads a whole file: its checksum and its bucket sequences.
// It is for a standby's own copy, which nothing else reads.
func fileSum(db *bolt.DB) (digestSum, map[string]uint64, error) {
	sum := contentSum{}
	sequences := map[string]uint64{}
	err := db.View(func(tx *bolt.Tx) error {
		for !sum.done.done() {
			part := readChunk(tx, sum.done)
			sequences[part.bucket] = part.sequence
			sum.count(part)
		}
		return nil
	})
	return sum.total, sequences, err
}
