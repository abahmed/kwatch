package scenarios

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/replay"
)

// A fail-closed webhook's backend is down and the alert is open; then the
// Service's EndpointSlices disappear while the pods stay unready. The
// webhook is still uncallable, so the incident must stay open: no slices
// means nothing ready, not "cannot tell".
func TestWebhookBackendSlicesGoneMidOutageKeepsTheIncidentOpen(
	t *testing.T,
) {
	c := newCluster(scenarioStart, "")
	hook, _ := buildWebhookBackendUnready(c)
	c.after(10 * time.Minute)
	c.remove(unreadyClusterSlice(c, "policy-system", "policy-webhook",
		hook.pod(0, "n1", notReady), hook.pod(1, "n2", notReady)))
	c.after(20 * time.Minute)

	result := replayLog(t, c.log(), replay.Options{Tail: 2 * time.Hour})

	announced := decisionsOf(result, incident.Announce, "")
	require.NotEmpty(t, announced, "the webhook outage was never announced")
	for _, d := range decisionsOf(result, incident.Resolve, "") {
		assert.Failf(t, "resolved while the webhook is still broken",
			"incident %s rooted at %s", d.Incident.ID,
			d.Incident.Root.String())
	}
	open := 0
	for _, p := range result.Incidents {
		if p.State == incident.Open {
			open++
		}
	}
	assert.Positive(t, open, "no incident is open at the end")
}
