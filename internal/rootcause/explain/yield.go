package explain

import (
	"slices"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/rootcause"
)

// Two candidates can explain one failure at two depths, and the set
// cover, which counts failures, may then pick the shallower because it
// covers one more. Where the evidence says which is deeper, the
// shallower one yields before the cover is chosen.

// yieldToWorkload hands what a pod explains as the failing backend of a
// Service to the workload that owns it, when every pod of the workload
// fails: the workload is what is broken, whichever of its pods the
// callers would have reached.
func (v *view) yieldToWorkload(viable []scored) []scored {
	for i := 0; i < len(viable); i++ {
		pod := viable[i].c
		if pod.id.Kind != kube.KindPod ||
			pod.bestMatch().match.row.Link != LinkBacks {
			continue
		}
		owner := rootcause.TopOwner(v.s.Model, pod.id)
		if owner == pod.id || !v.everyPodFails(owner) {
			continue
		}
		at := slices.IndexFunc(viable, func(s scored) bool {
			return s.c.id == owner
		})
		if at >= 0 {
			viable = handOverCoverage(viable, pod, viable[at].c)
			i--
		}
	}
	return viable
}

// yieldToUpstream hands what a workload explains as the backend of a
// Service to the candidate that explains why the workload itself fails:
// the callers fail for the same reason, one step further. The walk finds
// that reason by itself only while every link between is readable. A
// workload that changed keeps its callers, unless all the change did was
// load the edit the candidate blames.
func (v *view) yieldToUpstream(viable []scored) []scored {
	for i := 0; i < len(viable); i++ {
		middle := viable[i].c
		if !backendRows[middle.bestMatch().match.row.Name] {
			continue
		}
		own := v.ownFailures(middle, viable)
		changed := len(v.changesOf(middle.id)) > 0
		at := slices.IndexFunc(viable, func(s scored) bool {
			return s.c != middle && v.s.Model.Exists(s.c.id) &&
				coversAll(s.c, own) &&
				(!changed || loadedByRestart(s.c, own)) &&
				rootcause.TopOwner(v.s.Model, s.c.id) != middle.id
		})
		if at >= 0 {
			viable = handOverCoverage(viable, middle, viable[at].c)
			i = -1
		}
	}
	return viable
}

// backendRows blame a workload for the callers of its Service.
var backendRows = map[string]bool{RuleCalledServiceBackendsFailing: true,
	RuleCalledServiceBackendChanged: true,
	RuleCalledServiceBackendAtZero:  true,
	RuleStoreRefuses:                true}

// loadedByRestart reports a config whose edit a restart loaded into the
// pods of every one of effects.
func loadedByRestart(c *candidate, effects []inventory.EntityID) bool {
	for _, effect := range effects {
		if c.covers[effect].match.causeMode != ModeLoadedByRestart {
			return false
		}
	}
	return true
}

// ownFailures are the failures of c's own pods that any candidate
// explains.
func (v *view) ownFailures(
	c *candidate, viable []scored,
) []inventory.EntityID {
	own := map[inventory.EntityID]bool{}
	for _, s := range viable {
		for _, effect := range s.c.direct() {
			if pod, ok := v.podOf(effect); ok &&
				rootcause.TopOwner(v.s.Model, pod) == c.id {
				own[effect] = true
			}
		}
	}
	return sortedKeys(own)
}

// withoutHollowServices drops a Service that only stands for its failing
// pods when nothing explains those: why they fail is not known, and naming
// the Service would hide that.
func (v *view) withoutHollowServices(viable []scored) []scored {
	return slices.DeleteFunc(slices.Clone(viable), func(s scored) bool {
		if !v.standsForItsPods(s.c) {
			return false
		}
		pods := v.selected(s.c.id)
		return !slices.ContainsFunc(viable, func(o scored) bool {
			return slices.ContainsFunc(o.c.direct(),
				func(effect inventory.EntityID) bool {
					pod, ok := v.podOf(effect)
					return ok && pods[pod]
				})
		})
	})
}

// standsForItsPods reports a Service blamed for having no ready backend
// while every pod it selects fails by itself: what breaks the pods is the
// cause, known or not, and the Service only shows it.
func (v *view) standsForItsPods(c *candidate) bool {
	pods := v.selected(c.id)
	if c.bestMatch().match.row.Name != RuleServiceNoEndpoints ||
		len(pods) == 0 {
		return false
	}
	for pod := range pods {
		if !v.unitFailing(pod) {
			return false
		}
	}
	return true
}

// everyPodFails reports a workload with pods, none of which is well.
func (v *view) everyPodFails(workload inventory.EntityID) bool {
	pods := rootcause.OwnedPods(v.s.Model, workload)
	for _, pod := range pods {
		if !v.unitFailing(pod) {
			return false
		}
	}
	return len(pods) > 0
}

// yieldToRelease takes from a node under pressure the failures of a
// workload whose new revision alone fails: the revision before it runs
// on the same nodes, so the pressure is beside the failure, and may well
// come from it. The node keeps its own finding.
func (v *view) yieldToRelease(viable []scored) []scored {
	for _, node := range viable {
		if node.c.id.Kind != kube.KindNode ||
			!nodePressureRows[node.c.bestMatch().match.row.Name] {
			continue
		}
		for _, release := range viable {
			if onlyNewRevisionFails(release) &&
				coversAll(release.c, node.c.others()) {
				for _, effect := range node.c.others() {
					node.c.dropCover(effect)
				}
				break
			}
		}
	}
	return viable
}

// nodePressureRows blame a node for a shortage its pods suffer.
var nodePressureRows = map[string]bool{"node-pid-pressure": true,
	"node-disk-pressure": true, RuleNodeMemoryPressure: true}

// onlyNewRevisionFails reports a release proved by its two revisions.
func onlyNewRevisionFails(s scored) bool {
	return slices.ContainsFunc(s.contributions, func(c Contribution) bool {
		return c.Code == rootcause.ProofNewRevisionFails
	})
}

// coversAll reports a candidate that explains every one of effects.
func coversAll(c *candidate, effects []inventory.EntityID) bool {
	for _, effect := range effects {
		if _, ok := c.covers[effect]; !ok {
			return false
		}
	}
	return len(effects) > 0
}
