package explain

import (
	"slices"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/rootcause"
)

// LinkNodeAgent links an effect to a pod of a node-agent DaemonSet
// running on its node: one of kube-system, or one of any namespace that
// runs on every node. Such a pod (the CNI, kube-proxy, a CSI node
// plugin, a log shipper) serves every pod on its node; when it fails,
// the pods beside it lose their network, their storage or their
// readiness without any fault of their own.
const LinkNodeAgent LinkType = "node-agent"

// Event-only modes: a sandbox, mount or attach the kubelet or the
// attach-detach controller reported failing, named by the event reason.
const (
	modeFailedSandbox detection.Mode = "FailedCreatePodSandBox"
	modeFailedMount   detection.Mode = "FailedMount"
	modeFailedAttach  detection.Mode = "FailedAttachVolume"
)

// agentCause and agentEffect are the sides every agent row shares.
var (
	agentCause = Side{Kind: kube.KindPod, Modes: []detection.Mode{
		detection.ModeCrashLoop, detection.ModeNotReady,
		detection.ModeProbe, detection.ModeRestarting,
		detection.ModeError, detection.ModeExit, detection.ModeOOMKilled,
		detection.ModeCreateError, detection.ModeCreating}}
	agentEffectModes = []detection.Mode{
		detection.ModeNotReady, detection.ModeProbe,
		detection.ModeCrashLoop, detection.ModeCreating,
		detection.ModeCreateError, detection.ModeRestarting,
		detection.ModeError}
	// setupEffectModes are how a pod shows that its node's agents did not
	// set it up, when its own error says so: also placed and still
	// Pending, or refused its network.
	setupEffectModes = append([]detection.Mode{detection.ModePending,
		detection.ModeNetwork, modeFailedSandbox}, agentEffectModes...)
)

// agentRows blame a failing node agent for the pods on its node.
var agentRows = []Row{
	{
		Name: "node-agent-failing", Cause: agentCause,
		Link: LinkNodeAgent, Effect: podSide(agentEffectModes...),
		Prior: 0.6,
		// One failing workload beside a failing agent may be a
		// coincidence; two share the agent.
		MinWorkloads: 2,
	},
	{
		// One workload is enough when its own error names what the
		// agent does: the network plugin, a storage driver.
		Name: "node-agent-named-by-error", Cause: agentCause,
		Link: LinkNodeAgent,
		Effect: Side{Kind: kube.KindPod, Signal: SignalNodeAgent,
			Modes: append([]detection.Mode{modeFailedMount,
				modeFailedAttach}, setupEffectModes...)},
		Prior: 0.65,
	},
	{
		// A storage driver the pod's error names is registered by a
		// DaemonSet that has no pod on the pod's node.
		Name: RuleNodeAgentAbsent,
		Cause: Side{Kind: kube.KindDaemonSet,
			Modes: []detection.Mode{ModeAgentAbsent}},
		Link: LinkNodeAgent,
		Effect: Side{Kind: kube.KindPod, Signal: SignalNodeAgent,
			Modes: append([]detection.Mode{modeFailedMount,
				modeFailedAttach, detection.ModeNetworkCNINotReady},
				setupEffectModes...)},
		Prior: 0.65,
	},
}

// agentHops lead from a failing pod to the node-agent DaemonSet pods on
// its node that are failing too. The hop is added only for a failing
// pod, so healthy pods never fan out to their node's agents.
func (v *view) agentHops(pod inventory.EntityID) []hop {
	if !v.unitGate(pod) {
		return nil
	}
	own := rootcause.TopOwner(v.s.Model, pod)
	var out []hop
	for _, node := range v.s.Model.Related(pod, inventory.RunsOn,
		inventory.Outgoing) {
		for _, agent := range v.servingAgents(node) {
			// An agent does not explain the pods of its own workload.
			if agent.set != own && v.agentDown(agent.pod) {
				out = append(out, hop{link: LinkNodeAgent, to: agent.pod})
			}
		}
	}
	return append(out, v.absentAgentHops(pod)...)
}

// nodeAgent is a pod that serves its node and the DaemonSet it is of.
type nodeAgent struct{ pod, set inventory.EntityID }

// servingAgents are the pods on node that serve it: those of any DaemonSet
// of kube-system, or of a DaemonSet of another namespace that runs on
// every node of its kind. They are read once per view.
func (v *view) servingAgents(node inventory.EntityID) []nodeAgent {
	agents, ok := v.agents[node]
	if ok {
		return agents
	}
	for _, pod := range v.s.Model.Related(node, inventory.RunsOn,
		inventory.Incoming) {
		top := rootcause.TopOwner(v.s.Model, pod)
		if top.Kind == kube.KindDaemonSet && (pod.Namespace ==
			"kube-system" || v.runsOnEveryNode(top, pod)) {
			agents = append(agents, nodeAgent{pod: pod, set: top})
		}
	}
	if v.agents == nil {
		v.agents = map[inventory.EntityID][]nodeAgent{}
	}
	v.agents[node] = agents
	return agents
}

// runsOnEveryNode reports a DaemonSet with a pod on each of at least
// two nodes: all nodes of the cluster, or all of the pool or zone of the
// pod's own node, as an agent for one kind of node has. It serves its
// nodes and is not a workload that happens to be a DaemonSet.
func (v *view) runsOnEveryNode(ds, pod inventory.EntityID) bool {
	hosting := map[inventory.EntityID]bool{}
	for _, other := range v.s.Model.Related(ds, inventory.OwnedBy,
		inventory.Incoming) {
		for _, node := range v.s.Model.Related(other, inventory.RunsOn,
			inventory.Outgoing) {
			hosting[node] = true
		}
	}
	if hostsAll(hosting, v.s.Model.Entities(kube.KindNode)) {
		return true
	}
	for _, node := range v.s.Model.Related(pod, inventory.RunsOn,
		inventory.Outgoing) {
		for _, group := range v.s.Model.Related(node, inventory.PartOf,
			inventory.Outgoing) {
			if isTopology(group) && hostsAll(hosting, v.s.Model.Related(
				group, inventory.PartOf, inventory.Incoming)) {
				return true
			}
		}
	}
	return false
}

// hostsAll reports at least two nodes, all of them in hosting.
func hostsAll(
	hosting map[inventory.EntityID]bool, nodes []inventory.EntityID,
) bool {
	return len(nodes) > 1 && !slices.ContainsFunc(nodes,
		func(node inventory.EntityID) bool { return !hosting[node] })
}
