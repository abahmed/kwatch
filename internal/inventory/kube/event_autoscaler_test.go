package kube

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes/fake"
	"k8s.io/client-go/tools/cache"
)

// Each autoscaler reason has its own informer; one reaches the handler.
func TestScaleEventFactoriesDeliverEvents(t *testing.T) {
	client := fake.NewSimpleClientset(&corev1.Event{
		ObjectMeta: metav1.ObjectMeta{Name: "e", Namespace: "d"},
		Type:       corev1.EventTypeNormal, Reason: ReasonTriggeredScaleUp,
		InvolvedObject: corev1.ObjectReference{Kind: "Pod", Name: "p"},
	})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	// The fake client ignores field selectors, so every factory lists
	// the event and delivers it. The handler must never block once the
	// test stops reading, or Shutdown waits on it forever.
	got := make(chan string, len(keptNormalReasons))
	handler := cache.ResourceEventHandlerFuncs{
		AddFunc: func(obj any) {
			select {
			case got <- obj.(*corev1.Event).Reason:
			case <-ctx.Done():
			}
		},
	}
	factories, err := scaleEventFactories(SourceConfig{Client: client},
		handler)
	require.NoError(t, err)
	assert.Len(t, factories, len(keptNormalReasons))
	for _, f := range factories {
		f.Start(ctx.Done())
	}
	select {
	case reason := <-got:
		assert.Equal(t, ReasonTriggeredScaleUp, reason)
	case <-time.After(5 * time.Second):
		t.Fatal("no event delivered")
	}
	cancel()
	for _, f := range factories {
		f.Shutdown()
	}
}
