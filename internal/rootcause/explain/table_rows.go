package explain

import (
	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/rootcause"
)

// Virtual kinds that have no Kubernetes object of their own.
const (
	kindClusterDNS inventory.Kind = "cluster-dns"
	kindAPIServer  inventory.Kind = "apiserver"
)

// anything matches every entity of every kind.
var anything = Side{Group: AnyGroup, Kind: AnyKind}

// configModes are the effect modes of a broken or missing reference.
var configModes = []detection.Mode{
	detection.ModeCreateError, ModeMissing, detection.ModeReference,
	detection.ModeIngressTLSSecretMissing, detection.ModeCrashLoop,
	detection.ModeCreating}

// podFailures are the modes of a pod that does not run properly.
var podFailures = []detection.Mode{
	detection.ModeCrashLoop, detection.ModeNotReady, detection.ModeImagePull,
	detection.ModeOOMKilled, detection.ModeCreateError, detection.ModeProbe,
	detection.ModeRestarting, detection.ModeExit,
	detection.ModeFailed, detection.ModeError}

// genericRows cover every kind. They have lower priors than the
// specific rows so a precise row wins when both match.
var genericRows = []Row{
	{
		// An owner that fails (not one that merely summarises its
		// pods) explains what it owns: an operator's custom resource
		// that fails explains its pods.
		Name: "owner-failing",
		Cause: Side{Group: AnyGroup, Kind: AnyKind, NotModes: summaryModes,
			Health: []detection.Health{detection.Failing}},
		// An evicted pod's exit is the eviction (evictedVerdicts).
		Link: LinkOwns,
		Effect: Side{Group: AnyGroup, Kind: AnyKind,
			Unless: []detection.Mode{detection.ModeEvicted}},
		Prior: 0.6,
	},
	{
		// A missing or failing object explains the objects that name
		// it with a configuration or reference error.
		Name: "used-missing",
		Cause: Side{Group: AnyGroup, Kind: AnyKind,
			Modes: []detection.Mode{ModeMissing}, Health: []detection.Health{
				detection.Failing}},
		Link: LinkUses,
		Effect: Side{Group: AnyGroup, Kind: AnyKind,
			Modes: append([]detection.Mode{detection.ModeReplicaFailure,
				detection.ModeFailedCreate}, configModes...)},
		Prior: 0.6,
	},
	{
		// A failing controller explains the objects it writes that
		// stopped being reconciled.
		Name: "controller-failing",
		Cause: Side{Group: AnyGroup, Kind: AnyKind,
			Health: []detection.Health{detection.Failing}},
		Link: LinkManages,
		Effect: Side{Group: AnyGroup, Kind: AnyKind,
			Modes: []detection.Mode{detection.ModeNotReconciling}},
		// Above own-change (0.7): an edit of a resource nobody
		// reconciles looks like its own change while its controller
		// is down.
		Prior: 0.8,
	},
	{
		// A Service without endpoints explains what it serves: an
		// admission webhook or an APIService. Inferred from the webhooks'
		// own findings (the Service itself may be scaled to zero), it
		// needs more than one webhook: a single webhook stays its own root.
		Name: RuleServiceNoEndpoints,
		Cause: Side{Kind: kube.KindService,
			Modes: []detection.Mode{
				detection.ModeNoEndpoints, detection.ModeBackendsDegraded}},
		Link: LinkServedBy, Effect: anything, Prior: 0.7,
		InferredMinWorkloads: SharedMinWorkloads,
	},
	{
		// An unavailable APIService explains every client of its API.
		Name: "apiservice-unavailable",
		Cause: Side{Kind: kube.KindAPIService,
			Modes: []detection.Mode{detection.ModeAPIServiceUnavailable,
				ModeMetricsUnserved}},
		Link: LinkServedBy, Effect: anything, Prior: 0.6,
	},
	{
		// A namespace being deleted explains what it contains.
		Name: "namespace-terminating",
		Cause: Side{Kind: kube.KindNamespace,
			Modes: []detection.Mode{
				detection.ModeStuckDeleting, detection.ModeTerminating}},
		Link: LinkContains, Effect: anything, Prior: 0.6,
	},
	{
		// Failing pods explain the Service they back.
		Name:  RuleBackendsFailing,
		Cause: Side{Kind: kube.KindPod},
		Link:  LinkBacks,
		Effect: Side{Kind: kube.KindService,
			Modes: []detection.Mode{
				detection.ModeNoEndpoints, detection.ModeBackendsDegraded}},
		Prior: 0.6,
	},
	{
		// An object whose own spec changed just before it failed broke
		// itself: a custom resource given an invalid value, a Service
		// given a selector that matches nothing, a route its gateway
		// no longer accepts. Only objects without an owner match.
		Name: RuleOwnChange,
		Cause: Side{Group: AnyGroup, Kind: AnyKind,
			Modes: []detection.Mode{ModeSpecChanged}},
		Link:   LinkSelf,
		Effect: Side{Group: AnyGroup, Kind: AnyKind},
		Prior:  0.65,
	},
	{
		// An unavailable, slow or throttling API server explains
		// anything that stopped being reconciled and the autoscalers
		// whose scale reads or writes fail.
		Name: "apiserver-unavailable",
		Cause: Side{Kind: kindAPIServer,
			Modes: []detection.Mode{
				detection.ModeUnavailable, detection.ModeLatency,
				detection.ModeThrottlingAPIServer}},
		Link: LinkServedBy,
		Effect: Side{Group: AnyGroup, Kind: AnyKind,
			Modes: []detection.Mode{detection.ModeNotReconciling,
				detection.ModeScalingError,
				detection.ModeScalingUpdateFailed}},
		Prior: 0.5,
	},
}

