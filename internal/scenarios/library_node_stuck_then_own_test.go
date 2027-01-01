package scenarios

import "time"

// nodeStuckThenOwnFailures: the same replacement of node n3, but its
// network agent comes up only after twenty minutes. Until then the pods
// of the three workloads cannot set up their sandbox and the node is
// the cause. Then they start and fail for hours for their own reasons:
// app-a's image is not built for the node's CPU, app-b and app-c cannot
// reach their database. Each is then told on its own, and the node's
// incident ends as the node recovered.
func nodeStuckThenOwnFailures() scenario {
	return scenario{
		expect: expectation{
			Name: "node-stuck-then-own-failures",
			Description: "Pods of three workloads fail sandbox setup on " +
				"a new node for twenty minutes, then fail for hours " +
				"for their own reasons: an exec format error and a " +
				"database that refuses connections.",
			Root: "node//n3",
			OtherRoots: []string{"deployment/shop/app-a",
				"deployment/shop/app-b", "deployment/shop/app-c"},
			Tier: "notify", MaxMessages: 10, BootHeld: true,
			MustNotBlame: []string{"node//n1", "node//n2"},
			Tail:         duration(30 * time.Minute),
		},
		build: func(c *cluster) { buildWarmUp(c, warmUpLate) },
	}
}
