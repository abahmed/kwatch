package app

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/kubernetes/fake"
	k8stesting "k8s.io/client-go/testing"

	"github.com/abahmed/kwatch/internal/metrics"
)

var repairsOn = dutySettings{diskReplace: true, diskAfter: defaultDiskAfter,
	forceDelete: true, forceAfter: defaultForceAfter}

func repairsScene() repairScene {
	return repairScene{now: dutyNow, set: dutySet, owner: dutyUID,
		desired: 3, self: "kwatch-0", holder: "kwatch-0"}
}

// repairRig is a repairer on a fake API holding pods and objects.
func repairRig(
	settings dutySettings, pods []corev1.Pod, objects ...runtime.Object,
) (*repairer, *fake.Clientset, *healthLog) {
	client := dutyClient(pods, objects...)
	h := &healthLog{}
	return newRepairer(client, dutyNS, settings, h), client, h
}

// deleted names what was deleted, with the UID it was bound to.
func deleted(client *fake.Clientset, resource string) map[string]string {
	out := map[string]string{}
	for _, a := range actions(client, "delete", resource) {
		del := a.(k8stesting.DeleteAction)
		uid := ""
		if p := del.GetDeleteOptions().Preconditions; p != nil &&
			p.UID != nil {
			uid = string(*p.UID)
		}
		out[del.GetName()] = uid
	}
	return out
}

func repairEvents(t *testing.T, client *fake.Clientset) []corev1.Event {
	t.Helper()
	list, err := client.CoreV1().Events(dutyNS).List(context.Background(),
		metav1.ListOptions{})
	require.NoError(t, err)
	var out []corev1.Event
	for _, e := range list.Items {
		if e.InvolvedObject.Kind == "StatefulSet" {
			out = append(out, e)
		}
	}
	return out
}

func TestRepairerReplacesADiskStuckOnItsZone(t *testing.T) {
	before := metrics.DefaultRegistry().ReplicaRepairs[0].Load()
	pods := []corev1.Pod{setPod(0),
		setPod(1, unschedulable(dutyNow.Add(-11*time.Minute)))}
	rp, client, h := repairRig(repairsOn, pods, dutyClaim(1))

	rp.pass(context.Background(), repairsScene(), pods)

	assert.Equal(t, map[string]string{"data-kwatch-1": "uid-data-kwatch-1"},
		deleted(client, "persistentvolumeclaims"))
	assert.Equal(t, map[string]string{"kwatch-1": "uid-kwatch-1"},
		deleted(client, "pods"))
	events := repairEvents(t, client)
	require.Len(t, events, 1)
	assert.Equal(t, eventDiskReplaced, events[0].Reason)
	assert.Equal(t, dutyUID, events[0].InvolvedObject.UID)
	assert.Contains(t, events[0].Message,
		"Pending for 11m on a volume node affinity conflict")
	assert.Equal(t, before+1,
		metrics.DefaultRegistry().ReplicaRepairs[0].Load())
	reason, _ := h.reason(repairComponent)
	assert.Empty(t, reason)
	require.NotNil(t, rp.job, "it follows the pod made again")
}

func TestRepairerReplacesADiskHeldByMultiAttach(t *testing.T) {
	pods := []corev1.Pod{setPod(0),
		setPod(1, scheduledPending(dutyNow.Add(-11*time.Minute)))}
	attach := &corev1.Event{ObjectMeta: metav1.ObjectMeta{Name: "e1",
		Namespace: dutyNS}, Reason: "FailedAttachVolume",
		InvolvedObject: corev1.ObjectReference{Kind: "Pod",
			Name: "kwatch-1", UID: "uid-kwatch-1"},
		Message:       "Multi-Attach error for volume \"pvc-1\"",
		LastTimestamp: metav1.NewTime(dutyNow.Add(-time.Minute))}

	rp, client, _ := repairRig(repairsOn, pods, dutyClaim(1))
	rp.pass(context.Background(), repairsScene(), pods)
	assert.Empty(t, deleted(client, "pods"), "no Multi-Attach event yet")

	rp, client, _ = repairRig(repairsOn, pods, dutyClaim(1), attach)
	rp.pass(context.Background(), repairsScene(), pods)
	assert.Contains(t, deleted(client, "persistentvolumeclaims"),
		"data-kwatch-1")
}

func TestRepairerLeavesAloneWhatItMustNotTouch(t *testing.T) {
	stuck := unschedulable(dutyNow.Add(-11 * time.Minute))
	legacyClaim := setPod(1, stuck)
	legacyClaim.Spec.Volumes = []corev1.Volume{claimVolume("kwatch-data")}
	cases := map[string]struct {
		settings dutySettings
		scene    repairScene
		pod      corev1.Pod
	}{
		"waiting less than the setting": {repairsOn, repairsScene(),
			setPod(1, unschedulable(dutyNow.Add(-9*time.Minute)))},
		"the Lease holder": {repairsOn,
			withHolder(repairsScene(), "kwatch-1"), setPod(1, stuck)},
		"itself":           {repairsOn, repairsScene(), setPod(0, stuck)},
		"scaled away":      {repairsOn, repairsScene(), setPod(3, stuck)},
		"the legacy claim": {repairsOn, repairsScene(), legacyClaim},
		"replacement off": {dutySettings{forceDelete: true,
			forceAfter: defaultForceAfter}, repairsScene(),
			setPod(1, stuck)},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			pods := []corev1.Pod{c.pod}
			rp, client, _ := repairRig(c.settings, pods, dutyClaim(1),
				dutyClaim(3))
			rp.pass(context.Background(), c.scene, pods)
			assert.Empty(t, actions(client, "delete", "pods"))
			assert.Empty(t, actions(client, "delete",
				"persistentvolumeclaims"))
		})
	}
}

