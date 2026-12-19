package app

import (
	"context"
	"testing"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

func TestSubmitEvidenceGoesThroughTheBoundSubmit(t *testing.T) {
	p := &pipelineBuild{}
	obs := kube.MetricEvidenceNote(
		inventory.CoreID(kube.KindDeployment, "shop", "ledger"),
		kube.MetricEvidence{Signal: kube.SignalThrottle,
			State: kube.MetricSaturated})
	p.submitEvidence(context.Background(), obs)

	var got []inventory.Observation
	p.evidence = func(_ context.Context, o ...inventory.Observation) {
		got = append(got, o...)
	}
	p.submitEvidence(context.Background(), obs)
	if len(got) != 1 || got[0].Entity != obs.Entity {
		t.Fatalf("submitted %+v, want the one note", got)
	}
}
