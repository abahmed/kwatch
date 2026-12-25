package pipeline

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/detection"
)

// Until the sources are listed nothing is explained, and nothing that
// happened meanwhile is lost.
func TestTheFirstExplanationWaitsForTheLists(t *testing.T) {
	var f firstSolve
	f.start(editStart)
	one := detection.Transition{}

	assert.True(t, f.waiting(editStart, []detection.Transition{one}))
	assert.True(t, f.waiting(editStart.Add(time.Second),
		[]detection.Transition{one}))
	f.end()
	assert.False(t, f.waiting(editStart.Add(2*time.Second), nil))
	assert.Len(t, f.release([]detection.Transition{one}), 3)
	assert.Empty(t, f.release(nil), "held transitions are told once")
}

// A source that never lists does not keep kwatch quiet.
func TestTheFirstExplanationWaitIsBounded(t *testing.T) {
	var f firstSolve
	f.start(editStart)
	assert.False(t, f.waiting(editStart.Add(firstSolveWait), nil))
}

// An engine nobody promised a sync explains at once.
func TestWithoutASyncToAwaitNothingWaits(t *testing.T) {
	var f firstSolve
	assert.False(t, f.waiting(editStart, nil))
}

// What half of the cluster said while the lists were read, and took back,
// is not told as if it still held.
func TestARaiseTakenBackWhileWaitingIsNotTold(t *testing.T) {
	var f firstSolve
	f.start(editStart)
	gone := detection.Finding{Reason: "FailedGetScale"}
	stays := detection.Finding{Reason: "HPATargetMissing"}
	f.waiting(editStart, []detection.Transition{
		{Kind: detection.Raised, Finding: gone}})
	f.waiting(editStart, []detection.Transition{
		{Kind: detection.Cleared, Finding: gone},
		{Kind: detection.Raised, Finding: stays}})

	assert.Equal(t, []detection.Transition{
		{Kind: detection.Cleared, Finding: gone},
		{Kind: detection.Raised, Finding: stays}}, f.release(nil))
}
