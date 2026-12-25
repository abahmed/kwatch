package explain

import (
	"testing"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

func leadersLost(f *fixture, names ...string) inventory.EntityID {
	var first inventory.EntityID
	for _, name := range names {
		pod := f.workload("ops-"+name, name, 1)[0]
		f.failError(containerOf(pod), detection.ModeCrashLoop,
			`problem running manager {"error": "leader election lost"}`)
		if first.IsZero() {
			first = containerOf(pod)
		}
	}
	return first
}

var leadershipRowCases = []rowCase{
	{row: RuleLeadershipLost, want: "apiserver//kube-apiserver",
		build: func(f *fixture) inventory.EntityID {
			return leadersLost(f, "keda", "argo", "flux")
		}},
}

// One program alone that loses its leadership may have starved itself.
func TestOneLostLeadershipDoesNotBlameTheAPIServer(t *testing.T) {
	f := newFixture(t)
	effect := leadersLost(f, "keda")
	if c, ok := f.explain().CauseOf(effect); ok &&
		c.Root == kube.APIServer {
		t.Fatalf("API server blamed by %s", c.Row)
	}
}
