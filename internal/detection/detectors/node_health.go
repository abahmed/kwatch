package detectors

import (
	"sort"
	"strconv"
	"time"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/detection/reasons"
	"github.com/abahmed/kwatch/internal/format"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// Node heartbeat staleness. The kubelet renews its Lease in
// kube-node-lease every 10s; when neither the Lease nor the node status
// is renewed for the node-monitor-grace-period, the node lifecycle
// controller sets Ready=Unknown with reason NodeStatusUnknown
// (pkg/controller/nodelifecycle). kwatch reads that condition instead of
// watching Lease specs: Leases are watched for metadata only, because
// their renewals would otherwise update the model every 10s per node.
const (
	nodeStatusUnknown = "NodeStatusUnknown"
	// nodeHeartbeatGrace is how long the heartbeat must stay stale after
	// the controller noticed, so a brief API hiccup is not reported.
	nodeHeartbeatGrace = 40 * time.Second
)

// heartbeatFinding reports a node whose kubelet stopped renewing its
// heartbeat. It comes earlier than NodeNotReady, which waits longer.
func heartbeatFinding(
	ctx detection.Context, e inventory.Entity,
) (detection.Finding, bool) {
	status, reason, since := condition(e, "Ready")
	if status != "Unknown" || reason != nodeStatusUnknown ||
		!sustained(ctx, "node-heartbeat", since,
			silentGrace(ctx, since, nodeHeartbeatGrace)) {
		return detection.Finding{}, false
	}
	if holding, _ := joinHold(ctx, e, status, since); holding {
		return detection.Finding{}, false
	}
	return detection.Finding{
		Reason: reasons.NodeHeartbeatStale, Severity: detection.Warning,
		Since: since,
		Summary: "Node heartbeat is stale: the kubelet stopped renewing " +
			"its lease",
		Evidence: []detection.Evidence{{
			Label: "stale for", Value: format.Duration(ctx.Now.Sub(since)),
		}},
	}, true
}

// Pod network failures aggregate to the node when this many pods on it
// fail the same way within EventWindow.
const (
	nodeSandboxPods = 3
	// sandboxRecheck re-evaluates a node while pods on it are Pending:
	// their sandbox events touch only the pod, never the node.
	sandboxRecheck = time.Minute
)

// nodeSandboxReasons are the node findings for each failure class.
var nodeSandboxReasons = map[detection.Mode]struct {
	reason  string
	summary string
}{
	detection.ModeNetworkIPExhausted: {reasons.NodePodIPExhausted,
		"Node has run out of pod IP addresses"},
	detection.ModeNetworkCNINotReady: {reasons.NodeCNINotReady,
		"Node network plugin is not ready; pods cannot get a network"},
	detection.ModeNetworkConflict: {reasons.NodePodNetworkConflict,
		"Node cannot set up pod networking: an IP address or route it " +
			"assigns is already in use"},
}

// nodeConflictPods is how many pods must report an address already in
// use before the node's network is the cause: any process may hold an
// address once.
const nodeConflictPods = 2

// nodeSandboxMinPods is how many pods fail the same way before the node
// is the cause. A conflict that names a route, an interface or an
// allocation in the node's own network namespace (ofNode) is shown by
// one stuck pod; an address in use needs nodeConflictPods; a class that
// may come from the cluster needs three.
func nodeSandboxMinPods(mode detection.Mode, ofNode bool) int {
	switch {
	case mode != detection.ModeNetworkConflict:
		return nodeSandboxPods
	case ofNode:
		return 1
	}
	return nodeConflictPods
}

// sandboxFindings reports a node on which several pods cannot get their
// network for the same reason: IP exhaustion or an uninitialised CNI
// plugin is a node problem, not a pod one. A node in its boot window is
// held (see youngNodeHold), and a class whose pods all started since is
// over.
func sandboxFindings(
	ctx detection.Context, e inventory.Entity,
) []detection.Finding {
	if ctx.Model == nil || youngNodeHold(ctx, e.ID) {
		return nil
	}
	t := sandboxTally{pods: map[detection.Mode]int{},
		stuck:  map[detection.Mode]int{},
		ofNode: map[detection.Mode]bool{},
		first:  map[detection.Mode]time.Time{},
		newest: map[detection.Mode]inventory.Note{}}
	anyPending := false
	for _, id := range ctx.Model.Related(
		e.ID, inventory.RunsOn, inventory.Incoming,
	) {
		pod, ok := ctx.Model.Entity(id)
		anyPending = anyPending ||
			ok && text(pod, kube.AttrPhase) == "Pending"
		// A pod that got its address since is past its network: it is
		// ready, done, or held by something else (an init container
		// waiting on a dependency, a failing probe).
		stuck := ok && !podFinished(pod) && !flag(pod, kube.AttrReady) &&
			text(pod, kube.AttrPodIP) == ""
		for mode, note := range podSandboxFailures(ctx, id) {
			t.add(mode, note, stuck)
		}
	}
	if anyPending {
		ctx.RecheckAfter(sandboxRecheck)
	}
	return buildSandboxFindings(ctx, t)
}

// sandboxTally counts, per failure class, the pods that failed within
// the event window and the ones of them that have not started since,
// with the first and the newest event.
type sandboxTally struct {
	pods, stuck map[detection.Mode]int
	// ofNode marks a class one of whose pods quoted the node itself
	// (conflictOfNode).
	ofNode map[detection.Mode]bool
	first  map[detection.Mode]time.Time
	newest map[detection.Mode]inventory.Note
}

func (t sandboxTally) add(
	mode detection.Mode, note inventory.Note, stuck bool,
) {
	t.pods[mode]++
	if conflictOfNode(note.Message) {
		t.ofNode[mode] = true
	}
	if stuck {
		t.stuck[mode]++
	}
	// The failure began at the first of the repeated note, not at its
	// latest repeat: a node is not judged against its own retries.
	first := note.FirstSeen
	if first.IsZero() || first.After(note.At) {
		first = note.At
	}
	if t.first[mode].IsZero() || first.Before(t.first[mode]) {
		t.first[mode] = first
	}
	if note.At.After(t.newest[mode].At) {
		t.newest[mode] = note
	}
}

// podSandboxFailures returns the latest event of each classified network
// failure of one pod.
func podSandboxFailures(
	ctx detection.Context, pod inventory.EntityID,
) map[detection.Mode]inventory.Note {
	out := make(map[detection.Mode]inventory.Note)
	for _, note := range ctx.Model.Notes(pod, ctx.Now.Add(-EventWindow)) {
		if mode, ok := sandboxFailure(note); ok &&
			note.At.After(out[mode].At) {
			out[mode] = note
		}
	}
	return out
}

func buildSandboxFindings(
	ctx detection.Context, t sandboxTally,
) []detection.Finding {
	modes := make([]detection.Mode, 0, len(t.pods))
	for mode, count := range t.pods {
		// Pods that all started since were retried and recovered:
		// nothing fails now.
		if count >= nodeSandboxMinPods(mode, t.ofNode[mode]) &&
			t.stuck[mode] > 0 {
			modes = append(modes, mode)
		}
	}
	sort.Slice(modes, func(i, j int) bool { return modes[i] < modes[j] })
	out := make([]detection.Finding, 0, len(modes))
	for _, mode := range modes {
		spec := nodeSandboxReasons[mode]
		ctx.RecheckAfter(t.first[mode].Add(EventWindow).Sub(ctx.Now))
		out = append(out, detection.Finding{
			Reason: spec.reason, Severity: detection.Critical,
			Since: t.first[mode], Summary: spec.summary,
			Evidence: []detection.Evidence{{
				Label: "affected pods", Value: strconv.Itoa(t.pods[mode]),
			}, {
				Label: detection.EvidenceStuckPods,
				Value: strconv.Itoa(t.stuck[mode]),
			}, {
				Label: detection.EvidenceSandboxEvent,
				Value: sandboxQuote(t.newest[mode].Message),
			}},
		})
	}
	return out
}
