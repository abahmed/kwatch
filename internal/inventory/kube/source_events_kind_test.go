package kube_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"k8s.io/client-go/kubernetes/fake"

	"github.com/abahmed/kwatch/internal/inventory/kube"
)

func TestSourceEventsKindFollowsTheEventsWatch(t *testing.T) {
	client := fake.NewSimpleClientset(pod("p1"))
	src, ctx, stop := runSource(t, kube.SourceConfig{
		Client: client, Now: fixedTime, Submit: noSubmit,
		OptionalSyncTimeout: time.Hour,
	})
	defer stop()
	require.True(t, src.WaitForSync(ctx))
	assert.True(t, src.Synced(kube.KindEvent))
	assert.True(t, src.Verifiable(kube.KindEvent))

	denied := fake.NewSimpleClientset(pod("p1"))
	forbid(denied, "events")
	src, ctx, stop2 := runSource(t, kube.SourceConfig{
		Client: denied, Now: fixedTime, Submit: noSubmit,
		OptionalSyncTimeout: time.Hour,
	})
	defer stop2()
	require.True(t, src.WaitForSync(ctx))
	assert.False(t, src.Verifiable(kube.KindEvent),
		"events that cannot be listed are not verifiable")
}
