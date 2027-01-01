package dashboard

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/detection/reasons"
	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// stallIncident is a node incident whose one member reports a stall
// with the evidence given.
func stallIncident(evidence ...detection.Evidence) incident.Incident {
	p := testIncident("s1", "", 0)
	p.Root = inventory.CoreID(kube.KindNode, "", "n1")
	f := detection.Finding{Entity: p.Root, Reason: reasons.NodePSIHigh,
		Severity: detection.Warning, Since: testEpoch,
		Summary: "Node is under CPU pressure: tasks waited for CPU " +
			"over 20% of the time for 5 minutes",
		Evidence: evidence}
	p.Members = map[detection.Key]detection.Finding{f.Key(): f}
	return p
}

// A node incident proves its stall with the reading its finding
// carries: the page never shows a stall without one.
func TestStallProofShowsTheReading(t *testing.T) {
	p := stallIncident(
		detection.Evidence{Label: detection.EvidenceStalled,
			Value: "27% of the last minute"},
		detection.Evidence{Label: detection.EvidenceStalledOn,
			Value: "CPU"})

	d := buildDetail(p, detailContext{now: testEpoch})

	require.NotEmpty(t, d.Summary.Proof)
	assert.Equal(t, SummaryProof{Kind: "node",
		Text:   "Tasks on node n1 waited for CPU",
		Detail: "27% of the last minute", At: testEpoch},
		d.Summary.Proof[0])
}

// A finding kept from before the resource was in its evidence still
// shows its share.
func TestStallProofWithoutTheResource(t *testing.T) {
	p := stallIncident(detection.Evidence{
		Label: detection.EvidenceStalled, Value: "31% of the last minute"})

	got := stallProof(&IncidentDetail{stalls: stallsOf(p)})

	require.Len(t, got, 1)
	assert.Equal(t, "Tasks on node n1 stalled", got[0].Text)
	assert.Equal(t, "31% of the last minute", got[0].Detail)
}

// Only a node finding with a reading gives a stall proof.
func TestStallsOfSkipsFindingsWithoutAReading(t *testing.T) {
	p := stallIncident()

	assert.Empty(t, stallsOf(p))
}
