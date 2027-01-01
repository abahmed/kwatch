package app

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes/fake"
)

func TestDutySettingsDefaultsAndOverrides(t *testing.T) {
	for _, name := range []string{roleLabelEnv, diskReplaceEnv,
		diskReplaceAfterEnv, forceDeleteEnv, forceDeleteAfterEnv} {
		t.Setenv(name, "")
	}
	assert.Equal(t, dutySettings{roleLabel: true, diskReplace: true,
		diskAfter: 10 * time.Minute, forceAfter: 5 * time.Minute},
		dutySettingsFromEnv())

	t.Setenv(roleLabelEnv, "false")
	t.Setenv(diskReplaceEnv, "false")
	t.Setenv(forceDeleteEnv, "true")
	t.Setenv(diskReplaceAfterEnv, "20m")
	t.Setenv(forceDeleteAfterEnv, "10s")
	got := dutySettingsFromEnv()
	assert.Equal(t, dutySettings{forceDelete: true,
		diskAfter: 20 * time.Minute, forceAfter: minRepairAfter}, got,
		"a setting below the floor is raised to it")
	assert.True(t, got.repairs())

	t.Setenv(roleLabelEnv, "maybe")
	t.Setenv(diskReplaceAfterEnv, "soon")
	t.Setenv(forceDeleteAfterEnv, "-1m")
	t.Setenv(forceDeleteEnv, "false")
	got = dutySettingsFromEnv()
	assert.True(t, got.roleLabel, "unreadable keeps the default")
	assert.Equal(t, defaultDiskAfter, got.diskAfter)
	assert.Equal(t, defaultForceAfter, got.forceAfter)
	assert.False(t, got.repairs())
}

func TestReportDutyNeverFailsReadiness(t *testing.T) {
	h := &healthLog{}
	reportDuty(h, "c", "some_reason")
	reason, _ := h.reason("c")
	assert.Equal(t, "some_reason", reason)
	reportDuty(h, "c", "")
	reason, _ = h.reason("c")
	assert.Empty(t, reason)
	reportDuty(nil, "c", "x")
}

// A new duty ends the one before and waits for it: the follower's
// standby label never lands after the leader's.
func TestReplicaDutiesRunOneAtATime(t *testing.T) {
	var d replicaDuties
	first := make(chan struct{})
	ended := make(chan struct{})
	d.start(context.Background(), "first", func(ctx context.Context) {
		close(first)
		<-ctx.Done()
		close(ended)
	})
	<-first
	ran := make(chan struct{})
	d.start(context.Background(), "second", func(ctx context.Context) {
		select {
		case <-ended:
		default:
			t.Error("the second duty started before the first ended")
		}
		close(ran)
		<-ctx.Done()
	})
	<-ran
	d.halt()
	d.halt()
}

func TestReplicaDutiesEndWithTheirContext(t *testing.T) {
	var d replicaDuties
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	d.start(ctx, "duty", func(ctx context.Context) {
		<-ctx.Done()
		close(done)
	})
	cancel()
	<-done
	d.halt()
}

func dutyTopology() replicaTopology {
	return replicaTopology{namespace: dutyNS, pod: "kwatch-0",
		set: dutySet, setUID: dutyUID, ordinal: 0, instance: dutySet}
}

func dutyStatefulSet(replicas int32) *appsv1.StatefulSet {
	return &appsv1.StatefulSet{ObjectMeta: metav1.ObjectMeta{
		Name: dutySet, Namespace: dutyNS, UID: dutyUID},
		Spec: appsv1.StatefulSetSpec{Replicas: &replicas}}
}

func TestDutiesApplyOnlyToAKnownStatefulSetPod(t *testing.T) {
	assert.True(t, dutiesApply(dutyTopology()))
	for name, mod := range map[string]func(*replicaTopology){
		"legacy Deployment": func(t *replicaTopology) {
			t.set, t.deployment = "", "kwatch"
		},
		"v2 standby":    func(t *replicaTopology) { t.flagged = true },
		"owner unknown": func(t *replicaTopology) { t.setUID = "" },
		"outside a pod": func(t *replicaTopology) { t.pod = "" },
		"no installation label": func(t *replicaTopology) {
			t.instance = ""
		},
	} {
		topo := dutyTopology()
		mod(&topo)
		assert.False(t, dutiesApply(topo), name)
	}
}

// dutyRig is a leader duty on a fake API whose passes the test paces.
type dutyRig struct {
	duty   *leaderDuty
	client *fake.Clientset
	health *healthLog
	passed chan struct{}
	ticks  chan time.Time
	holder atomic.Value
	ready  atomic.Bool
}

