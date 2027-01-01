package compose

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/incident"
)

// An incident that split is no resolve of the week, now or as an earlier
// occurrence: its failures went on in the incidents they went to, which
// the facts count, as for a superseded incident.
func TestWeeklyFactsLeaveOutASplit(t *testing.T) {
	split := rolledBackIncident()
	split.Timeline = []incident.Event{{At: split.Resolved,
		Text: "resolved: " + string(incident.ReasonApart)}}
	split.History[0].Split = true
	facts := collectWeekly(WeeklyInput{Now: weeklyNow,
		Incidents: []incident.Incident{split}})
	assert.Zero(t, facts.resolved)
	assert.Nil(t, facts.longest)

	healed := rolledBackIncident()
	facts = collectWeekly(WeeklyInput{Now: weeklyNow,
		Incidents: []incident.Incident{healed}})
	assert.Equal(t, 2, facts.resolved)
}
