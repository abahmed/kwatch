package explain

import (
	"regexp"
	"slices"
	"time"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/rootcause"
)

// A readiness or startup probe that a pod passed reached something that
// listens on its port: a pod is Ready only once both pass. So a pod of
// the same template that is Ready, or the failing pod itself while its
// container ran, shows that the app listens where the probe looks, even
// on a port it does not declare. A refusal then is that pod's app not
// answering, not the probe's port. A liveness probe does not gate
// readiness: its port answered when a container of the template ran
// longer than the probe allows a port that never answers.

// readyProbeFailed is the kubelet's word for a failed probe that gates
// readiness; liveProbeFailed for a failed liveness probe.
var (
	readyProbeFailed = regexp.MustCompile(`(?i)\b(?:readiness|startup) ` +
		`probe failed`)
	liveProbeFailed = regexp.MustCompile(`(?i)\bliveness probe failed`)
)

// probePortWorked reports a container whose probe was refused while
// its pod, or a pod of the same template with the same probe ports,
// shows that every refused probe's port answered before: it has been
// Ready (a probe that gates readiness), or it ran past what liveness
// allows (a liveness probe).
func (v *view) probePortWorked(id, failing inventory.EntityID) bool {
	pod, ok := v.podOf(id)
	ready := v.probeRefusedAs(readyProbeFailed, id, failing)
	live := v.probeRefusedAs(liveProbeFailed, id, failing)
	if !ok || !ready && !live {
		return false
	}
	ports := v.probePortsOf(id)
	name := containerName(id)
	for _, other := range v.templatePods(pod) {
		peer := kube.ContainerID(other.Namespace, other.Name, name)
		if v.probePortsOf(peer) != ports {
			continue
		}
		wasReady := v.wasReady(other)
		ready = ready && !wasReady
		live = live && !v.ranPastLiveness(peer) &&
			!(wasReady && v.livenessChecksReadiness(peer))
	}
	return !ready && !live
}

// probeRefusedAs reports a probe failure of one of ids, of the kind
// kind matches, that found nothing listening.
func (v *view) probeRefusedAs(
	kind *regexp.Regexp, ids ...inventory.EntityID,
) bool {
	for _, id := range ids {
		for _, f := range v.s.Findings[id] {
			for _, e := range f.Evidence {
				if kind.MatchString(e.Value) &&
					probeNoListener.MatchString(e.Value) {
					return true
				}
			}
		}
	}
	return false
}

// livenessChecksReadiness reports a container whose liveness probe
// asks what its readiness probe asks: a Ready pod passed it too.
func (v *view) livenessChecksReadiness(container inventory.EntityID) bool {
	e, ok := v.s.Model.Entity(container)
	return ok && attrBool(e, kube.AttrLivenessSameCheck)
}

// ranPastLiveness reports a container that ran longer than its liveness
// probe allows a port that never answers (its initial delay and every
// failure it permits) by more than TemporalSlack: it runs that long
// now, or its last run lasted that long. It is false without the
// probe's timing, as with a startup probe that holds liveness back.
func (v *view) ranPastLiveness(container inventory.EntityID) bool {
	e, ok := v.s.Model.Entity(container)
	if !ok {
		return false
	}
	delay, ok1 := attrNumber(e, kube.AttrLivenessDelay)
	period, ok2 := attrNumber(e, kube.AttrLivenessPeriod)
	failures, ok3 := attrNumber(e, kube.AttrLivenessFailures)
	if !ok1 || !ok2 || !ok3 {
		return false
	}
	allowed := time.Duration((delay+period*failures)*float64(time.Second)) +
		TemporalSlack
	from, ok1 := attrTime(e, kube.AttrLastStarted)
	to, ok2 := attrTime(e, kube.AttrLastFinished)
	if ok1 && ok2 && to.Sub(from) > allowed {
		return true
	}
	// A run that began before the last one ended is a stale status.
	started, ok := attrTime(e, kube.AttrStartedAt)
	return ok && attrText(e, kube.AttrState) == "running" &&
		!(ok2 && started.Before(to)) && v.s.Now.Sub(started) > allowed
}

// probePortsOf is the probe ports a container declares, "" when it is
// not known.
func (v *view) probePortsOf(container inventory.EntityID) string {
	e, ok := v.s.Model.Entity(container)
	if !ok {
		return ""
	}
	return attrText(e, kube.AttrProbePorts)
}

// templatePods are pod and the pods of its owner that run the same
// template: one ReplicaSet, or one revision of a StatefulSet or
// DaemonSet.
func (v *view) templatePods(pod inventory.EntityID) []inventory.EntityID {
	owners := v.s.Model.Related(pod, inventory.OwnedBy, inventory.Outgoing)
	if len(owners) == 0 {
		return []inventory.EntityID{pod}
	}
	revision := kube.PodRevisionHash(v.s.Model, pod)
	out := []inventory.EntityID{pod}
	for _, other := range rootcause.OwnedPods(v.s.Model, owners[0]) {
		if other != pod &&
			kube.PodRevisionHash(v.s.Model, other) == revision &&
			!slices.Contains(out, other) {
			out = append(out, other)
		}
	}
	return out
}

// wasReady reports a pod that is Ready, or that turned unready more
// than TemporalSlack after its newest container started: it was Ready
// before.
func (v *view) wasReady(pod inventory.EntityID) bool {
	e, ok := v.s.Model.Entity(pod)
	if !ok {
		return false
	}
	if attrBool(e, kube.AttrReady) {
		return !attrBool(e, kube.AttrDeleting)
	}
	started, ok1 := attrTime(e, kube.AttrContainersStarted)
	unready, ok2 := attrTime(e, kube.AttrReadySince)
	return ok1 && ok2 && unready.Sub(started) > TemporalSlack
}