func newDutyRig(pods []corev1.Pod, settings dutySettings) *dutyRig {
	client := dutyClient(pods, dutyStatefulSet(3), dutyClaim(1),
		dutyClaim(2), dutyNode("node-0", "a", true, dutyNow),
		dutyNode("node-1", "a", true, dutyNow))
	rig := &dutyRig{client: client, health: &healthLog{},
		passed: make(chan struct{}, 8), ticks: make(chan time.Time)}
	rig.holder.Store("kwatch-0")
	r := &replicas{topo: dutyTopology(), now: func() time.Time {
		return dutyNow
	}, peers: newReplicaPeers(client, func() time.Time {
		return dutyNow
	}, dutyTopology())}
	settings.roleLabel = true
	rig.duty = r.newLeaderDuty(&serverDeps{}, settings)
	rig.duty.health = rig.health
	rig.duty.roles.health = rig.health
	rig.duty.repairs.health = rig.health
	rig.duty.ready = rig.ready.Load
	rig.duty.holder = func() string { return rig.holder.Load().(string) }
	rig.duty.after = func(time.Duration) <-chan time.Time {
		rig.passed <- struct{}{}
		return rig.ticks
	}
	return rig
}

func (rig *dutyRig) pod(t *testing.T, name string) *corev1.Pod {
	t.Helper()
	pod, err := rig.client.CoreV1().Pods(dutyNS).Get(context.Background(),
		name, metav1.GetOptions{})
	require.NoError(t, err)
	return pod
}

func TestLeaderDutyLabelsPlacesAndRepairsWhileLeading(t *testing.T) {
	pods := []corev1.Pod{setPod(0), setPod(1),
		setPod(2, unschedulable(dutyNow.Add(-11*time.Minute)))}
	rig := newDutyRig(pods, repairsOn)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		rig.duty.run(ctx)
	}()

	<-rig.passed
	assert.Equal(t, roleLeader, rig.pod(t, "kwatch-0").Labels[roleLabelKey])
	assert.Equal(t, roleStandby, rig.pod(t, "kwatch-1").Labels[roleLabelKey])
	where := rig.duty.where.Load()
	require.NotNil(t, where)
	assert.Equal(t, 3, where.desired)
	assert.Contains(t, where.warning,
		"All 2 scheduled replicas run in zone a")
	assert.Empty(t, actions(rig.client, "delete", "pods"),
		"no repair before the session is ready")

	rig.ready.Store(true)
	rig.holder.Store("kwatch-1")
	patches := len(actions(rig.client, "patch", "pods"))
	labels := rig.pod(t, "kwatch-1")
	labels.Labels[roleLabelKey] = roleLeader
	_, err := rig.client.CoreV1().Pods(dutyNS).Update(ctx, labels,
		metav1.UpdateOptions{})
	require.NoError(t, err)
	rig.ticks <- dutyNow
	<-rig.passed
	assert.Empty(t, actions(rig.client, "delete", "pods"),
		"no repair while another pod holds the Lease")
	assert.Len(t, actions(rig.client, "patch", "pods"), patches,
		"no labels written against the new leader's")

	rig.holder.Store("kwatch-0")
	rig.ticks <- dutyNow
	<-rig.passed
	assert.Contains(t, deleted(rig.client, "pods"), "kwatch-2")
	assert.Equal(t, int64(3), rig.duty.passes.Load())

	cancel()
	<-done
	assert.Nil(t, rig.duty.where.Load(), "a follower shows no placement")
	assert.ElementsMatch(t, []string{roleComponent, repairComponent},
		rig.health.cleared)
}

func TestLeaderDutyWithEverythingOffOnlyPlaces(t *testing.T) {
	pods := []corev1.Pod{setPod(0),
		setPod(1, unschedulable(dutyNow.Add(-11*time.Minute)))}
	client := dutyClient(pods, dutyStatefulSet(2), dutyClaim(1))
	r := &replicas{topo: dutyTopology(), now: func() time.Time {
		return dutyNow
	}, peers: newReplicaPeers(client, func() time.Time {
		return dutyNow
	}, dutyTopology()), watch: &leaseWatch{identity: "kwatch-0"}}
	duty := r.newLeaderDuty(&serverDeps{}, dutySettings{})
	assert.Nil(t, duty.roles)
	assert.Nil(t, duty.repairs)
	duty.pass(context.Background())
	assert.Empty(t, actions(client, "patch", "pods"))
	assert.Empty(t, actions(client, "delete", "pods"))
	assert.NotNil(t, r.duties.placement())
}

