package explain

import (
	"testing"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// exitingInit adds to pod, Pending since minute 1, an init container
// that exited with an error at minute at and says nothing more. calls
// names the Service it is configured to call, "" for none.
func exitingInit(
	f *fixture, pod inventory.EntityID, calls string, at int,
) inventory.EntityID {
	init := inventory.CoreID(kube.KindContainer, pod.Namespace,
		pod.Name+"/fetch")
	attrs := map[string]inventory.Value{kube.AttrInit: inventory.Bool(true)}
	if calls != "" {
		attrs[kube.AttrServiceCalls] = inventory.Text(calls)
	}
	f.apply(inventory.Observation{Kind: inventory.Observed, Entity: init,
		Attributes: attrs})
	f.relate(init, inventory.PartOf, pod)
	f.fail(init, detection.ModeInitError, failingH, at, "")
	f.fail(pod, detection.ModePending, failingH, 1, "")
	return init
}

// heldFor reports whether the explanation holds root for failure.
func heldFor(e Explanation, root, failure inventory.EntityID) bool {
	for _, area := range e.Areas {
		for _, cause := range area.Held {
			if cause.Root == root && containsID(cause.Covers, failure) {
				return true
			}
		}
	}
	return false
}

// An init container that exits saying nothing while the Service it
// calls has no ready endpoint may fail because of that Service: its
// pod gets no stated cause, and the container is held, so the pod
// stays in its group.
func TestHelperCallingAnEmptyServiceIsHeld(t *testing.T) {
	f := newFixture(t)
	svc, api, cache := redisFixture(f, 1, 0)
	f.fail(svc, detection.ModeNoEndpoints, failingH, 2, "")
	f.fail(cache[0], detection.ModeNotReady, failingH, 1, "")
	init := exitingInit(f, api[0], "shop/redis:6379", 3)

	e := f.explain()

	if c, ok := e.CauseOf(api[0]); ok {
		t.Fatalf("cause of %s = %s (%s), want none", api[0], c.Root, c.Row)
	}
	if !heldFor(e, init, api[0]) {
		t.Fatalf("%s is not held for %s", init, api[0])
	}
}

// A failing init container that calls no Service, or one whose Service
// answers, fails on its own: it is stated as what keeps its pod from
// starting.
func TestHelperWithoutAnEmptyServiceIsStated(t *testing.T) {
	tests := []struct {
		name  string
		calls string
	}{
		{"calls no service", ""},
		{"calls a service that answers", "shop/redis:6379"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t)
			_, api, _ := redisFixture(f, 1, 1)
			init := exitingInit(f, api[0], tt.calls, 3)
			requireCause(t, f.explain(), api[0], init.String())
		})
	}
}
