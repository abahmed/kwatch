package pipeline

import (
	"testing"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// A Deployment is judged by its running pods too (its risks are read
// from their containers), so its first pod to run and its last to go
// have the Deployment judged again, though its own object did not
// change. The pods in between read the same and judge nothing again.
func TestEngineMarksTheWorkloadOfItsFirstAndLastPod(t *testing.T) {
	e := solveInputEngine(t)
	deploy := inventory.CoreID(kube.KindDeployment, "shop", "api")
	rs := inventory.CoreID(kube.KindReplicaSet, "shop", "api-1")
	a := inventory.CoreID(kube.KindPod, "shop", "api-1-a")
	b := inventory.CoreID(kube.KindPod, "shop", "api-1-b")
	e.apply([]inventory.Observation{
		seen(deploy, restartBase, nil), seen(rs, restartBase, nil),
		link(rs, inventory.OwnedBy, deploy),
	})
	gone := func(pod inventory.EntityID) inventory.Observation {
		return inventory.Observation{Kind: inventory.Gone,
			Source: "test", At: restartBase, Entity: pod}
	}
	steps := []struct {
		name string
		obs  []inventory.Observation
		want bool
	}{
		{"first pod joins", []inventory.Observation{
			seen(a, restartBase, nil), link(a, inventory.OwnedBy, rs),
		}, true},
		{"same owner again", []inventory.Observation{
			link(a, inventory.OwnedBy, rs),
		}, false},
		{"second pod joins", []inventory.Observation{
			seen(b, restartBase, nil), link(b, inventory.OwnedBy, rs),
		}, false},
		{"one of two goes", []inventory.Observation{gone(a)}, false},
		{"last pod goes", []inventory.Observation{gone(b)}, true},
	}
	for _, step := range steps {
		dirty := e.apply(step.obs)
		if containsEntity(dirty, deploy) != step.want {
			t.Fatalf("%s: dirty = %v, want %s there: %v", step.name,
				dirty, deploy, step.want)
		}
	}
}

// A finished pod does not run: the first pod to run after it still has
// its workload judged again.
func TestEngineMarksTheWorkloadOfAPodAfterFinishedOnes(t *testing.T) {
	e := solveInputEngine(t)
	deploy := inventory.CoreID(kube.KindDeployment, "shop", "api")
	rs := inventory.CoreID(kube.KindReplicaSet, "shop", "api-1")
	evicted := inventory.CoreID(kube.KindPod, "shop", "api-1-a")
	next := inventory.CoreID(kube.KindPod, "shop", "api-1-b")
	e.apply([]inventory.Observation{
		seen(deploy, restartBase, nil), seen(rs, restartBase, nil),
		link(rs, inventory.OwnedBy, deploy),
		seen(evicted, restartBase, map[string]inventory.Value{
			kube.AttrPhase: inventory.Text("Failed")}),
		link(evicted, inventory.OwnedBy, rs),
	})
	dirty := e.apply([]inventory.Observation{
		seen(next, restartBase, nil), link(next, inventory.OwnedBy, rs),
	})
	if !containsEntity(dirty, deploy) {
		t.Fatalf("dirty = %v, want %s", dirty, deploy)
	}
}
