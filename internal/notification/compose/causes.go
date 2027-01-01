package compose

import (
	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/rootcause"
	"github.com/abahmed/kwatch/internal/rootcause/explain"
)

// causeWording says in plain English what is wrong with a cause that
// has no finding of its own. Rule and mode identifiers never reach a
// reader; this table is where they become words.
type causeWording struct {
	// words follow the cause's name: "secret db-creds does not exist".
	words string
	// own marks a cause in the subject's own configuration: words are
	// then a whole clause about the subject ("its memory limit is too
	// low for normal use").
	own bool
}

// causeWords are keyed by the explain row that blamed the cause
// (rootcause.CauseRecord.Rule). A row missing here reads "is failing".
var causeWords = map[string]causeWording{
	"account-missing-at-create":      {words: "does not exist"},
	"apiserver-unavailable":          {words: "is not answering"},
	"component-pod-etcd":             {words: "is not running"},
	"component-pod-kube-scheduler":   {words: "is not running"},
	"apiservice-backend-missing":     {words: "does not exist"},
	"apiservice-unavailable":         {words: "is unavailable"},
	"backends-failing":               {words: "has no healthy backends"},
	"called-service-backend-changed": {words: "changed shortly before"},
	explain.RuleCalledServiceBackendAtZero: {
		words: "is scaled to 0 replicas"},
	"called-service-backends-failing": {words: "is failing"},
	explain.RuleStoreRefuses: {
		words: "refuses its own health check with the same error"},
	explain.RuleCalledServiceRejects: {words: "changed and rejects its callers"},
	explain.RuleGatewayConfigEdited:  {words: "changed shortly before"},
	explain.RuleDisruptedOnPurpose: {
		words: "is injecting a fault on purpose"},
	"called-service-no-endpoints": {words: "has no ready endpoints"},
	"autoscaling-limit": {
		words: "has reached its autoscaling limit"},
	explain.RuleLeadershipLost: {
		words: "stopped renewing their leader election leases"},
	"apiserver-throttles-clients": {
		words: "is rejecting their requests (too many requests)"},
	"owner-fills-pod-slots": {
		words: "fills every node to its pod limit with its new pods"},
	"autoscaler-flaps-replicas": {
		words: "keeps changing the replica count"},
	"scheduler-names-priority-class": {
		words: "never preempts, which leaves its pods waiting for room"},
	"scheduler-names-owner": {
		words: "has an old pod that still holds its single-pod volume claim"},
	"scheduler-names-claim": {
		words: "has no node with enough free storage"},
	"scheduler-names-affinity-target": {
		words: "has no ready pods for the waiting pod to be placed beside"},
	"scheduler-names-pinned-node": {
		words: "has no room for the pod pinned to it"},
	"scheduler-names-scarce-node": {
		words: "has none left of the resource the pod asks for"},
	"autoscaling-limit-unavailable": {
		words: "has reached its autoscaling limit"},
	"budget-blocks-drain": {words: "allows no eviction"},
	"certificate-expired": {words: "holds an expired certificate"},
	"claim-not-usable":    {words: "cannot be used"},
	"conversion-webhook-down": {
		words: "cannot convert its resources: its webhook backend does not exist"},
	"volume-bound-elsewhere": {
		words: "is already bound to a different claim"},
	"claim-pins-pod": {
		words: "is bound to a volume in a zone with no node for the pod"},
	"cluster-dns-failing": {words: "is not resolving names"},
	"cluster-dns-fails-probe": {
		words: "is not resolving names"},
	"dns-config-changed":  {words: "changed shortly before"},
	"dns-service-changed": {words: "changed shortly before"},
	"dns-role-changed": {
		words: "no longer grants the access it needs",
	},
	"cluster-dns-servers":          {words: "is not resolving names"},
	"dns-servers-not-resolving":    {words: "is not resolving names"},
	"cluster-dns-server-workload":  {words: "is not resolving names"},
	"config-missing-or-changed":    {words: "does not exist"},
	"configmap-missing-or-changed": {words: "does not exist"},
	"controller-failing": {
		words: "is down, so nothing processes their changes"},
	"custom-resource-failing": {words: "is not ready"},
	"ephemeral-limit-too-low": {own: true,
		words: "it writes more to local disk than its limit allows"},
	"etcd-unavailable": {words: "is unavailable"},
	"finalizer-handler-stopped": {
		words: "is not running, so it removes no finalizers"},
	"finalizer-unhandled": {words: "is never removed"},
	// The rows of a Job run word like the pod rows.
	"run-configmap-missing-or-changed": {words: "does not exist"},
	"run-secret-missing-or-changed":    {words: "does not exist"},
	// external-endpoint-failing is worded by endpointWords.
	"external-endpoint-failing":         {words: "cannot be reached"},
	explain.RuleExternalEndpointStopped: {words: "cannot be reached"},
	explain.RuleClusterEgressDown: {
		words: "gets no answer from several outside addresses"},
	"external-endpoint-unreachable": {words: "does not accept connections"},
	"external-endpoint-unready-callers": {
		words: "does not accept connections"},
	"external-endpoint-unavailable-callers": {
		words: "does not accept connections"},
	// helper-container-blocks-pod is worded by containerPhrase.
	"helper-container-blocks-pod": {words: "keeps failing and blocks its pod"},
	"init-waits-on-service":       {words: "has no ready endpoints"},
	// A Helm release blamed for its workloads states its own finding;
	// these words are only the fallback.
	explain.RuleToolDependencyMissing: {words: "does not exist"},
	explain.RuleToolNamesObject:       {words: "is not ready"},
	explain.RuleHelmReleaseWaited: {own: true,
		// The incident is the workload's; that Helm gave up on it is
		// not why it waits.
		words: fallbackCauseWords},
	explain.RuleHelmReleaseFailed: {
		words: "failed to install or upgrade, or is stuck"},
	"image-drift": {own: true,
		words: "its pods run different builds of the same image tag"},
	"liveness-shorter-than-start": {own: true,
		words: "its containers get too little time to start"},
	// log-names-dependency is worded by dependencyWords.
	"log-names-dependency": {own: true,
		words: "it cannot connect to a service it depends on"},
	// log-names-own-setup is worded by ownLogWords.
	explain.OwnLogRow: {words: "its own setup is wrong"},
	"liveness-kills-before-ready": {own: true,
		words: "its containers are not ready when liveness gives up"},
	"memory-over-request": {own: true,
		words: "its memory use is above what it requests"},
	"memory-limit-too-low": {own: true,
		words: "its memory limit is too low for normal use"},
	"metrics-api-down": {words: "is not serving metrics"},
	"lease-holder-failing": {
		words: "holds the Lease and is failing, so nobody renews it"},
	"namespace-terminating": {words: "is being deleted"},
	"node-degraded": {
		words: "is struggling and hurting the pods on it"},
	"node-disk-pressure":           {words: "is low on disk"},
	"node-memory-pressure":         {words: "is low on memory"},
	"node-memory-pressure-unready": {words: "is low on memory"},
	"node-network":                 {words: "has lost its network"},
	"node-agent-failing": {
		words: "serves every pod on that node and is failing"},
	"node-agent-named-by-error": {
		words: "serves every pod on that node and is failing"},
	"node-agent-absent": {
		words: "has no pod on the node the failing pods run on",
	},
	"node-not-ready":     {words: "is not ready"},
	"node-overcommitted": {words: "is overcommitted on memory"},
	"node-pid-pressure":  {words: "is short of process IDs"},
	"node-removed":       {words: "was removed"},
	"node-pulls-throttled": {
		words: "holds image pulls back under its kubelet's pull rate " +
			"limit (pull QPS exceeded); the kubelet retries them"},
	"node-removed-capacity": {
		words: "was removed and no other node has room"},
	explain.RuleNodeRemovedArch: {
		words: "was removed, and the pods moved to nodes with a CPU " +
			"their image is not built for"},
	"nodepool-failing":               {words: "is failing as a whole"},
	"preemptor":                      {words: "is preempting lower-priority pods"},
	"own-change":                     {words: "changed shortly before"},
	"owner-failing":                  {words: "is failing"},
	"policy-restricts":               {words: "blocks its traffic"},
	"policy-blocks-call":             {words: "blocks its traffic"},
	explain.RuleMeshPolicyDeniesCall: {words: "denies its requests"},
	explain.RuleProbePortMismatch: {own: true,
		words: "its probe checks a port the container does not listen on"},
	explain.RuleProbeProtocol: {own: true,
		words: "its probe uses another protocol than the port it checks " +
			"(such as HTTP on a gRPC or TLS port)"},
	explain.RuleCallsUnservedPort: {own: true,
		words: "it calls a port the Service does not have"},
	explain.RuleVolumeDenied: {own: true,
		words: "it has no permission to use files on its volume"},
	explain.RuleOwnResolver: {own: true,
		words: "its pods do not ask the cluster DNS (dnsPolicy or " +
			"dnsConfig), so they cannot find a Service by name"},
	"pull-without-secret": {own: true,
		words: "it names no image pull Secret, though other workloads " +
			"pull from the same registry with one"},
	"workload-fills-disks": {
		words: "fills the disks of the nodes it runs on, so pods on " +
			"those nodes are evicted"},
	"resolver-workload-failing": {
		words: "holds the resolver address that lookups time out on"},
	"workload-exhausts-memory": {
		words: "exhausts the memory of the nodes it runs on, which stop " +
			"reporting"},
	"account-has-no-grant": {
		words: "is named by no role binding, so nothing is granted to it"},
	"role-lacks-grant": {
		words: "does not grant the access its account is refused"},
	"account-replaced": {
		words: "was deleted and created again, which invalidates the " +
			"tokens of running pods"},
	"quota-exhausted": {words: "is used up"},
	"resource-claim-unallocated": {
		words: "has no device allocated, so its pod cannot start"},
	"pod-security-rejects": {
		words: "enforces a Pod Security level the new pods do not meet"},
	"limit-range-rejects": {
		words: "has bounds the new pods are outside of"},
	"tool-dependency-failing": {
		words: "is not ready, so the objects that depend on it fail too"},
	"tool-controller-down": {
		words: "is failing, so the objects it reconciles are not updated"},
	"producer-failing": {
		words: "fails to make the Secret the pods need"},
	"webhook-injects-refused": {
		words: "adds a container or volume to the new pods that their " +
			"namespace's Pod Security level refuses"},
	"admission-policy-denies":    {words: "denies the pods being created"},
	"rbac-change":                {words: "no longer grants the access it needs"},
	"registry-refuses":           {words: "refuses the image pulls"},
	"webhook-injects-image":      {words: "injects an image the pods cannot pull"},
	"rollout":                    {words: "rolled out a change shortly before"},
	"routed-missing":             {words: "does not exist"},
	"missing-service-called":     {words: "does not exist"},
	"missing-service-configured": {words: "does not exist"},
	"dependency-removed":         {words: "was removed"},
	// scheduler-capacity is worded by schedulingWords.
	"scheduler-capacity":    {words: "rejects every node"},
	"scheduler-unavailable": {words: "is down"},
	"self":                  {words: "is failing on its own"},
	// shared-node suspects what failing workloads have in common.
	"shared-node": {
		words: "is what the failing workloads have in common, though " +
			"it looks healthy"},
	"service-no-endpoints": {words: "has no ready endpoints"},
	// shared-failure-signature is worded by signatureLead.
	"shared-failure-signature": {
		words: "is what several workloads fail with"},
	"volume-held-by-pod": {words: "still holds the volume"},
	"volume-held-by-node": {
		words: "still has the volume attached"},
	"provisioner-down": {
		words: "runs the claim's provisioner and has no ready pods"},
	"provisioner-down-pending": {
		words: "runs the claim's provisioner and has no ready pods"},
	"claim-no-storage-class": {
		words: "sets no storage class and the cluster has no default one"},
	"storage-class-missing":         {words: "does not exist"},
	"storage-class-missing-pending": {words: "does not exist"},
	"claim-pins-volume": {
		words: "is bound to the volume whose deletion waits for it"},
	"attacher-down": {
		words: "runs the volume attacher the pods wait for and has no " +
			"ready pods"},
	"claim-selected-node-gone": {
		words: "waits on a selected node that no longer exists"},
	"claim-restores-from-snapshot": {
		words: "is restored from the snapshot whose deletion waits for it"},
	"storage-class-rejects": {
		words: "sets a secret or parameter its provisioner rejects"},
	"startup-budget-too-short": {own: true,
		words: "its containers get too little time to start"},
	"summary":                 {words: "is failing"},
	"used-missing":            {words: "does not exist"},
	"webhook-backend-missing": {words: "does not exist"},
	"webhook-rejects":         {words: "is rejecting requests"},
	"webhook-slows-api":       {words: "is slowing the API server"},
	"zone-failing":            {words: "is failing as a whole"},
	"node-kubelet-silent": {
		words: "has reported nothing on the pods bound to it"},
	"node-ended-pod": {words: "shut down and its kubelet ended the pod"},
	"shared-zone": {
		words: "has pods on its nodes failing the same way"},
	"shared-nodepool": {
		words: "has pods on its nodes failing the same way"},

	// Rows that blame a workload whose pods run but are not ready.
	"backends-not-ready": {
		words: "has pods that run but are not ready"},
	"called-service-backends-not-ready": {
		words: "has pods that run but are not ready"},
}

