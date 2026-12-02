package incident

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

// The recurrence note counts the told occurrences History keeps, not
// every opening: openings whose failures moved to another incident are no
// time of their own, and nobody was told of these. With no earlier time
// told it gives no count. It names when the last time was, never the ID
// of an incident it forgets.
func TestManagerRecurrenceNoteUsesOneCountAndNoID(t *testing.T) {
	m := NewManager(Config{IDNonce: testNonce}, &stubExplainer{})
	now := at(48 * time.Hour)
	var openings []time.Time
	for i := range 20 {
		openings = append(openings, at(time.Duration(i)*time.Hour))
	}
	previous := &Incident{ID: "inc-old", Root: podSig("service-a").Entity,
		State: Resolved, Opened: at(40 * time.Hour),
		Resolved: at(41 * time.Hour), Occurrences: openings,
		History: []Occurrence{{Opened: at(time.Hour),
			Resolved: at(2 * time.Hour)}}}
	p := &Incident{ID: "inc-new", Root: previous.Root, Opened: now}

	m.recur(p, previous, now)

	note := p.Timeline[len(p.Timeline)-1].Text
	assert.Equal(t, "happened again (last time Wed 04:00 UTC)", note)
	assert.False(t, strings.Contains(note, "inc-"))
	assert.Equal(t, 1, p.TimesThisWeek(now))
}

// The timeline counts what Slack counts: the times people were told of.
// A blip nobody heard of is no "time this week" in either, so the note
// and the message never give two numbers for one return.
func TestRecurrenceNoteCountsOnlyToldTimes(t *testing.T) {
	m := NewManager(Config{IDNonce: testNonce}, &stubExplainer{})
	now := at(48 * time.Hour)
	previous := &Incident{ID: "inc-old", Root: podSig("service-a").Entity,
		State: Resolved, Opened: at(40 * time.Hour),
		Resolved: at(41 * time.Hour),
		History: []Occurrence{
			{Opened: at(time.Hour), Resolved: at(2 * time.Hour),
				Heard: true},
			{Opened: at(20 * time.Hour), Resolved: at(20*time.Hour +
				time.Minute)}}}
	previous.sent.told = true
	p := &Incident{ID: "inc-new", Root: previous.Root, Opened: now}

	m.recur(p, previous, now)

	note := p.Timeline[len(p.Timeline)-1].Text
	assert.Equal(t, "happened again (3rd time this week, last time "+
		"Wed 04:00 UTC)", note, "two told before, the blip is not")
}

// The week count never falls below the "Nth time in 2h" count the
// incident told last: no number contradicts another.
func TestTimesThisWeekIsNeverBelowTheRepeatCount(t *testing.T) {
	p := Incident{RepeatCount: 4, History: []Occurrence{
		{Opened: at(time.Hour), Heard: true}}}
	assert.Equal(t, 4, p.TimesThisWeek(at(2*time.Hour)))
	p.RepeatCount = 0
	assert.Equal(t, 2, p.TimesThisWeek(at(2*time.Hour)))
}
