package storage

import (
	"bytes"
	"net"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// v2.1 upgrades v2.0 installations in place, with standbys of either
// release following a primary of the other during the upgrade: both
// numbers must stay what v2.0 wrote and spoke.
func TestStreamFormatAndSchemaArePinned(t *testing.T) {
	assert.Equal(t, 2, SchemaVersion)
	assert.Equal(t, 1, StreamFormat)
}

// olderPrimary makes the primary's frames say the schema before this
// one, as a primary of the previous release does.
func olderPrimary(t *testing.T) tapFunc {
	return func(m message, _ []byte) []byte {
		m.Schema = SchemaVersion - 1
		var frame bytes.Buffer
		require.NoError(t, writeMessage(&frame, m))
		return frame.Bytes()
	}
}

func TestFollowerKnowsWhenItWasCaughtUp(t *testing.T) {
	s := openPrimary(t)
	require.NoError(t, state(s).Put("k", "v"))
	src := newSource(t, s, StreamOptions{})
	clock := newFakeClock()
	f, err := OpenFollower(filepath.Join(t.TempDir(), "standby.db"),
		clock.Now)
	require.NoError(t, err)
	t.Cleanup(func() { _ = f.Close() })
	assert.True(t, f.Status().CaughtUpAt.IsZero(), "never in sync")

	l := connect(src, f, nil)
	l.waitSynced(t, src.Head())
	clock.Advance(time.Minute)
	synced := clock.Now()
	assert.Equal(t, synced, f.Status().CaughtUpAt, "in sync now")
	l.stop()
	clock.Advance(time.Minute)

	status := f.Status()
	assert.False(t, status.Synced)
	assert.Equal(t, synced, status.CaughtUpAt, "the last time in sync")
}

func TestSourceTakesANewerStandbyOnly(t *testing.T) {
	for name, tc := range map[string]struct {
		schema uint64
		answer kind
	}{
		"same":  {SchemaVersion, kindWelcome},
		"newer": {SchemaVersion + 1, kindWelcome},
		"older": {SchemaVersion - 1, kindRefuse},
	} {
		t.Run(name, func(t *testing.T) {
			src := newSource(t, openPrimary(t), StreamOptions{})
			primary, standby := net.Pipe()
			done := make(chan error, 1)
			go func() { done <- src.Serve(t.Context(), primary) }()
			require.NoError(t, writeMessage(standby, message{
				Kind: kindHello, Format: StreamFormat,
				Schema: tc.schema}))
			answer, err := readMessage(standby)
			require.NoError(t, err)
			assert.Equal(t, tc.answer, answer.Kind)
			_ = standby.Close()
			<-done
		})
	}
}

// A newer standby copies an older primary, keeps its schema while it
// follows, and migrates the copy when it claims it.
func TestStandbyFollowsAnOlderPrimaryAndMigratesOnClaim(t *testing.T) {
	runs := 0
	withMigrations(t, markStep(SchemaVersion-1, &runs))
	s := openPrimary(t)
	require.NoError(t, state(s).Put("k", "old"))
	src := newSource(t, s, StreamOptions{})
	path := filepath.Join(t.TempDir(), "standby.db")
	f := followerAt(t, path)

	l := connect(src, f, olderPrimary(t))
	l.waitSynced(t, src.Head())
	l.stop()
	require.NoError(t, f.Close())
	version, _ := fileFacts(t, path)
	assert.Equal(t, uint64(SchemaVersion-1), version)
	f = followerAt(t, path)
	require.NoError(t, f.Close())
	version, _ = fileFacts(t, path)
	assert.Equal(t, uint64(SchemaVersion-1), version,
		"a copy is not migrated while it follows")
	assert.Zero(t, runs)

	claimed := openStoreAt(t, path)
	claim(t, claimed)
	got, found, err := state(claimed).Get("k")
	require.NoError(t, err)
	require.NoError(t, claimed.Close())
	assert.True(t, found)
	assert.Equal(t, "old", got)
	version, marked := fileFacts(t, path)
	assert.Equal(t, uint64(SchemaVersion), version)
	assert.True(t, marked)
}

func TestStandbyRefusesAPrimaryItCannotMigrate(t *testing.T) {
	src := newSource(t, openPrimary(t), StreamOptions{})
	l := connect(src, newFollower(t), olderPrimary(t))

	_, followed := l.ends()
	assert.ErrorIs(t, followed, ErrRefused)
}

// A copy of an older primary that the primary's upgrade made newer
// cannot resume: it syncs again from the start.
func TestCopySyncsAgainWhenThePrimarySchemaChanged(t *testing.T) {
	withMigrations(t, markStep(SchemaVersion-1, new(int)))
	s := openPrimary(t)
	require.NoError(t, state(s).Put("k", "v"))
	src := newSource(t, s, StreamOptions{})
	path := filepath.Join(t.TempDir(), "standby.db")
	f := followerAt(t, path)
	l := connect(src, f, olderPrimary(t))
	l.waitSynced(t, src.Head())
	l.stop()

	l = connect(src, f, nil)
	_, followed := l.ends()
	assert.ErrorIs(t, followed, ErrRefused, "no resume across schemas")
	l = connect(src, f, nil)
	l.waitSynced(t, src.Head())
	l.stop()
	require.NoError(t, f.Close())

	assert.Positive(t, l.sent[kindChunk], "synced from the start")
	version, _ := fileFacts(t, path)
	assert.Equal(t, uint64(SchemaVersion), version)
}

func TestSequencesOfBucketsOnlyOneSideKnowsAreZero(t *testing.T) {
	assert.True(t, sameSequences(map[string]uint64{"a": 1, "new": 0},
		map[string]uint64{"a": 1}))
	assert.False(t, sameSequences(map[string]uint64{"a": 1, "new": 2},
		map[string]uint64{"a": 1}))
	assert.False(t, sameSequences(map[string]uint64{"a": 1},
		map[string]uint64{"a": 2}))
}
