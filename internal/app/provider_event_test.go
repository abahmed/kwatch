package app

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes/fake"

	"github.com/abahmed/kwatch/internal/clock"
)

func TestEmitNoDestinationWritesAWarningOnTheDeployment(t *testing.T) {
	client := fake.NewSimpleClientset()
	now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)

	emitNoDestination(context.Background(), client, "kwatch", "kwatch",
		clock.Func(func() time.Time { return now }))

	list, err := client.CoreV1().Events("kwatch").List(
		context.Background(), metav1.ListOptions{})
	require.NoError(t, err)
	require.Len(t, list.Items, 1)
	ev := list.Items[0]
	require.Equal(t, "Warning", ev.Type)
	require.Equal(t, noDestinationReason, ev.Reason)
	require.Equal(t, noDestinationMessage, ev.Message)
	require.Equal(t, "Deployment", ev.InvolvedObject.Kind)
	require.Equal(t, "kwatch", ev.InvolvedObject.Name)
}
