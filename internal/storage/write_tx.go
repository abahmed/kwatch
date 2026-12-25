package storage

import (
	"bytes"

	bolt "go.etcd.io/bbolt"
)

// opKind is what one operation of a change set does.
type opKind uint8

const (
	opPut opKind = iota + 1
	opDelete
	opSequence // sets a bucket's sequence
)

// op is one write of a committed transaction. A change set is the ops
// of one transaction, in the order they were made.
type op struct {
	Kind       opKind
	Bucket     string
	Key, Value []byte
	Sequence   uint64
}

// writeTx is the only way an update closure can write, so that no write
// can miss a standby. It has no way to create or delete a bucket: the
// buckets are made when a file is opened.
type writeTx struct {
	tx  *bolt.Tx
	rec *recorder // nil when no standby stream is attached
}

// Bucket returns the named bucket, which must exist.
func (t writeTx) Bucket(name []byte) writeBucket {
	w := writeBucket{b: t.tx.Bucket(name), rec: t.rec}
	if t.rec != nil {
		w.name = string(name)
	}
	return w
}

// writeBucket is a bucket of a writeTx.
type writeBucket struct {
	b    *bolt.Bucket
	name string
	rec  *recorder
}

func (w writeBucket) Get(key []byte) []byte { return w.b.Get(key) }

func (w writeBucket) Cursor() *bolt.Cursor { return w.b.Cursor() }

func (w writeBucket) ForEach(fn func(k, v []byte) error) error {
	return w.b.ForEach(fn)
}

func (w writeBucket) Put(key, value []byte) error {
	if w.rec == nil {
		return w.b.Put(key, value)
	}
	// Copied first: value may point into the file's memory map.
	k, v := bytes.Clone(key), bytes.Clone(value)
	w.rec.forget(w.name, k, w.b.Get(k))
	if err := w.b.Put(key, value); err != nil {
		return err
	}
	w.rec.add(w.name, k, v)
	w.rec.ops = append(w.rec.ops,
		op{Kind: opPut, Bucket: w.name, Key: k, Value: v})
	return nil
}

func (w writeBucket) Delete(key []byte) error {
	if w.rec == nil {
		return w.b.Delete(key)
	}
	k := bytes.Clone(key)
	old := w.b.Get(k)
	if old == nil {
		return w.b.Delete(key)
	}
	w.rec.forget(w.name, k, old)
	if err := w.b.Delete(key); err != nil {
		return err
	}
	w.rec.ops = append(w.rec.ops,
		op{Kind: opDelete, Bucket: w.name, Key: k})
	return nil
}

func (w writeBucket) NextSequence() (uint64, error) {
	seq, err := w.b.NextSequence()
	if err == nil && w.rec != nil {
		w.rec.ops = append(w.rec.ops,
			op{Kind: opSequence, Bucket: w.name, Sequence: seq})
	}
	return seq, err
}

// recorder collects the ops of one transaction and how they change the
// content checksum. It takes effect only if the transaction commits.
type recorder struct {
	ops   []op
	sum   *contentSum
	delta digestSum
}

func (r *recorder) forget(bucket string, key, old []byte) {
	if old != nil && r.sum.covers(bucket, key) {
		r.delta.sub(entryDigest(bucket, key, old))
	}
}

func (r *recorder) add(bucket string, key, value []byte) {
	if r.sum.covers(bucket, key) {
		r.delta.add(entryDigest(bucket, key, value))
	}
}
