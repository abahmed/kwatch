package incident

import (
	"math/bits"
	"strconv"

	"github.com/abahmed/kwatch/internal/detection/reasons"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// impactSize counts affected workloads, Services and Ingresses. Pods and
// containers are excluded: replicas failing one by one are not news.
// So are namespaces other than the root: a namespace stuck deleting
// beside the API that blocks it is the same story, not a wider one.
func impactSize(p *Incident) int {
	n := 0
	for _, id := range p.Impact {
		if id.Kind == kube.KindNamespace && id != p.Root {
			continue
		}
		if id.Kind != kube.KindPod && id.Kind != kube.KindContainer {
			n++
		}
	}
	return n
}

// impactBucket changes only when impact crosses 1 → N or roughly doubles.
func impactBucket(n int) string {
	switch {
	case n <= 1:
		return "1"
	case n <= 3:
		return "2-3"
	case n <= 7:
		return "4-7"
	case n <= 15:
		return "8-15"
	default:
		return "16+"
	}
}

// podBucket groups pod counts so that one or two more pods of a crash
// loop are not news but a tripling is: 0-2 pods, 3-5, 6-11, 12-23 and so
// on.
func podBucket(pods int) string {
	return strconv.Itoa(bits.Len(uint(pods / 3)))
}

// rolloutStuck reports a member that says a workload's rollout stopped.
func rolloutStuck(p *Incident) bool {
	for key := range p.Members {
		switch key.Reason {
		case reasons.ProgressDeadlineExceeded,
			reasons.StatefulSetRolloutStuck, reasons.DaemonSetRolloutStuck:
			return true
		}
	}
	return false
}
