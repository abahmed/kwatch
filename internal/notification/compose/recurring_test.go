package compose

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/notification"
)

// The one message that says an incident keeps coming back gives the
// count and says where its returns go now.
func TestWriteKeepsComingBackSaysWhereReturnsGo(t *testing.T) {
	p := podCrash(incident.Digest)
	p.RepeatCount = 3
	d := incident.Decision{Action: incident.Update, Incident: p,
		Reason: incident.ReasonFailingAgain, KeepsComingBack: true}

	msg := Writer{}.Write(d, writerNow.Add(time.Minute))

	assert.Contains(t, msg.Note,
		"keeps coming back: 3rd time in two hours.")
	assert.Contains(t, msg.Note,
		"Later returns post here as short updates, and once a day in the digest.")
	assert.NotContains(t, msg.Note, "is failing again")
}

// Any other return is worded as before.
func TestWriteFailingAgainIsNotTheKeepsComingBackMessage(t *testing.T) {
	p := podCrash(incident.Notify)
	p.RepeatCount = 3
	d := incident.Decision{Action: incident.Update, Incident: p,
		Reason: incident.ReasonFailingAgain}

	msg := Writer{}.Write(d, writerNow.Add(time.Minute))

	assert.Contains(t, msg.Note, "is failing again: 3rd time in two hours.")
	assert.NotContains(t, msg.Note, "keeps coming back")
}

// A later return of an incident that keeps coming back is one short
// sentence in its thread: the thread already has the story.
func TestWriteRecurringReturnIsOneShortSentence(t *testing.T) {
	p := podCrash(incident.Digest)
	p.RepeatCount = 4
	d := incident.Decision{Action: incident.Update, Incident: p,
		Reason: incident.ReasonFailingAgain, Recurring: true,
		Thread: true}

	msg := Writer{}.Write(d, writerNow.Add(time.Minute))

	assert.Contains(t, msg.Note, "is failing again: 4th time in two hours.")
	assert.NotContains(t, msg.Note, "keeps coming back")
	assert.Equal(t, notification.StatusLow, msg.Status,
		"the digest tier: not a page, not a notification")
	assert.Equal(t, "info", msg.Route.Severity)
	assert.False(t, msg.RaisesPage)
	assert.False(t, msg.PageKeyed)
}

// The digest line of an incident that keeps coming back says how often
// it came back, not how long it has been failing.
func TestDigestLineSaysItKeepsComingBack(t *testing.T) {
	p := podCrash(incident.Digest)
	p.RepeatCount = 4
	p.Delivery.MarkRecurring()

	title := Writer{}.OngoingTitle(p, nil, writerNow)

	assert.Contains(t, title, "keeps coming back: 4 times in two hours")
	assert.NotContains(t, title, "still failing")
	assert.NotContains(t, title, "failing again")
}

// An incident that does not keep coming back is listed as before.
func TestDigestLineOfAnOrdinaryIncidentIsUnchanged(t *testing.T) {
	p := podCrash(incident.Digest)
	p.RepeatCount = 4

	title := Writer{}.OngoingTitle(p, nil, writerNow)

	assert.NotContains(t, title, "keeps coming back")
}

// The Community edition words a recurring return the same way: it is a
// lead only, so there is no detail Pro adds to leave out.
func TestWriteRecurringReturnInTheCommunityEdition(t *testing.T) {
	p := podCrash(incident.Digest)
	p.RepeatCount = 5
	d := incident.Decision{Action: incident.Update, Incident: p,
		Reason: incident.ReasonFailingAgain, Recurring: true,
		Thread: true}

	msg := Writer{Community: true}.Write(d, writerNow.Add(time.Minute))

	assert.Contains(t, msg.Note, "is failing again: 5th time in two hours.")
	assert.NotContains(t, msg.Note, "Pro")
}

// A return long after the run began is told in the window it spans.
func TestWriteRecurringReturnNamesTheWindowTheRunSpans(t *testing.T) {
	p := podCrash(incident.Digest)
	p.RepeatCount = 6
	d := incident.Decision{Action: incident.Update, Incident: p,
		Reason: incident.ReasonFailingAgain, Recurring: true,
		Thread: true}

	msg := Writer{}.Write(d, p.Opened.Add(3*time.Hour+30*time.Minute))

	assert.Contains(t, msg.Note, "is failing again: 6th time in four hours.")
}
