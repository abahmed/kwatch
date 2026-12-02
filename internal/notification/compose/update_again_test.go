package compose

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
)

func TestWriteFailingAgainCarriesTheReturnCount(t *testing.T) {
	p := podCrash(incident.Notify)
	p.RepeatCount = 4
	d := incident.Decision{Action: incident.Update, Incident: p,
		Reason: incident.ReasonFailingAgain}

	msg := Writer{}.Write(d, writerNow.Add(time.Minute))

	assert.Contains(t, msg.Note,
		"is failing again: 4th time in two hours.")
}

func TestWriteFailingAgainWithoutANoteStillSaysSo(t *testing.T) {
	d := incident.Decision{Action: incident.Update,
		Incident: podCrash(incident.Notify),
		Reason:   incident.ReasonFailingAgain}

	msg := Writer{}.Write(d, writerNow)

	assert.Contains(t, msg.Note, "is failing again.")
}

// A failure that left the incident it was moved into while still
// failing never stopped: its thread hears it is still failing, and no
// return count.
func TestWriteFailingAgainOfAFailureThatLeftAnotherIncident(t *testing.T) {
	p := podCrash(incident.Notify)
	p.RepeatCount = 4
	np1 := inventory.CoreID("Node", "", "np1")
	p.Pending.ScheduleLeftUpdate(writerNow, np1)
	d := incident.Decision{Action: incident.Update, Incident: p,
		Reason: incident.ReasonFailingAgain}

	msg := Writer{}.Write(d, writerNow.Add(time.Minute))

	assert.Contains(t, msg.Note,
		"is still failing and is no longer part of the Node np1 incident.")
	assert.NotContains(t, msg.Note, "failing again")
	assert.NotContains(t, msg.Note, "4th time")
}

// aboutEntity is the Entity of a timeline event about one member.
func aboutEntity(id inventory.EntityID) *inventory.EntityID { return &id }
