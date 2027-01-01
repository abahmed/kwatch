package explain

import (
	"testing"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
)

// Clients of a headless Service call one of its pods by its stable
// name ("<pod>.<service>", "<pod>.<service>.<namespace>"), as Mongo
// replica sets, Kafka and Redis Sentinel do. The pod's name is a call
// to the Service, never to an endpoint outside the cluster.
func TestPodDNSNameCallsItsService(t *testing.T) {
	for _, host := range []string{"redis", "redis-1-0.redis",
		"redis-1-0.redis.shop"} {
		f := newFixture(t)
		svc, api, cache := redisFixture(f, 1, 0)
		f.fail(svc, detection.ModeNoEndpoints, failingH, 2, "")
		f.fail(cache[0], detection.ModeNotReady, failingH, 1, "")
		line := "dial tcp " + host + ":6379: connect: connection refused"
		var effects []inventory.EntityID
		for _, pod := range api {
			f.failError(containerOf(pod), detection.ModeCrashLoop, line)
			effects = append(effects, containerOf(pod))
		}
		for _, pod := range f.workload("shop", "worker", 2) {
			f.failError(containerOf(pod), detection.ModeCrashLoop, line)
			effects = append(effects, containerOf(pod))
		}
		e := f.explain()
		for _, id := range effects {
			c, ok := e.CauseOf(id)
			if !ok || c.Root.String() != "deployment/shop/redis" {
				t.Errorf("%s: %s blamed %v (%s), want the redis "+
					"workload", host, id, c.Root, c.Row)
			}
		}
	}
}
