package storage

import (
	"bytes"
	"context"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	bolt "go.etcd.io/bbolt"
)

func testCipher(t *testing.T, fill byte) *Cipher {
	t.Helper()
	c, err := NewCipher(bytes.Repeat([]byte{fill}, KeySize))
	require.NoError(t, err)
	return c
}

// openSealed opens path claimed; encrypt false with a cipher reads
// sealed values and migrates them back to plain.
func openSealed(
	t *testing.T, path string, c *Cipher, encrypt bool,
) (*Store, error) {
	t.Helper()
	s, err := Open(path, Options{
		Now: newFakeClock().Now, Cipher: c, Encrypt: encrypt})
	if err != nil {
		return nil, err
	}
	t.Cleanup(func() { _ = s.Close() })
	if _, err := s.Claim(); err != nil {
		return nil, err
	}
	return s, nil
}

func rawValue(t *testing.T, s *Store, key string) []byte {
	t.Helper()
	var out []byte
	require.NoError(t, s.view(func(tx *bolt.Tx) error {
		out = append(out, tx.Bucket([]byte(State)).Get([]byte(key))...)
		return nil
	}))
	return out
}

func TestSealedValuesRoundTripAndHideThePayload(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.db")
	s, err := openSealed(t, path, testCipher(t, 1), true)
	require.NoError(t, err)
	require.NoError(t, state(s).Put("k", "super-secret-value"))
	got, ok, err := state(s).Get("k")
	require.NoError(t, err)
	assert.True(t, ok)
	assert.Equal(t, "super-secret-value", got)
	raw := rawValue(t, s, "k")
	assert.True(t, isSealed(raw))
	assert.NotContains(t, string(raw), "super-secret")
}

func TestSealedValuesSurviveARestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.db")
	c := testCipher(t, 1)
	s, err := openSealed(t, path, c, true)
	require.NoError(t, err)
	require.NoError(t, state(s).Put("k", "v"))
	require.NoError(t, s.Close())
	s, err = openSealed(t, path, c, true)
	require.NoError(t, err)
	got, ok, err := state(s).Get("k")
	require.NoError(t, err)
	assert.True(t, ok)
	assert.Equal(t, "v", got)
}

func TestEnablingEncryptionSealsPlainValuesOnTheNextPass(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.db")
	plain := openStoreAt(t, path)
	claim(t, plain)
	require.NoError(t, state(plain).Put("k", "v"))
	require.NoError(t, plain.Close())

	s, err := openSealed(t, path, testCipher(t, 1), true)
	require.NoError(t, err)
	assert.False(t, isSealed(rawValue(t, s, "k")))
	n, err := s.Recrypt(context.Background())
	require.NoError(t, err)
	assert.Equal(t, 1, n)
	assert.True(t, isSealed(rawValue(t, s, "k")))
	got, _, _ := state(s).Get("k")
	assert.Equal(t, "v", got)
	n, err = s.Recrypt(context.Background())
	require.NoError(t, err)
	assert.Zero(t, n, "a finished migration is a no-op")
}

func TestDisablingEncryptionWritesPlainValuesBack(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.db")
	c := testCipher(t, 1)
	s, err := openSealed(t, path, c, true)
	require.NoError(t, err)
	require.NoError(t, state(s).Put("k", "v"))
	require.NoError(t, s.Close())

	s, err = openSealed(t, path, c, false)
	require.NoError(t, err)
	got, ok, _ := state(s).Get("k")
	assert.True(t, ok, "sealed values stay readable with the key")
	assert.Equal(t, "v", got)
	_, err = s.Recrypt(context.Background())
	require.NoError(t, err)
	assert.False(t, isSealed(rawValue(t, s, "k")))
	require.NoError(t, s.Close())

	s = openStoreAt(t, path)
	claim(t, s)
	got, ok, _ = state(s).Get("k")
	assert.True(t, ok, "plain file opens without any key")
	assert.Equal(t, "v", got)
}

func TestSealedFileWithoutOrWithWrongKeyFailsLoudly(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.db")
	s, err := openSealed(t, path, testCipher(t, 1), true)
	require.NoError(t, err)
	require.NoError(t, state(s).Put("k", "v"))
	require.NoError(t, s.Close())

	_, err = Open(path, Options{Now: newFakeClock().Now})
	assert.ErrorIs(t, err, ErrEncryptedNoKey)
	_, err = Open(path, Options{
		Now: newFakeClock().Now, Cipher: testCipher(t, 2)})
	assert.ErrorIs(t, err, ErrWrongKey)
	_, err = Open(path, Options{Now: newFakeClock().Now, Encrypt: true})
	assert.ErrorIs(t, err, ErrEncryptedNoKey)
}