func TestRepairerForceDeletesOnlyWhenSwitchedOn(t *testing.T) {
	pods := []corev1.Pod{setPod(0),
		setPod(1, stopping(dutyNow.Add(-10*time.Minute), 150))}
	lost := dutyNode("node-1", "a", false, dutyNow.Add(-6*time.Minute))
	off := repairsOn
	off.forceDelete = false

	rp, client, _ := repairRig(off, pods, lost)
	rp.pass(context.Background(), repairsScene(), pods)
	assert.Empty(t, actions(client, "delete", "pods"), "off by default")

	rp, client, _ = repairRig(repairsOn, pods, lost)
	rp.pass(context.Background(), repairsScene(), pods)
	dels := actions(client, "delete", "pods")
	require.Len(t, dels, 1)
	opts := dels[0].(k8stesting.DeleteAction).GetDeleteOptions()
	require.NotNil(t, opts.GracePeriodSeconds)
	assert.Zero(t, *opts.GracePeriodSeconds)
	assert.Equal(t, "uid-kwatch-1", string(*opts.Preconditions.UID))
	events := repairEvents(t, client)
	require.Len(t, events, 1)
	assert.Equal(t, eventPodForceDeleted, events[0].Reason)
	assert.Contains(t, events[0].Message, "on node node-1, not Ready for 6m")
	assert.Nil(t, rp.job)
}

func TestRepairerReportsARefusalAndWaitsItsCooldown(t *testing.T) {
	pods := []corev1.Pod{setPod(0),
		setPod(1, unschedulable(dutyNow.Add(-11*time.Minute)))}
	rp, client, h := repairRig(repairsOn, pods, dutyClaim(1))
	refuse(client, "delete", "persistentvolumeclaims")

	rp.pass(context.Background(), repairsScene(), pods)
	reason, _ := h.reason(repairComponent)
	assert.Equal(t, reasonRepairForbidden, reason)
	assert.True(t, rp.refusedLogged)
	assert.Empty(t, deleted(client, "pods"), "the pod stays with its claim")

	tries := len(actions(client, "delete", "persistentvolumeclaims"))
	rp.pass(context.Background(), withNow(repairsScene(),
		dutyNow.Add(time.Minute)), pods)
	assert.Len(t, actions(client, "delete", "persistentvolumeclaims"),
		tries, "no second try inside the cooldown")
}

func TestRepairerMakesOneRepairAtATime(t *testing.T) {
	stuck := unschedulable(dutyNow.Add(-11 * time.Minute))
	pods := []corev1.Pod{setPod(0), setPod(1, stuck), setPod(2, stuck)}
	rp, client, _ := repairRig(repairsOn, pods, dutyClaim(1), dutyClaim(2))

	rp.pass(context.Background(), repairsScene(), pods)
	rp.pass(context.Background(), repairsScene(), pods)
	assert.Len(t, deleted(client, "persistentvolumeclaims"), 1,
		"the second waits for the first to finish")
}

func TestDiskJobSteps(t *testing.T) {
	job := &diskJob{claimUID: "old", until: dutyNow.Add(time.Minute),
		deleted: map[types.UID]bool{"uid-kwatch-1": true}}
	made := setPod(1)
	made.UID = "uid-new"
	going := setPod(1, stopping(dutyNow, 30))
	going.UID = "uid-new"
	cases := map[string]struct {
		claim string
		pod   *corev1.Pod
		now   time.Time
		want  diskStep
	}{
		"old claim gone":      {"", &made, dutyNow, diskDone},
		"claim made again":    {"new", &made, dutyNow, diskDone},
		"pod not made yet":    {"old", nil, dutyNow, diskWait},
		"the pod it deleted":  {"old", new(setPod(1)), dutyNow, diskWait},
		"a pod made too soon": {"old", &made, dutyNow, diskDeletePod},
		"that pod going":      {"old", &going, dutyNow, diskWait},
		"out of time": {"old", &made, dutyNow.Add(2 * time.Minute),
			diskGiveUp},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			assert.Equal(t, c.want, nextDiskStep(job, types.UID(c.claim),
				c.pod, c.now))
		})
	}
	job.retries = diskRetries
	assert.Equal(t, diskGiveUp, nextDiskStep(job, "old", &made, dutyNow),
		"bounded retries")
}

// The StatefulSet makes the pod again while the old claim is still
// going away: that pod would wait on it, so it is deleted again, and
// the job ends once the claim is gone.
func TestDiskJobDeletesAPodMadeTooSoon(t *testing.T) {
	ctx := context.Background()
	pods := []corev1.Pod{setPod(0),
		setPod(1, unschedulable(dutyNow.Add(-11*time.Minute)))}
	rp, client, _ := repairRig(repairsOn, pods, dutyClaim(1))
	rp.pass(ctx, repairsScene(), pods)
	require.NotNil(t, rp.job)

	going := dutyClaim(1)
	_, err := client.CoreV1().PersistentVolumeClaims(dutyNS).Create(ctx,
		going, metav1.CreateOptions{})
	require.NoError(t, err)
	made := setPod(1)
	made.UID = "uid-made"
	_, err = client.CoreV1().Pods(dutyNS).Create(ctx, &made,
		metav1.CreateOptions{})
	require.NoError(t, err)

	rp.stepDisk(ctx, repairsScene())
	assert.Equal(t, "uid-made", deleted(client, "pods")["kwatch-1"])
	assert.Equal(t, 1, rp.job.retries)

	require.NoError(t, client.CoreV1().PersistentVolumeClaims(dutyNS).
		Delete(ctx, going.Name, metav1.DeleteOptions{}))
	rp.stepDisk(ctx, repairsScene())
	assert.Nil(t, rp.job, "done once the old claim is gone")
}
