package dashboard

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/redact"
)

// splitAt is an incident that split an hour before testEpoch, after an
// earlier occurrence that split as well: its failures went on under
// causes of their own, so nothing of it resolved.
func splitAt(id string) incident.Incident {
	p := testIncident(id, "shop", -3*time.Hour)
	p.State, p.Resolved = incident.Resolved, before(time.Hour)
	p.Timeline = []incident.Event{{At: p.Resolved,
		Text: resolvedPrefix + string(incident.ReasonApart)}}
	p.History = []incident.Occurrence{{Opened: before(6 * time.Hour),
		Resolved: before(5 * time.Hour), Heard: true, Split: true}}
	return p
}

// A split is no resolve: today's count, the activity, the days, the
// told resolves, the week's durations and the noisy occurrences leave
// it out, as they leave out a superseded close.
func TestSplitClosesAreNoResolves(t *testing.T) {
	p := splitAt("s")
	assert.Zero(t, insightsOf(p).Today.Resolved)
	day := buildActivity([]incident.Incident{p}, testEpoch,
		24*time.Hour, redact.Evidence, true)
	for _, e := range day.Events {
		assert.NotEqual(t, activityResolved, e.Kind, "%+v", e)
	}
	assert.Empty(t, resolves(p))
	assert.Empty(t, resolvesTold(p))
	week := newTrendWeek(testEpoch, time.UTC)
	assert.Empty(t, resolvedIn(p, week, nil))
	for _, o := range occurrencesOf(p) {
		assert.True(t, o.resolved.IsZero(), "%+v", o)
	}

	healed := splitAt("h")
	healed.Timeline[0].Text = resolvedPrefix + "healthy for 3m0s"
	healed.History[0].Split = false
	assert.Equal(t, 2, insightsOf(healed).Today.Resolved)
	assert.Len(t, resolves(healed), 2)
}
