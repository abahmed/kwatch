package app

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/kubernetes/fake"
	clienttesting "k8s.io/client-go/testing"

	"github.com/abahmed/kwatch/internal/clock"
	"github.com/abahmed/kwatch/internal/config"
	"github.com/abahmed/kwatch/internal/health"
	"github.com/abahmed/kwatch/internal/kubeclient"
	"github.com/abahmed/kwatch/internal/metrics"
)

// standbyStatus is what /health says of the standbys.
func standbyStatus(hs *health.HealthServer) health.ComponentStatus {
	return hs.ComponentStatuses()[standbyComponent]
}

// A leader that no standby should run beside never misses one; one that
// should have a standby says so after standbyMissingAfter.
func TestStandbyMissingOnlyWhenOneShouldRun(t *testing.T) {
	for name, tc := range map[string]struct {
		replicas int32
		missing  bool
	}{
		"replicas 1": {replicas: 1},
		"replicas 3": {replicas: 3, missing: true},
	} {
		t.Run(name, func(t *testing.T) {
			client := fake.NewClientset()
			withReplicas(t, client, tc.replicas)
			leader := newReplicaPod(t, client, "one")
			hold(t, client, "one")
			leader.readLease(t, client)
			store := leader.claim(t)
			defer closeStore(store)
			defer leader.endLead()
			source := leader.source.Load()
			hs := health.NewHealthServerWithClock(config.HealthCheck{},
				clock.RealClock{})
			deps := &serverDeps{healthServer: hs}
			start := time.Now()
			ctx := context.Background()

			since := leader.reportOnce(ctx, deps, source, start)
			assert.Equal(t, "running", standbyStatus(hs).State)
			assert.Equal(t, int64(tc.replicas-1),
				metrics.DefaultRegistry().Delivery.ReplicasExpected.Load())
			leader.reportOnce(ctx, deps, source,
				since.Add(-standbyMissingAfter-time.Second))

			got := standbyStatus(hs)
			assert.Equal(t, tc.missing, got.Reason == reasonStandbyMissing)
		})
	}
}

// failSecrets makes every Secret request of client fail.
func failSecrets(client *fake.Clientset) {
	client.PrependReactor("*", "secrets",
		func(clienttesting.Action) (bool, runtime.Object, error) {
			return true, nil, errors.New("the API refused")
		})
}

// Without the CA a pod that should run alone runs without replicas; one
// that should have standbys cannot start.
func TestUnavailableCAOnlyStopsAPodThatNeedsStandbys(t *testing.T) {
	t.Setenv("POD_IP", "127.0.0.1")
	t.Setenv("KWATCH_DATA_DIR", t.TempDir())
	for name, tc := range map[string]struct {
		replicas int32
		fails    bool
	}{
		"alone":         {replicas: 1},
		"with standbys": {replicas: 2, fails: true},
	} {
		t.Run(name, func(t *testing.T) {
			client := fake.NewClientset()
			withReplicas(t, client, tc.replicas)
			failSecrets(client)
			hs := health.NewHealthServerWithClock(config.HealthCheck{},
				clock.RealClock{})
			topo := replicaTopology{namespace: kubeclient.GetNamespace(),
				pod: "kwatch-0", set: testSet}

			r, err := newReplicas(context.Background(),
				kubeclient.ClientSet{Kubernetes: client,
					Clock: clock.RealClock{}},
				config.RuntimeConfig{}, topo, hs)
			assert.Nil(t, r)
			if tc.fails {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, reasonCAUnavailable,
				standbyStatus(hs).Reason)
		})
	}
}

func TestReplicaModeIsThePodAddress(t *testing.T) {
	t.Setenv("POD_IP", "")
	t.Setenv("KWATCH_STANDBYS", "1")
	assert.False(t, replicaMode(), "a v2.0 single pod")
	t.Setenv("POD_IP", "10.0.0.7")
	t.Setenv("KWATCH_STANDBYS", "")
	assert.True(t, replicaMode(), "a v2.1 StatefulSet pod")
}