// ownCause reports a cause worded as a clause about the subject.
func ownCause(cause *rootcause.CauseRecord) bool {
	return cause != nil && causeWords[cause.Rule].own
}

// causeWordsFor is what follows the cause's name when it has no
// finding of its own.
func causeWordsFor(cause *rootcause.CauseRecord) string {
	if ownLogCause(cause) {
		return ownLogWords(cause)
	}
	return measuredGap(cause, tableWordsFor(cause))
}

func tableWordsFor(cause *rootcause.CauseRecord) string {
	if words, ok := registryWords(cause); ok {
		return words
	}
	if cause.Root.Kind == explain.KindExternalEndpoint &&
		cause.Rule != explain.RuleExternalEndpointUnreachable {
		return endpointWords(cause.Mode)
	}
	if words, ok := targetPortWords(cause); ok {
		return words
	}
	if claimFull(cause) {
		if cause.Mode == detection.ModeVolumeInodes {
			return "is out of inodes"
		}
		return "is out of space"
	}
	if words, ok := webhookCallWords[cause.Mode]; ok {
		return words
	}
	if dependencyLogCause(cause) {
		return dependencyWords(cause)
	}
	if words, ok := modalWords(cause); ok {
		return words
	}
	if cause.Mode == explain.ModeStoreSays && cause.SharedError != "" {
		return cause.SharedError
	}
	if cause.Rule == explain.RuleStoreRefuses && cause.SharedError != "" {
		return "refuses its own health check too, with " +
			quoted(cause.SharedError)
	}
	if wording, ok := causeWords[cause.Rule]; ok {
		return probeKindWords(cause, wording.words)
	}
	return fallbackCauseWords
}

