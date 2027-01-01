package app

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/kubernetes/fake"
	clienttesting "k8s.io/client-go/testing"
)

// peerClock is a settable clock for the peer cache.
type peerClock struct{ at time.Time }

func (c *peerClock) now() time.Time { return c.at }

// kwatchPod is a pod of the installation "kwatch" owned by kind/owner.
func kwatchPod(name, kind, owner string, labels map[string]string) *corev1.Pod {
	yes := true
	pod := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{
		Name: name, Namespace: "kwatch",
		Labels: map[string]string{instanceLabel: "kwatch"},
	}}
	for k, v := range labels {
		pod.Labels[k] = v
	}
	if kind != "" {
		pod.OwnerReferences = []metav1.OwnerReference{{Kind: kind,
			Name: owner, UID: types.UID("uid-" + owner), Controller: &yes}}
	}
	return pod
}

func kwatchSet(replicas int32, update string) *appsv1.StatefulSet {
	return &appsv1.StatefulSet{
		ObjectMeta: metav1.ObjectMeta{Name: "kwatch", Namespace: "kwatch"},
		Spec:       appsv1.StatefulSetSpec{Replicas: &replicas},
		Status:     appsv1.StatefulSetStatus{UpdateRevision: update},
	}
}

func clearReplicaEnv(t *testing.T) {
	t.Helper()
	t.Setenv("POD_NAMESPACE", "kwatch")
	for _, name := range []string{"KWATCH_STANDBY", "KWATCH_STANDBYS",
		podIndexEnv, podRevisionEnv} {
		t.Setenv(name, "")
		require.NoError(t, os.Unsetenv(name))
	}
}

func TestTopologyReadsTheOwnerOfThePod(t *testing.T) {
	cases := map[string]struct {
		pod  *corev1.Pod
		want replicaTopology
	}{
		"a StatefulSet pod": {
			pod: kwatchPod("kwatch-2", "StatefulSet", "kwatch",
				map[string]string{revisionLabel: "kwatch-abc"}),
			want: replicaTopology{set: "kwatch", setUID: "uid-kwatch",
				ordinal: 2, revision: "kwatch-abc"}},
		"its index label": {
			pod: kwatchPod("kwatch-x", "StatefulSet", "kwatch",
				map[string]string{podIndexLabel: "3"}),
			want: replicaTopology{set: "kwatch", setUID: "uid-kwatch",
				ordinal: 3}},
		"a legacy Deployment pod": {
			pod: kwatchPod("kwatch-5d8f9-abcde", "ReplicaSet",
				"kwatch-5d8f9", map[string]string{templateLabel: "5d8f9"}),
			want: replicaTopology{deployment: "kwatch", ordinal: -1}},
		"a bare pod": {pod: kwatchPod("kwatch", "", "", nil),
			want: replicaTopology{ordinal: -1}},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			clearReplicaEnv(t)
			t.Setenv("POD_NAME", tc.pod.Name)
			client := fake.NewClientset(tc.pod)

			got := resolveTopology(context.Background(), client)
			tc.want.namespace, tc.want.pod = "kwatch", tc.pod.Name
			tc.want.instance = "kwatch"
			assert.Equal(t, tc.want, got)
		})
	}
}

func TestTopologyWithoutThePodReadsItsName(t *testing.T) {
	clearReplicaEnv(t)
	t.Setenv("POD_NAME", "kwatch-1")
	got := resolveTopology(context.Background(), fake.NewClientset())
	assert.Equal(t, "", got.set, "a v2.0 pod sets no index")
	assert.Equal(t, -1, got.ordinal)

	t.Setenv(podIndexEnv, "")
	t.Setenv(podRevisionEnv, "")
	got = resolveTopology(context.Background(), fake.NewClientset())
	assert.Equal(t, "", got.set, "the legacy seat has empty variables")

	t.Setenv(podRevisionEnv, "kwatch-abc")
	got = resolveTopology(context.Background(), fake.NewClientset())
	assert.Equal(t, "kwatch", got.set, "before 1.28 the name says it")
	assert.Equal(t, 1, got.ordinal)
	assert.Equal(t, ownWorkload{kind: "statefulset", name: "kwatch"},
		got.ownWorkload())

	clearReplicaEnv(t)
	t.Setenv("POD_NAME", "kwatch-5569b48575-bmfbl")
	got = resolveTopology(context.Background(), fake.NewClientset())
	assert.Equal(t, ownWorkload{kind: "deployment", name: "kwatch"},
		got.ownWorkload())
}

