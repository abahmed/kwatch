package storage

import (
	"math/rand/v2"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSourceNeedsClaim(t *testing.T) {
	s := openStoreAt(t, filepath.Join(t.TempDir(), "state.db"))
	t.Cleanup(func() { _ = s.Close() })
	_, err := s.NewSource(StreamOptions{})
	assert.ErrorIs(t, err, ErrNotClaimed)
}

func TestFollowerCopiesContentAndSequences(t *testing.T) {
	s := openPrimary(t)
	r := rand.New(rand.NewPCG(1, 2))
	seed(t, s, 2*chunkEntries+1)
	randomWrites(t, s, r, 100)
	src := newSource(t, s, StreamOptions{})
	f := newFollower(t)

	l := connect(src, f, nil)
	l.waitSynced(t, 0)
	randomWrites(t, s, r, 200)
	l.waitSynced(t, src.Head())
	followers := src.Followers()
	status := f.Status()
	l.stop()

	require.Len(t, followers, 1)
	assert.True(t, status.Synced)
	assert.Zero(t, status.Lag())
	assert.Equal(t, s.Epoch(), status.Term)
	assert.Equal(t, src.Head(), status.Number)
	assert.False(t, f.Status().Synced, "a cut standby is not in sync")
	assert.Empty(t, src.Followers())
	requireSame(t, s, f)
}

func TestFollowerResumesAfterCutsAndRestarts(t *testing.T) {
	s := openPrimary(t)
	r := rand.New(rand.NewPCG(3, 4))
	src := newSource(t, s, StreamOptions{})
	path := filepath.Join(t.TempDir(), "standby.db")
	f := followerAt(t, path)
	for round := range 12 {
		l := connect(src, f, nil)
		l.waitSynced(t, src.Head())
		randomWrites(t, s, r, 20)
		l.waitSynced(t, src.Head())
		l.stop()
		requireSame(t, s, f)
		if round > 0 {
			assert.Zero(t, l.sent[kindChunk], "round %d", round)
		}
		randomWrites(t, s, r, 20)
		if round%3 == 0 {
			require.NoError(t, f.Close())
			f = followerAt(t, path)
		}
	}
}

func TestFollowerCutAtAnyFrame(t *testing.T) {
	s := openPrimary(t)
	r := rand.New(rand.NewPCG(5, 6))
	seed(t, s, chunkEntries)
	src := newSource(t, s, StreamOptions{})
	f := newFollower(t)
	for range 30 {
		left := 1 + r.IntN(25)
		l := connect(src, f, func(_ message, frame []byte) []byte {
			randomWrite(t, s, r)
			if left--; left == 0 {
				return nil
			}
			return frame
		})
		l.ends()
	}
	l := connect(src, f, nil)
	l.waitSynced(t, src.Head())
	l.stop()
	requireSame(t, s, f)
}

func TestFollowerCopiesEncryptionMarks(t *testing.T) {
	cipher, err := NewCipher(make([]byte, 32))
	require.NoError(t, err)
	s, err := Open(filepath.Join(t.TempDir(), "state.db"), Options{
		Now: newFakeClock().Now, Cipher: cipher, Encrypt: true})
	require.NoError(t, err)
	t.Cleanup(func() { _ = s.Close() })
	claim(t, s)
	require.NoError(t, state(s).Put("a", "b"))
	src := newSource(t, s, StreamOptions{})
	f := newFollower(t)
	l := connect(src, f, nil)
	l.waitSynced(t, 0)
	_, err = s.Recrypt(t.Context())
	require.NoError(t, err)
	l.waitSynced(t, src.Head())
	l.stop()

	requireSame(t, s, f)
	assert.Contains(t, contentOf(t, f.db).entries,
		"meta/"+string(encCompleteKey))
}
