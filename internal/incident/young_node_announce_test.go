package incident

import (
	"testing"
	"time"

	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// A failure held on a new node that outlasts the hold is announced even
// when nothing else in the cluster moves: only ticks follow, no Apply.
func TestYoungNodeFailureIsAnnouncedOnAQuietCluster(t *testing.T) {
	r := youngRig(t)
	r.youngPod("api-1-a", "n1", t0, true)
	r.youngPod("api-1-b", "n2", t0, true)
	r.raise(at(30*time.Second), youngSig("api-1-a", at(30*time.Second)))

	announced := 0
	for d := kube.YoungNodeWindow; d <= time.Hour; d += time.Minute {
		for _, decision := range r.tick(at(d)) {
			if decision.Action == Announce {
				announced++
			}
		}
	}
	if announced != 1 {
		t.Errorf("announced %d times, want once", announced)
	}
}
