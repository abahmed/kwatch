package kube

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/inventory"
)

// memoryKeptStore is a KeptLogStore in memory.
type memoryKeptStore struct {
	logs    []KeptLog
	loadErr error
	saves   int
}

func (s *memoryKeptStore) LoadKept() ([]KeptLog, error) {
	return s.logs, s.loadErr
}

func (s *memoryKeptStore) SaveKept(logs []KeptLog) error {
	s.saves++
	s.logs = logs
	return nil
}

// keptRound is a crash-log round over an empty model with keep and
// store, at the clock now.
func keptRound(
	store KeptLogStore, now *time.Time,
) (*CrashLogRound, *LogKeep) {
	keep := NewLogKeep()
	return NewCrashLogRound(CrashLogConfig{
		Model: inventory.NewModel(inventory.Options{
			EnrichmentSources: EnrichmentSources()}),
		Now:    func() time.Time { return *now },
		Submit: func(context.Context, ...inventory.Observation) {},
		Keep:   keep, KeepStore: store,
	}), keep
}

// runStopped runs round until its context ends, as at shutdown.
func runStopped(round *CrashLogRound) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	round.Run(ctx)
}

// A pod deleted before a restart keeps its crash lines after it: the
// kubelet cannot serve them again.
func TestKeptLinesOutliveARestart(t *testing.T) {
	store := &memoryKeptStore{}
	now := fixedNow()
	first, keep := keptRound(store, &now)
	pod := inventory.CoreID(KindPod, "ns", "job-1")
	keep.keep(ContainerID("ns", "job-1", "app"), true, now,
		[]string{"panic: boom"})
	runStopped(first)

	now = now.Add(time.Hour)
	second, restored := keptRound(store, &now)
	runStopped(second)

	got := restored.OfPod(pod, now)
	require.Len(t, got, 1, "restored after the restart")
	assert.Equal(t, []string{"panic: boom"}, got[0].Lines)
	assert.True(t, got[0].Previous)
	assert.Equal(t, fixedNow(), got[0].At, "read when the failure was seen")
}

// Saves are spaced out and skipped when nothing changed; the final
// save is not spaced out.
func TestKeptLinesSaveCadence(t *testing.T) {
	store := &memoryKeptStore{}
	now := fixedNow()
	round, keep := keptRound(store, &now)
	round.loadKept()
	round.saveKept(false)
	assert.Zero(t, store.saves, "nothing kept, nothing to save")

	keep.keep(ContainerID("ns", "a", "app"), false, now, []string{"x"})
	round.saveKept(false)
	keep.keep(ContainerID("ns", "b", "app"), false, now, []string{"y"})
	now = now.Add(time.Minute)
	round.saveKept(false)
	assert.Equal(t, 1, store.saves, "spaced out by keptSaveEvery")

	round.saveKept(true)
	assert.Equal(t, 2, store.saves)
	assert.Len(t, store.logs, 2)
	round.saveKept(true)
	assert.Equal(t, 2, store.saves, "unchanged")

	now = now.Add(keptLogTTL)
	round.saveKept(true)
	assert.Empty(t, store.logs, "expired lines leave the saved copy")
}

// Lines that cannot be read are not overwritten by this session's.
func TestKeptLinesNotSavedAfterAFailedLoad(t *testing.T) {
	store := &memoryKeptStore{loadErr: errors.New("disk")}
	now := fixedNow()
	round, keep := keptRound(store, &now)
	keep.keep(ContainerID("ns", "a", "app"), false, now, []string{"x"})
	runStopped(round)
	assert.Zero(t, store.saves)
}

// Saved lines are checked like a fresh read: expired, future, foreign
// or empty logs are dropped, and the count, lines and line length are
// bounded.
func TestKeptLinesRestoreIsBounded(t *testing.T) {
	now := fixedNow()
	long := strings.Repeat("e", 4*maxMessageLength)
	var many []string
	for i := range 4 * keptLogLines {
		many = append(many, fmt.Sprintf("line %d", i))
	}
	saved := []KeptLog{
		{Container: ContainerID("ns", "old", "app"),
			At: now.Add(-keptLogTTL - time.Second), Lines: []string{"x"}},
		{Container: ContainerID("ns", "future", "app"),
			At: now.Add(time.Hour), Lines: []string{"x"}},
		{Container: inventory.CoreID(KindPod, "ns", "pod"),
			At: now, Lines: []string{"x"}},
		{Container: ContainerID("ns", "quiet", "app"), At: now,
			Lines: []string{""}},
		{Container: ContainerID("ns", "big", "app"), At: now,
			Lines: append(many, long)},
	}
	for i := range 2 * maxKeptLogs {
		saved = append(saved, KeptLog{
			Container: ContainerID("ns", fmt.Sprintf("p%d", i), "app"),
			At:        now.Add(-time.Duration(i+1) * time.Second),
			Lines:     []string{"y"}})
	}
	keep := NewLogKeep()

	assert.Equal(t, maxKeptLogs, keep.restore(saved, now))

	big := keep.OfPod(inventory.CoreID(KindPod, "ns", "big"), now)
	require.Len(t, big, 1)
	assert.Len(t, big[0].Lines, keptLogLines)
	assert.LessOrEqual(t, len(big[0].Lines[keptLogLines-1]), keptLineBytes)
	for _, gone := range []string{"old", "future", "pod", "quiet"} {
		assert.Empty(t, keep.OfPod(
			inventory.CoreID(KindPod, "ns", gone), now), gone)
	}
	assert.Empty(t, keep.OfPod(inventory.CoreID(KindPod, "ns",
		fmt.Sprintf("p%d", 2*maxKeptLogs-1)), now), "the oldest went first")
}
