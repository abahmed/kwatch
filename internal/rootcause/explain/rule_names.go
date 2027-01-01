package explain

// Names of the rows other packages branch on. A cause record carries
// its row's name (rootcause.CauseRecord.Rule), and messages, incidents
// and pages choose their words by it. The rows themselves use these
// constants, so renaming a row renames every branch on it, and a test
// keeps each constant the name of exactly one row. Code outside this
// package compares a rule with these constants, never with a string.
const (
	RuleSelf                         = "self"
	RuleRegistryRefuses              = "registry-refuses"
	RuleNodeAgentAbsent              = "node-agent-absent"
	RuleRollout                      = "rollout"
	RuleBackendsFailing              = "backends-failing"
	RuleOwnChange                    = "own-change"
	RuleConfigMissingOrChanged       = "config-missing-or-changed"
	RuleConfigMapMissingOrChanged    = "configmap-missing-or-changed"
	RuleRunConfigMapMissingOrChanged = "run-configmap-missing-or-changed"
	RuleRunSecretMissingOrChanged    = "run-secret-missing-or-changed"
	RuleFinalizerUnhandled           = "finalizer-unhandled"
	RuleFinalizerHandlerStopped      = "finalizer-handler-stopped"
	RuleExternalEndpointUnreachable  = "external-endpoint-unreachable"
	RuleExternalEndpointFailing      = "external-endpoint-failing"
	// RuleCalledServiceRejects blames a release whose callers it no
	// longer serves.
	RuleCalledServiceRejects = "called-service-rejects"
	// RuleCalledServiceSilent blames a release since which the callers get
	// no answer, RuleCalledServiceConfigRejects a config the called
	// workload loaded, since which it turns its callers away.
	RuleCalledServiceSilent        = "called-service-silent"
	RuleCalledServiceConfigRejects = "called-service-config-rejects"
	// RuleCalledServiceJoined blames a new workload that a Service it was
	// not made for selects too, since when calls to it are refused.
	RuleCalledServiceJoined = "called-service-joined"
	// RuleDisruptedOnPurpose blames a tool that breaks pods on purpose.
	RuleDisruptedOnPurpose = "disrupted-on-purpose"
	// RuleExternalEndpointStopped blames an endpoint that one workload had
	// called fine, RuleClusterEgressDown the way out of the cluster.
	RuleExternalEndpointStopped      = "external-endpoint-stopped"
	RuleClusterEgressDown            = "cluster-egress-down"
	RuleExternalEndpointSlow         = "external-endpoint-slow"
	RuleExternalEndpointTLS          = "external-endpoint-tls"
	RulePolicyBlocksCall             = "policy-blocks-call"
	RuleReleaseDropsAllowedLabel     = "release-drops-allowed-label"
	RuleMissingServiceCalled         = "missing-service-called"
	RuleMissingServiceConfigured     = "missing-service-configured"
	RuleDependencyRemoved            = "dependency-removed"
	RuleAccountMissingAtCreate       = "account-missing-at-create"
	RuleCalledServiceBackendsFailing = "called-service-backends-failing"
	// RuleServiceNoEndpoints blames a Service without endpoints for what it
	// serves.
	RuleServiceNoEndpoints = "service-no-endpoints"
	// RuleCalledServiceBackendChanged blames a workload behind a called
	// Service that changed just before the call failed.
	RuleCalledServiceBackendChanged = "called-service-backend-changed"
	// RuleCalledServiceBackendAtZero blames a workload with zero replicas
	// behind a called Service.
	RuleCalledServiceBackendAtZero = "called-service-backend-at-zero"
	// RuleSchedulerNamesDownNode blames a node that is down for the pods
	// that wait for one and would fit it.
	RuleSchedulerNamesDownNode = "scheduler-names-down-node"
	// RuleStoreRefuses blames a store whose own probe is refused with the
	// words its callers fail with.
	RuleStoreRefuses                = "store-refuses-callers"
	RuleClaimNoStorageClass         = "claim-no-storage-class"
	RuleStorageClassMissing         = "storage-class-missing"
	RuleStorageClassMissingPending  = "storage-class-missing-pending"
	RuleStorageClassRejects         = "storage-class-rejects"
	RuleClaimPinsVolume             = "claim-pins-volume"
	RuleProvisionerDown             = "provisioner-down"
	RuleProvisionerDownPending      = "provisioner-down-pending"
	RuleNodeMemoryPressure          = "node-memory-pressure"
	RuleNodeOvercommitted           = "node-overcommitted"
	RuleVolumeHeldByPod             = "volume-held-by-pod"
	RuleVolumeHeldByNode            = "volume-held-by-node"
	RuleVolumeBoundElsewhere        = "volume-bound-elsewhere"
	RuleVolumeReportedFaulty        = "volume-reported-faulty"
	RuleNodeNetworkFault            = "node-network-fault"
	RuleNodeCannotStartPods         = "node-cannot-start-pods"
	RuleNodeNoPodAddress            = "node-no-pod-address"
	RuleCalledServiceChanged        = "called-service-changed"
	RuleConversionWebhookDown       = "conversion-webhook-down"
	RuleWebhookRejects              = "webhook-rejects"
	RuleLivenessShorterThanStart    = "liveness-shorter-than-start"
	RuleLivenessKillsBeforeReady    = "liveness-kills-before-ready"
	RuleStartupBudgetTooShort       = "startup-budget-too-short"
	RuleProbePortMismatch           = "probe-port-mismatch"
	RuleProbeProtocol               = "probe-wrong-protocol"
	RuleOwnResolver                 = "own-resolver"
	RuleVolumeDenied                = "volume-denied"
	RuleCallsUnservedPort           = "calls-unserved-port"
	RuleHelmReleaseFailed           = "helm-release-failed"
	RuleHelmReleaseWaited           = "helm-release-waited-for-pods"
	RuleGatewayConfigEdited         = "gateway-config-edit-fails-requests"
	RuleToolNamesObject             = "tool-names-object"
	RuleNodeRefusesPods             = "node-refuses-pods"
	RuleNodeEndedPod                = "node-ended-pod"
	RuleNodeKubeletSilent           = "node-kubelet-silent"
	RuleWebhookInjectsImage         = "webhook-injects-image"
	RuleWebhookInjectsRefused       = "webhook-injects-refused"
	RuleProducerFailing             = "producer-failing"
	RuleToolDependencyFailing       = "tool-dependency-failing"
	RuleToolDependencyMissing       = "tool-dependency-missing"
	RuleToolControllerDown          = "tool-controller-down"
	RuleServiceProtocolMismatch     = "service-protocol-mismatch"
	RuleServiceNameIsAddress        = "service-name-is-address"
	RuleServiceFamilyMismatch       = "service-family-mismatch"
	RuleServiceTargetPortUnlistened = "service-target-port-unlistened"
	RuleFinalizerHoldsAddresses     = "finalizer-holds-addresses"
	RuleClaimRestoresFromSnapshot   = "claim-restores-from-snapshot"
	RulePolicyIsolatesBackend       = "policy-isolates-backend"
	RuleAttacherDown                = "attacher-down"
	RuleClaimSelectedNodeGone       = "claim-selected-node-gone"
	RuleNodeRemovedArch             = "node-removed-arch"
	// RuleLeadershipLost blames the API server for the programs that
	// stopped at once because it renewed none of their leases.
	RuleLeadershipLost = "apiserver-renews-no-leases"
	// RuleAPIServerThrottles blames a throttling API server for the
	// workloads whose calls it refuses (api_throttled.go).
	RuleAPIServerThrottles = "apiserver-throttles-clients"
	// RuleOwnerFillsPodSlots blames the workload whose new pods fill
	// every node to its pod limit (pod_slots.go).
	RuleOwnerFillsPodSlots = "owner-fills-pod-slots"
)

