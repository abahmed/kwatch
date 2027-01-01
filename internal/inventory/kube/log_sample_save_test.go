package kube

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/inventory"
)

type memorySamples struct {
	saved []SavedSample
	err   error
	saves int
}

func (m *memorySamples) LoadSamples() ([]SavedSample, error) {
	return m.saved, m.err
}

func (m *memorySamples) SaveSamples(s []SavedSample) error {
	m.saved, m.saves = s, m.saves+1
	return nil
}

func savedRound(store SampleStore, now *time.Time) *LogSampleRound {
	return NewLogSampleRound(LogSampleConfig{
		Model: inventory.NewModel(inventory.Options{}),
		Now:   func() time.Time { return *now }, Store: store})
}

// Saved windows are checked like fresh ones: in order, read before now,
// within the history, of a sampled kind, and bounded in number.
func TestRestoredWindowsAreBounded(t *testing.T) {
	now := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	var windows []SavedWindow
	for i := range 3 * maxSavedWindows {
		windows = append(windows, SavedWindow{
			At: now.Add(-time.Duration(i) * time.Second)})
	}
	got := restoredWindows(append([]SavedWindow{{},
		{At: now.Add(-2 * time.Hour), Burst: true},
		{At: now.Add(-time.Hour / 2)}, {At: now.Add(-time.Hour)},
		{At: now.Add(time.Hour)}}, windows...), now)
	require.Len(t, got, 2, "out of order, future and old bursts go")
	assert.Equal(t, now.Add(-time.Hour/2), got[0].at)
	assert.Equal(t, now, got[1].at)
	assert.True(t, got[0].capped, "its lines are unknown")

	var many []SavedWindow
	for i := range 3 * maxSavedWindows {
		many = append(many, SavedWindow{
			At: now.Add(-time.Hour + time.Duration(i)*time.Second)})
	}
	assert.Len(t, restoredWindows(many, now), maxSavedWindows)

	store := &memorySamples{}
	for i := range 2 * maxSavedSamples {
		store.saved = append(store.saved, SavedSample{
			Workload: inventory.CoreID(KindDeployment, "shop",
				fmt.Sprintf("w%d", i)),
			Windows: []SavedWindow{{At: now, Burst: true}}})
	}
	store.saved = append([]SavedSample{{
		Workload: inventory.CoreID(KindPod, "shop", "p"),
		Windows:  []SavedWindow{{At: now}}}}, store.saved...)
	round := savedRound(store, &now)
	round.loadSaved()
	assert.Len(t, round.restored, maxSavedSamples)
	assert.NotContains(t, round.restored,
		inventory.CoreID(KindPod, "shop", "p"))
}

// Only the windows a restart would lose something of are saved, the
// most recently read first.
func TestSavedSamplesAreTheOnesWorthIt(t *testing.T) {
	now := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	store := &memorySamples{}
	round := savedRound(store, &now)
	round.loadSaved()
	quiet := inventory.CoreID(KindDeployment, "shop", "quiet")
	burst := inventory.CoreID(KindDeployment, "shop", "burst")
	call := inventory.CoreID(KindDeployment, "shop", "call")
	round.history[quiet] = []windowCount{{at: now, errors: 3}}
	round.history[burst] = []windowCount{{at: now.Add(-time.Minute)},
		{at: now, burst: true}}
	round.history[call] = []windowCount{{at: now.Add(time.Second),
		callFailure: "error: dial tcp 10.0.0.1:80: i/o timeout"}}

	round.saveSamples(false)

	require.Len(t, store.saved, 2)
	assert.Equal(t, call, store.saved[0].Workload)
	assert.Equal(t, burst, store.saved[1].Workload)
	assert.Len(t, store.saved[1].Windows, 2, "with its quiet windows")
	round.saveSamples(false)
	assert.Equal(t, 1, store.saves, "at most every sampleSaveEvery")
	round.saveSamples(true)
	assert.Equal(t, 2, store.saves, "and when it stops")
}

// Windows that could not be read are never replaced with none.
func TestSampleWindowsNotReadAreNotSaved(t *testing.T) {
	now := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	store := &memorySamples{err: errors.New("unreadable")}
	round := savedRound(store, &now)
	round.loadSaved()
	round.history[inventory.CoreID(KindDeployment, "shop", "a")] =
		[]windowCount{{at: now, burst: true}}
	round.saveSamples(true)
	assert.Zero(t, store.saves)
}

// The round starts before the model is synced: restored windows wait
// for their workload to be listed, and go once they are older than the
// history without it.
func TestRestoredWindowsWaitForTheirWorkload(t *testing.T) {
	now := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	w := inventory.CoreID(KindDeployment, "shop", "api")
	gone := inventory.CoreID(KindDeployment, "shop", "gone")
	saved := []SavedWindow{{At: now.Add(-time.Minute), Burst: true}}
	store := &memorySamples{saved: []SavedSample{
		{Workload: w, Windows: saved}, {Workload: gone, Windows: saved}}}
	round := savedRound(store, &now)
	round.loadSaved()

	round.adoptRestored(nil)
	round.forgetGone(nil)
	require.Len(t, round.restored, 2, "nothing listed yet")

	now = now.Add(30 * time.Minute)
	round.adoptRestored([]inventory.EntityID{w})
	assert.Len(t, round.history[w], 1)
	assert.NotContains(t, round.restored, w)

	now = now.Add(31 * time.Minute)
	round.adoptRestored([]inventory.EntityID{w})
	assert.Empty(t, round.restored, "never listed within the history")
}

// A name's line is saved once, with its newest window, and the saved
// windows stay within a size whatever the workloads hold.
func TestSavedSamplesStaySmall(t *testing.T) {
	now := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	line := strings.Repeat("x", maxQuotedLine)
	missing := map[string]string{"db.shop": line}
	windows := []windowCount{{at: now.Add(-time.Minute),
		unresolved: missing}, {at: now, unresolved: missing}}
	saved := savedSample(inventory.CoreID(KindDeployment, "shop", "a"),
		windows)
	assert.Equal(t, map[string]string{"db.shop": ""},
		saved.Windows[0].Unresolved)
	assert.Equal(t, missing, saved.Windows[1].Unresolved)
	got := persistentLine(restoredWindows(saved.Windows, now))
	assert.Equal(t, line, got, "the line it is reported with")

	round := savedRound(&memorySamples{}, &now)
	full := map[string]string{}
	for i := range maxTrackedLines {
		full[fmt.Sprintf("db%d.shop", i)] = line
	}
	for i := range maxSavedSamples {
		var held []windowCount
		for j := range maxSavedWindows {
			held = append(held, windowCount{burst: true, unresolved: full,
				at: now.Add(time.Duration(j-maxSavedWindows) * time.Minute)})
		}
		round.history[inventory.CoreID(KindDeployment, "shop",
			fmt.Sprintf("w%d", i))] = held
	}
	size := 0
	for _, s := range round.snapshot() {
		size += savedSize(s)
	}
	assert.LessOrEqual(t, size, maxSavedBytes)
}

func persistentLine(windows []windowCount) string {
	line := ""
	for _, w := range windows {
		if l, ok := w.unresolved["db.shop"]; ok {
			line = l
		}
	}
	return line
}
