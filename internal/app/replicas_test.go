package app

import (
	"context"
	"net"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	appsv1 "k8s.io/api/apps/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes/fake"

	"github.com/abahmed/kwatch/internal/clock"
	"github.com/abahmed/kwatch/internal/config"
	"github.com/abahmed/kwatch/internal/dashboard"
	"github.com/abahmed/kwatch/internal/kubeclient"
	"github.com/abahmed/kwatch/internal/storage"
)

// replicaPod is one kwatch pod of a test: its part, its Lease client.
type replicaPod struct {
	*replicas
	deps *serverDeps
	name string
}

// testSet is the StatefulSet the replica pods of a test belong to.
const testSet = "kwatch"

// withReplicas makes the test's StatefulSet want n replicas.
func withReplicas(t *testing.T, client *fake.Clientset, n int32) {
	t.Helper()
	sets := client.AppsV1().StatefulSets(kubeclient.GetNamespace())
	set := &appsv1.StatefulSet{
		ObjectMeta: metav1.ObjectMeta{Name: testSet, UID: "set-uid"},
		Spec:       appsv1.StatefulSetSpec{Replicas: &n},
		Status:     appsv1.StatefulSetStatus{UpdateRevision: "kwatch-2"},
	}
	_, err := sets.Update(context.Background(), set, metav1.UpdateOptions{})
	if err != nil {
		_, err = sets.Create(context.Background(), set,
			metav1.CreateOptions{})
	}
	require.NoError(t, err)
}

// newReplicaPod is pod ordinal of the test's StatefulSet; the set wants
// two replicas unless the test says otherwise first.
func newReplicaPod(
	t *testing.T, client *fake.Clientset, name string,
) *replicaPod {
	t.Helper()
	free, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	port := free.Addr().(*net.TCPAddr).Port
	require.NoError(t, free.Close())
	t.Setenv("POD_IP", "127.0.0.1")
	t.Setenv("KWATCH_REPLICA_PORT", strconv.Itoa(port))
	t.Setenv("KWATCH_DATA_DIR", t.TempDir())
	if _, err := client.AppsV1().StatefulSets(kubeclient.GetNamespace()).
		Get(context.Background(), testSet, metav1.GetOptions{}); err != nil {
		withReplicas(t, client, 2)
	}
	clients := kubeclient.ClientSet{Kubernetes: client,
		Clock: clock.RealClock{}}
	topo := replicaTopology{namespace: kubeclient.GetNamespace(),
		pod: name, set: testSet, setUID: "set-uid", ordinal: 1}
	r, err := newReplicas(context.Background(), clients,
		config.RuntimeConfigFor(&config.Config{}), topo, nil)
	require.NoError(t, err)
	require.NotNil(t, r)
	r.leases(client.CoordinationV1(), name)
	return &replicaPod{replicas: r, name: name, deps: &serverDeps{
		clients: clients}}
}

// readLease reads the Lease as this pod's election does.
func (p *replicaPod) readLease(t *testing.T, client *fake.Clientset) {
	t.Helper()
	_, err := watchedLeases{client.CoordinationV1(), p.watch}.
		Leases(kubeclient.GetNamespace()).Get(context.Background(),
		electionLeaseName(), metav1.GetOptions{})
	require.NoError(t, err)
}

// hold makes the Lease name holder.
func hold(t *testing.T, client *fake.Clientset, holder string) {
	t.Helper()
	ctx := context.Background()
	leases := client.CoordinationV1().Leases(kubeclient.GetNamespace())
	now := metav1.NowMicro()
	lease, err := leases.Get(ctx, electionLeaseName(), metav1.GetOptions{})
	if err != nil {
		lease = leaseHeld(holder, "", now.Time)
		lease.Name = electionLeaseName()
		_, err = leases.Create(ctx, lease, metav1.CreateOptions{})
		require.NoError(t, err)
		return
	}
	lease.Spec.HolderIdentity, lease.Spec.RenewTime = &holder, &now
	_, err = leases.Update(ctx, lease, metav1.UpdateOptions{})
	require.NoError(t, err)
}

