package incident

import (
	"time"

	"github.com/abahmed/kwatch/internal/inventory"
)

// Event is one line of the incident timeline.
type Event struct {
	At   time.Time
	Text string
	// Entity is the member the event is about: the one that joined or
	// recovered. Nil for events about the incident itself.
	Entity *inventory.EntityID `json:",omitempty"`
	// Repeats counts earlier entries that said the same thing and were
	// folded into this one to keep the timeline within its bound.
	Repeats int `json:",omitempty"`
	// Gap counts the entries dropped right after this one to keep the
	// timeline within its bound (see trimTimeline). Entries before and
	// after the gap are kept, so the gap marks where history is missing.
	Gap int `json:",omitempty"`
	// StillFailing marks the note of a member that left while its object
	// still failed in another way: it moved to another incident or was
	// reworded, and did not recover.
	StillFailing bool `json:",omitempty"`
}

// notedAt reports an event that says text about the same entity at the
// same instant already on the timeline. Several members moving together
// each wrote "cause revised: now explained by X" at one instant, so one
// revision showed as six identical lines and crowded out history.
func (inc *Incident) notedAt(
	at time.Time, text string, about *inventory.EntityID,
) bool {
	for i := len(inc.Timeline) - 1; i >= 0; i-- {
		e := inc.Timeline[i]
		if !e.At.Equal(at) {
			return false
		}
		if e.Text == text && sameEntity(e.Entity, about) {
			return true
		}
	}
	return false
}

func sameEntity(a, b *inventory.EntityID) bool {
	return a == b || a != nil && b != nil && *a == *b
}
