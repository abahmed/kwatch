package explain

import (
	"testing"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// A probe comes from the pod's node, which no NetworkPolicy cuts off: a
// policy edited lately is not why the kubelet gets no answer.
func TestKubeletProbeIsNotACallAPolicyStops(t *testing.T) {
	const probe = `Liveness probe failed: Get "http://10.0.0.9:80/ok": `
	for said, want := range map[string]bool{
		probe + "context deadline exceeded (Client.Timeout exceeded " +
			"while awaiting headers)": false,
		probe + "dial tcp 10.0.0.9:80: connect: connection refused": false,
		"Readiness probe failed: dial tcp 10.0.0.9:80: i/o timeout": false,
		probe + "context deadline exceeded " + timedOutDB:           true,
		"Readiness probe failed: db: " + timedOutDB:                 true,
		timedOutDB: true,
	} {
		f := newFixture(t)
		pods := f.workload("shop", "api", 2)
		policy := inventory.CoreID(kube.KindNetworkPolicy, "shop", "deny")
		f.add(policy)
		f.change(policy, 1)
		for _, pod := range pods {
			f.links[policy] = append(f.links[policy],
				Link{Type: inventory.Selects, To: pod})
			f.fail(containerOf(pod), detection.ModeProbe,
				failingH, 2, said)
		}
		c, ok := f.explain().CauseOf(containerOf(pods[0]))
		got := ok && c.Root == policy
		if got != want {
			t.Errorf("%q: policy blamed %v, want %v", said, got, want)
		}
	}
}
