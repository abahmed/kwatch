package kube_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// sampleStore keeps the saved windows in memory.
type sampleStore struct {
	saved []kube.SavedSample
	saves int
}

func (s *sampleStore) LoadSamples() ([]kube.SavedSample, error) {
	return s.saved, nil
}

func (s *sampleStore) SaveSamples(samples []kube.SavedSample) error {
	s.saved, s.saves = samples, s.saves+1
	return nil
}

// restart stops the round, which saves its windows, and starts a new
// one on the same store, which restores them.
func (h *sampleHarness) restart(store *sampleStore) {
	stopped(h.round)
	h.round = kube.NewLogSampleRound(kube.LogSampleConfig{
		Logs: h.reader, Model: h.model, Now: func() time.Time { return h.now },
		Submit: func(_ context.Context, o ...inventory.Observation) {
			h.sent = append(h.sent, o...)
		}, Store: store})
	stopped(h.round)
}

// stopped runs round with a context that has ended: it loads, makes a
// round that reads nothing, and saves.
func stopped(round *kube.LogSampleRound) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	round.Run(ctx)
}

func (h *sampleHarness) withStore(store *sampleStore) {
	h.round = kube.NewLogSampleRound(kube.LogSampleConfig{
		Logs: h.reader, Model: h.model, Now: func() time.Time { return h.now },
		Submit: func(_ context.Context, o ...inventory.Observation) {
			h.sent = append(h.sent, o...)
		}, Store: store})
}

func newestOf(sent []inventory.Observation) map[string]inventory.Value {
	return sent[len(sent)-1].Attributes
}

// An error storm going on when kwatch restarts is still a burst against
// the windows read before the storm.
func TestLogSampleStormStaysABurstAcrossARestart(t *testing.T) {
	h := newSampleHarness(t)
	store := &sampleStore{}
	h.withStore(store)
	dep := inventory.CoreID(kube.KindDeployment, "shop", "orders")
	h.workload("orders", true)
	h.reader.lines = []string{"info ok"}
	for range 10 {
		h.round.Round(context.Background())
		h.now = h.now.Add(2 * time.Minute)
	}
	h.reader.lines = errorLines(60)
	h.round.Round(context.Background())
	pattern, _ := h.sampled(dep)
	require.Equal(t, "..........B", pattern)

	h.now = h.now.Add(time.Minute)
	h.restart(store)
	h.sent = nil
	for range 10 {
		h.now = h.now.Add(2 * time.Minute)
		h.round.Round(context.Background())
	}
	pattern, _ = h.sampled(dep)
	assert.Equal(t, "BBBBBBBBBB", pattern)
}

// A call failing when kwatch restarts goes on from when it began, not
// from the start of the windows read since.
func TestLogSampleFailingCallKeepsItsStartAcrossARestart(t *testing.T) {
	h := newSampleHarness(t)
	store := &sampleStore{}
	h.withStore(store)
	h.workload("orders", true)
	h.reader.lines = []string{"info ok"}
	for range 5 {
		h.round.Round(context.Background())
		h.now = h.now.Add(2 * time.Minute)
	}
	began := h.now
	h.reader.lines = []string{
		"error: dial tcp 10.0.0.5:5432: connect: connection refused"}
	for range 3 {
		h.round.Round(context.Background())
		h.now = h.now.Add(2 * time.Minute)
	}
	require.True(t, began.Equal(newestOf(h.sent)[kube.AttrLogCallSince].
		AsTime()))

	h.restart(store)
	for range 5 {
		h.round.Round(context.Background())
		h.now = h.now.Add(2 * time.Minute)
	}
	newest := newestOf(h.sent)
	_, fromStart := newest[kube.AttrLogCallFromStart]
	assert.False(t, fromStart)
	assert.True(t, began.Equal(newest[kube.AttrLogCallSince].AsTime()),
		"%v", newest[kube.AttrLogCallSince])
}
