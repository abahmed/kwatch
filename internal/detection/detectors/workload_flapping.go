package detectors

import (
	"sort"
	"strconv"
	"time"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/detection/reasons"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// Readiness flapping: pods that keep switching between ready and not
// ready. Each switch changes the endpoints of the Service in front of
// them, so clients see connections fail and requests move between pods.
// Nothing crashes, so no other finding says it.
const (
	// flapWindow is how far back a switch still counts.
	flapWindow = 10 * time.Minute
	// flapMinFlips is how many switches, across the workload's pods,
	// inside flapWindow make flapping.
	flapMinFlips = 6
)

// readinessFlapping reports a Deployment, StatefulSet or DaemonSet whose
// pods switched Ready at least flapMinFlips times in flapWindow without
// restarting. A pod's first Ready, pods that restart, pods in a booting
// node pool and young pods of a rollout are the ordinary churn of
// starting, and are not counted.
func readinessFlapping(
	ctx detection.Context, e inventory.Entity,
) (detection.Finding, bool) {
	if f, ok := flappingWithin(ctx, e, flapWindow); ok {
		return f, true
	}
	// Sporadic flips over a longer time are history for the digest.
	f, ok := flappingWithin(ctx, e, flapLongWindow)
	f.Severity = detection.Info
	return f, ok
}

// flapLongWindow is the window of sporadic flapping, which is only
// worth the digest.
const flapLongWindow = time.Hour

func flappingWithin(
	ctx detection.Context, e inventory.Entity, window time.Duration,
) (detection.Finding, bool) {
	if ctx.Model == nil ||
		!ctx.SyncedFor(kube.KindPod, reasons.ReadinessFlapping) {
		return detection.Finding{}, false
	}
	var pods []inventory.Entity
	var since time.Time
	downs, total := 0, 0
	for _, id := range runningPodsOf(ctx.Model, e.ID) {
		pod, ok := ctx.Model.Entity(id)
		if !ok || flapExcluded(ctx, pod, window) {
			continue
		}
		times, down := recentFlips(ctx.Now, pod, window)
		if len(times) == 0 {
			continue
		}
		pods = append(pods, pod)
		downs, total = downs+down, total+len(times)
		since = earliest(since, times[0])
	}
	if total < flapMinFlips {
		return detection.Finding{}, false
	}
	ctx.RecheckAfter(since.Add(window).Sub(ctx.Now) + time.Nanosecond)
	finding := detection.Finding{
		Reason: reasons.ReadinessFlapping, Severity: detection.Warning,
		Since: since,
		Summary: "Has pods that went ready to unready " +
			strconv.Itoa(downs) + " times in the last " +
			strconv.Itoa(int(window/time.Minute)) +
			" min; the endpoints of its " +
			"Service keep changing",
		Evidence: flapEvidence(ctx, e, pods, total),
	}
	flapJudgement(ctx, e, pods).apply(&finding)
	return finding, true
}

// flapJudgement sets the readiness failures of the last hour against
// what the workload usually has: a workload that never flaps is
// unusual when it does. A probe Event counts only what it added in the
// hour, not the failures of hours before.
func flapJudgement(
	ctx detection.Context, e inventory.Entity, pods []inventory.Entity,
) judgement {
	b := baselinesOf(ctx)
	if b == nil {
		return judgement{}
	}
	failures, since := 0, ctx.Now.Add(-time.Hour)
	for _, pod := range pods {
		for _, id := range podAndContainers(ctx, pod.ID) {
			for _, note := range ctx.Model.Notes(id, since) {
				if isReadinessFailure(note) {
					failures += note.CountSince(since)
				}
			}
		}
	}
	cmp := b.Compare(e.ID, inventory.WarningMetric(inventory.WarningTopic(
		unhealthyEvent, kube.ReadinessTopic)), float64(failures))
	return weigh(cmp, "readiness probe failures "+
		vsUsualRate(float64(failures), cmp.Typical),
		higher(float64(failures), cmp.Typical, perHour))
}

// earliest is the older of two times, ignoring a zero one.
func earliest(a, b time.Time) time.Time {
	if a.IsZero() || b.Before(a) {
		return b
	}
	return a
}

// flapExcluded reports a pod whose Ready changes say nothing about
// flapping: it is going away, boots with its node pool, starts inside a
// rollout, or restarted inside the window.
func flapExcluded(
	ctx detection.Context, pod inventory.Entity, window time.Duration,
) bool {
	return flag(pod, kube.AttrDeleting) || bootGraceFor(ctx, pod) > 0 ||
		podStartingInRollout(ctx, pod) ||
		restartedWithin(ctx, pod, min(window, flapWindow)) ||
		nodeFlippedWithin(ctx, pod, window)
}

// nodeFlippedWithin reports a pod whose node went ready or not ready
// inside the window: the pod followed its node, which the node's own
// incident says, so its flips are no flapping of the workload.
func nodeFlippedWithin(
	ctx detection.Context, pod inventory.Entity, window time.Duration,
) bool {
	for _, id := range ctx.Model.Related(pod.ID, inventory.RunsOn,
		inventory.Outgoing) {
		attr, ok := ctx.Model.Attribute(id, kube.AttrReadySince)
		if !ok {
			continue
		}
		if at := attr.Value.AsTime(); !at.IsZero() &&
			ctx.Now.Sub(at) < window {
			return true
		}
	}
	return false
}

// restartedWithin reports a pod with a container whose restart count
// changed inside the window, or that kwatch first saw inside it.
func restartedWithin(
	ctx detection.Context, pod inventory.Entity, window time.Duration,
) bool {
	for _, id := range ctx.Model.Related(pod.ID, inventory.PartOf,
		inventory.Incoming) {
		container, ok := ctx.Model.Entity(id)
		if !ok {
			continue
		}
		if _, known := number(container, kube.AttrRestarts); known &&
			ctx.Now.Sub(valueSince(container, kube.AttrRestarts)) < window {
			return true
		}
	}
	return false
}

// recentFlips are the times inside flapWindow the pod's Ready changed,
// oldest first, and how many of them were to not ready. The first
// change of a pod that was not ready when first seen is its first Ready,
// part of starting, and is left out unless older ones were forgotten.
// Changes from before the pod was created belong to an earlier pod of
// the same name (a StatefulSet's pod deleted and created again).
func recentFlips(
	now time.Time, pod inventory.Entity, window time.Duration,
) ([]time.Time, int) {
	attribute, ok := pod.Attribute(kube.AttrReady)
	if !ok || len(attribute.Flips) == 0 {
		return nil, 0
	}
	ready, _ := attribute.Value.AsBool()
	flips := attribute.Flips
	// The last flip led to the current value, the one before it away
	// from it, and so on: an even position from the end led to ready
	// when the pod is ready now.
	toReady := func(i int) bool { return (len(flips)-1-i)%2 == 0 == ready }
	first := ownFlips(pod, flips)
	known := first > 0 || len(flips) < inventory.MaxAttributeFlips
	if first < len(flips) && known && toReady(first) {
		first++
	}
	var times []time.Time
	downs := 0
	for i := first; i < len(flips); i++ {
		if now.Sub(flips[i]) >= window {
			continue
		}
		times = append(times, flips[i])
		if !toReady(i) {
			downs++
		}
	}
	return times, downs
}

// ownFlips is the index of the first flip of the pod itself: the flips
// before its creation time are an earlier pod's of the same name.
func ownFlips(pod inventory.Entity, flips []time.Time) int {
	created := timestamp(pod, kube.AttrCreated)
	if created.IsZero() {
		return 0
	}
	first := 0
	for first < len(flips) && flips[first].Before(created) {
		first++
	}
	return first
}

// flapEvidence names the pods, the Services whose endpoints change and
// the newest readiness failure the kubelet reported, quoted as written.
func flapEvidence(
	ctx detection.Context, e inventory.Entity, pods []inventory.Entity,
	flips int,
) []detection.Evidence {
	names := make([]string, 0, len(pods))
	for _, pod := range pods {
		names = append(names, pod.ID.Name)
	}
	sort.Strings(names)
	out := []detection.Evidence{
		{Label: "ready changes", Value: strconv.Itoa(flips)},
		{Label: "pods", Value: nameList(names)},
	}
	if services := kube.ServicesSelecting(ctx.Model, e); len(services) > 0 {
		out = append(out, detection.Evidence{Label: "service",
			Value: services[0].Name})
	}
	if message, ok := readinessMessage(ctx, pods); ok {
		out = append(out, detection.Evidence{
			Label: "readiness probe", Value: message})
	}
	return out
}
