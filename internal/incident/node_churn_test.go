package incident

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// churnRig announces a notify incident for the pod service-a, resolves it, and
// then lets the node n1 leave the model at the returned time. A pod service-a
// is created on n2 at that time, as the controller does after a reclaim.
func churnRig(t *testing.T) (*rig, detection.Finding, time.Time) {
	t.Helper()
	r := newRig(t, Config{})
	serviceA := podSig("service-a")
	node := entity(kube.KindNode, "n1")
	r.setAttrs(node, map[string]inventory.Value{
		kube.AttrReady: inventory.Bool(true)})
	announced(t, r, serviceA)
	r.clear(at(2*time.Minute), serviceA)
	r.tick(at(2 * time.Minute))
	wantAction(t, r.tick(at(2*time.Minute+DefaultHold)), Resolve,
		"healthy for 3m0s")

	gone := at(10 * time.Minute)
	_, err := r.model.Apply(inventory.Observation{
		Kind: inventory.Gone, Source: "test", At: gone, Entity: node})
	require.NoError(t, err)
	r.markNode(node)
	r.setAttrs(serviceA.Entity, map[string]inventory.Value{
		kube.AttrCreated: inventory.Time(gone)})
	r.tick(gone) // the manager sees the node leave
	return r, serviceA, gone
}

// A pod that a node's removal displaced fails for two minutes and is
// ready again: the resolved notify incident does not reopen.
func TestNodeChurnBlipDoesNotReopenAnIncident(t *testing.T) {
	r, serviceA, gone := churnRig(t)

	r.raise(gone.Add(10*time.Second), serviceA)
	wantNone(t, r.tick(gone.Add(10*time.Second+DefaultReviseSettle)))
	r.clear(gone.Add(2*time.Minute), serviceA)
	wantNone(t, r.tick(gone.Add(2*time.Minute)))
	wantNone(t, r.tick(gone.Add(churnStart+time.Minute)))
	assert.Empty(t, r.m.churn.held, "the cleared finding is not held")
	assert.Equal(t, Resolved, r.of(serviceA.Entity).State)
}

// The same pod still failing when the hold is over is reported, as an
// incident of its own and not as the old one failing again.
func TestNodeChurnLongFailureIsANewIncident(t *testing.T) {
	r, serviceA, gone := churnRig(t)
	old := r.idOf(serviceA.Entity)

	r.raise(gone.Add(10*time.Second), serviceA)
	wantNone(t, r.tick(gone.Add(churnStart-time.Second)))
	r.tick(gone.Add(churnStart + time.Second))
	// The pod is past boot noise by now, so the incident is announced.
	ds := r.tick(gone.Add(20 * time.Minute))
	require.Len(t, ds, 1)
	assert.Equal(t, Announce, ds[0].Action)
	assert.NotEqual(t, old, ds[0].Incident.ID)
	assert.Equal(t, Notify, ds[0].Incident.Tier)
}

// A failure on settled infrastructure, with no node leaving since the
// incident resolved, still continues it.
func TestSettledRecurrenceStillFailsAgain(t *testing.T) {
	r := newRig(t, Config{})
	serviceA := podSig("service-a")
	r.setAttrs(entity(kube.KindNode, "n1"), map[string]inventory.Value{
		kube.AttrReady: inventory.Bool(true)})
	announced(t, r, serviceA)
	r.clear(at(2*time.Minute), serviceA)
	r.tick(at(2 * time.Minute))
	r.tick(at(2*time.Minute + DefaultHold))

	again := at(20 * time.Minute)
	r.raise(again, serviceA)
	wantAction(t, r.tick(again.Add(DefaultReviseSettle)), Update,
		ReasonFailingAgain)
}

// A node cordoned long ago is not a fresh displacement: a failure that
// comes back on it still continues the resolved incident.
func TestCordonedForDaysNodeIsNotADisplacement(t *testing.T) {
	r := newRig(t, Config{})
	serviceA := podSig("service-a")
	node := entity(kube.KindNode, "n1")
	r.setAttrs(node, map[string]inventory.Value{
		kube.AttrReady:         inventory.Bool(true),
		kube.AttrUnschedulable: inventory.Bool(true)})
	r.setAttrs(serviceA.Entity, map[string]inventory.Value{
		kube.AttrCreated: inventory.Time(at(-48 * time.Hour))})
	r.relate(serviceA.Entity, inventory.RunsOn, node)
	announced(t, r, serviceA)
	r.clear(at(2*time.Minute), serviceA)
	r.tick(at(2 * time.Minute))
	r.tick(at(2*time.Minute + DefaultHold))

	again := at(30 * time.Minute)
	r.tick(again.Add(-time.Second))
	r.raise(again, serviceA)
	wantAction(t, r.tick(again.Add(DefaultReviseSettle)), Update,
		ReasonFailingAgain)
}
