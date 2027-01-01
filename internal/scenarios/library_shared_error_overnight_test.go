package scenarios

import (
	"time"

	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// overnightStore and overnightCache are the errors the services log
// while the store, and for some of them the cache, are away.
const (
	overnightStore = "error: the operation was canceled"
	overnightCache = "error: cannot connect to the cache servers"
)

// overnightStoreApps share the store error; the last of them talks to
// the cache too, and its log sometimes ends with the cache error.
// overnightCacheApps share the cache error alone.
var (
	overnightStoreApps = []string{"service-a", "service-b", "service-c"}
	overnightCacheApps = []string{"app-a", "app-b", "app-c"}
)

// overnightSpan is how long the store and the cache stay away.
const overnightSpan = 7 * time.Hour

// overnightRecovery is when everything is back, after the start.
const overnightRecovery = 5*time.Minute + overnightSpan

// sharedErrorGroupHoldsOvernight: the store and the cache stay away for
// a night. Three services fail with the store error and three with the
// cache error, each group one incident. One of the store's callers
// sometimes logs the cache error for a few minutes; the other two keep
// the store error the whole time. The store's incident must hold its
// members until they recover: no split, no "failing again", no
// "healthy again" while they still fail.
func sharedErrorGroupHoldsOvernight() scenario {
	return scenario{
		expect: expectation{
			Name: "shared-error-group-holds-overnight",
			Description: "Six single-replica services fail their " +
				"readiness check for seven hours, three with one error " +
				"and three with another; one of the first three " +
				"sometimes logs the second error. Then all recover.",
			Root: "failure-signature//" + overnightStore,
			OtherRoots: []string{
				"failure-signature//" + overnightCache},
			Tier:         "notify",
			MaxMessages:  4,
			MustNotBlame: []string{"node//n1"},
			Tail:         duration(time.Hour),
		},
		build: buildSharedErrorOvernight,
	}
}

// buildSharedErrorOvernight: six single-replica services keep running
// and fail their readiness check (HTTP 503) for seven hours, as when the
// store and the cache they use are stopped for the night. None
// restarts. Three log the store error, three the cache error; one of
// the store's callers talks to the cache too: every half hour, for one
// look, its log ends with the cache error and its readiness check
// answers 500 instead of 503. The kubelet repeats its probe warning
// every five minutes and the crash-log round reads each one's current
// log as often. Then everything is back and ready.
func buildSharedErrorOvernight(c *cluster) {
	c.list(c.node("n1", "zone-a"))
	store := overnightPool(c, overnightStoreApps)
	cache := overnightPool(c, overnightCacheApps)
	c.after(5 * time.Minute)
	began := c.now
	count := int32(3)
	for look := 0; c.now.Before(began.Add(overnightSpan)); look++ {
		for i, w := range store {
			line, status := overnightStore, "503"
			if i == len(store)-1 && look%6 == 3 {
				line, status = overnightCache, "500"
			}
			overnightUnready(c, w, began, count, status, line)
		}
		for _, w := range cache {
			overnightUnready(c, w, began, count, "503", overnightCache)
		}
		count += 30
		c.after(5 * time.Minute)
	}
	for _, w := range append(store, cache...) {
		w.setReady(1)
		c.update(w.pod(0, "n1"))
		c.update(w.objects())
		c.emit(kube.ProbeLogObservation(containerOf(w.pod(0, "n1")),
			c.now, nil))
	}
	c.after(10 * time.Minute)
}

// overnightPool lists one healthy single-replica Deployment per app.
func overnightPool(c *cluster, apps []string) []*workload {
	var pool []*workload
	for _, app := range apps {
		w := c.deployment("shop", app, "registry.example.com/"+app+":3",
			1)
		c.list(w.objects())
		c.list(w.pod(0, "n1"))
		pool = append(pool, w)
	}
	return pool
}

// overnightUnready is one five-minute look at w while what it calls is
// away: its pod runs and is not ready since began, the kubelet's probe
// warning has count failures and says its readiness check answered
// status, and its current log ends with line.
func overnightUnready(c *cluster, w *workload, began time.Time,
	count int32, status, line string) {
	pod := w.pod(0, "n1", notReadySince(began))
	c.update(pod)
	w.setReady(0)
	c.update(w.objects())
	ev := c.warningEvent(pod, "Pod", "Unhealthy", "Readiness probe "+
		"failed: HTTP probe failed with statuscode: "+status, "kubelet",
		count)
	ev.FirstTimestamp.Time = began
	ev.InvolvedObject.FieldPath = "spec.containers{app}"
	c.warn(ev)
	c.emit(kube.ProbeLogObservation(containerOf(pod), c.now,
		[]string{"info: GET /health/ready " + status, line}))
}
