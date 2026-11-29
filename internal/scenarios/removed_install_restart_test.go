package scenarios

import (
	"testing"
	"time"

	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/replay"
)

// liveRoots are the roots of the incidents of result that still hold
// members and are not resolved.
func liveRoots(result replay.Result) map[string]incident.Tier {
	live := map[string]incident.Tier{}
	for _, p := range result.Incidents {
		if p.State != incident.Resolved && len(p.Members) > 0 {
			live[p.Root.String()] = p.Tier
		}
	}
	return live
}

// twoSessions replays first, restarts kwatch with the state it saved,
// and replays second from a fresh initial list.
func twoSessions(
	t *testing.T, first, second func(c *cluster),
) replay.Result {
	t.Helper()
	store := newPersistingStore()
	c := newCluster(scenarioStart, "")
	first(c)
	log := c.log()
	done := restartReplay(t, log, store, replay.Options{
		SyncAt: log.Start, Tail: 2 * time.Hour})
	restartAt := done.End.Add(restartGap)
	again := newCluster(scenarioStart, "")
	again.now = restartAt
	second(again)
	log = again.log()
	log.Start = restartAt.UTC()
	return restartReplay(t, log, store, replay.Options{
		SyncAt: restartAt, Tail: time.Hour})
}

// A parked workload told about on its own before an upgrade converges,
// after the restart, to the one group of its namespace that the others
// parked there form, though it was placed back in its own incident
// first: the same condition groups the same way, restored or not, and
// the move sends at most one message.
func TestRestoredParkedWorkloadJoinsItsNamespaceGroup(t *testing.T) {
	park := func(c *cluster, names ...string) {
		for _, name := range names {
			listParked(c, "demo", name)
		}
		c.after(time.Minute)
	}
	// After the restart its own slice lists first, the others later.
	second := twoSessions(t,
		func(c *cluster) {
			c.list(c.node("n1", "zone-a"))
			park(c, "app-g")
		},
		func(c *cluster) {
			c.list(c.node("n1", "zone-a"))
			park(c, "app-g")
			park(c, "app-e", "app-f")
		})

	live := liveRoots(second)
	if _, ok := live["namespace//demo"]; !ok || len(live) != 1 {
		t.Fatalf("live incidents = %v, want namespace//demo only: %s",
			live, describeDecisions(second))
	}
	if n := len(second.Messages); n > 1 {
		t.Errorf("%d messages after the restart: %s", n,
			describeDecisions(second))
	}
}

// A removed mesh control plane whose fail-closed validators were told
// about before an upgrade, as an incident of their Service, converges
// after the restart to the one incident of the removed Deployment.
func TestRestoredValidatorsJoinTheirRemovedControlPlane(t *testing.T) {
	second := twoSessions(t,
		func(c *cluster) {
			c.list(c.node("n1", "zone-a"))
			listMeshValidators(c)
			c.after(time.Minute)
		},
		func(c *cluster) {
			c.list(c.node("n1", "zone-a"))
			listRemovedMesh(c)
			c.after(time.Minute)
		})

	live := liveRoots(second)
	if _, ok := live["deployment/mesh-ctl/meshd"]; !ok || len(live) != 1 {
		t.Fatalf("live incidents = %v, want deployment/mesh-ctl/meshd "+
			"only: %s", live, describeDecisions(second))
	}
	if n := len(second.Messages); n > 2 {
		t.Errorf("%d messages after the restart: %s", n,
			describeDecisions(second))
	}
}
