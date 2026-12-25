package incident

import (
	"math/bits"
	"slices"
	"strconv"

	"github.com/abahmed/kwatch/internal/detection/reasons"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/rootcause"
)

// impactSize counts affected workloads, Services and Ingresses. Pods and
// containers count as the workload they belong to, once: replicas failing
// one by one are not news, nor is their workload seen failing after them.
// So are namespaces other than the root: a namespace stuck deleting
// beside the API that blocks it is the same story, not a wider one. A
// Service that only fronts the root's one pod counts from the start
// (unseenFronts).
func impactSize(p *Incident) int {
	counted := map[inventory.EntityID]bool{}
	for _, id := range p.Impact {
		switch id.Kind {
		case kube.KindNamespace:
			if id != p.Root {
				continue
			}
		case kube.KindPod, kube.KindContainer:
			workload, ok := p.Belongs[id]
			if !ok || workload == p.Root || !IsWorkload(workload.Kind) {
				continue
			}
			id = workload
		}
		counted[id] = true
	}
	if missingVolumeRoot(p) {
		return widestLayer(counted)
	}
	return len(counted) + p.unseenFronts()
}

// missingVolumeRoot reports an incident about a volume nobody gets: its
// root is a claim or the class the claim asks for.
func missingVolumeRoot(p *Incident) bool {
	return p.Root.Kind == kube.KindPVC || p.Root.Kind == kube.KindStorageClass
}

// widestLayer is the size of an outage that climbs: the claim waits for
// its volume, the workload for the claim, the Service for the workload.
// Each layer tells of the one below again, so only the widest counts.
func widestLayer(counted map[inventory.EntityID]bool) int {
	services, claims := 0, 0
	for id := range counted {
		switch id.Kind {
		case kube.KindService, kube.KindIngress:
			services++
		case kube.KindPVC:
			claims++
		}
	}
	return max(services, claims, len(counted)-services-claims)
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

// stuckReasons say that a workload's rollout stopped.
var stuckReasons = map[string]bool{
	reasons.ProgressDeadlineExceeded: true,
	reasons.StatefulSetRolloutStuck:  true,
	reasons.DaemonSetRolloutStuck:    true,
}

// rolloutStuck reports a member that says so while it is news.
func rolloutStuck(p *Incident) bool {
	for key := range p.Members {
		if stuckReasons[key.Reason] && !restatedOnce(p, key.Reason) {
			return true
		}
	}
	return false
}

// causeTold reports that people were told what stops the workload, by
// more than the change it came with. That its rollout then misses its
// deadline follows from it, and says nothing new.
func causeTold(p *Incident) bool {
	if !p.causes.known || p.Cause == nil {
		return false
	}
	high := rootcause.CertaintyOf(p.Cause) == rootcause.LevelHigh
	switch {
	case p.Cause.Root != p.Root:
		return p.causes.last != "" && high
	case stuckOnRoot(p):
		return ownAnswerOf(p) != "" &&
			slices.Contains(p.causes.told, causeHash(ownAnswer))
	}
	// The root is what holds the workload up, such as a claim nobody
	// created: the first message named it, whether or not its identity
	// says more than the root does.
	return high && (p.causes.last != "" ||
		slices.Contains(p.causes.told, causeHash(selfCause)))
}

// stuckOnRoot reports a stopped rollout of the root itself.
func stuckOnRoot(p *Incident) bool {
	for key := range p.Members {
		if stuckReasons[key.Reason] && key.Entity == p.Root {
			return true
		}
	}
	return false
}