func TestTamperedSealedValueIsSkippedNotTrusted(t *testing.T) {
	for name, tamper := range map[string]func([]byte){
		"ciphertext": func(b []byte) { b[len(b)-1] ^= 1 },
		"expiry":     func(b []byte) { b[9] ^= 1 },
		"key id":     func(b []byte) { b[headerSize+3] ^= 1 },
	} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "state.db")
			s, err := openSealed(t, path, testCipher(t, 1), true)
			require.NoError(t, err)
			require.NoError(t, state(s).Put("k", "v"))
			raw := rawValue(t, s, "k")
			tamper(raw)
			require.NoError(t, s.update(func(tx *bolt.Tx) error {
				return tx.Bucket([]byte(State)).Put([]byte("k"), raw)
			}))
			_, ok, err := state(s).Get("k")
			require.NoError(t, err)
			assert.False(t, ok)
			assert.Equal(t, uint64(1), s.Stats().CorruptRecords)
		})
	}
}

func TestUnopenableValueIsKeptByThePass(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.db")
	s, err := openSealed(t, path, testCipher(t, 1), true)
	require.NoError(t, err)
	require.NoError(t, state(s).Put("k", "v"))
	raw := rawValue(t, s, "k")
	raw[len(raw)-1] ^= 1
	require.NoError(t, s.update(func(tx *bolt.Tx) error {
		s.encrypt = false
		return tx.Bucket([]byte(State)).Put([]byte("k"), raw)
	}))
	_, err = s.Recrypt(context.Background())
	require.NoError(t, err)
	assert.Equal(t, raw, rawValue(t, s, "k"), "nothing is discarded")
}

func TestMirrorDoesNotRewriteUnchangedSealedValues(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.db")
	s, err := openSealed(t, path, testCipher(t, 1), true)
	require.NoError(t, err)
	m := NewMirror(state(s))
	items := map[string]Item[string]{"a": {Value: "1"}, "b": {Value: "2"}}
	diff, err := m.Replace(items)
	require.NoError(t, err)
	assert.Equal(t, 2, diff.Put)
	// A new mirror re-reads the file and must see the same digests.
	diff, err = NewMirror(state(s)).Replace(items)
	require.NoError(t, err)
	assert.Zero(t, diff.Put)
}

func BenchmarkPutValue(b *testing.B) {
	for name, encrypt := range map[string]bool{
		"plain": false, "sealed": true} {
		b.Run(name, func(b *testing.B) {
			var c *Cipher
			if encrypt {
				c, _ = NewCipher(bytes.Repeat([]byte{1}, KeySize))
			}
			s, err := Open(filepath.Join(b.TempDir(), "s.db"), Options{
				Now: newFakeClock().Now, Cipher: c, Encrypt: encrypt})
			if err != nil {
				b.Fatal(err)
			}
			defer func() { _ = s.Close() }()
			if _, err := s.Claim(); err != nil {
				b.Fatal(err)
			}
			value := string(bytes.Repeat([]byte("x"), 2048))
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				if err := state(s).Put("k", value); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func BenchmarkRecryptBucket(b *testing.B) {
	c, _ := NewCipher(bytes.Repeat([]byte{1}, KeySize))
	value := string(bytes.Repeat([]byte("x"), 2048))
	for i := 0; i < b.N; i++ {
		b.StopTimer()
		path := filepath.Join(b.TempDir(), "s.db")
		p, _ := Open(path, Options{Now: newFakeClock().Now})
		_, _ = p.Claim()
		items := map[string]Item[string]{}
		for j := 0; j < 5000; j++ {
			items[string(rune('a'+j%26))+string(rune(j))] =
				Item[string]{Value: value}
		}
		_ = state(p).PutAll(items)
		_ = p.Close()
		s, _ := Open(path, Options{
			Now: newFakeClock().Now, Cipher: c, Encrypt: true})
		_, _ = s.Claim()
		b.StartTimer()
		if _, err := s.Recrypt(context.Background()); err != nil {
			b.Fatal(err)
		}
		b.StopTimer()
		_ = s.Close()
	}
}
