package storage

import (
	"context"
	"encoding/binary"
	"fmt"

	bolt "go.etcd.io/bbolt"
	"k8s.io/klog/v2"
)

var (
	// encKeyIDKey records the key that sealed values may exist for.
	// It is set at Claim when the file encrypts and removed once the
	// compactor has written every value back plain.
	encKeyIDKey = []byte("enc.keyid")
	// encCompleteKey records the key every value is sealed with.
	encCompleteKey = []byte("enc.complete")
)

func keyIDBytes(id uint32) []byte {
	return binary.BigEndian.AppendUint32(nil, id)
}

// checkKey fails when the file may hold values sealed with a key this
// handle does not have, so a missing or wrong key stops the start with a
// clear error instead of reading every value as corrupt.
func (f *file) checkKey(meta *bolt.Bucket) error {
	if meta == nil {
		return nil
	}
	stored := meta.Get(encKeyIDKey)
	if len(stored) != 4 {
		return nil
	}
	switch {
	case f.cipher == nil:
		return ErrEncryptedNoKey
	case binary.BigEndian.Uint32(stored) != f.cipher.id:
		return fmt.Errorf("%w (file key %08x, given key %08x)",
			ErrWrongKey, binary.BigEndian.Uint32(stored), f.cipher.id)
	}
	return nil
}

// checkOpenKey runs checkKey in a read transaction at Open and closes
// the file when it fails. A short peek (skip) checks nothing.
func (f *file) checkOpenKey(skip bool) error {
	if f.db == nil || skip {
		return nil
	}
	err := f.db.View(func(tx *bolt.Tx) error {
		return f.checkKey(tx.Bucket(metaBucket))
	})
	if err != nil {
		_ = f.db.Close()
	}
	return err
}

// claimKey runs checkKey inside the claim transaction and, when the file
// encrypts, records the key before the first sealed write.
func (f *file) claimKey(meta *bolt.Bucket) error {
	if err := f.checkKey(meta); err != nil {
		return err
	}
	if !f.encrypt {
		return nil
	}
	id := keyIDBytes(f.cipher.id)
	if string(meta.Get(encCompleteKey)) != string(id) {
		if err := meta.Delete(encCompleteKey); err != nil {
			return err
		}
	}
	return meta.Put(encKeyIDKey, id)
}

// recryptDue reports whether some value may not match the target format.
func (s *Store) recryptDue() (bool, error) {
	due := false
	err := s.view(func(tx *bolt.Tx) error {
		meta := tx.Bucket(metaBucket)
		if meta == nil {
			return nil
		}
		if s.encrypt {
			due = string(meta.Get(encCompleteKey)) !=
				string(keyIDBytes(s.cipher.id))
		} else {
			due = len(meta.Get(encKeyIDKey)) == 4
		}
		return nil
	})
	return due, err
}

// Recrypt writes every value in the target format: sealed when the file
// encrypts, plain when it does not. It runs in small transactions and is
// a no-op once the file matches. A value that cannot be opened is left
// as it is, counted, and keeps the file marked: it is never discarded.
// It returns how many values it rewrote.
func (s *Store) Recrypt(ctx context.Context) (int, error) {
	due, err := s.recryptDue()
	if err != nil || !due {
		return 0, err
	}
	total, failed := 0, 0
	for _, sp := range specs {
		n, bad, err := s.recryptBucket(ctx, sp.name)
		total, failed = total+n, failed+bad
		if err != nil {
			return total, err
		}
	}
	if failed > 0 {
		klog.ErrorS(errSealed, "some state values could not be re-sealed "+
			"and were left as they are", "component", "state",
			"operation", "recrypt", "values", failed)
		return total, nil
	}
	err = s.update(func(tx *bolt.Tx) error {
		meta := tx.Bucket(metaBucket)
		if s.encrypt {
			return meta.Put(encCompleteKey, keyIDBytes(s.cipher.id))
		}
		if err := meta.Delete(encCompleteKey); err != nil {
			return err
		}
		return meta.Delete(encKeyIDKey)
	})
	if err == nil {
		klog.InfoS("state file re-sealed", "component", "state",
			"operation", "recrypt", "encrypted", s.encrypt,
			"values", total)
	}
	return total, err
}

// needsRecrypt reports whether data is not in the target format.
func (f *file) needsRecrypt(data []byte) bool {
	if len(data) < headerSize {
		return false
	}
	if isSealed(data) != f.encrypt {
		return true
	}
	return f.encrypt && sealedKeyID(data) != f.cipher.id
}

func (s *Store) recryptBucket(
	ctx context.Context, b Bucket,
) (rewritten, failed int, err error) {
	var from []byte
	for {
		if ctx.Err() != nil {
			return rewritten, failed, ctx.Err()
		}
		var keys [][]byte
		var next []byte
		err = s.view(func(tx *bolt.Tx) error {
			bucket := tx.Bucket([]byte(b))
			if bucket == nil {
				return nil
			}
			keys, next = s.collectRecrypt(bucket.Cursor(), from)
			return nil
		})
		if err != nil {
			return rewritten, failed, err
		}
		n, bad, err := s.recryptKeys(b, keys)
		rewritten, failed = rewritten+n, failed+bad
		if err != nil || next == nil {
			return rewritten, failed, err
		}
		from = next
	}
}

func (s *Store) collectRecrypt(
	cursor *bolt.Cursor, from []byte,
) (keys [][]byte, next []byte) {
	k, v := cursor.First()
	if from != nil {
		k, v = cursor.Seek(from)
	}
	for visited := 0; k != nil; visited++ {
		if len(keys) >= defaultBatch || visited >= scanLimit {
			return keys, append([]byte(nil), k...)
		}
		if s.needsRecrypt(v) {
			keys = append(keys, append([]byte(nil), k...))
		}
		k, v = cursor.Next()
	}
	return keys, nil
}

func (s *Store) recryptKeys(b Bucket, keys [][]byte) (int, int, error) {
	if len(keys) == 0 {
		return 0, 0, nil
	}
	done, failed := 0, 0
	err := s.update(func(tx *bolt.Tx) error {
		s.touch(b)
		bucket := tx.Bucket([]byte(b))
		for _, key := range keys {
			data := bucket.Get(key)
			if !s.needsRecrypt(data) {
				continue
			}
			plain, err := s.plainFrame(data)
			if err == nil {
				plain, err = s.sealFrame(plain)
			}
			if err != nil {
				failed++
				continue
			}
			if err := bucket.Put(key, plain); err != nil {
				return err
			}
			done++
		}
		return nil
	})
	return done, failed, err
}
