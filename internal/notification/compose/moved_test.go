package compose

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// movedInto is the "Moved" resolve of a chat-told crash whose failures
// went to the namespace's incident, which people find at reach.
func movedInto(reach incident.MovedReach) incident.Decision {
	p := crashIncident()
	p.Members = nil
	p.State, p.Resolved = incident.Resolved, revisionNow
	p.SupersededBy = "inc-20240115-0002"
	p.SupersededRoot = inventory.CoreID("namespace", "", "staging")
	p.Moved = incident.Moved{Into: p.SupersededBy, IntoReach: reach}
	return incident.Decision{Action: incident.Resolve, Incident: p,
		Reason: incident.ReasonSuperseded}
}

// A thread that says "Moved" never points at nothing: when the incident
// that took over is only in the daily summary, or nowhere, it says so,
// in both editions. The title stays the move itself.
func TestMovedNoteSaysWhereAnUnpostedIncidentIs(t *testing.T) {
	cases := []struct {
		reach incident.MovedReach
		want  string
	}{
		{incident.ReachSummary, "That incident is Low, so kwatch posts " +
			"nothing about it here: find it in the daily summary."},
		{incident.ReachNone, "That incident needs no alert, so kwatch " +
			"posts nothing about it here or in the daily summary."},
	}
	for _, tc := range cases {
		for _, w := range []Writer{{}, {Community: true}} {
			msg := w.Write(movedInto(tc.reach), revisionNow)
			assert.Contains(t, msg.Note, tc.want)
			assert.Equal(t, "Moved: this is now part of the namespace "+
				"staging failure.", msg.Title)
		}
	}
}

// When the chat shows the incident that took over, the move is all the
// thread needs.
func TestMovedNoteIntoAPostedIncidentSaysOnlyTheMove(t *testing.T) {
	msg := Writer{}.Write(movedInto(incident.ReachChat), revisionNow)

	assert.Equal(t, "Moved: this is now part of the namespace staging "+
		"failure.", msg.Title)
	assert.NotContains(t, msg.Note, "daily summary")
	assert.NotContains(t, msg.Note, "posts nothing")
}

// A root whose name already begins with "the" gets no second one.
func TestMovedNoteNamesTheKubernetesAPIOnce(t *testing.T) {
	d := movedInto(incident.ReachChat)
	d.Incident.SupersededRoot = kube.APIServer

	assert.Contains(t, Writer{}.Write(d, revisionNow).Title,
		"now part of the Kubernetes API failure")
}