func TestDeploymentOfPod(t *testing.T) {
	for pod, want := range map[string]string{
		"kwatch-5569b48575-bmfbl":   "kwatch",
		"my-watch-7d4f9c6b8d-x2k9p": "my-watch",
		"watcher-0":                 "",
		"":                          "",
		"kwatch-Upper-case":         "",
	} {
		assert.Equal(t, want, deploymentOfPod(pod), pod)
	}
}

func TestFirstPod(t *testing.T) {
	cases := map[string]struct {
		flag  string
		topo  replicaTopology
		first bool
	}{
		"ordinal 0": {topo: replicaTopology{set: "kwatch"}, first: true},
		"ordinal 1": {topo: replicaTopology{set: "kwatch", ordinal: 1}},
		"a Deployment pod": {
			topo: replicaTopology{deployment: "kwatch"}, first: true},
		"v2 primary": {flag: "false",
			topo:  replicaTopology{set: "kwatch", ordinal: 1},
			first: true},
		"v2 standby ordinal 0": {flag: "true",
			topo: replicaTopology{set: "kwatch-standby"}},
		"v2 standby Deployment": {flag: "true",
			topo: replicaTopology{deployment: "kwatch"}},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			t.Setenv("KWATCH_STANDBY", tc.flag)
			assert.Equal(t, tc.first, tc.topo.first())
		})
	}
}

func statefulTopology(ordinal int) replicaTopology {
	return replicaTopology{namespace: "kwatch", pod: "kwatch-0",
		set: "kwatch", setUID: "uid-kwatch", ordinal: ordinal,
		instance: "kwatch", revision: "kwatch-old"}
}

func TestExpectedReadsTheStatefulSetEvery30Seconds(t *testing.T) {
	clearReplicaEnv(t)
	client := fake.NewClientset(kwatchSet(3, "kwatch-new"))
	clock := &peerClock{at: time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)}
	peers := newReplicaPeers(client, clock.now, statefulTopology(0))
	ctx := context.Background()

	assert.Equal(t, 2, peers.expected(ctx))
	assert.Equal(t, "kwatch-new", peers.updateRevision(ctx))
	assert.True(t, peers.outdated(ctx))
	assert.Equal(t, "uid-kwatch", string(peers.ownerUID()))

	_, err := client.AppsV1().StatefulSets("kwatch").Update(ctx,
		kwatchSet(1, "kwatch-old"), metav1.UpdateOptions{})
	require.NoError(t, err)
	clock.at = clock.at.Add(peerCacheFor - time.Second)
	assert.Equal(t, 2, peers.expected(ctx), "still cached")
	clock.at = clock.at.Add(time.Second)
	assert.Zero(t, peers.expected(ctx), "read again")
	assert.False(t, peers.outdated(ctx))

	require.NoError(t, client.AppsV1().StatefulSets("kwatch").Delete(ctx,
		"kwatch", metav1.DeleteOptions{}))
	assert.Zero(t, peers.expected(ctx), "cached until refresh")
	peers.refresh()
	assert.Zero(t, peers.expected(ctx), "nobody seen")
}

func forbidStatefulSets(client *fake.Clientset) {
	client.PrependReactor("get", "statefulsets",
		func(clienttesting.Action) (bool, runtime.Object, error) {
			return true, nil, apierrors.NewForbidden(schema.GroupResource{
				Group: "apps", Resource: "statefulsets"}, "kwatch",
				errors.New("no"))
		})
}

