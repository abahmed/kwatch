package incident

import (
	"testing"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/detection/reasons"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/rootcause/explain"
)

// The pods of service-a wait for the model-builder Service, which has no
// ready endpoints because model-builder's own pod cannot pull its image.
// The solver chooses both the Service (it explains the waiting pods) and
// model-builder (it explains the Service). The Service is a step of
// model-builder's failure, not a root of its own: one cause, one
// incident, rooted at model-builder.
func TestServiceOfAFailingWorkloadIsNoRoot(t *testing.T) {
	r := newRig(t, Config{})
	waiting, _ := workload(r, "service-a")
	pulling, builder := workload(r, "model-builder")
	service := entity(kube.KindService, "model-builder")
	r.observeAttrs(builder, map[string]string{
		kube.AttrTemplateLabels: "app=model-builder"})
	r.observeAttrs(service, map[string]string{
		kube.AttrSelector: "app=model-builder"})
	r.m.explainer = twoCauses(service, builder, waiting, pulling)

	r.raise(at(0), sig(pulling, reasons.ImagePullBackOff, detection.Warning),
		sig(service, "ServiceNoEndpoints", detection.Warning),
		sig(waiting, "InitContainerWaiting", detection.Warning))

	got := r.only()
	if got.Root != builder || len(got.Members) != 3 {
		t.Fatalf("want one incident rooted at model-builder holding "+
			"all three failures, got root %s with %d members",
			got.Root, len(got.Members))
	}
}

// The workload that explains the Service must be the one behind it: a
// cause elsewhere that also covers the Service does not take the
// Service's callers.
func TestServiceKeepsItsRootWhenTheOtherCauseIsNotItsBackend(t *testing.T) {
	r := newRig(t, Config{})
	waiting, _ := workload(r, "service-a")
	other, unrelated := workload(r, "service-b")
	service := entity(kube.KindService, "model-builder")
	r.observeAttrs(unrelated, map[string]string{
		kube.AttrTemplateLabels: "app=service-b"})
	r.observeAttrs(service, map[string]string{
		kube.AttrSelector: "app=model-builder"})
	r.m.explainer = twoCauses(service, unrelated, waiting, other)

	r.raise(at(0), sig(other, reasons.CrashLoopBackOff, detection.Warning),
		sig(service, "ServiceNoEndpoints", detection.Warning),
		sig(waiting, "InitContainerWaiting", detection.Warning))

	if got := r.of(service); len(got.Members) != 2 {
		t.Fatalf("the Service keeps its callers, got %d members",
			len(got.Members))
	}
}

// twoCauses solves one area with the Service explaining itself and
// waiting, and backend explaining itself, failing, and the Service.
func twoCauses(
	service, backend, waiting, failing inventory.EntityID,
) explainerFunc {
	return func(explain.Snapshot, []inventory.EntityID) []explain.Area {
		all := []inventory.EntityID{failing, service, waiting}
		return []explain.Area{{Failures: all, Causes: []explain.Cause{
			{Root: service, Row: "init-waits-on-service",
				Covers:     []inventory.EntityID{service, waiting},
				Confidence: 0.8},
			{Root: backend, Row: explain.RuleSelf,
				Covers:     []inventory.EntityID{failing, service},
				Confidence: 0.6},
		}}}
	}
}
