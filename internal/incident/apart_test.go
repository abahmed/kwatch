package incident

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/inventory"
)

// An occurrence that ended in a split remembers it, so a return soon
// after never reads as one after a recovery.
func TestOccurrenceRemembersASplit(t *testing.T) {
	at := time.Date(2026, 1, 15, 10, 0, 0, 0, time.UTC)
	ended := func(why Reason) *Incident {
		return &Incident{State: Resolved, Resolved: at, Timeline: []Event{
			{At: at.Add(-time.Hour), Text: "its failures went their own " +
				"ways; this ends here"},
			{At: at, Text: "resolved: " + string(why)}}}
	}
	assert.True(t, occurrenceOf(ended(ReasonApart)).Split)
	assert.False(t, occurrenceOf(ended("healthy for 3m0s")).Split)
	open := ended(ReasonApart)
	open.State = Open
	assert.False(t, open.EndedApart(), "only a resolved incident")
}

// A split close is no recovery: nothing is watched for a fix.
func TestSplitIsNoRecovery(t *testing.T) {
	assert.False(t, isRecovery(ReasonApart))
	m := &Manager{}
	got := m.recoveryOf(&Incident{}, time.Time{}, ReasonApart)
	assert.Equal(t, Recovery{}, got)
}

// An incident one of whose failures recovered since people last heard
// does not split as its last one moves: it ends as a recovery.
func TestRecoveredFailureStopsASplit(t *testing.T) {
	root := inventory.CoreID("deployment", "shop", "api")
	p := &Incident{movedTo: []inventory.EntityID{root}}
	p.markApart()
	assert.Equal(t, []inventory.EntityID{root}, p.Moved.Apart)
	p.Moved.recovered = true
	p.markApart()
	assert.Empty(t, p.Moved.Apart)
}