func (p *replicaPod) claim(t *testing.T) *storage.Store {
	t.Helper()
	p.stopFollowing()
	s, err := storage.Open(p.path, storage.Options{Now: time.Now,
		DeferRepair: true})
	require.NoError(t, err)
	_, err = s.ClaimAbove(p.leaseTerm())
	require.NoError(t, err)
	require.NoError(t, p.lead(context.Background(), p.deps, s))
	return s
}

func waitForStandby(t *testing.T, primary *replicaPod) {
	t.Helper()
	require.Eventually(t, func() bool {
		source := primary.source.Load()
		states := source.Followers()
		return len(states) == 1 && states[0].Synced
	}, 30*time.Second, 5*time.Millisecond)
}

// Two planned switches in a row: each new primary has everything the one
// before wrote, in a higher term, and the old one follows it.
func TestStandbyTakesOverWithEverything(t *testing.T) {
	ctx := context.Background()
	client := fake.NewClientset()
	pods := []*replicaPod{newReplicaPod(t, client, "one"),
		newReplicaPod(t, client, "two")}
	hold(t, client, "one")
	pods[0].readLease(t, client)
	store := pods[0].claim(t)
	terms := []uint64{store.Epoch()}

	for round := range 2 {
		primary, standby := pods[round%2], pods[(round+1)%2]
		standby.readLease(t, client)
		standby.follow(ctx)
		waitForStandby(t, primary)
		assert.Equal(t, dashboard.Standbys{Primary: primary.name,
			Configured: 1, Synced: 1}, primary.standbys())
		key := "round" + strconv.Itoa(round)
		require.NoError(t, storage.StateValues[string](store).Put(key, "x"))
		assert.True(t, primary.Needed())
		assert.True(t, primary.Confirm(ctx))

		primary.handOver()
		closeStore(store)
		primary.endLead()
		hold(t, client, "")
		standby.readLease(t, client)
		require.NoError(t, standby.watch.mayTake(ctx, false))
		hold(t, client, standby.name)
		standby.readLease(t, client)
		store = standby.claim(t)
		terms = append(terms, store.Epoch())

		for seen := range round + 1 {
			_, ok, err := storage.StateValues[string](store).Get(
				"round" + strconv.Itoa(seen))
			require.NoError(t, err)
			assert.True(t, ok, "round %d lost round %d", round, seen)
		}
	}

	assert.IsIncreasing(t, terms)
	pods[0].endLead()
	closeStore(store)
}

// A pod replaced on the same volume starts while the one before it still
// holds the file: it has the whole state as soon as that one is gone.
func TestReplacedPodWaitsForTheFileOfTheOneBefore(t *testing.T) {
	client := fake.NewClientset()
	before := newReplicaPod(t, client, "before")
	hold(t, client, "before")
	before.readLease(t, client)
	store := before.claim(t)
	after := newReplicaPod(t, client, "after")
	after.path = before.path
	after.readLease(t, client)

	after.follow(context.Background())
	before.handOver()
	closeStore(store)
	before.endLead()
	hold(t, client, "")
	after.readLease(t, client)

	require.Eventually(t, func() bool {
		return after.watch.mayTake(context.Background(), false) == nil
	}, 30*time.Second, 10*time.Millisecond)
	after.stopFollowing()
}

func TestNoStandbysMeansNoReplicaWork(t *testing.T) {
	t.Setenv("POD_IP", "")
	t.Setenv("KWATCH_STANDBYS", "2")
	r, err := newReplicas(context.Background(), kubeclient.ClientSet{},
		config.RuntimeConfig{}, replicaTopology{}, nil)
	require.NoError(t, err)
	require.Nil(t, r)

	r.follow(context.Background())
	r.stopFollowing()
	require.NoError(t, r.lead(context.Background(), nil, nil))
	r.handOver()
	r.endLead()
	assert.Zero(t, r.leaseTerm())
}

// Replicas that start together must agree on one CA.
func TestReplicasShareOneCA(t *testing.T) {
	client := fake.NewClientset()
	first, err := replicaCA(context.Background(), client, "kwatch",
		time.Now())
	require.NoError(t, err)
	second, err := replicaCA(context.Background(), client, "kwatch",
		time.Now())
	require.NoError(t, err)

	assert.Equal(t, first, second)
}
