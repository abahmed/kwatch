package compose

import (
	"net"
	"strconv"

	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/notification"
	"github.com/abahmed/kwatch/internal/rootcause/explain"
)

// endpointCheckImage is the small image of the one-off pod that tests
// an external endpoint from inside the cluster; its nc can test a port.
const endpointCheckImage = "busybox:1.36"

// endpointSteps are the checks for a cause that is an endpoint outside
// the cluster (host:port): whether it answers from a pod in the failing
// workload's namespace, its own status (kwatch cannot see it) and the
// namespace's NetworkPolicies, which may block egress to it. They use
// the real host and port; nothing is run against the endpoint but a
// connection test. The test is a check, not a fix: its pod only lives
// while nc runs (the text says so), and kwatch's own close call
// (CheckCloseCall) tests the same endpoint, so it is covered like the
// other read-only steps. Nil for any other cause, and for a cause read from
// a log line, which has its own steps (dependencySteps).
func endpointSteps(p incident.Incident) []notification.Step {
	c := p.Cause
	if c == nil || c.Root.Kind != explain.KindExternalEndpoint ||
		dependencyLogCause(c) {
		return nil
	}
	host, port, err := net.SplitHostPort(c.Root.Name)
	if err != nil || host == "" {
		return nil
	}
	if _, err := strconv.Atoi(port); err != nil {
		return nil
	}
	ns := p.Root.Namespace
	where := ns
	if where == "" {
		where = "the cluster"
	}
	return []notification.Step{
		{Text: "Test whether " + c.Root.Name + " answers from " + where +
			" (a one-off pod, removed when it ends)",
			Command: "kubectl run endpoint-check --rm -i --restart=Never" +
				" --image=" + endpointCheckImage + namespaceFlag(ns) +
				" -- nc -zv -w 5 " + quote(host) + " " + port},
		{Text: "Check " + host + "'s own status where it runs: kwatch " +
			"only sees it from the cluster"},
		{Text: "See whether a NetworkPolicy in " + where +
			" limits egress to " + c.Root.Name,
			Command: "kubectl get networkpolicy" + nsOrAll(ns)},
	}
}

// nsOrAll is the namespace flag, or every namespace without one.
func nsOrAll(ns string) string {
	if ns == "" {
		return " -A"
	}
	return namespaceFlag(ns)
}
