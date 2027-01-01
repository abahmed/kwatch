package investigate

import (
	"context"
	"slices"
	"testing"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

var (
	planDeploy = inventory.CoreID(kube.KindDeployment, "shop", "api")
	planRS     = inventory.CoreID(kube.KindReplicaSet, "shop", "api-5d4")
	planPod    = inventory.CoreID(kube.KindPod, "shop", "api-5d4-x")
	planApp    = inventory.CoreID(kube.KindContainer, "shop",
		"api-5d4-x/app")
	planClaim   = inventory.CoreID(kube.KindPVC, "shop", "data")
	planService = inventory.CoreID(kube.KindService, "shop", "api")
	planIngress = inventory.CoreID(kube.KindIngress, "shop", "api")
	planHPA     = inventory.CoreID(kube.KindHPA, "shop", "api")
	planNode    = inventory.CoreID(kube.KindNode, "", "node-a")
)

// planModel is an ordinary Deployment: a pod that mounts a claim,
// behind a Service and an Ingress, scaled by an autoscaler, on node-a.
func planModel(t testing.TB) *inventory.Model {
	t.Helper()
	return testModel(t,
		observed(planDeploy, nil), observed(planRS, nil),
		related(planRS, inventory.OwnedBy, planDeploy),
		observed(planPod, map[string]inventory.Value{
			kube.AttrLabels: text("app=api")}),
		related(planPod, inventory.OwnedBy, planRS),
		related(planPod, inventory.Mounts, planClaim),
		related(planPod, inventory.RunsOn, planNode),
		observed(planApp, map[string]inventory.Value{
			kube.AttrRestarts: num(6), kube.AttrLastReason: text("OOMKilled"),
			kube.AttrLastExitCode: num(137)}),
		related(planApp, inventory.PartOf, planPod),
		observed(planClaim, nil), observed(planNode, nil),
		observed(planService, map[string]inventory.Value{
			kube.AttrSelector: text("app=api")}),
		observed(planIngress, nil),
		related(planIngress, inventory.RoutesTo, planService),
		observed(planHPA, nil),
		related(planHPA, inventory.Scales, planDeploy),
		inventory.Observation{Kind: inventory.Changed, Entity: planDeploy,
			Change: inventory.Change{Entity: planDeploy, At: investigatedAt,
				Fields: []inventory.FieldChange{{
					Path:   "spec.template.spec.containers[0].image",
					Before: "api:1", After: "api:2"}}}},
	)
}

// planIncident is the Deployment's container crash looping after the
// node killed it for memory, and failing its liveness probe.
func planIncident() incident.Incident {
	return incidentOf(planDeploy,
		finding(planApp, string(detection.ModeCrashLoop), detection.Evidence{
			Label: detection.EvidenceKilledByNode, Value: planNode.Name}),
		finding(planApp, "Liveness"))
}

// A plan runs every check that applies: an ordinary crash looping
// Deployment needs more than ten, and the ones last in the registry
// read what proves a cause (the rollout's before and after, the probe
// settings, the autoscaler, the object itself).
func TestPlanRunsEveryApplicableCheck(t *testing.T) {
	model := planModel(t)
	p := planIncident()
	var want []string
	for _, c := range checks {
		if c.applies(p, model) {
			want = append(want, c.name)
		}
	}
	for _, name := range []string{incident.CheckRollout,
		incident.CheckHPA, incident.CheckProbe, incident.CheckObject} {
		if !slices.Contains(want, name) {
			t.Fatalf("fixture: %s does not apply (%v)", name, want)
		}
	}
	if len(want) <= 10 {
		t.Fatalf("fixture: only %d checks apply", len(want))
	}

	var got []string
	for _, c := range applicable(p, model) {
		got = append(got, c.name)
	}
	if !slices.Equal(got, want) {
		t.Fatalf("planned %v\nwant    %v", got, want)
	}
}

// The rollout check, last but a few in the registry, shows what the
// release changed: the plan must reach it.
func TestPlanShowsWhatTheReleaseChanged(t *testing.T) {
	_, r := planAndRun(t, Sources{Model: planModel(t)}, planIncident())
	if r.Correlation == nil {
		t.Fatal("no correlation")
	}
	for _, f := range r.Correlation.Facts {
		if f.Label == incident.CorrelationDiff {
			return
		}
	}
	t.Fatalf("no %q fact in %+v", incident.CorrelationDiff,
		r.Correlation.Facts)
}

// BenchmarkPlanEveryApplicableCheck measures a plan and its run for
// the ordinary Deployment above: the cost of running every check that
// applies instead of the first ten.
func BenchmarkPlanEveryApplicableCheck(b *testing.B) {
	investigator := NewInvestigator(Sources{Model: planModel(b)})
	p := planIncident()
	b.ReportAllocs()
	for b.Loop() {
		plan, _ := investigator.Plan(p)
		Bounded(plan.Run(context.Background()))
	}
}
