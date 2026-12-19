package explain

import (
	"strings"
	"time"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/rootcause"
)

// preemptedMarker ends the scheduler's DisruptionTarget message on a
// pod it preempted ("batch/importer-x: preempting to accommodate a
// higher priority pod").
const preemptedMarker = ": preempting to accommodate"

// reasonPreemptedByScheduler is the DisruptionTarget reason of a pod
// the scheduler preempted.
const reasonPreemptedByScheduler = "PreemptionByScheduler"

// conditionPreemptor is the workload of the pod the scheduler's
// DisruptionTarget condition on pod names as its preemptor, and when
// the condition was set. The words are the scheduler's own, never
// guessed; a pod the model does not hold names nothing.
func (v *view) conditionPreemptor(
	pod inventory.EntityID) (inventory.EntityID, time.Time, bool) {
	e, ok := v.s.Model.Entity(pod)
	key := kube.ConditionKey("DisruptionTarget")
	if !ok || attrText(e, key+kube.AttrConditionReason) !=
		reasonPreemptedByScheduler {
		return inventory.EntityID{}, time.Time{}, false
	}
	name, _, marked := strings.Cut(
		attrText(e, key+kube.AttrConditionMessage), preemptedMarker)
	since, dated := attrTime(e, key+kube.AttrConditionSince)
	ns, short, named := strings.Cut(strings.TrimSpace(name), "/")
	preemptor := inventory.CoreID(kube.KindPod, ns, short)
	if !marked || !dated || !named || !v.s.Model.Exists(preemptor) {
		return inventory.EntityID{}, time.Time{}, false
	}
	return rootcause.TopOwner(v.s.Model, preemptor), since, true
}