func TestExpectedFallsBackToTheLegacyCountThenFollowersSeen(t *testing.T) {
	clearReplicaEnv(t)
	client := fake.NewClientset(kwatchSet(3, ""))
	forbidStatefulSets(client)
	clock := &peerClock{at: time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)}
	ctx := context.Background()

	t.Setenv("KWATCH_STANDBYS", "1")
	assert.Equal(t, 1, newReplicaPeers(client, clock.now,
		statefulTopology(0)).expected(ctx))

	clearReplicaEnv(t)
	peers := newReplicaPeers(client, clock.now, statefulTopology(0))
	assert.Zero(t, peers.expected(ctx))
	peers.seeFollowers(2)
	peers.seeFollowers(1)
	assert.Equal(t, 2, peers.expected(ctx), "the most seen at once")
	clock.at = clock.at.Add(followersSeenFor + time.Second)
	assert.Zero(t, peers.expected(ctx), "none seen for too long")
	peers.seeFollowers(1)
	assert.Equal(t, 1, peers.expected(ctx))
}

// A v2 primary or standby counts with KWATCH_STANDBYS: its StatefulSet
// (kwatch-standby) does not count the primary.
func TestExpectedOfAV2PodIgnoresItsStatefulSet(t *testing.T) {
	clearReplicaEnv(t)
	t.Setenv("KWATCH_STANDBY", "true")
	t.Setenv("KWATCH_STANDBYS", "1")
	client := fake.NewClientset(kwatchSet(1, ""))
	topo := statefulTopology(0)
	topo.flagged = true
	peers := newReplicaPeers(client, time.Now, topo)

	assert.Equal(t, 1, peers.expected(context.Background()))
	assert.False(t, peers.outdated(context.Background()))
}

func TestOtherReplicaPodsAndAlone(t *testing.T) {
	clearReplicaEnv(t)
	self := kwatchPod("kwatch-0", "StatefulSet", "kwatch", nil)
	done := kwatchPod("kwatch-old", "ReplicaSet", "kwatch-5d8f", nil)
	done.Status.Phase = corev1.PodSucceeded
	other := kwatchPod("other-0", "StatefulSet", "other", nil)
	other.Labels[instanceLabel] = "other"
	client := fake.NewClientset(kwatchSet(1, ""), self, done, other)
	peers := newReplicaPeers(client, time.Now, statefulTopology(0))
	ctx := context.Background()

	pods, err := peers.otherReplicaPods(ctx)
	require.NoError(t, err)
	assert.Empty(t, pods)
	assert.True(t, peers.alone(ctx))

	legacy := kwatchPod("kwatch-5d8f-abcde", "ReplicaSet", "kwatch-5d8f",
		nil)
	_, err = client.CoreV1().Pods("kwatch").Create(ctx, legacy,
		metav1.CreateOptions{})
	require.NoError(t, err)
	pods, err = peers.otherReplicaPods(ctx)
	require.NoError(t, err)
	require.Len(t, pods, 1)
	assert.False(t, peers.topo.setPod(&pods[0]))
	assert.True(t, peers.topo.setPod(self))
	assert.False(t, peers.alone(ctx), "another kwatch pod runs")

	unknown := statefulTopology(0)
	unknown.instance = ""
	assert.False(t, newReplicaPeers(client, time.Now, unknown).alone(ctx),
		"unknown is not alone")
}

func TestNilPeersKnowNothing(t *testing.T) {
	var peers *replicaPeers
	ctx := context.Background()
	assert.Zero(t, peers.expected(ctx))
	assert.Empty(t, peers.updateRevision(ctx))
	assert.False(t, peers.outdated(ctx))
	assert.False(t, peers.alone(ctx))
	assert.Empty(t, peers.ownerUID())
	peers.refresh()
	peers.seeFollowers(1)
	_, err := peers.otherReplicaPods(ctx)
	assert.Error(t, err)
}