// fallbackCauseWords follow the name of a cause kwatch has no words
// for.
const fallbackCauseWords = "is failing"

// pullClassOfMode names the pull class of the two registry modes whose
// lowercase name differs from it.
var pullClassOfMode = map[string]string{
	"ratelimit":   "rate-limit",
	"unreachable": "network",
}

// webhookCallWords say how a webhook the API server could not call
// fails, by explain's pseudo mode.
var webhookCallWords = map[detection.Mode]string{
	explain.ModeWebhookTimeout:    "times out on every call",
	explain.ModeWebhookCallFailed: "cannot be called",
	explain.ModeWebhookTLS:        "fails every call's TLS handshake",
}

// claimFull reports a volume claim blamed because it has no space left.
func claimFull(cause *rootcause.CauseRecord) bool {
	return cause != nil && cause.Root.Kind == kube.KindPVC &&
		(cause.Mode == detection.ModeVolumeFull ||
			cause.Mode == detection.ModeVolumeInodes)
}

// knownRule reports a cause whose rule has words in causeWords.
func knownRule(cause *rootcause.CauseRecord) bool {
	_, ok := causeWords[cause.Rule]
	return ok
}

// readableSummary reports a cause summary written for people. Explain
// always names its row, and its summary is for traces; a cause without
// a row was written by hand, and its summary is what to say.
func readableSummary(cause *rootcause.CauseRecord) bool {
	return cause.Rule == "" && cause.Summary != ""
}

// schedulingWords name a cluster-wide scheduling blocker, whose entity
// name is the scheduler's reason: "Insufficient cpu" becomes "no node
// has enough cpu". casePhrase words it with the other blockers.
func schedulingWords(id inventory.EntityID) string {
	return rootcause.SchedulingWords(id.Name, false)
}
