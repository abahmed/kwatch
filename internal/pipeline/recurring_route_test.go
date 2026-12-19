package pipeline

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/notification"
)

// A return of an incident that keeps coming back reaches every provider
// as an update of the conversation it already has, at the digest tier.
// No provider is paged for it: it raises no page, opens no page key and
// is not a message of its own for the pagers to open.
func TestRecurringReturnPagesNoOne(t *testing.T) {
	e, seen := holdsHarness(t, incident.Digest, "r")
	e.deps.Incidents.RecordPaged("r", true)
	d := decisionOf(e, "r", incident.Update)
	d.Reason, d.Recurring, d.Thread = incident.ReasonFailingAgain, true, true
	d.Incident.RepeatCount = 4

	e.announcer.send(context.Background(), d, holdsNow)

	require.Len(t, *seen, 1)
	m := (*seen)[0]
	assert.Equal(t, notification.StatusLow, m.Status)
	assert.Equal(t, "info", m.Route.Severity)
	assert.False(t, m.RaisesPage, "no new page")
	assert.False(t, m.PageKeyed)
	assert.False(t, m.Opens, "an update of its own thread")
}
