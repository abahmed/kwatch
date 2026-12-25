package explain

import (
	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// Rows for shared cluster services.

// clusterRows cover shared services every workload depends on.
var clusterRows = concatRows(
	schedulerNamesRows(), memoryHogRows, resolverWorkloadRows, []Row{
		pullWithoutSecretRow, diskHogRow, accountNoGrantRow, roleShortRow,
		accountReplacedRow, apiThrottledRow, podSlotRow,
		leadershipLostRow,
		{
			Name: RuleRegistryRefuses,
			Cause: Side{Kind: kube.KindRegistry, Modes: []detection.Mode{
				pullAuth, pullRateLimit, pullServer, pullNetwork,
				pullStatus, pullRemoved, pullSilent}},
			Link: LinkPulls, Effect: podSide(detection.ModeImagePull), Prior: 0.7,
			MinCovered: 2,
		},
		{
			// A certificate the nodes reject is the registry's, however
			// many images fail: no image can cause it.
			Name: RuleRegistryRefuses,
			Cause: Side{Kind: kube.KindRegistry,
				Modes: []detection.Mode{pullTLS}},
			Link: LinkPulls, Effect: podSide(detection.ModeImagePull), Prior: 0.7,
		},
		{
			// The cluster DNS servers fail with the service they make
			// up: their crash is the cluster DNS outage, not a second
			// incident.
			Name: "cluster-dns-servers",
			Cause: Side{Kind: kindClusterDNS, Modes: []detection.Mode{
				detection.ModeUnavailable, detection.ModeActiveProbe,
				ModeResolution}},
			Link:   LinkContains,
			Effect: podSide(podFailures...),
			Prior:  0.7,
		},
		{
			// The DNS servers' Deployment that runs but never gets ready
			// is the same outage seen one level up.
			Name: "cluster-dns-server-workload",
			Cause: Side{Kind: kindClusterDNS, Modes: []detection.Mode{
				detection.ModeUnavailable, detection.ModeActiveProbe,
				ModeResolution}},
			Link: LinkContains,
			Effect: Side{Kind: kube.KindDeployment,
				Modes: []detection.Mode{detection.ModeNeverReady}},
			Prior: 0.7,
		},
		{
			Name: "cluster-dns-failing",
			Cause: Side{Kind: kindClusterDNS, Modes: []detection.Mode{
				detection.ModeUnavailable, detection.ModeActiveProbe,
				ModeResolution}},
			Link: LinkResolvesVia,
			Effect: Side{Kind: kube.KindPod, Modes: podFailures,
				Signal: SignalDNS},
			Prior: 0.7, InferredMinWorkloads: SharedMinWorkloads,
		},
		{
			Name: RuleWebhookRejects,
			Cause: Side{Group: AnyGroup, Kind: AnyKind,
				Modes: []detection.Mode{
					detection.ModeWebhook, detection.ModeNoEndpoints}},
			Link: LinkAdmits,
			Effect: Side{Group: AnyGroup, Kind: AnyKind,
				Modes: []detection.Mode{
					detection.ModeFailedCreate, detection.ModeReplicaFailure},
				Signal: SignalWebhook},
			Prior: 0.8,
		},
		{
			// Several webhooks calling one Service that does not exist fail
			// together; the missing Service is their one root. A single
			// webhook keeps its own root.
			Name: "webhook-backend-missing",
			Cause: Side{Kind: kube.KindService,
				Modes: []detection.Mode{ModeMissing}},
			Link: LinkServedBy,
			Effect: Side{Group: AnyGroup, Kind: AnyKind,
				Modes: []detection.Mode{detection.ModeWebhookBackendMissing}},
			Prior: 0.8, InferredMinWorkloads: SharedMinWorkloads,
		},
		{
			// An APIService whose Service does not exist ("service not
			// found") is unavailable for that reason alone.
			Name: "apiservice-backend-missing",
			Cause: Side{Kind: kube.KindService,
				Modes: []detection.Mode{ModeMissing}},
			Link: LinkServedBy,
			Effect: Side{Kind: kube.KindAPIService,
				Modes: []detection.Mode{detection.ModeAPIServiceUnavailable}},
			Prior: 0.8,
		},
		{
			Name: "metrics-api-down",
			Cause: Side{Kind: kube.KindAPIService,
				Modes: []detection.Mode{detection.ModeAPIServiceUnavailable,
					ModeMetricsUnserved}},
			Link: LinkServedBy,
			Effect: Side{Kind: kube.KindHPA,
				Modes: []detection.Mode{detection.ModeScalingNoMetrics}},
			Prior: 0.8, InferredMinWorkloads: SharedMinWorkloads,
		},
		{
			Name: "quota-exhausted",
			Cause: Side{Kind: kube.KindQuota,
				Modes: []detection.Mode{
					detection.ModeQuotaExhausted, detection.ModeQuota}},
			Link: LinkAdmits,
			Effect: Side{Group: AnyGroup, Kind: AnyKind,
				Modes: append([]detection.Mode{
					detection.ModeEndpointSlicesFailed,
					detection.ModeNotReconciling}, createModes...),
				Signal: SignalQuota},
			Prior: 0.8,
		},
		{
			// A pod waits for the claim of its ephemeral volume while the
			// namespace's quota is used up: the claim create is refused.
			Name: "quota-exhausted",
			Cause: Side{Kind: kube.KindQuota,
				Modes: []detection.Mode{detection.ModeQuotaExhausted}},
			Link: LinkAdmits,
			Effect: Side{Kind: kube.KindPod, Signal: SignalClaimWait,
				Modes: []detection.Mode{detection.ModePending,
					detection.ModeUnschedulable}},
			Prior: 0.8,
		},
		{
			Name: "scheduler-capacity",
			Cause: Side{Kind: KindScheduling,
				Modes: []detection.Mode{ModeRejectsNodes}},
			Link:   LinkSchedules,
			Effect: podSide(detection.ModePending, detection.ModeUnschedulable),
			Prior:  0.7,
		},
		{
			// The scheduler names a volume node affinity conflict: the
			// pod's claim is bound to a volume in a zone with no node for
			// it. The claim is the cause, not the scheduler.
			Name: "claim-pins-pod",
			Cause: Side{Kind: kube.KindPVC,
				Modes: []detection.Mode{ModeVolumePinned}},
			Link:   LinkMounts,
			Effect: podSide(detection.ModePending, detection.ModeUnschedulable),
			Prior:  0.8,
		},
		{
			// Several failing nodes of one zone: an outage, not one
			// broken node.
			Name: RowZoneFailing,
			Cause: Side{Kind: kube.KindZone, Modes: []detection.Mode{
				ModeMembersFailing}},
			Link: LinkContains, Effect: anything, Prior: 0.6,
			MinCovered: 2,
		},
		{
			// Several failing nodes of one pool: often a bad node image.
			Name: RowNodePoolFailing,
			Cause: Side{Kind: kube.KindNodePool,
				Modes: []detection.Mode{ModeMembersFailing}},
			Link: LinkContains, Effect: anything, Prior: 0.6,
			MinCovered: 2,
		},
	})

// Names of the rows that blame failing nodes, for the incident layer to
// recognise them.
const (
	// RowNodeNotReady blames one node that is not ready.
	RowNodeNotReady = "node-not-ready"
	// RowZoneFailing and RowNodePoolFailing blame a zone or a pool
	// with several failing nodes.
	RowZoneFailing     = "zone-failing"
	RowNodePoolFailing = "nodepool-failing"
)
