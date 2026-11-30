package kube_test

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"k8s.io/client-go/kubernetes/fake"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

func TestSourceWithConfigMapsDisabledDoesNotWatchThem(t *testing.T) {
	client := fake.NewSimpleClientset(pod("p1"), node("n1"),
		configMap("c1"), secret("s1"))
	var configMaps atomic.Int32
	src, err := kube.NewSource(kube.SourceConfig{
		Client: client, Resync: time.Hour, Now: fixedTime,
		DisableConfigMaps: true,
		Submit: func(_ context.Context, f ...inventory.Observation) {
			for _, observation := range f {
				if observation.Entity.Kind == kube.KindConfigMap {
					configMaps.Add(1)
				}
			}
		},
	})
	require.NoError(t, err)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { src.Run(ctx); close(done) }()
	require.True(t, src.WaitForSync(ctx))

	assert.False(t, src.Synced(kube.KindConfigMap))
	assert.False(t, src.Verifiable(kube.KindConfigMap),
		"checks that need ConfigMaps cannot verify")
	assert.True(t, src.Verifiable(kube.KindSecret))
	assert.Equal(t, []kube.SourceStatus{{
		Resource: "configmaps", Reason: kube.ReasonDisabledByConfig,
	}}, src.Disabled())
	for _, s := range src.Unavailable() {
		assert.NotEqual(t, "configmaps", s.Resource,
			"a disabled kind is not a failure")
	}
	for _, action := range client.Actions() {
		assert.NotEqual(t, "configmaps", action.GetResource().Resource,
			"no ConfigMap list or watch is sent")
	}
	cancel()
	<-done
	assert.Zero(t, configMaps.Load())
}
