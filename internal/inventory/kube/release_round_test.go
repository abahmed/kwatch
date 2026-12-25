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

// releaseHarness runs the round over a Deployment whose ReplicaSets and
// pods the test puts in the model.
type releaseHarness struct {
	*sampleHarness
	round *kube.ReleaseRound
	dep   inventory.EntityID
}

func newReleaseHarness(t *testing.T) *releaseHarness {
	h := &releaseHarness{sampleHarness: newSampleHarness(t),
		dep: inventory.CoreID(kube.KindDeployment, "shop", "cart")}
	h.put(h.dep, nil, nil)
	h.round = kube.NewReleaseRound(kube.ReleaseRoundConfig{
		Model: h.model, Now: func() time.Time { return h.now },
		Submit: func(_ context.Context, o ...inventory.Observation) {
			h.sent = append(h.sent, o...)
		}})
	return h
}

// version puts a ReplicaSet with one pod that uses that much memory.
func (h *releaseHarness) version(
	revision, name string, ready bool, memory, throttled float64,
) {
	set := inventory.CoreID(kube.KindReplicaSet, "shop", name)
	pod := inventory.CoreID(kube.KindPod, "shop", name+"-x")
	h.put(set, map[string]inventory.Value{
		kube.AttrRevision: inventory.Text(revision)}, &h.dep)
	h.put(pod, map[string]inventory.Value{
		kube.AttrPhase: inventory.Text("Running"),
		kube.AttrReady: inventory.Bool(ready)}, &set)
	h.put(inventory.CoreID(kube.KindContainer, "shop", name+"-x/app"),
		map[string]inventory.Value{
			kube.AttrMemoryWorking: inventory.Number(memory),
			kube.AttrThrottledPct:  inventory.Number(throttled)}, &pod)
}

func (h *releaseHarness) last() map[string]inventory.Value {
	require.NotEmpty(h.t, h.sent)
	return h.sent[len(h.sent)-1].Attributes
}

const mib = 1 << 20

func (h *releaseHarness) minutes(n int, step func()) {
	for range n {
		h.now = h.now.Add(time.Minute)
		step()
		h.round.Round(context.Background())
	}
}

func TestReleaseRoundComparesTheVersionWithTheOneBefore(t *testing.T) {
	h := newReleaseHarness(t)
	h.minutes(10, func() { h.version("1", "cart-a", true, 100*mib, 2) })
	assert.Empty(t, h.sent, "one version is nothing to compare")

	h.minutes(4, func() { h.version("2", "cart-b", true, 300*mib, 40) })
	assert.Empty(t, h.sent, "too few readings of the new version")

	h.minutes(1, func() { h.version("2", "cart-b", true, 300*mib, 40) })
	got := h.last()
	assert.Equal(t, inventory.Number(100*mib),
		got[kube.AttrReleaseMemoryBefore])
	assert.Equal(t, inventory.Number(300*mib),
		got[kube.AttrReleaseMemoryAfter])
	assert.Equal(t, inventory.Number(2),
		got[kube.AttrReleaseThrottledBefore])
	assert.Equal(t, inventory.Number(40),
		got[kube.AttrReleaseThrottledAfter])
	assert.NotContains(t, got, kube.AttrReleaseErrorsAfter,
		"no log was sampled")
}

func TestReleaseRoundLeavesOutPodsThatAreNotReady(t *testing.T) {
	h := newReleaseHarness(t)
	h.minutes(10, func() { h.version("1", "cart-a", true, 100*mib, 2) })
	h.minutes(20, func() { h.version("2", "cart-b", false, 900*mib, 90) })
	assert.Empty(t, h.sent)
}

func TestReleaseRoundCountsALogSampleOnceForItsVersion(t *testing.T) {
	h := newReleaseHarness(t)
	sample := func(pod string, errs float64) {
		h.put(h.dep, map[string]inventory.Value{
			kube.AttrLogPod:    inventory.Text(pod),
			kube.AttrLogErrors: inventory.Number(errs),
			kube.AttrLogWindow: inventory.Number(120)}, nil)
	}
	h.minutes(6, func() {
		h.version("1", "cart-a", true, 100*mib, 0)
		sample("cart-a-x", 2)
	})
	h.minutes(6, func() {
		h.version("2", "cart-b", true, 100*mib, 0)
		sample("cart-b-x", 40)
	})
	got := h.last()
	assert.Equal(t, inventory.Number(1), got[kube.AttrReleaseErrorsBefore])
	assert.Equal(t, inventory.Number(20), got[kube.AttrReleaseErrorsAfter])
}

func TestReleaseRoundStopsTellingAnOldRelease(t *testing.T) {
	h := newReleaseHarness(t)
	h.minutes(6, func() { h.version("1", "cart-a", true, 100*mib, 0) })
	h.minutes(6, func() { h.version("2", "cart-b", true, 200*mib, 0) })
	require.NotEmpty(t, h.last())
	h.now = h.now.Add(25 * time.Hour)
	h.minutes(1, func() { h.version("2", "cart-b", true, 200*mib, 0) })
	assert.Empty(t, h.last(), "the comparison is cleared")
}
