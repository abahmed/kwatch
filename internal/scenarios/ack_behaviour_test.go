package scenarios

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/incident"
)

// An acknowledged incident says so once, stays quiet for the eight days
// it is acknowledged (a reminder would be due after seven), and says once
// that the acknowledgement is gone.
func TestAckAnnotationIsToldOnceEachWayAndSilencesReminders(t *testing.T) {
	result := replayNamed(t, "ack-annotation")

	var reasons []incident.Reason
	for _, d := range result.Decisions {
		reasons = append(reasons, d.Reason)
	}
	assert.Equal(t, []incident.Reason{incident.ReasonSettled,
		incident.ReasonAcknowledged, incident.ReasonAckRemoved}, reasons)
	assert.Empty(t, decisionsOf(result, incident.Update,
		incident.ReasonReminder))
	ack := result.Decisions[1].Incident.Ack
	require.NotNil(t, ack)
	assert.Equal(t, "looking into it", ack.Note)
	assert.Equal(t, "deployment", string(ack.On.Kind))
}

// An annotation written while the incident settles is mentioned in the
// announcement, and the thread gets no separate acknowledgement.
func TestAckAlreadyPresentIsMentionedInTheAnnouncement(t *testing.T) {
	result := replayNamed(t, "ack-at-announce")

	require.Len(t, result.Messages, 1)
	assert.Contains(t, result.Messages[0].Note,
		"It is already acknowledged (annotation on deployment/service-b)")
	assert.Empty(t, decisionsOf(result, incident.Update,
		incident.ReasonAcknowledged))
}

// An annotation left over from an earlier incident does not acknowledge
// the new one: nothing says it is acknowledged, and it still reminds.
func TestStaleAckIsIgnoredAndTheIncidentStillReminds(t *testing.T) {
	result := replayNamed(t, "ack-stale-ignored")

	var reasons []incident.Reason
	digests := 0
	for _, d := range result.Decisions {
		if d.Reason == "digest" {
			// The daily line of a notification still failing.
			digests++
			continue
		}
		reasons = append(reasons, d.Reason)
		assert.Nil(t, d.Incident.Ack)
	}
	assert.Equal(t, []incident.Reason{incident.ReasonSettled,
		incident.ReasonReminder}, reasons)
	assert.Equal(t, 7, digests, "one a day after the first")
	for _, m := range result.Messages {
		assert.NotContains(t, m.Note, "acknowledged")
	}
}

// A crashing pod that was deleted and replaced is not "a change fixed
// it": nothing was changed.
func TestReplacedPodIsNotCreditedWithTheFix(t *testing.T) {
	result := replayNamed(t, "pod-replaced-not-the-fix")

	resolves := decisionsOf(result, incident.Resolve, "")
	require.Len(t, resolves, 1)
	assert.Equal(t, incident.FixNone, resolves[0].Incident.Fix)
	assert.Nil(t, resolves[0].Incident.FixedBy)
}

// The owner of the namespace routes an incident whose workload has none.
func TestOwnerOfTheNamespaceRoutesTheIncident(t *testing.T) {
	result := replayNamed(t, "owner-routed")

	require.NotEmpty(t, result.Messages)
	for i, m := range result.Messages {
		assert.Equal(t, []string{"service-b"}, m.Route.Owners, "message %d", i)
	}
}

// With no owner anywhere the incident has none, and goes to the routes
// that ask for no owner.
func TestIncidentWithoutAnOwnerRoutesWithNone(t *testing.T) {
	result := replayNamed(t, "bad-rollout")

	require.NotEmpty(t, result.Messages)
	for _, m := range result.Messages {
		assert.Empty(t, m.Route.Owners)
	}
}
