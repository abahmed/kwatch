package investigate

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// The only recent line of a container killed out of memory is a warning:
// nothing is quoted.
func TestInvestigateMemoryKillQuotesNoWarning(t *testing.T) {
	_, p, app := crashedIncident(t)
	model := testModel(t, observed(app, map[string]inventory.Value{
		kube.AttrRestarts: num(3), kube.AttrLastExitCode: num(137),
		kube.AttrLastReason: text("OOMKilled")}))
	logs := func(context.Context, inventory.EntityID) []string {
		return []string{"[08:07:41 WRN] Failed to determine the https port"}
	}

	_, r := planAndRun(t, Sources{Model: model, Logs: logs}, p)

	assert.Empty(t, evidenceOf(r, incident.FactError))
	assert.Empty(t, r.Output)
}
