package explain

import (
	"fmt"
	"testing"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// configFanIn gives two crashing pods the same n ConfigMaps.
func configFanIn(
	t *testing.T, n int, absent ...int,
) (*fixture, []inventory.EntityID, []inventory.EntityID) {
	f := newFixture(t)
	pods := f.workload("shop", "api", 2)
	var maps []inventory.EntityID
	for i := 0; i < n; i++ {
		maps = append(maps, inventory.CoreID(kube.KindConfigMap, "shop",
			fmt.Sprintf("cm-%03d", i)))
	}
	for i, id := range maps {
		if len(absent) == 0 || absent[0] != i {
			f.add(id)
		}
	}
	for _, pod := range pods {
		f.relate(pod, inventory.References, maps...)
		f.fail(pod, "CrashLoop", failingH, 4, "")
	}
	return f, pods, maps
}

func TestSampleHopsKeepsSuspectTargets(t *testing.T) {
	const n = 60
	suspects := map[string]func(*fixture, inventory.EntityID){
		"changed": func(f *fixture, id inventory.EntityID) {
			f.change(id, 2, "data.key")
		},
		"failing": func(f *fixture, id inventory.EntityID) {
			f.fail(id, "Invalid", failingH, 2, "")
		},
		"missing": nil,
	}
	for name, mark := range suspects {
		t.Run(name, func(t *testing.T) {
			for i := 0; i < n; i++ {
				var absent []int
				if mark == nil {
					absent = []int{i}
				}
				f, pods, maps := configFanIn(t, n, absent...)
				if mark != nil {
					mark(f, maps[i])
				}
				requireHop(t, f, pods[0], maps[i])
			}
		})
	}
}

func requireHop(t *testing.T, f *fixture, from, to inventory.EntityID) {
	t.Helper()
	hops := newView(f.snapshot()).upstream(from)
	if len(hops) != MaxFanIn {
		t.Fatalf("kept %d hops, want %d", len(hops), MaxFanIn)
	}
	for _, h := range hops {
		if h.to == to {
			return
		}
	}
	t.Fatalf("%s was dropped", to)
}

func TestExplainNamesAChangedConfigAmongMany(t *testing.T) {
	f, pods, maps := configFanIn(t, 60)
	// Position 1 is outside the even spread of 60.
	f.change(maps[1], 2, "data.key")
	requireCause(t, f.explain(), pods[0], maps[1].String())
}

func TestSolverSolvesAgainWhenADroppedDependencyChanges(t *testing.T) {
	f, pods, maps := configFanIn(t, 60)
	sv := NewSolver()
	sv.Solve(f.snapshot(), nil)

	f.change(maps[1], 2, "data.key")
	sv.Solve(f.snapshot(), []inventory.EntityID{maps[1]})
	c, ok := (Explanation{Areas: sv.Areas()}).CauseOf(pods[0])
	if !ok || c.Root != maps[1] {
		t.Fatalf("cause = %v, %v; want %s", c.Root, ok, maps[1])
	}
}

// replicaSetPods adds n pods of a ReplicaSet of shop/api on node.
func replicaSetPods(
	f *fixture, set string, n int, node inventory.EntityID, failed bool,
) []inventory.EntityID {
	rs := inventory.CoreID(kube.KindReplicaSet, "shop", set)
	f.add(rs)
	f.relate(rs, inventory.OwnedBy,
		inventory.CoreID(kube.KindDeployment, "shop", "api"))
	var pods []inventory.EntityID
	for i := 0; i < n; i++ {
		pod := inventory.CoreID(kube.KindPod, "shop",
			fmt.Sprintf("%s-%s-%02d", set, node.Name, i))
		f.add(pod)
		f.relate(pod, inventory.OwnedBy, rs)
		f.relate(pod, inventory.RunsOn, node)
		if failed {
			f.fail(pod, "NotReady", failingH, 2, "")
		}
		pods = append(pods, pod)
	}
	return pods
}

func TestExclusivityDoesNotDependOnReplicaSetNames(t *testing.T) {
	for _, old := range []string{"api-1", "api-9"} {
		t.Run(old, func(t *testing.T) {
			f := newFixture(t)
			f.add(inventory.CoreID(kube.KindDeployment, "shop", "api"))
			nodes := f.nodes("zone-a", "n1", "n2")
			f.fail(nodes[0], "NotReady", failingH, 1, "")
			replicaSetPods(f, "api-5", 3, nodes[0], true)
			replicaSetPods(f, old, 12, nodes[1], false)
			replicaSetPods(f, "api-5", 40, nodes[1], true)
			requireWeight(t, scoreOf(t, f, nodes[0], scoreExclusivity),
				-ExclusivityPenalty)
		})
	}
}

func TestExclusivityNeverCallsSiblingsHealthyWhenOneFails(t *testing.T) {
	for i := 0; i < 20; i++ {
		f := newFixture(t)
		f.add(inventory.CoreID(kube.KindDeployment, "shop", "api"))
		nodes := f.nodes("zone-a", "n1", "n2")
		f.fail(nodes[0], "NotReady", failingH, 1, "")
		replicaSetPods(f, "api-5", 1, nodes[0], true)
		others := replicaSetPods(f, "api-5", 20, nodes[1], false)
		f.fail(others[i], "NotReady", failingH, 2, "")
		o := scoreOf(t, f, nodes[0], scoreExclusivity)
		if o.weight > 0 {
			t.Fatalf("failing sibling %d: claimed %q", i, o.text)
		}
	}
}

func TestScoreRevisionChecksEveryPod(t *testing.T) {
	deployment := inventory.CoreID(kube.KindDeployment, "shop", "api")
	for i := 0; i < 40; i++ {
		f := rolloutFixture(t, false)
		node := f.nodes("zone-a", "n1")[0]
		old := replicaSetPods(f, "api-1", 40, node, false)
		f.fail(old[i], "CrashLoop", failingH, 2, "")
		o := scoreOf(t, f, deployment, scoreRevision)
		if o.weight > 0 {
			t.Fatalf("failing old pod %d: claimed %q", i, o.text)
		}
	}
}
