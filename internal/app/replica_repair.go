package app

import (
	"strconv"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/types"

	"github.com/abahmed/kwatch/internal/format"
)

// The leader repairs two ways a standby gets stuck that Kubernetes does
// not undo on its own. A standby's disk holds only a copy of the
// leader's state, so replacing it costs a fresh copy and nothing else.
// Every guard below must hold, or nothing is touched.
const (
	repairDiskReplaced    = "disk_replaced"
	repairPodForceDeleted = "pod_force_deleted"
	// repairCooldown spaces two repairs of the same ordinal.
	repairCooldown = 15 * time.Minute
	// claimTemplate is the StatefulSet's volumeClaimTemplates name: the
	// claim of ordinal n of set s is data-s-n.
	claimTemplate = "data"
	// multiAttachWindow is how recent a Multi-Attach event must be.
	multiAttachWindow = 10 * time.Minute
)

// repair is one action: kind on pod (uid), whose disk is claim.
type repair struct {
	kind    string
	pod     string
	uid     types.UID
	ordinal int
	claim   string
	// why says what kept the pod stuck, for the Event.
	why string
}

// repairScene is what one repair decision sees.
type repairScene struct {
	now     time.Time
	set     string
	owner   types.UID
	desired int
	self    string
	holder  string
	// last is when each ordinal was last repaired.
	last map[int]time.Time
}

// ordinalOf is n when name is set-n with n a plain non-negative number.
func ordinalOf(set, name string) (int, bool) {
	rest, ok := strings.CutPrefix(name, set+"-")
	if !ok || rest == "" {
		return 0, false
	}
	n, err := strconv.Atoi(rest)
	if err != nil || n < 0 || strconv.Itoa(n) != rest {
		return 0, false
	}
	return n, true
}

// claimName is the only claim a repair may delete for ordinal n.
func claimName(set string, n int) string {
	return claimTemplate + "-" + set + "-" + strconv.Itoa(n)
}

// eligible applies the guards every repair shares: the pod belongs to
// this StatefulSet, is not being scaled away, is neither this pod nor
// the Lease holder, and its ordinal is out of its cooldown.
func (s repairScene) eligible(pod *corev1.Pod) (int, bool) {
	if s.set == "" || !ownedBy(pod, s.owner) || pod.Name == s.self ||
		pod.Name == s.holder || s.holder == "" {
		return 0, false
	}
	n, ok := ordinalOf(s.set, pod.Name)
	if !ok || n >= s.desired {
		return 0, false
	}
	if at, seen := s.last[n]; seen && s.now.Sub(at) < repairCooldown {
		return 0, false
	}
	return n, true
}

// podClaim is the pod's claim when it is exactly the one of ordinal n;
// a pod on any other claim (kwatch-data, an existing claim) is left
// alone.
func podClaim(pod *corev1.Pod, set string, n int) (string, bool) {
	want := claimName(set, n)
	found := false
	for _, v := range pod.Spec.Volumes {
		pvc := v.PersistentVolumeClaim
		if pvc == nil {
			continue
		}
		if pvc.ClaimName != want {
			return "", false
		}
		found = true
	}
	return want, found
}

// diskStuck says why the pod's disk keeps it Pending for after or
// longer, "" when it does not: unschedulable on a volume node affinity
// conflict, or scheduled and held by a Multi-Attach error (multiAttach
// is set when a recent event says so).
func diskStuck(
	pod *corev1.Pod, now time.Time, after time.Duration,
	multiAttach bool,
) string {
	if pod.DeletionTimestamp != nil ||
		pod.Status.Phase != corev1.PodPending {
		return ""
	}
	cond := scheduledCondition(pod)
	if cond == nil {
		return ""
	}
	since := cond.LastTransitionTime.Time
	if since.IsZero() {
		since = pod.CreationTimestamp.Time
	}
	if now.Sub(since) < after {
		return ""
	}
	pending := "Pending for " + format.Duration(now.Sub(since))
	switch {
	case cond.Status == corev1.ConditionFalse &&
		cond.Reason == corev1.PodReasonUnschedulable &&
		strings.Contains(cond.Message, "volume node affinity conflict"):
		return pending + " on a volume node affinity conflict"
	case cond.Status == corev1.ConditionTrue && multiAttach:
		return pending + " on a Multi-Attach error"
	}
	return ""
}

// scheduledCondition is the pod's PodScheduled condition, nil without.
func scheduledCondition(pod *corev1.Pod) *corev1.PodCondition {
	for i := range pod.Status.Conditions {
		if pod.Status.Conditions[i].Type == corev1.PodScheduled {
			return &pod.Status.Conditions[i]
		}
	}
	return nil
}

// awaitsAttach reports a pod that diskStuck may judge once events show
// a Multi-Attach error: scheduled, still Pending, for after or longer.
func awaitsAttach(pod *corev1.Pod, now time.Time, after time.Duration) bool {
	cond := scheduledCondition(pod)
	return pod.DeletionTimestamp == nil &&
		pod.Status.Phase == corev1.PodPending && cond != nil &&
		cond.Status == corev1.ConditionTrue &&
		now.Sub(cond.LastTransitionTime.Time) >= after
}

// multiAttached reports a FailedAttachVolume Multi-Attach event about
// this very pod seen within multiAttachWindow.
func multiAttached(
	pod *corev1.Pod, events []corev1.Event, now time.Time,
) bool {
	for i := range events {
		e := &events[i]
		if e.InvolvedObject.UID != pod.UID ||
			e.Reason != "FailedAttachVolume" ||
			!strings.Contains(e.Message, "Multi-Attach") {
			continue
		}
		if now.Sub(eventSeen(e)) <= multiAttachWindow {
			return true
		}
	}
	return false
}

// eventSeen is when an event last happened.
func eventSeen(e *corev1.Event) time.Time {
	switch {
	case e.Series != nil && !e.Series.LastObservedTime.IsZero():
		return e.Series.LastObservedTime.Time
	case !e.LastTimestamp.IsZero():
		return e.LastTimestamp.Time
	case !e.EventTime.IsZero():
		return e.EventTime.Time
	}
	return e.FirstTimestamp.Time
}

// terminatingFor is how long ago the pod was asked to stop, and whether
// its grace period is over; zero and false while it is not stopping.
func terminatingFor(pod *corev1.Pod, now time.Time) (time.Duration, bool) {
	if pod.DeletionTimestamp == nil {
		return 0, false
	}
	end := pod.DeletionTimestamp.Time
	start := end
	if g := pod.DeletionGracePeriodSeconds; g != nil {
		start = end.Add(-time.Duration(*g) * time.Second)
	}
	return now.Sub(start), !now.Before(end)
}

// notReadyFor is how long the node has not been Ready; false while it
// is Ready or has not said.
func notReadyFor(node *corev1.Node, now time.Time) (time.Duration, bool) {
	for _, c := range node.Status.Conditions {
		if c.Type != corev1.NodeReady {
			continue
		}
		if c.Status == corev1.ConditionTrue ||
			c.LastTransitionTime.IsZero() {
			return 0, false
		}
		return now.Sub(c.LastTransitionTime.Time), true
	}
	return 0, false
}

// forceDue reports a pod stopping for after or longer, past its grace
// period, on a node that is not Ready for after or longer.
func forceDue(
	pod *corev1.Pod, node *corev1.Node, now time.Time, after time.Duration,
) bool {
	stopping, graceOver := terminatingFor(pod, now)
	if !graceOver || stopping < after || node == nil ||
		node.Name != pod.Spec.NodeName {
		return false
	}
	down, ok := notReadyFor(node, now)
	return ok && down >= after
}
