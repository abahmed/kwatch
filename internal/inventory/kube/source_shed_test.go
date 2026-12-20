package kube_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"k8s.io/client-go/kubernetes/fake"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

func shedSource(t *testing.T) (*kube.Source, func()) {
	t.Helper()
	client := fake.NewSimpleClientset(pod("p1"), node("n1"),
		configMap("c1"), secret("s1"))
	src, err := kube.NewSource(kube.SourceConfig{
		Client: client, Resync: time.Hour, Now: fixedTime,
		Submit: func(context.Context, ...inventory.Observation) {},
	})
	require.NoError(t, err)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { src.Run(ctx); close(done) }()
	require.True(t, src.WaitForSync(ctx))
	return src, func() { cancel(); <-done }
}

// Shedding stops the optional kinds only: pods, nodes, workloads and
// events keep their watches, and a stopped kind is neither synced nor
// verifiable nor an unavailable resource.
func TestSourceShedStopsOptionalKindsOnly(t *testing.T) {
	src, stop := shedSource(t)
	defer stop()

	shed := src.Shed()
	assert.Contains(t, shed, "secrets")
	assert.Contains(t, shed, "configmaps")
	assert.Contains(t, shed, "services")
	for _, core := range []string{"pods", "nodes", "deployments",
		"replicasets", "statefulsets", "daemonsets", "jobs", "cronjobs",
		"namespaces", "events"} {
		assert.NotContains(t, shed, core)
	}
	assert.Equal(t, shed, src.ShedKinds())
	assert.False(t, src.Synced(kube.KindSecret))
	assert.False(t, src.Verifiable(kube.KindConfigMap))
	assert.True(t, src.Synced(kube.KindPod))
	assert.True(t, src.Synced(kube.KindNode))
	assert.True(t, src.Synced(kube.KindEvent))
	for _, u := range src.Unavailable() {
		assert.NotEqual(t, "secrets", u.Resource, "shed is not a failure")
	}
	assert.Empty(t, src.Shed(), "a second shed stops nothing")
}

func TestSourceResumeWatchesShedKindsAgain(t *testing.T) {
	src, stop := shedSource(t)
	defer stop()
	shed := src.Shed()

	assert.Equal(t, shed, src.Resume())
	assert.Empty(t, src.ShedKinds())
	require.Eventually(t, func() bool {
		return src.Synced(kube.KindSecret) &&
			src.Synced(kube.KindConfigMap)
	}, 5*time.Second, 10*time.Millisecond)
	assert.Empty(t, src.Resume())
}
