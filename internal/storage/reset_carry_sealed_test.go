package storage

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	bolt "go.etcd.io/bbolt"
)

// sealedQueue writes a sealed queued page and thread id with c into a
// file of a newer schema, as after a downgrade, and returns its path.
func sealedQueue(t *testing.T, c *Cipher) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "state.db")
	s, err := openSealed(t, path, c, true)
	require.NoError(t, err)
	require.NoError(t, OutboxValues[string](s).Put("0001", "page"))
	require.NoError(t, ThreadValues[string](s).Put("inc-1", "ts-1"))
	require.NoError(t, s.Close())
	writeVersion(t, path, SchemaVersion+1)
	return path
}

// carriedRaw reads the carried values of the closed file at path.
func carriedRaw(t *testing.T, path string) (page, thread []byte) {
	t.Helper()
	db, err := bolt.Open(path, 0o600, &bolt.Options{ReadOnly: true})
	require.NoError(t, err)
	defer db.Close()
	require.NoError(t, db.View(func(tx *bolt.Tx) error {
		page = append(page, tx.Bucket([]byte(Outbox)).Get([]byte("0001"))...)
		thread = append(thread,
			tx.Bucket([]byte(Threads)).Get([]byte("inc-1"))...)
		return nil
	}))
	return page, thread
}

func assertQueueCarried(t *testing.T, s *Store) {
	t.Helper()
	reset, ok := s.Reset()
	require.True(t, ok)
	assert.Equal(t, 2, reset.CarriedRecords)
	assert.Zero(t, reset.SkippedRecords)
	page, found, err := OutboxValues[string](s).Get("0001")
	require.NoError(t, err)
	assert.True(t, found, "the sealed queued page survives the reset")
	assert.Equal(t, "page", page)
	thread, found, err := ThreadValues[string](s).Get("inc-1")
	require.NoError(t, err)
	assert.True(t, found, "the sealed thread id survives the reset")
	assert.Equal(t, "ts-1", thread)
}

// With state encryption on, every value is sealed: a reset carries the
// queued pages and thread ids it can open with the key, still sealed.
func TestSchemaResetCarriesSealedValues(t *testing.T) {
	c := testCipher(t, 7)
	path := sealedQueue(t, c)
	// Not claimed: the claim records the key, and a stop before it
	// must not leave sealed values in a file that does not.
	s, err := Open(path, Options{Now: newFakeClock().Now,
		Cipher: c, Encrypt: true})
	require.NoError(t, err)
	assertQueueCarried(t, s)
	require.NoError(t, s.Close())
	page, thread := carriedRaw(t, path)
	assert.True(t, isSealed(page), "an encrypting file stays sealed")
	assert.True(t, isSealed(thread))

	_, err = Open(path, Options{Now: newFakeClock().Now})
	assert.ErrorIs(t, err, ErrEncryptedNoKey,
		"the fresh file records the key its values need")
}

// A file whose encryption is being turned off gets the carried values
// plain, as Recrypt would leave them.
func TestSchemaResetWritesSealedValuesPlainWhenNotEncrypting(t *testing.T) {
	c := testCipher(t, 7)
	path := sealedQueue(t, c)
	s, err := openSealed(t, path, c, false)
	require.NoError(t, err)
	assertQueueCarried(t, s)
	require.NoError(t, s.Close())
	page, thread := carriedRaw(t, path)
	assert.False(t, isSealed(page))
	assert.False(t, isSealed(thread))
}

// A sealed value that cannot be opened (no key, another key) cannot be
// checked: it is skipped and counted, never carried.
func TestSchemaResetSkipsSealedValuesItCannotOpen(t *testing.T) {
	for name, c := range map[string]*Cipher{
		"no key": nil, "another key": testCipher(t, 8),
	} {
		t.Run(name, func(t *testing.T) {
			path := sealedQueue(t, testCipher(t, 7))
			s, err := Open(path, Options{Now: newFakeClock().Now,
				Cipher: c, Encrypt: c != nil})
			require.NoError(t, err)
			defer s.Close()
			reset, ok := s.Reset()
			require.True(t, ok)
			assert.Zero(t, reset.CarriedRecords)
			assert.Equal(t, 2, reset.SkippedRecords)
			assert.Equal(t, uint64(2), s.Stats().CorruptRecords)
		})
	}
}
