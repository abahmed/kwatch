package scenarios

import (
	"time"
)

// initFetchBackendPullFlaps: initFetchFromUnpullableBackend where the
// builder's pull does not sit in one state. The kubelet alternates
// ErrImagePull and ImagePullBackOff and, between two tries, the pod
// shows no pull failure at all for a while, so the builder's failing
// finding lapses and returns. The cause must not step down to the
// caller (a shallower rung of the same chain) at each lapse and back:
// one root, the builder Deployment, and at most one cause line.
func initFetchBackendPullFlaps() scenario {
	return scenario{
		expect: expectation{
			Name: "init-fetch-backend-pull-flaps",
			Description: "The init container of a routed Deployment " +
				"downloads from a Service whose only pod alternates " +
				"ErrImagePull and ImagePullBackOff with gaps between " +
				"tries; the cause stays the builder Deployment and " +
				"does not step down to the caller and back.",
			Root: "deployment/shop/builder",
			Tier: "page", MaxMessages: 5, MaxPages: 2, Alone: true,
			MustNotBlame: []string{"node//n1", "node//n2",
				"service/shop/builder", "deployment/shop/api"},
			Tail: duration(10 * time.Minute),
		},
		build: func(c *cluster) {
			buildInitFetch(c, func(c *cluster, b *workload) waiter {
				return &pullFlap{pullRetry{c: c, b: b,
					next: c.now.Add(4 * time.Minute)}}
			})
		},
	}
}

// pullFlap is the kubelet retrying the builder's image every minute:
// ErrImagePull, ImagePullBackOff, then a gap in which the pod waits to
// create its container and shows no pull failure.
type pullFlap struct {
	pullRetry
}

// wait moves the clock on by d, retrying the pull when it is due.
func (p *pullFlap) wait(d time.Duration) {
	end := p.c.now.Add(d)
	for !p.next.After(end) {
		p.c.now = p.next
		p.c.update(p.b.pod(0, "n2", waiting("ErrImagePull",
			"rpc error: code = NotFound desc = failed to pull and "+
				"unpack image builder:4: not found")))
		p.c.after(5 * time.Second)
		p.c.update(p.b.pod(0, "n2", waiting("ImagePullBackOff",
			"Back-off pulling image builder:4")))
		p.c.after(15 * time.Second)
		p.c.update(p.b.pod(0, "n2", waiting("ContainerCreating", "")))
		p.next = p.next.Add(40 * time.Second)
	}
	if p.c.now.Before(end) {
		p.c.now = end
	}
}
