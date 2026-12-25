package explain

import (
	"testing"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

var serviceChangedRowCases = []rowCase{
	{row: RuleCalledServiceChanged, want: "service/shop/redis",
		build: func(f *fixture) inventory.EntityID {
			svc, api, _ := redisFixture(f, 1, 1)
			f.change(svc, 1, "ports")
			failAPI(f, api, refusedRedis)
			return containerOf(api[0])
		}},
}

// A program says how a call failed in many ways. Each names the Service
// by its name or by its address.
func TestCallsAreReadInTheWordsProgramsUse(t *testing.T) {
	for _, line := range []string{
		"error: request to http://redis:6379/ failed",
		"wget: can't connect to remote host (10.96.0.44): Connection refused",
		`connection to server at "redis" (10.96.0.44), port 6379 failed: ` +
			"Connection refused",
	} {
		f := newFixture(t)
		svc, api, _ := redisFixture(f, 0, 0)
		f.observe(svc, map[string]inventory.Value{
			kube.AttrClusterIP: inventory.Text("10.96.0.44")})
		failAPI(f, api, line)
		c, ok := f.explain().CauseOf(containerOf(api[0]))
		if !ok || c.Root != svc {
			t.Errorf("%q: cause %s, want the Service", line, c.Root)
		}
	}
}

// Workloads that write the same words about two Services have two
// problems, whatever the words.
func TestSameWordsAboutTwoServicesAreNotOneError(t *testing.T) {
	f := newFixture(t)
	const line = "error: could not reach http://db:8080/ at start"
	var effects []inventory.EntityID
	for _, ns := range []string{"shop", "media", "lab"} {
		f.add(inventory.CoreID(kube.KindService, ns, "db"))
		for _, name := range []string{"api", "front"} {
			c := containerOf(f.workload(ns, name, 1)[0])
			f.failError(c, detection.ModeCrashLoop, line)
			effects = append(effects, c)
		}
	}
	e := f.explain()
	shared := map[string]bool{}
	for _, effect := range effects {
		if c, ok := e.CauseOf(effect); ok &&
			c.Root.Kind == KindFailureSignature {
			shared[effect.Namespace] = true
		}
	}
	if len(shared) > 1 {
		t.Errorf("one error blamed across %v", shared)
	}
}
