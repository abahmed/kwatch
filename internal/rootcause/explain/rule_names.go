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
	RuleOwnChange                    = "own-change"
	RuleConfigMissingOrChanged       = "config-missing-or-changed"
	RuleConfigMapMissingOrChanged    = "configmap-missing-or-changed"
	RuleRunConfigMapMissingOrChanged = "run-configmap-missing-or-changed"
	RuleRunSecretMissingOrChanged    = "run-secret-missing-or-changed"
	RuleFinalizerUnhandled           = "finalizer-unhandled"
	RuleFinalizerHandlerStopped      = "finalizer-handler-stopped"
	RuleExternalEndpointUnreachable  = "external-endpoint-unreachable"
	RuleExternalEndpointFailing      = "external-endpoint-failing"
	RuleExternalEndpointSlow         = "external-endpoint-slow"
	RuleExternalEndpointTLS          = "external-endpoint-tls"
	RulePolicyBlocksCall             = "policy-blocks-call"
	RuleMissingServiceCalled         = "missing-service-called"
	RuleMissingServiceConfigured     = "missing-service-configured"
	RuleDependencyRemoved            = "dependency-removed"
	RuleAccountMissingAtCreate       = "account-missing-at-create"
	RuleCalledServiceBackendsFailing = "called-service-backends-failing"
	RuleClaimNoStorageClass          = "claim-no-storage-class"
	RuleStorageClassMissing          = "storage-class-missing"
	RuleStorageClassMissingPending   = "storage-class-missing-pending"
	RuleStorageClassRejects          = "storage-class-rejects"
	RuleClaimPinsVolume              = "claim-pins-volume"
	RuleProvisionerDown              = "provisioner-down"
	RuleProvisionerDownPending       = "provisioner-down-pending"
	RuleNodeMemoryPressure           = "node-memory-pressure"
	RuleNodeOvercommitted            = "node-overcommitted"
	RuleVolumeHeldByPod              = "volume-held-by-pod"
	RuleVolumeHeldByNode             = "volume-held-by-node"
	RuleVolumeBoundElsewhere         = "volume-bound-elsewhere"
	RuleConversionWebhookDown        = "conversion-webhook-down"
	RuleWebhookRejects               = "webhook-rejects"
	RuleLivenessShorterThanStart     = "liveness-shorter-than-start"
	RuleLivenessKillsBeforeReady     = "liveness-kills-before-ready"
	RuleStartupBudgetTooShort        = "startup-budget-too-short"
	RuleProbePortMismatch            = "probe-port-mismatch"
	RuleHelmReleaseFailed            = "helm-release-failed"
	RuleNodeRefusesPods              = "node-refuses-pods"
	RuleNodeEndedPod                 = "node-ended-pod"
	RuleNodeKubeletSilent            = "node-kubelet-silent"
	RuleWebhookInjectsImage          = "webhook-injects-image"
	RuleWebhookInjectsRefused        = "webhook-injects-refused"
	RuleProducerFailing              = "producer-failing"
	RuleToolDependencyFailing        = "tool-dependency-failing"
	RuleToolControllerDown           = "tool-controller-down"
	RuleServiceProtocolMismatch      = "service-protocol-mismatch"
	RuleServiceNameIsAddress         = "service-name-is-address"
	RuleServiceFamilyMismatch        = "service-family-mismatch"
	RuleServiceTargetPortUnlistened  = "service-target-port-unlistened"
	RuleFinalizerHoldsAddresses      = "finalizer-holds-addresses"
	RuleClaimRestoresFromSnapshot    = "claim-restores-from-snapshot"
	RulePolicyIsolatesBackend        = "policy-isolates-backend"
	RuleAttacherDown                 = "attacher-down"
	RuleClaimSelectedNodeGone        = "claim-selected-node-gone"
	RuleNodeRemovedArch              = "node-removed-arch"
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
