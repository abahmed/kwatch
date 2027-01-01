package app

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
)

func TestOrdinalOfReadsOnlyPlainOrdinals(t *testing.T) {
	cases := map[string]int{"kwatch-0": 0, "kwatch-12": 12}
	for name, want := range cases {
		n, ok := ordinalOf("kwatch", name)
		assert.True(t, ok, name)
		assert.Equal(t, want, n, name)
	}
	for _, name := range []string{"kwatch", "kwatch-", "kwatch-01",
		"kwatch--1", "kwatch-1a", "kwatch-standby-0", "other-1",
		"kwatch-5d8f9c7b6-x2x4q"} {
		_, ok := ordinalOf("kwatch", name)
		assert.False(t, ok, name)
	}
}

func TestRepairGuardsHoldForEveryRepair(t *testing.T) {
	scene := repairScene{now: dutyNow, set: dutySet, owner: dutyUID,
		desired: 3, self: "kwatch-0", holder: "kwatch-0",
		last: map[int]time.Time{2: dutyNow.Add(-time.Minute)}}
	foreign := setPod(1)
	foreign.OwnerReferences[0].UID = "other"
	legacy := setPod(1)
	legacy.OwnerReferences = nil
	cases := map[string]struct {
		scene repairScene
		pod   corev1.Pod
		ok    bool
	}{
		"a standby":        {scene, setPod(1), true},
		"itself":           {scene, setPod(0), false},
		"in its cooldown":  {scene, setPod(2), false},
		"scaled away":      {scene, setPod(3), false},
		"another set":      {scene, foreign, false},
		"a legacy pod":     {scene, legacy, false},
		"the Lease holder": {withHolder(scene, "kwatch-1"), setPod(1), false},
		"nobody holds":     {withHolder(scene, ""), setPod(1), false},
		"no set known":     {repairScene{desired: 3}, setPod(1), false},
		"cooldown is over": {withNow(scene, dutyNow.Add(repairCooldown)),
			setPod(2), true},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			_, ok := c.scene.eligible(&c.pod)
			assert.Equal(t, c.ok, ok)
		})
	}
}

func withHolder(s repairScene, holder string) repairScene {
	s.holder = holder
	return s
}

func withNow(s repairScene, now time.Time) repairScene {
	s.now = now
	return s
}

func TestPodClaimIsOnlyTheOrdinalsOwnClaim(t *testing.T) {
	claim, ok := podClaim(new(setPod(1)), dutySet, 1)
	assert.True(t, ok)
	assert.Equal(t, "data-kwatch-1", claim)

	for name, volumes := range map[string][]corev1.Volume{
		"the legacy claim":    {claimVolume("kwatch-data")},
		"another ordinal":     {claimVolume("data-kwatch-2")},
		"an existing claim":   {claimVolume("my-claim")},
		"one claim too many":  {claimVolume("data-kwatch-1"), claimVolume("x")},
		"no claim (emptyDir)": {{Name: "data"}},
		"no volumes":          nil,
	} {
		pod := setPod(1)
		pod.Spec.Volumes = volumes
		_, ok := podClaim(&pod, dutySet, 1)
		assert.False(t, ok, name)
	}
}

func TestDiskStuckOnlyForADiskThatHoldsThePod(t *testing.T) {
	after := 10 * time.Minute
	long, short := dutyNow.Add(-11*time.Minute), dutyNow.Add(-9*time.Minute)
	other := setPod(1, unschedulable(long))
	other.Status.Conditions[0].Message = "0/3 nodes are available: " +
		"3 Insufficient cpu."
	// What the scheduler says of a disk local to a cordoned node.
	cordoned := setPod(1, unschedulable(long))
	cordoned.Status.Conditions[0].Message = "0/4 nodes are available: " +
		"1 node(s) were unschedulable."
	cases := map[string]struct {
		pod   corev1.Pod
		multi bool
		want  string
	}{
		"volume node affinity conflict": {setPod(1, unschedulable(long)),
			false, "Pending for 11m on a volume node affinity conflict"},
		"not for long enough": {setPod(1, unschedulable(short)),
			false, ""},
		"unschedulable for another reason": {other, false, ""},
		"a local disk on a cordoned node":  {cordoned, false, ""},
		"Multi-Attach": {setPod(1, scheduledPending(long)), true,
			"Pending for 11m on a Multi-Attach error"},
		"scheduled without Multi-Attach": {
			setPod(1, scheduledPending(long)), false, ""},
		"running": {setPod(1), true, ""},
		"stopping": {setPod(1, unschedulable(long),
			stopping(long, 0)), false, ""},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			assert.Equal(t, c.want, diskStuck(&c.pod, dutyNow, after, c.multi))
		})
	}
}

