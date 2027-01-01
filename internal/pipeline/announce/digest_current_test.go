package announce

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/notification"
	"github.com/abahmed/kwatch/internal/notification/compose"
	"github.com/abahmed/kwatch/internal/rootcause/explain"
)

// A digest entry queued while a node stalled on memory, whose finding
// then says the stall moved to CPU without a decision, is listed with
// the words its incident holds when the digest is written.
func TestDigestListsWhatTheIncidentHoldsWhenSent(t *testing.T) {
	node := inventory.EntityID{Kind: kube.KindNode, Name: "node-a"}
	stall := func(words string) detection.Finding {
		return detection.Finding{Entity: node, Reason: "NodeStall",
			Severity: detection.Warning, Since: foldNow.Add(-time.Hour),
			Summary: "Node is under " + words + " pressure"}
	}
	m := incident.NewManager(incident.Config{}, explain.NewSolver())
	m.Restore([]incident.Record{{ID: "inc-n", Root: node,
		Tier: incident.Digest, State: incident.Open,
		Opened: foldNow.Add(-time.Hour), ToldKnown: true,
		PagedKnown: true}}, foldNow)
	m.Apply(explain.Snapshot{Now: foldNow,
		Model: inventory.NewModel(inventory.Options{}),
		Findings: map[inventory.EntityID][]detection.Finding{
			node: {stall("memory")}}}, nil,
		[]detection.Transition{{Kind: detection.Raised,
			Finding: stall("memory")}})
	queued := m.Incident("inc-n")
	require.NotNil(t, queued)
	var sent []notification.Message
	writer := compose.Writer{}
	c := New(Env{Incidents: m, Messages: writer, Write: writer.Write,
		SaveStartup: func(StartupState) {},
		Sink: func(_ context.Context, _ incident.Decision,
			msg notification.Message) {
			sent = append(sent, msg)
		}})
	c.Low.Since = foldNow.Add(-DigestWindow)
	c.Low.Opened = []incident.Decision{{Action: incident.Announce,
		Incident: *queued}}

	m.Restate([]detection.Finding{stall("CPU")})
	c.flushDigest(context.Background(), foldNow)

	require.Len(t, sent, 1)
	assert.Contains(t, sent[0].Note, "under CPU pressure")
	assert.NotContains(t, sent[0].Note, "memory")
}