// podSide matches pods (and their containers) in the given modes.
func podSide(modes ...detection.Mode) Side {
	return Side{Kind: kube.KindPod, Modes: modes}
}

// nodeRows cover the node conditions that hurt the pods on the node.
var nodeRows = []Row{
	{
		Name: RowNodeNotReady,
		Cause: Side{Kind: kube.KindNode, Modes: []detection.Mode{
			detection.ModeNotReady, detection.ModeHeartbeatStale,
			detection.ModeStuckDeleting}},
		Link: LinkRunsOn,
		Effect: podSide(
			detection.ModeNotReady, detection.ModeStatusUnknown,
			detection.ModeEvicted, detection.ModeUnreachable,
			detection.ModeFailed, detection.ModeStuckDeleting,
			detection.ModeProbe, detection.ModePending),
		Prior: 0.8,
	},
	{
		// Exit code 137 without OOMKilled is a plain SIGKILL, which
		// the kubelet sends when it reclaims memory.
		Name: RuleNodeMemoryPressure,
		Cause: Side{Kind: kube.KindNode,
			Modes: []detection.Mode{
				detection.ModeMemoryPressure, detection.ModeMemory}},
		Link: LinkRunsOn,
		Effect: podSide(
			detection.ModeEvicted, detection.ModeOOMKilledNode,
			detection.ModeFailed, detection.ModeError, detection.ModeExitKilled,
			detection.ModeKilled),
		Prior: 0.7,
	},
	nodeAllocationRow,
	{
		// Under memory pressure probes time out and pods turn
		// unready before anything is evicted. Weaker than an
		// eviction: unready pods have many other causes.
		Name: "node-memory-pressure-unready",
		Cause: Side{Kind: kube.KindNode,
			Modes: []detection.Mode{
				detection.ModeMemoryPressure, detection.ModeMemory}},
		// A pod whose container was killed at its own limit is unready
		// because of that kill, whatever the node reports.
		Link: LinkRunsOn,
		Effect: Side{Kind: kube.KindPod,
			Modes: []detection.Mode{
				detection.ModeNotReady, detection.ModeProbe},
			Unless: []detection.Mode{detection.ModeOOMKilledLimit}},
		Prior: 0.55,
	},
	{
		// A pull or create the disk refused says so (nodeTextRows).
		Name:   "node-disk-pressure",
		Cause:  Side{Kind: kube.KindNode, Modes: nodeDiskModes},
		Link:   LinkRunsOn,
		Effect: podSide(detection.ModeEvicted, detection.ModeFailed),
		Prior:  0.6,
	},
	{
		Name: "node-pid-pressure",
		Cause: Side{Kind: kube.KindNode, Modes: []detection.Mode{
			detection.ModePIDPressure}},
		Link: LinkRunsOn,
		Effect: podSide(
			detection.ModeEvicted, detection.ModeFailed,
			detection.ModeCrashLoop),
		Prior: 0.6,
	},
	{
		// A rate of network card errors is weaker (nodeTextRows).
		Name: "node-network",
		Cause: Side{Kind: kube.KindNode, Modes: []detection.Mode{
			detection.ModeNetworkUnavailable, detection.ModeNetwork}},
		Link: LinkRunsOn,
		// A pod's own "networking cannot be set up" (ModeNetwork) is
		// the symptom a node out of addresses produces; a running
		// container is not (contradictions).
		Effect: podSide(
			detection.ModeNotReady, detection.ModeCreating,
			detection.ModeCreateError, detection.ModeProbe,
			detection.ModeCrashLoop, detection.ModeNetwork),
		Prior: 0.7,
	},
	{
		// The node is short of memory and the limits of its pods add up
		// to more than it has: a pod killed within its own limit was
		// killed for the node's sake. The finding exists only while the
		// node is short, never for the limits alone. Weaker than memory
		// pressure, which the kubelet states outright.
		Name: RuleNodeOvercommitted,
		Cause: Side{Kind: kube.KindNode, Modes: []detection.Mode{
			detection.ModeMemoryOvercommitted}},
		Link: LinkRunsOn,
		Effect: podSide(
			detection.ModeOOMKilledNode, detection.ModeEvicted,
			detection.ModeExitKilled, detection.ModeKilled),
		Prior: 0.5,
	},
}