func TestMultiAttachedReadsOnlyRecentEventsOfThisPod(t *testing.T) {
	pod := setPod(1)
	event := func(uid string, reason, message string,
		at time.Time) corev1.Event {
		return corev1.Event{InvolvedObject: corev1.ObjectReference{
			UID: types.UID(uid)}, Reason: reason, Message: message,
			LastTimestamp: metav1.NewTime(at)}
	}
	recent := dutyNow.Add(-time.Minute)
	multi := "Multi-Attach error for volume \"pvc-1\" Volume is " +
		"already exclusively attached to one node"
	assert.True(t, multiAttached(&pod, []corev1.Event{
		event("uid-kwatch-1", "FailedAttachVolume", multi, recent)}, dutyNow))
	for name, e := range map[string]corev1.Event{
		"another pod": event("uid-old", "FailedAttachVolume", multi, recent),
		"another reason": event("uid-kwatch-1", "FailedMount", multi,
			recent),
		"another error": event("uid-kwatch-1", "FailedAttachVolume",
			"timed out", recent),
		"too old": event("uid-kwatch-1", "FailedAttachVolume", multi,
			dutyNow.Add(-multiAttachWindow-time.Minute)),
	} {
		assert.False(t, multiAttached(&pod, []corev1.Event{e}, dutyNow),
			name)
	}
}

func TestForceDueNeedsAStuckStopOnALostNode(t *testing.T) {
	after := 5 * time.Minute
	asked := dutyNow.Add(-10 * time.Minute)
	lost := dutyNode("node-1", "a", false, dutyNow.Add(-6*time.Minute))
	cases := map[string]struct {
		pod  corev1.Pod
		node *corev1.Node
		want bool
	}{
		"stuck on a lost node": {setPod(1, stopping(asked, 150)), lost, true},
		"still in its grace period": {setPod(1, stopping(
			dutyNow.Add(-6*time.Minute), 600)), lost, false},
		"asked moments ago": {setPod(1, stopping(
			dutyNow.Add(-time.Minute), 0)), lost, false},
		"node Ready": {setPod(1, stopping(asked, 150)),
			dutyNode("node-1", "a", true, asked), false},
		"node lost moments ago": {setPod(1, stopping(asked, 150)),
			dutyNode("node-1", "a", false, dutyNow.Add(-time.Minute)),
			false},
		"another node": {setPod(1, stopping(asked, 150)),
			dutyNode("node-2", "a", false, asked), false},
		"not stopping": {setPod(1), lost, false},
		"no node":      {setPod(1, stopping(asked, 150)), nil, false},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			assert.Equal(t, c.want, forceDue(&c.pod, c.node, dutyNow, after))
		})
	}
}

func TestEventSeenReadsWhicheverTimeTheEventHas(t *testing.T) {
	at := metav1.NewTime(dutyNow)
	micro := metav1.NewMicroTime(dutyNow)
	for name, e := range map[string]corev1.Event{
		"a series": {Series: &corev1.EventSeries{LastObservedTime: micro},
			LastTimestamp: metav1.NewTime(dutyNow.Add(-time.Hour))},
		"a last time":   {LastTimestamp: at},
		"an event time": {EventTime: micro},
		"a first time":  {FirstTimestamp: at},
	} {
		assert.True(t, eventSeen(&e).Equal(dutyNow), name)
	}
}
