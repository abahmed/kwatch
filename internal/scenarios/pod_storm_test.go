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

// podStormBudget bounds the CPU of a whole storm replay, which lasts a
// few seconds. Work that grows with the square of the pods takes
// minutes, and in a cluster it stops the pipeline for so long that
// kwatch restarts itself.
const podStormBudget = 60 * time.Second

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
	t.Logf("storm: %v CPU, %d messages", processCPU()-began,
		len(first.Messages))
	if n := len(first.Incidents); n != 1 {
		t.Errorf("incidents = %d, want 1", n)
	}

	again := newCluster(scenarioStart, "")
	again.now = first.End.Add(restartGap)
	start := again.now
	podStorm(again, true)
	log := again.log()
	log.Start = start.UTC()
	restarted := processCPU()
	restartReplay(t, log, store, replay.Options{
		SyncAt: start.Add(time.Second), Tail: 10 * time.Minute})
	t.Logf("restart: %v CPU", processCPU()-restarted)

	if used := processCPU() - began; used > podStormBudget {
		t.Errorf("a storm of %d pods used %v CPU, want under %v",
			podStormSize, used, podStormBudget)
	}
}
