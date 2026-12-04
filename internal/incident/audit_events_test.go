package incident

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// eventsOf takes the lifecycle events of incident id.
func eventsOf(r *rig, id string) []LifecycleEvent {
	var out []LifecycleEvent
	for _, ev := range r.m.TakeLifecycleEvents() {
		if ev.Incident.ID == id {
			out = append(out, ev)
		}
	}
	return out
}

// A told incident that fails again reopens without a decision, and then
// closes quietly into another incident: both steps are noted, the close
// with the incident it moved into.
func TestReopenAndQuietSupersedeAreNoted(t *testing.T) {
	r := newRig(t, Config{})
	node, api := entity(kube.KindNode, "n1"), entity(kube.KindPod, "api")
	serviceA := podSig("service-a")
	r.cause(api, node, "node n1 is down")
	r.raise(at(0), serviceA, podSig("api"))
	tickEvery(r, 0, 2*time.Minute)
	id := r.idOf(serviceA.Entity)
	r.clear(at(5*time.Minute), serviceA)
	tickEvery(r, 5*time.Minute, 20*time.Minute)
	assert.Empty(t, eventsOf(r, id), "a resolve decision is no event")

	back := 21 * time.Minute
	r.raise(at(back), serviceA)
	tickEvery(r, back, back+10*time.Second)
	r.cause(serviceA.Entity, node, "node n1 is down")
	r.raise(at(back+15*time.Second), serviceA)
	tickEvery(r, back+20*time.Second, back+10*time.Minute)

	events := eventsOf(r, id)
	require.Len(t, events, 2)
	assert.True(t, events[0].Reopened)
	assert.Equal(t, ReasonReopened, events[0].Reason)
	assert.False(t, events[1].Reopened)
	assert.Equal(t, ReasonSuperseded, events[1].Reason)
	assert.Equal(t, r.idOf(node), events[1].Into)
}

// A reopen that recovers before its "failing again" update closes
// without a decision: the close is noted after the reopen.
func TestUnheardReopenCloseIsNoted(t *testing.T) {
	r := newRig(t, Config{})
	serviceA := podSig("service-a")
	announced(t, r, serviceA)
	id := r.idOf(serviceA.Entity)
	r.clear(at(DefaultSettle+time.Second), serviceA)
	tickEvery(r, DefaultSettle+time.Second, 20*time.Minute)
	require.Equal(t, Resolved, r.of(serviceA.Entity).State)
	r.m.TakeLifecycleEvents()

	back := 21 * time.Minute
	r.raise(at(back), serviceA)
	r.clear(at(back+time.Second), serviceA)
	tickEvery(r, back+time.Second, back+40*time.Minute)
	require.Equal(t, Resolved, r.of(serviceA.Entity).State)

	events := eventsOf(r, id)
	require.Len(t, events, 2)
	assert.True(t, events[0].Reopened)
	assert.Equal(t, ReasonReopenedUnheard, events[1].Reason)
}

// An incident a decision was made for, settling again (a held
// announcement restored after a restart), that ends before alerting is
// noted as closed; one no decision was made for is not.
func TestUntoldCloseIsNotedOnlyAfterADecision(t *testing.T) {
	r := newRig(t, Config{})
	serviceA, serviceB := podSig("service-a"), podSig("service-b")
	announced(t, r, serviceA)
	id := r.idOf(serviceA.Entity)
	r.m.mu.Lock()
	r.m.incidents[id].State = Settling
	r.m.mu.Unlock()
	r.raise(at(DefaultSettle), serviceB)
	r.clear(at(DefaultSettle+time.Second), serviceA, serviceB)
	r.tick(at(DefaultSettle + 2*time.Second))

	events := r.m.TakeLifecycleEvents()
	require.Len(t, events, 1)
	assert.Equal(t, id, events[0].Incident.ID)
	assert.Equal(t, Reason(reasonUntold), events[0].Reason)
}
