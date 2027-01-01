package storage

import (
	"fmt"

	bolt "go.etcd.io/bbolt"
)

// A standby may run a newer kwatch than its primary during a rolling
// update: the primary accepts a standby whose schema is the same or
// newer, and the standby follows an older primary when its migrations
// (migrate.go) bring that schema to its own. Its file then keeps the
// primary's schema version, and the store migrates it when the standby
// claims it (Open). A schema change that drops a bucket must keep it
// streamed: a standby's checksum covers the buckets it knows.

// errSchemaChanged: the copy on disk has another schema than the
// primary's stream, so it cannot resume; the next connection syncs it
// again from the start.
var errSchemaChanged = fmt.Errorf("%w: the copy has another schema",
	ErrRefused)

// followable reports a primary's schema this standby can copy.
func followable(schema uint64) bool {
	_, ok := migrationChain(schema)
	return ok
}

// openCopyFile opens a standby's file like openChecked, but leaves an
// older schema as it is: the file is a copy of a primary of that schema
// until its own replica claims it.
func openCopyFile(path string) (*bolt.DB, error) {
	return openPrepared(path, false, true, initialiseCopy)
}

// initialiseCopy creates the buckets of a new copy and checks the
// version of an existing one without migrating it.
func initialiseCopy(db *bolt.DB) error {
	return db.Update(func(tx *bolt.Tx) error {
		if err := checkVersion(tx); err != nil {
			return err
		}
		_, known := storedVersion(tx)
		meta, err := tx.CreateBucketIfNotExists(metaBucket)
		if err != nil {
			return err
		}
		for _, spec := range specs {
			if _, err := tx.CreateBucketIfNotExists(
				[]byte(spec.name)); err != nil {
				return err
			}
		}
		if known {
			return nil
		}
		return meta.Put(versionKey, writeUint(SchemaVersion))
	})
}

// copySchema is the schema version stored in a standby's file.
func copySchema(db *bolt.DB) (uint64, error) {
	var version uint64
	err := db.View(func(tx *bolt.Tx) error {
		version, _ = storedVersion(tx)
		return nil
	})
	return version, err
}

// putSchema stores the primary's schema version in a copy.
func putSchema(tx *bolt.Tx, schema uint64) error {
	return tx.Bucket(metaBucket).Put(versionKey, writeUint(schema))
}

// forgetPosition drops the resume position of a copy, so that it syncs
// from the start at the next connection.
func forgetPosition(db *bolt.DB) error {
	return db.Update(func(tx *bolt.Tx) error {
		return tx.Bucket(metaBucket).Delete(replTermKey)
	})
}

// sameSequences compares bucket sequences, a missing bucket counting as
// zero: a newer standby knows buckets an older primary does not.
func sameSequences(a, b map[string]uint64) bool {
	for name, n := range a {
		if b[name] != n {
			return false
		}
	}
	for name, n := range b {
		if a[name] != n {
			return false
		}
	}
	return true
}
