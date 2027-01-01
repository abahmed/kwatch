package explain

import (
	"slices"
	"testing"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// A node under disk pressure evicts the only cache pod, and the API pods
// that call the cache crash with "connection refused". The cache yields
// its callers to the node, which explains why the cache fails: the node
// is still stated with its own row, mode and chain, not with the row
// that blamed the cache. With a second workload evicted on the node, the
// node is a strong cause and the same holds.
func TestAHandOverKeepsTheRootsOwnRow(t *testing.T) {
	for _, strong := range []bool{false, true} {
		f := newFixture(t)
		nodes := f.nodes("zone-a", "n1", "n2")
		svc, api, cache := redisFixture(f, 1, 0)
		f.relate(cache[0], inventory.RunsOn, nodes[0])
		for _, pod := range api {
			f.relate(pod, inventory.RunsOn, nodes[1])
		}
		f.fail(nodes[0], detection.ModeDiskPressure, failingH, 1, "")
		f.fail(cache[0], detection.ModeEvicted, failingH, 2, "")
		if strong {
			for _, pod := range f.workload("shop", "batch", 2, nodes[0]) {
				f.fail(pod, detection.ModeEvicted, failingH, 2, "")
			}
		}
		f.fail(svc, detection.ModeNoEndpoints, failingH, 2, "")
		failAPI(f, api, refusedRedis)

		c, ok := f.explain().CauseOf(containerOf(api[0]))
		if !ok || c.Root != nodes[0] {
			t.Fatalf("strong %v: cause %+v, want the node", strong, c.Root)
		}
		if c.Row != "node-disk-pressure" ||
			c.Mode != detection.ModeDiskPressure {
			t.Errorf("strong %v: node stated with row %q mode %q, want "+
				"its own", strong, c.Row, c.Mode)
		}
		if len(c.Chain) == 0 || c.Chain[0] != c.Root {
			t.Errorf("strong %v: chain %v does not start at the node",
				strong, c.Chain)
		}
	}
}

// A pod behind a Service that yields to its workload leaves the workload
// its own row: the pod's backend row names a pod, not the workload.
func TestAWorkloadKeepsItsRowAfterItsPodYields(t *testing.T) {
	f := newFixture(t)
	pods := f.workload("shop", "builder", 1)
	f.fail(pods[0], detection.ModeNotReady, failingH, 1, "")
	service := inventory.CoreID(kube.KindService, "shop", "builder")
	owner := inventory.CoreID(kube.KindDeployment, "shop", "builder")
	pod := candidateOf(pods[0], Row{Name: RuleBackendsFailing,
		Link: LinkBacks, Prior: 0.6}, "", service)
	self := candidateOf(owner, selfRow, "", pods[0])
	self.c.covers[pods[0]] = coverage{match: rowMatch{row: selfRow},
		link: LinkSelf, chain: []inventory.EntityID{owner, pods[0]}}

	viable := newView(f.snapshot()).yieldToWorkload([]scored{pod, self})
	if len(viable) != 1 {
		t.Fatalf("the pod did not yield: %d candidates", len(viable))
	}
	how, ok := self.c.covers[service]
	if !ok || !how.derived {
		t.Fatalf("the workload covers the Service as %+v, want derived",
			how)
	}
	want := []inventory.EntityID{owner, pods[0], service}
	if !slices.Equal(how.chain, want) {
		t.Errorf("chain %v, want %v", how.chain, want)
	}
	if best := self.c.bestMatch(); best.match.row.Name != selfRow.Name {
		t.Errorf("the workload is stated with row %q",
			best.match.row.Name)
	}
}