// RuleCalledServiceBackendsSaturated blames a workload behind a called
// Service whose pods are ready while its metrics show it saturated
// (metric_evidence.go). It has a block of its own so its length does not
// realign the block above.
const RuleCalledServiceBackendsSaturated = "called-service-backends-saturated"

// RuleMeshPolicyDeniesCall blames a mesh or CNI policy whose written
// rules deny a call the failing pods make (virtual_mesh_calls.go).
const RuleMeshPolicyDeniesCall = "mesh-policy-denies-call"

// The rows of unready callers (virtual_unready_callers.go): an endpoint
// that fails kwatch's probe, blamed for the running, unready pods and the
// workloads short of replicas that are configured to call it. A block of
// their own keeps their length from realigning the block above.
const (
	RuleExternalEndpointUnreadyCallers     = "external-endpoint-unready-callers"
	RuleExternalEndpointUnavailableCallers = "external-endpoint-" +
		"unavailable-callers"
	RuleClusterDNSFailsProbe = "cluster-dns-fails-probe"
)

// RuleCertificateExpired blames a Secret whose certificate expired for
// the pods that fail on it (table_rows_traffic.go, cert_expiry.go).
const RuleCertificateExpired = "certificate-expired"

// RuleMemoryLimitTooLow blames a container's own memory limit
// (self_config.go, self_container.go). A block of its own keeps its
// length from realigning the blocks above.
const RuleMemoryLimitTooLow = "memory-limit-too-low"
