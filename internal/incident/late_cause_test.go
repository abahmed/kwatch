package incident

import (
	"testing"
	"time"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/rootcause/explain"
)

// A cause that began long after an incident was announced did not cause
// what people were told about: the incident keeps its root.
func TestManagerLateCauseDoesNotTakeOverAnnouncedIncident(t *testing.T) {
	r := newRig(t, Config{})
	serviceA := podSig("service-a")
	announced(t, r, serviceA)
	id := r.idOf(serviceA.Entity)
	node := entity(kube.KindNode, "n1")
	cause := r.cause(serviceA.Entity, node, "node n1 is out of memory")
	cause.Began = at(30 * time.Minute)
	r.rule.causes[serviceA.Entity] = cause

	r.apply(at(31*time.Minute), detection.Changed, serviceA)

	if r.idOf(serviceA.Entity) != id {
		t.Fatal("the announced incident must keep its root")
	}
	if p := r.of(serviceA.Entity); len(p.Members) != 1 || p.Cause != nil {
		t.Fatalf("incident = %+v, want its member kept and no cause", p)
	}
}

// A cause that began within the window after the announcement is a
// revised cause, as before.
func TestManagerEarlyCauseStillRevisesAnnouncedIncident(t *testing.T) {
	r := newRig(t, Config{})
	serviceA := podSig("service-a")
	announced(t, r, serviceA)
	id := r.idOf(serviceA.Entity)
	node := entity(kube.KindNode, "n1")
	cause := r.cause(serviceA.Entity, node, "node n1 is out of memory")
	cause.Began = at(explain.TemporalExclusion / 2)
	r.rule.causes[serviceA.Entity] = cause

	r.apply(at(2*time.Minute), detection.Changed, serviceA)

	if r.idOf(node) != id {
		t.Fatalf("the incident must move to the node, got %s", r.idOf(node))
	}
}

// An object deleted and made again under the same name fails anew: what
// broke it began with it, however old the incident of that name is.
func TestManagerObjectMadeAgainTakesItsOwnCause(t *testing.T) {
	r := newRig(t, Config{})
	serviceA := podSig("service-a")
	announced(t, r, serviceA)
	id := r.idOf(serviceA.Entity)
	again := at(3 * time.Hour)
	r.model.Apply(inventory.Observation{Kind: inventory.Observed,
		Entity: serviceA.Entity, At: again,
		Attributes: map[string]inventory.Value{
			kube.AttrCreated: inventory.Time(again)}})
	claim := entity(kube.KindPVC, "data")
	cause := r.cause(serviceA.Entity, claim, "claim data does not exist")
	cause.Began = again
	r.rule.causes[serviceA.Entity] = cause

	r.apply(again.Add(2*time.Minute), detection.Changed, serviceA)

	if r.idOf(claim) != id {
		t.Fatalf("the incident must move to the claim, got %s",
			r.idOf(claim))
	}
}
