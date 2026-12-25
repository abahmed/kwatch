package explain

import (
	"testing"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// waitingInit adds an init container to pod that is configured to wait
// for the redis Service and has run far longer than usual.
func waitingInit(f *fixture, pod inventory.EntityID) inventory.EntityID {
	init := inventory.CoreID(kube.KindContainer, pod.Namespace,
		pod.Name+"/wait-for-redis")
	f.apply(inventory.Observation{Kind: inventory.Observed, Entity: init,
		Attributes: map[string]inventory.Value{
			kube.AttrInit:         inventory.Bool(true),
			kube.AttrServiceCalls: inventory.Text("shop/redis:6379"),
		}})
	f.relate(init, inventory.PartOf, pod)
	f.fail(init, detection.ModeInitWaiting, failingH, 3, "")
	return init
}

var initWaitRowCases = []rowCase{
	{row: "init-waits-on-service", want: "service/shop/redis",
		build: func(f *fixture) inventory.EntityID {
			svc, api, _ := redisFixture(f, 0, 0)
			f.fail(svc, detection.ModeNoEndpoints, failingH, 2, "")
			return waitingInit(f, api[0])
		}},
}

func TestInitWaitIsExplainedByTheFailingBackends(t *testing.T) {
	f := newFixture(t)
	svc, api, cache := redisFixture(f, 1, 0)
	f.fail(svc, detection.ModeNoEndpoints, failingH, 2, "")
	f.fail(cache[0], detection.ModeNotReady, failingH, 1, "")
	init := waitingInit(f, api[0])
	c := requireCause(t, f.explain(), init, "deployment/shop/redis")
	if c.Row != RuleCalledServiceBackendsFailing {
		t.Errorf("row = %s", c.Row)
	}
}

// An init container whose Service answers is not blamed on it.
func TestInitWaitIgnoresAHealthyService(t *testing.T) {
	f := newFixture(t)
	_, api, _ := redisFixture(f, 0, 0)
	init := waitingInit(f, api[0])

	c, ok := f.explain().CauseOf(init)

	if ok && c.Root.Kind == kube.KindService {
		t.Fatalf("blamed %s, which has no finding", c.Root)
	}
}

// An init container that gave up and exited, its log naming the
// Service it could not reach, is explained by the workload behind that
// Service as its crash loop is: between the exit and the kubelet's
// back-off the exit is its pod's only failure.
func TestInitExitNamingServiceRootsAtFailingBackend(t *testing.T) {
	f := newFixture(t)
	svc, api, cache := redisFixture(f, 1, 0)
	f.fail(svc, detection.ModeNoEndpoints, failingH, 2, "")
	f.fail(cache[0], detection.ModeNotReady, failingH, 1, "")
	init := inventory.CoreID(kube.KindContainer, api[0].Namespace,
		api[0].Name+"/fetch")
	f.apply(inventory.Observation{Kind: inventory.Observed, Entity: init,
		Attributes: map[string]inventory.Value{
			kube.AttrInit: inventory.Bool(true)}})
	f.relate(init, inventory.PartOf, api[0])
	f.failError(init, detection.ModeInitError, refusedRedis)

	c := requireRoot(t, f, init, "deployment/shop/redis")

	if c.Row != RuleCalledServiceBackendsFailing {
		t.Fatalf("row = %q", c.Row)
	}
}