// workloadRows cover rollouts and references.
var workloadRows = []Row{
	{
		// A new template explains pods that fail right after it.
		Name: RuleRollout,
		Cause: Side{Group: AnyGroup, Kind: AnyKind,
			Modes: []detection.Mode{ModeSpecChanged, ModeCreated}},
		Link: LinkOwns,
		// An evicted pod's exit is the eviction (evictedVerdicts).
		Effect: Side{Kind: kube.KindPod, Modes: podFailures,
			Unless: []detection.Mode{detection.ModeEvicted}},
		Prior: 0.7,
	},
	rolloutStartRow, rolloutInitRow,
	{
		// A new template explains the new pod that cannot be placed:
		// what it asks for or how it spreads is what the release set.
		Name: "rollout-unschedulable",
		Cause: Side{Group: AnyGroup, Kind: AnyKind,
			Modes: []detection.Mode{ModeSpecChanged}},
		Link: LinkOwns, Effect: Side{Kind: kube.KindPod,
			Signal: SignalSpread, Modes: []detection.Mode{
				detection.ModePending, detection.ModeUnschedulable}},
		Prior: 0.85,
	},
	{
		Name: RuleConfigMissingOrChanged,
		Cause: Side{Kind: kube.KindSecret, Modes: []detection.Mode{ModeMissing,
			ModeChanged, ModeKeyMissing, ModeWrongType}},
		// A Secret can be an image pull Secret: a pod that cannot
		// pull with a missing or rotated login fails with ImagePull.
		Link: LinkUses, Effect: podSide(
			append([]detection.Mode{detection.ModeImagePull},
				configModes...)...), Prior: 0.7,
	},
	{
		Name: RuleConfigMapMissingOrChanged,
		Cause: Side{Kind: kube.KindConfigMap, Modes: []detection.Mode{
			ModeMissing, ModeChanged, ModeKeyMissing}},
		Link: LinkUses, Effect: podSide(configModes...), Prior: 0.7,
	},
	{
		// A restart that loaded an edited ConfigMap or Secret: the
		// edit is all that differs, so however the new pods fail, it
		// is the cause.
		Name: RuleConfigMissingOrChanged,
		Cause: Side{Kind: kube.KindSecret,
			Modes: []detection.Mode{ModeLoadedByRestart}},
		Link: LinkUses, Effect: podSide(podFailures...), Prior: 0.8,
	},
	{
		Name: RuleConfigMapMissingOrChanged,
		Cause: Side{Kind: kube.KindConfigMap,
			Modes: []detection.Mode{ModeLoadedByRestart}},
		Link: LinkUses, Effect: podSide(podFailures...), Prior: 0.8,
	},
	{
		Name: "claim-not-usable",
		Cause: Side{Kind: kube.KindPVC, Modes: []detection.Mode{
			detection.ModeClaimFailed, detection.ModeVolume,
			detection.ModeVolumeFull,
			detection.ModeAttachFailed, detection.ModePending, ModeMissing,
			detection.ModeStuckDeleting}},
		Link: LinkMounts,
		Effect: podSide(
			detection.ModePending, detection.ModeUnschedulable,
			detection.ModeCreating, detection.ModeCrashLoop,
			detection.ModeCreateError, detection.ModeFailed,
			modeFailedMount, modeFailedAttach),
		Prior: 0.7,
	},
	{
		Name: "policy-restricts",
		Cause: Side{Kind: kube.KindNetworkPolicy, Modes: []detection.Mode{
			ModeChanged}},
		Link: LinkRestricts,
		// A policy drops packets: the failure must say that a call the
		// workload made got no answer. A refusal, a TLS error or a
		// name that does not exist came from a server that answered.
		Effect: Side{Kind: kube.KindPod, Signal: SignalUnanswered,
			Modes: []detection.Mode{detection.ModeCrashLoop,
				detection.ModeNotReady, detection.ModeProbe}},
		Prior: 0.6,
	},
}

