package dashboard

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/detection/reasons"
	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
)

// oomIncident is an OOM incident of deployment api whose container was
// killed after the given restarts and a last run of ran.
func oomIncident(restarts, ran string, previous bool) incident.Incident {
	p := summaryIncident()
	p.Mode, p.PreviousServes = detection.ModeOOMKilled, previous
	container := inventory.EntityID{Kind: "Container", Namespace: "shop",
		Name: "api-1/app"}
	f := detection.Finding{Entity: container, Reason: reasons.OOMKilled,
		Mode: detection.ModeOOMKilled, Severity: detection.Critical,
		Evidence: []detection.Evidence{
			{Label: "restarts", Value: restarts},
			{Label: detection.EvidenceRanFor, Value: ran}}}
	p.Members = map[detection.Key]detection.Finding{f.Key(): f}
	return p
}

func TestSummaryWhatSaysALoneMemoryKillOnce(t *testing.T) {
	p := oomIncident("1", "10h57m", false)
	d := toDetail(p)

	assert.Equal(t, "Deployment api in shop ran out of memory once.",
		whatOf(&d, p))
}

func TestSummaryWhatSaysALoneMemoryKillOfANewVersionOnce(t *testing.T) {
	p := oomIncident("1", "40m", true)
	d := toDetail(p)

	assert.Equal(t, "The new version of api ran out of memory once. "+
		"The previous version is still serving users.", whatOf(&d, p))
}

func TestSummaryWhatKeepsRepeatedMemoryKills(t *testing.T) {
	for _, c := range []struct{ restarts, ran string }{
		{"4", "3h59m"}, {"1", "10s"},
	} {
		p := oomIncident(c.restarts, c.ran, false)
		d := toDetail(p)

		assert.Equal(t, "Deployment api in shop keeps running out of "+
			"memory.", whatOf(&d, p), c)
	}
}
