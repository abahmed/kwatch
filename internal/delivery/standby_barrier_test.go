package delivery

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fakeBarrier is a standby that confirms when the store has a record.
type fakeBarrier struct {
	needed bool
	hang   bool
	asked  chan int // records on disk when a confirmation was asked
	store  *memOutbox
}

func (b *fakeBarrier) Needed() bool { return b.needed }

func (b *fakeBarrier) Confirm(ctx context.Context) bool {
	b.asked <- b.store.len()
	if b.hang {
		<-ctx.Done()
		return false
	}
	return true
}

func sendThrough(t *testing.T, b *fakeBarrier) time.Duration {
	t.Helper()
	b.store, b.asked = newMemOutbox(), make(chan int, 8)
	provider := newScriptedProvider(nil)
	manager := outboxManager(t, provider, b.store)
	manager.SetBarrier(b)
	require.NoError(t, manager.Start(context.Background()))
	t.Cleanup(func() { shutdownManager(manager) })
	began := time.Now()
	manager.Notify("disk full")
	require.Equal(t, "disk full", provider.receive(t))
	return time.Since(began)
}

func TestSendWaitsForItsRecordAndTheStandby(t *testing.T) {
	b := &fakeBarrier{needed: true}
	sendThrough(t, b)

	assert.Equal(t, 1, <-b.asked, "the record is on disk before it asks")
}

func TestSendGoesOutWhenTheStandbyHangs(t *testing.T) {
	b := &fakeBarrier{needed: true, hang: true}

	assert.GreaterOrEqual(t, sendThrough(t, b), standbyWait)
}

func TestSendAsksNobodyWithoutAStandby(t *testing.T) {
	b := &fakeBarrier{}
	sendThrough(t, b)

	assert.Empty(t, b.asked)
}
