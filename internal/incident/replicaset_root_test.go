package incident

import (
	"testing"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/detection/reasons"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// A ReplicaSet that fails on its own with no cause found is the failure of
// its Deployment: revisions come and go, so the incident is keyed by the
// workload, as a cause blamed on a revision is.
func TestOwnFailureOfReplicaSetIsKeyedByItsDeployment(t *testing.T) {
	r := newRig(t, Config{})
	deploy := entity(kube.KindDeployment, "service-a")
	rs := entity(kube.KindReplicaSet, "service-a-rs")
	r.relate(rs, inventory.OwnedBy, deploy)

	r.raise(at(0), sig(rs, reasons.CrashLoopBackOff, detection.Warning))

	if got := r.only(); got.Root != deploy {
		t.Fatalf("root = %v, want %v", got.Root, deploy)
	}
}
