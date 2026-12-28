package scenarios

import (
	"testing"
	"time"

	"github.com/abahmed/kwatch/internal/replay"
)

// podStormSize is how many rejected pods one Deployment leaves behind: a
// kubelet that refuses a pod marks it Failed, the ReplicaSet makes
// another at once, and the failed ones are kept until the cluster has
// 12,500 of them.
const podStormSize = 2000

// podStormBudget bounds the CPU of a storm as a number of restarts, each
// of which reads all its pods once. Both run on the same machine, so the
// ratio is the same on a fast and a slow one, about 26; it was 110 when
// every pod was solved on its own. podStormLimit is far above both on a
// CI runner, and catches a restart that became slow itself.
const (
	podStormBudget = 60
	podStormLimit  = 4 * time.Minute
)

// podStorm lists or creates the rejected pods, a few each second.
func podStorm(c *cluster, listed bool) {
	c.list(c.node("n1", "zone-a"))
	w := c.deployment("shop", "web", "registry.example.com/web:1", 1)
	w.setReady(0)
	c.list(w.objects())
	const message = `Pod was rejected: forbidden sysctl: ` +
		`"net.core.somaxconn" not allowlisted`
	for i := range podStormSize {
		pod := w.pod(i, "n1", g2Failed("SysctlForbidden", message))
		if listed {
			c.list(pod)
			continue
		}
		c.create(pod)
		if i%4 == 3 {
			c.after(time.Second)
		}
	}
	c.after(time.Minute)
}

// Thousands of failed pods of one Deployment stay one incident, told
// once, and cost time in proportion to their number, also after a
// restart that finds them all at once.
func TestPodStormStaysCheap(t *testing.T) {
	if raceEnabled {
		t.Skip("the race detector slows the engine several times over; " +
			"make verify-latency runs this budget")
	}
	store := newPersistingStore()
	c := newCluster(scenarioStart, "")
	podStorm(c, false)
	began := processCPU()
	first := restartReplay(t, c.log(), store, replay.Options{
		SyncAt: scenarioStart, Tail: 5 * time.Minute})
	storm := processCPU() - began
	t.Logf("storm: %v CPU, %d messages", storm, len(first.Messages))
	if n := len(first.Incidents); n != 1 {
		t.Errorf("incidents = %d, want 1", n)
	}

	again := newCluster(scenarioStart, "")
	again.now = first.End.Add(restartGap)
	start := again.now
	podStorm(again, true)
	log := again.log()
	log.Start = start.UTC()
	began = processCPU()
	restartReplay(t, log, store, replay.Options{
		SyncAt: start.Add(time.Second), Tail: 10 * time.Minute})
	restart := processCPU() - began
	ratio := storm.Seconds() / restart.Seconds()
	t.Logf("restart: %v CPU, the storm used %.0f times that", restart, ratio)

	if ratio > podStormBudget || storm+restart > podStormLimit {
		t.Errorf("a storm of %d pods used %v CPU, %.0f times its restart; "+
			"want at most %d times, and %v in all", podStormSize, storm,
			ratio, podStormBudget, podStormLimit)
	}
}
