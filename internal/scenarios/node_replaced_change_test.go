package scenarios

import (
	"context"
	"strings"
	"testing"

	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/pipeline/investigate"
	"github.com/abahmed/kwatch/internal/replay"
)

// The replay leaves the investigation out (newDependencies), so the
// change it names before a failure is checked here: the incident as it
// was told, correlated on the model of the replay. The OOM kill comes
// eleven hours after node-a was tainted and replaced by a new machine
// of the same name. The single-replica risk stands since minutes after
// the replacement, so the taint of the earlier machine sits just before
// it; neither that taint nor the replacement is a change before this
// failure, and nothing else changed then.
func TestNoChangeBeforeAnOOMHoursAfterTheNodeWasReplaced(t *testing.T) {
	log, e := loadScenario(t, "oom-hours-after-node-replaced")
	opts := e.options(log.Start)
	deps := withSync(newDependencies(), opts)
	result, err := replay.Run(context.Background(), log, deps, opts)
	if err != nil {
		t.Fatal(err)
	}
	told := toldIncident(t, result, "deployment/shop/api")
	if !hasAdvisory(told) {
		t.Fatal("the told incident carries no configuration risk: the " +
			"scenario no longer reproduces an early risk")
	}
	got := investigate.NewInvestigator(investigate.Sources{
		Model: deps.Model}).Recorrelate(told, nil)
	if got == nil {
		return
	}
	for _, f := range got.Facts {
		if f.Label == incident.CorrelationChange {
			t.Errorf("change fact %q, want none", f.Value)
		}
		if strings.Contains(f.Value, "node-a") {
			t.Errorf("fact %s names the replaced node: %q", f.Label,
				f.Value)
		}
	}
}

// toldIncident is the incident of root as its first message told it.
func toldIncident(
	t *testing.T, result replay.Result, root string,
) incident.Incident {
	t.Helper()
	for i := range result.Messages {
		if p := result.Decisions[i].Incident; p.Root.String() == root {
			return p
		}
	}
	t.Fatalf("no message told an incident of %s", root)
	return incident.Incident{}
}

func hasAdvisory(p incident.Incident) bool {
	for _, m := range p.Members {
		if m.Advisory {
			return true
		}
	}
	return false
}