// specificRows are the precise rows for the most common failures.
var specificRows = concatRows(nodeRows, workloadRows, clusterRows,
	[]Row{injectedImageRow},
	controlPlaneRows, apiLatencyRows, accessRows, dnsConfigRows,
	dnsServingRows, trafficRows,
	nodeLifecycleRows,
	operatorRows, workloadConfigRows, containerRows, calledRows, probeDegradedRows,
	unreadyCallerRows,
	backendAtZeroRows, []Row{storeRefusesRow, storeSaysRow}, gatewayRows,
	serviceCallRows, policyCallRows, livenessStartRows,
	impossibleSettingRows, dependencyLogRows,
	scalingRows, sharedRows, agentRows, preemptionRows, leaseRows, runConfigRows,
	missingServiceRows, removedServiceRows, peerRows, serviceDefectRows,
	isolationRows, loggedCallRows, meshCallRows, outsideRows, backendRejectsRows,
	relabeledRows,
	disruptedRows, calledPortRows,
	addressHolderRows, initWaitRows, ownLogRows,
	finalizerRows, storageRows, policyAdmitRows, nodeDegradedRows,
	componentRows, claimRows, helmRows, toolRows, toolChainRows,
	toolNamedRows)

func concatRows(groups ...[]Row) []Row {
	var out []Row
	for _, group := range groups {
		out = append(out, group...)
	}
	return out
}

// KindScheduling is the virtual entity of a scheduling constraint,
// named after the blocker the scheduler reported most.
const KindScheduling = rootcause.KindScheduling
