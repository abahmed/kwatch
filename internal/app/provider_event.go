package app

import (
	"context"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	"k8s.io/klog/v2"

	"github.com/abahmed/kwatch/internal/clock"
)

const (
	noDestinationEvery   = 24 * time.Hour
	noDestinationTimeout = 10 * time.Second
)

// announceNoDestination emits a Warning Event on kwatch's own workload
// at startup and every 24 hours while no alert destination is
// configured. It returns when ctx ends, or at once when a destination
// exists or the workload cannot be named.
func announceNoDestination(ctx context.Context, boot *bootstrap) {
	if alertingState(boot.runtime) == "" || boot.clients.Kubernetes == nil {
		return
	}
	own := resolveTopology(ctx, boot.clients.Kubernetes).ownWorkload()
	if own.name == "" {
		return
	}
	ns := envOrKwatch("POD_NAMESPACE")
	after := clock.Require(boot.clock)
	for {
		emitNoDestination(ctx, boot.clients.Kubernetes, ns, own, after)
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
	namespace string, own ownWorkload, c clock.Clock,
) {
	emitOwnWarning(ctx, client, namespace, own, c,
		noDestinationReason, noDestinationMessage)
}

// emitOwnWarning records one Warning Event on kwatch's own workload. A
// failure is logged and dropped: the event is a courtesy, not state.
func emitOwnWarning(
	ctx context.Context, client kubernetes.Interface,
	namespace string, own ownWorkload, c clock.Clock,
	reason, message string,
) {
	ctx, cancel := context.WithTimeout(ctx, noDestinationTimeout)
	defer cancel()
	now := metav1.NewTime(c.Now())
	ev := &corev1.Event{
		ObjectMeta: metav1.ObjectMeta{
			GenerateName: own.name + ".",
			Namespace:    namespace,
		},
		InvolvedObject: corev1.ObjectReference{
			Kind: own.apiKind(), APIVersion: "apps/v1",
			Namespace: namespace, Name: own.name,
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
