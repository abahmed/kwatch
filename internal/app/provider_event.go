package app

import (
	"context"
	"os"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	"k8s.io/klog/v2"

	"github.com/abahmed/kwatch/internal/clock"
	"github.com/abahmed/kwatch/internal/incident"
)

const (
	noDestinationEvery   = 24 * time.Hour
	noDestinationTimeout = 10 * time.Second
)

// announceNoDestination emits a Warning Event on kwatch's own
// Deployment at startup and every 24 hours while no alert destination
// is configured. It returns when ctx ends, or at once when a
// destination exists or the Deployment cannot be named.
func announceNoDestination(ctx context.Context, boot *bootstrap) {
	if alertingState(boot.runtime) == "" || boot.clients.Kubernetes == nil {
		return
	}
	name := incident.OwnWorkloadOf(os.Getenv("POD_NAME"))
	if name == "" {
		return
	}
	ns := envOrKwatch("POD_NAMESPACE")
	after := clock.Require(boot.clock)
	for {
		emitNoDestination(ctx, boot.clients.Kubernetes, ns, name, after)
		select {
		case <-ctx.Done():
			return
		case <-clockAfter(boot.clock, noDestinationEvery):
		}
	}
}

// clockAfter waits on the injected clock when it can, else on real time.
func clockAfter(c clock.Clock, d time.Duration) <-chan time.Time {
	if a, ok := c.(interface {
		After(time.Duration) <-chan time.Time
	}); ok {
		return a.After(d)
	}
	return clock.RealClock{}.After(d)
}

func emitNoDestination(
	ctx context.Context, client kubernetes.Interface,
	namespace, deployment string, c clock.Clock,
) {
	emitOwnWarning(ctx, client, namespace, deployment, c,
		noDestinationReason, noDestinationMessage)
}

// emitOwnWarning records one Warning Event on kwatch's own Deployment.
// A failure is logged and dropped: the event is a courtesy, not state.
func emitOwnWarning(
	ctx context.Context, client kubernetes.Interface,
	namespace, deployment string, c clock.Clock, reason, message string,
) {
	ctx, cancel := context.WithTimeout(ctx, noDestinationTimeout)
	defer cancel()
	now := metav1.NewTime(c.Now())
	ev := &corev1.Event{
		ObjectMeta: metav1.ObjectMeta{
			GenerateName: deployment + ".",
			Namespace:    namespace,
		},
		InvolvedObject: corev1.ObjectReference{
			Kind: "Deployment", APIVersion: "apps/v1",
			Namespace: namespace, Name: deployment,
		},
		Type:           corev1.EventTypeWarning,
		Reason:         reason,
		Message:        message,
		Source:         corev1.EventSource{Component: "kwatch"},
		FirstTimestamp: now, LastTimestamp: now, Count: 1,
	}
	_, err := client.CoreV1().Events(namespace).Create(
		ctx, ev, metav1.CreateOptions{})
	if err != nil {
		klog.V(2).InfoS("could not record the event",
			"reason", reason, "err", err)
	}
}