// The duties start and stop with the session on the pod's replicas.
func TestLeadDutiesStartAndHalt(t *testing.T) {
	client := dutyClient([]corev1.Pod{setPod(0)}, dutyStatefulSet(1))
	r := &replicas{topo: dutyTopology(), now: func() time.Time {
		return dutyNow
	}, peers: newReplicaPeers(client, func() time.Time {
		return dutyNow
	}, dutyTopology()), watch: &leaseWatch{identity: "kwatch-0"}}
	r.watch.view.holder = "kwatch-0"
	r.leadDuties(context.Background(), &serverDeps{})
	require.Eventually(t, func() bool { return r.duties.passes.Load() > 0 },
		10*time.Second, time.Millisecond)
	r.haltDuties()
	assert.Nil(t, r.duties.placement())
	assert.Equal(t, roleLeader, mustPod(t, client, "kwatch-0").
		Labels[roleLabelKey])

	var none *replicas
	none.leadDuties(context.Background(), &serverDeps{})
	none.followDuties(context.Background(), &serverDeps{})
	none.haltDuties()
	legacy := &replicas{topo: replicaTopology{deployment: "kwatch"},
		peers: r.peers}
	legacy.leadDuties(context.Background(), &serverDeps{})
	assert.Zero(t, legacy.duties.passes.Load(), "off on a legacy layout")
}

func TestFollowDutiesStandDownAFormerLeader(t *testing.T) {
	client := dutyClient([]corev1.Pod{setPod(0, labeled(roleLeader))})
	r := &replicas{topo: dutyTopology(),
		peers: newReplicaPeers(client, func() time.Time {
			return dutyNow
		}, dutyTopology())}
	r.followDuties(context.Background(), &serverDeps{})
	require.Eventually(t, func() bool {
		return mustPod(t, client, "kwatch-0").Labels[roleLabelKey] ==
			roleStandby
	}, 10*time.Second, time.Millisecond)
	r.haltDuties()

	t.Setenv(roleLabelEnv, "false")
	client = dutyClient([]corev1.Pod{setPod(0, labeled(roleLeader))})
	r.peers = newReplicaPeers(client, func() time.Time { return dutyNow },
		dutyTopology())
	r.followDuties(context.Background(), &serverDeps{})
	r.haltDuties()
	assert.Empty(t, client.Actions(), "switched off")
}

func mustPod(t *testing.T, client *fake.Clientset, name string) *corev1.Pod {
	t.Helper()
	pod, err := client.CoreV1().Pods(dutyNS).Get(context.Background(),
		name, metav1.GetOptions{})
	require.NoError(t, err)
	return pod
}

func TestReplicaPermissionChecksOnlyForAStatefulSetPod(t *testing.T) {
	t.Setenv("POD_IP", "10.0.0.1")
	t.Setenv("POD_NAME", "kw-1")
	t.Setenv(podIndexEnv, "1")
	t.Setenv("KWATCH_STANDBY", "")
	t.Setenv(diskReplaceEnv, "")
	t.Setenv(forceDeleteEnv, "")
	checks := replicaPermissionChecks()
	require.NotEmpty(t, checks)
	assert.Equal(t, "kw", checks[0].Name)

	t.Setenv(diskReplaceEnv, "false")
	assert.Less(t, len(replicaPermissionChecks()), len(checks),
		"no delete checks with both repairs off")

	t.Setenv("KWATCH_STANDBY", "false")
	assert.Empty(t, replicaPermissionChecks(), "a v2 manifest")
	t.Setenv("KWATCH_STANDBY", "")
	t.Setenv("POD_IP", "")
	assert.Empty(t, replicaPermissionChecks(), "not in replica mode")
}

func TestLeaseHolderIsWhatTheLeaseSays(t *testing.T) {
	r := &replicas{}
	assert.Empty(t, r.leaseHolder(), "no Lease read yet")
	r.watch = &leaseWatch{identity: "kwatch-0"}
	r.watch.view.holder = "kwatch-1"
	assert.Equal(t, "kwatch-1", r.leaseHolder())
}

func TestEnvSwitchReadsTheUsualWords(t *testing.T) {
	const name = "KWATCH_REPLICA_FORCE_DELETE"
	for text, want := range map[string]bool{
		"": false, "yes": true, "On": true, "1": true, "off": false,
		"no": false, "maybe": false,
	} {
		t.Setenv(name, text)
		if got := envSwitch(name, false); got != want {
			t.Errorf("%s=%q: got %v, want %v", name, text, got, want)
		}
	}
	t.Setenv(name, "maybe")
	if !envSwitch(name, true) {
		t.Error("a typo did not keep the default")
	}
}
