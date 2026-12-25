package storage

import (
	"math/rand/v2"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFirstSyncWithWritesBetweenChunks(t *testing.T) {
	s := openPrimary(t)
	r := rand.New(rand.NewPCG(7, 8))
	seed(t, s, 4*chunkEntries)
	randomWrites(t, s, r, 200)
	src := newSource(t, s, StreamOptions{})
	f := newFollower(t)
	l := connect(src, f, func(m message, frame []byte) []byte {
		if m.Kind == kindChunk {
			randomWrites(t, s, r, 40)
			require.NoError(t, state(s).Delete(
				"seed"+strconv.Itoa(10000+r.IntN(4*chunkEntries))))
		}
		return frame
	})
	l.waitSynced(t, src.Head())
	l.stop()

	assert.Greater(t, l.sent[kindChunk], len(streamedBuckets))
	requireSame(t, s, f)
}

func TestFirstSyncDuringOnlineRewrite(t *testing.T) {
	old := reclaimMin
	reclaimMin = 1
	t.Cleanup(func() { reclaimMin = old })
	s := openPrimary(t)
	big := strings.Repeat("x", 4000)
	var keys []string
	for i := range 3 * chunkEntries {
		keys = append(keys, "big"+strconv.Itoa(10000+i))
		require.NoError(t, state(s).Put(keys[i], big))
	}
	require.NoError(t, TimelineLog[string](s).Append("e", s.Now(), "v"))
	require.NoError(t, state(s).DeleteMany(keys[:len(keys)-chunkEntries/2]))
	src := newSource(t, s, StreamOptions{})
	f := newFollower(t)
	rewritten := false
	l := connect(src, f, func(m message, frame []byte) []byte {
		if m.Kind == kindChunk && !rewritten {
			var err error
			rewritten, err = s.Reclaim()
			require.NoError(t, err)
			require.NoError(t,
				TimelineLog[string](s).Append("e", s.Now(), "w"))
		}
		return frame
	})
	l.waitSynced(t, src.Head())
	l.stop()

	assert.True(t, rewritten)
	requireSame(t, s, f)
}

func TestFirstSyncAfterBacklogOverflow(t *testing.T) {
	for name, limits := range map[string]StreamOptions{
		"changes": {BacklogChanges: 5},
		"bytes":   {BacklogBytes: 400},
	} {
		t.Run(name, func(t *testing.T) {
			s := openPrimary(t)
			r := rand.New(rand.NewPCG(9, 10))
			src := newSource(t, s, limits)
			f := newFollower(t)
			l := connect(src, f, nil)
			l.waitSynced(t, 0)
			l.stop()
			randomWrites(t, s, r, 100)

			l = connect(src, f, nil)
			l.waitSynced(t, src.Head())
			l.stop()
			assert.Positive(t, l.sent[kindChunk])
			requireSame(t, s, f)
		})
	}
}

func TestBacklogOverflowDuringFirstSyncEndsSession(t *testing.T) {
	s := openPrimary(t)
	r := rand.New(rand.NewPCG(11, 12))
	seed(t, s, 10)
	src := newSource(t, s, StreamOptions{BacklogChanges: 3})
	f := newFollower(t)
	once := false
	l := connect(src, f, func(m message, frame []byte) []byte {
		if m.Kind == kindChunk && !once {
			once = true
			randomWrites(t, s, r, 50)
		}
		return frame
	})
	served, _ := l.ends()

	assert.ErrorIs(t, served, ErrBacklog)
	assert.Zero(t, f.Status().Number)
	assert.NoFileExists(t, f.path+syncSuffix)
}

func TestFirstSyncRejectsWrongContent(t *testing.T) {
	s := openPrimary(t)
	seed(t, s, 3)
	src := newSource(t, s, StreamOptions{})
	f := newFollower(t)
	before := contentOf(t, f.db)
	l := connect(src, f, func(m message, frame []byte) []byte {
		if m.Kind == kindChunk && len(m.Pairs) > 0 {
			m.Pairs = m.Pairs[1:]
			var out strings.Builder
			require.NoError(t, writeMessage(&out, m))
			return []byte(out.String())
		}
		return frame
	})
	_, followed := l.ends()

	assert.ErrorIs(t, followed, ErrChecksum)
	assert.Equal(t, before, contentOf(t, f.db), "old file is kept")
}

func TestSumFollowsWritesAfterFirstSync(t *testing.T) {
	s := openPrimary(t)
	r := rand.New(rand.NewPCG(13, 14))
	seed(t, s, chunkEntries+7)
	src := newSource(t, s, StreamOptions{})
	for range 3 {
		point, err := src.checkpoint()
		require.NoError(t, err)
		sum, sequences, err := fileSum(s.bolt())
		require.NoError(t, err)
		require.Equal(t, sum, point.sum)
		require.Equal(t, sequences, point.sequences)
		randomWrites(t, s, r, 100)
	}
}

func TestFollowerTakesOverAndRefusesOlderTerm(t *testing.T) {
	old := openPrimary(t)
	require.NoError(t, state(old).Put("a", "b"))
	oldSource := newSource(t, old, StreamOptions{})
	path := filepath.Join(t.TempDir(), "standby.db")
	f := followerAt(t, path)
	l := connect(oldSource, f, nil)
	l.waitSynced(t, 0)
	l.stop()
	require.NoError(t, f.Close())

	next := openStoreAt(t, path)
	term := claim(t, next)
	require.NoError(t, state(next).Put("c", "d"))
	assert.Equal(t, old.Epoch()+1, term)
	newSrc := newSource(t, next, StreamOptions{})
	other := newFollower(t)
	l = connect(newSrc, other, nil)
	l.waitSynced(t, 0)
	l.stop()
	requireSame(t, next, other)

	served, followed := connect(oldSource, other, nil).ends()
	assert.ErrorIs(t, served, ErrRefused)
	assert.ErrorIs(t, followed, ErrRefused)
	requireSame(t, next, other)
	require.NoError(t, next.Close())

	// The claimed file's own position no longer counts.
	again := followerAt(t, path)
	_, _, valid, err := again.held()
	require.NoError(t, err)
	assert.False(t, valid)
}

func TestNewTermMeansFirstSync(t *testing.T) {
	s := openPrimary(t)
	require.NoError(t, state(s).Put("a", "b"))
	src := newSource(t, s, StreamOptions{})
	f := newFollower(t)
	l := connect(src, f, nil)
	l.waitSynced(t, 0)

	next, err := s.ClaimNew()
	require.NoError(t, err)
	served, _ := l.ends()
	assert.ErrorIs(t, served, ErrSourceClosed)

	l = connect(newSource(t, next, StreamOptions{}), f, nil)
	l.waitSynced(t, 0)
	l.stop()
	assert.Positive(t, l.sent[kindChunk])
	assert.Equal(t, next.Epoch(), f.Status().Term)
	requireSame(t, next, f)
}
