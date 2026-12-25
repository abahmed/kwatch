package storage

import (
	"context"
	"math/rand/v2"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// confirmWithin is Confirm with a deadline.
func confirmWithin(src *Source, wait time.Duration) Confirmation {
	ctx, cancel := context.WithTimeout(context.Background(), wait)
	defer cancel()
	return src.Confirm(ctx)
}

// waitHeard blocks until the source heard the standby confirm its head.
// waitSynced returns when the confirmation leaves the standby.
func waitHeard(t *testing.T, src *Source) {
	t.Helper()
	require.Eventually(t, func() bool {
		states := src.Followers()
		return len(states) == 1 && states[0].Synced &&
			states[0].Confirmed >= src.Head()
	}, 30*time.Second, time.Millisecond)
}

func TestConfirmDoesNotWaitWithoutAStandby(t *testing.T) {
	src := newSource(t, openPrimary(t), StreamOptions{})

	assert.Equal(t, NoStandby, confirmWithin(src, time.Minute))
}

func TestConfirmMeansTheStandbyHasTheChange(t *testing.T) {
	s := openPrimary(t)
	src := newSource(t, s, StreamOptions{})
	f := newFollower(t)
	l := connect(src, f, nil)
	waitHeard(t, src)
	r := rand.New(rand.NewPCG(5, 6))

	for range 50 {
		randomWrites(t, s, r, 1)
		head := src.Head()
		assert.Equal(t, Confirmed, confirmWithin(src, time.Minute))
		assert.GreaterOrEqual(t, f.Status().Number, head)
	}
	l.stop()

	assert.Equal(t, NoStandby, confirmWithin(src, time.Minute),
		"a standby that left is not waited for")
}

// A standby that hangs costs one wait. It counts again once it caught up.
func TestConfirmWaitsOnceForAStandbyThatHangs(t *testing.T) {
	s := openPrimary(t)
	src := newSource(t, s, StreamOptions{})
	hang := make(chan struct{})
	l := connect(src, newFollower(t), func(m message, f []byte) []byte {
		if m.Kind == kindChange {
			<-hang
		}
		return f
	})
	waitHeard(t, src)
	require.NoError(t, state(s).Put("one", "x"))

	assert.Equal(t, Late, confirmWithin(src, 20*time.Millisecond))
	require.NoError(t, state(s).Put("two", "x"))
	assert.Equal(t, NoStandby, confirmWithin(src, time.Minute))

	close(hang)
	waitHeard(t, src)
	require.NoError(t, state(s).Put("three", "x"))
	assert.Equal(t, Confirmed, confirmWithin(src, time.Minute))
	l.stop()
}

func TestConfirmEndsWithTheSource(t *testing.T) {
	s := openPrimary(t)
	src := newSource(t, s, StreamOptions{})
	hang := make(chan struct{})
	l := connect(src, newFollower(t), func(m message, f []byte) []byte {
		if m.Kind == kindChange {
			<-hang
		}
		return f
	})
	waitHeard(t, src)
	require.NoError(t, state(s).Put("one", "x"))
	time.AfterFunc(20*time.Millisecond, src.Close)

	assert.Equal(t, NoStandby, confirmWithin(src, time.Minute))
	close(hang)
	l.stop()
}
