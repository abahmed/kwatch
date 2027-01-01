package scenarios

import (
	"encoding/json"
	"flag"
	"time"

	"github.com/abahmed/kwatch/internal/replay"
)

var update = flag.Bool("update", false,
	"rewrite the scenario logs and expectations in testdata")

// scenarioStart is when every labelled scenario begins. Nothing depends on
// the date; a fixed one keeps the logs byte-for-byte reproducible.
var scenarioStart = time.Date(2026, 9, 29, 10, 0, 0, 0, time.UTC)

// Expected roots that are not entities.
const (
	// rootUnknown expects an incident that states no cause: nothing may
	// be blamed.
	rootUnknown = "unknown"
)

// expectation is the label of one scenario, committed next to its log as
// <name>.expect.json.
type expectation struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	// Root is the entity the first incident must end rooted at, as
	// "kind/namespace/name", or "unknown" when it must state no cause.
	// Empty only for a scenario that must stay quiet.
	Root string `json:"root,omitempty"`
	// OtherRoots are roots of further, independent incidents the scenario
	// must also report, each as its own incident.
	OtherRoots []string `json:"otherRoots,omitempty"`
	// Tier is the expected delivery tier of the first incident.
	Tier string `json:"tier,omitempty"`
	// BootHeld marks a scenario whose first message is held on purpose
	// by a start grace: a node's boot, or kwatch's own start. It is
	// measured by its own gate, not the general first-message gate.
	BootHeld bool `json:"bootHeld,omitempty"`
	// DeletionHeld marks a scenario whose first message is a stuck
	// deletion that began while kwatch watched: the deletion grace
	// holds it on purpose. It is measured by its own gate, and
	// TestDeletionHeldIsAStuckDeletion checks the label.
	DeletionHeld bool `json:"deletionHeld,omitempty"`
	// MaxMessages bounds every message the scenario may produce.
	MaxMessages int `json:"maxMessages"`
	// MaxPages bounds the paging alerts the scenario may raise. Zero
	// takes one per expected root: one page per outage.
	MaxPages int `json:"maxPages,omitempty"`
	// Alone marks a multi-node outage studied by itself: the staging day
	// does not mix it in, as its messages would crowd one hour.
	Alone bool `json:"alone,omitempty"`
	// Unrelated lists roots of real incidents about other entities that
	// may be heard before the failing workload's own (a node under
	// pressure next to a bad rollout). They are not counted as the
	// first incident when the first root is judged; their messages
	// still count against the budget, and they may not be blamed.
	Unrelated []string `json:"unrelated,omitempty"`
	// MustNotBlame lists entities no stated cause may name.
	MustNotBlame []string `json:"mustNotBlame,omitempty"`
	// RevisesRoot opts a scenario out of the "right root at every
	// message" gates: its story is a legitimate revision, so an early
	// message may state a root that a later one replaces. The final
	// root is still judged.
	RevisesRoot bool `json:"revisesRoot,omitempty"`
	// Ambiguous marks evidence that cannot separate the expected root
	// from a rival. A wrong root stated at likely confidence is only
	// tolerated while the cause names that rival, a hedge.
	Ambiguous bool `json:"ambiguous,omitempty"`
	// Hidden lists kinds kwatch never syncs, as when its RBAC lacks the
	// permission. Detectors skip them and the engine names the blind
	// spot instead of saying an object does not exist.
	Hidden []string `json:"hidden,omitempty"`
	// Quiet scenarios must produce no message at all.
	Quiet bool `json:"quiet,omitempty"`
	// SyncAfter, when set, signals that every source synced this long
	// after the start, as a cold start of kwatch does.
	SyncAfter duration `json:"syncAfter,omitempty"`
	// Tail is how long the replay runs after the last observation. Zero
	// takes the replay default.
	Tail duration `json:"tail,omitempty"`
}

// roots lists every expected root, the first incident's first.
func (e expectation) roots() []string {
	if e.Quiet {
		return nil
	}
	return append([]string{e.Root}, e.OtherRoots...)
}

// options returns the replay options the scenario needs.
func (e expectation) options(start time.Time) replay.Options {
	opts := replay.Options{Tail: time.Duration(e.Tail)}
	if e.SyncAfter > 0 {
		opts.SyncAt = start.Add(time.Duration(e.SyncAfter))
	}
	return opts
}

// duration is a time.Duration written as "90s" in expectation files.
type duration time.Duration

func (d duration) MarshalJSON() ([]byte, error) {
	return json.Marshal(time.Duration(d).String())
}

func (d *duration) UnmarshalJSON(data []byte) error {
	var text string
	if err := json.Unmarshal(data, &text); err != nil {
		return err
	}
	parsed, err := time.ParseDuration(text)
	*d = duration(parsed)
	return err
}

// scenario is one labelled case: the label and the generator that records
// what the cluster shows.
type scenario struct {
	expect expectation
	build  func(c *cluster)
}

// library returns every labelled scenario in a fixed order.
func library() []scenario {
	var out []scenario
	for _, group := range [][]scenario{
		workloadScenarios(), releaseReportScenarios(), configScenarios(),
		selfCauseScenarios(), ownSetupScenarios(), silentCallScenarios(),
		stuckReleaseScenarios(), releaseSettingScenarios(),
		gitOpsAppScenarios(),
		revisionRollbackScenarios(), rollbackEvidenceScenarios(),
		endedLinkScenarios(),
		droppedCallScenarios(),
		nodeScenarios(),
		clusterScenarios(), schedulingScenarios(), lifecycleScenarios(),
		controlPlaneScenarios(), accessScenarios(), trafficScenarios(),
		portScenarios(), initWaitScenarios(),
		certificateScenarios(), nodeLifecycleScenarios(),
		operatorScenarios(), workloadConfigScenarios(),
		containerScenarios(), borderlineScenarios(),
		borderlineTrafficScenarios(), storageScenarios(),
		admissionScenarios(), webhookTLSScenarios(), webhookReachScenarios(),
		policyAdmissionScenarios(), policyToolScenarios(),
		meshPolicyScenarios(),
		nodeDegradedScenarios(), nodeSignalScenarios(),
		nodeAgentScenarios(), csiRegistrationScenarios(),
		kubeletCertScenarios(),
		apiThrottlingScenarios(), coverageScenarios(),
		builtinKindScenarios(),
		loadBalancerScenarios(),
		trafficBackendScenarios(),
		autoscalingScenarios(), sharedErrorScenarios(), outsideScenarios(),
		memoryScenarios(), itbenchScenarios(), chaosScenarios(),
		measuredScenarios(),
		startStateScenarios(), newWorkloadScenarios(),
		quotaServiceScenarios(), nodeServiceScenarios(),
		wrongAddressScenarios(),
		crossedRouteScenarios(),
		gatewayScenarios(),
		slowRequestScenarios(),
		objectAlertScenarios(),
		endpointStartScenarios(),
		logsOnlyScenarios(), dependencyLogScenarios(),
		commonFactorScenarios(), coOnsetScenarios(), dependencyScenarios(),
		unreadyCallerScenarios(),
		dependencyConfigScenarios(), logBurstScenarios(),
		logReadScenarios(),
		userReachScenarios(), blastOverlapScenarios(),
		resolveCauseScenarios(), bootScenarios(),
		bootEndpointScenarios(),
		releaseScenarios(), metricsHPAScenarios(), nodeFlapScenarios(),
		nodePinnedScenarios(), errorDictionaryScenarios(),
		recentChangeScenarios(), fixAttemptScenarios(),
		flipScenarios(), unschedulableQuantifiedScenarios(),
		articleScenarios(),
		schedulingFitScenarios(), jobBlockedScenarios(),
		readyNeverScenarios(), readyZeroScenarios(), probeLogScenarios(),
		readinessOutageScenarios(),
		kindOnlyScenarios(), youngNodeScenarios(),
		logMissingScenarios(),
		nodeClearedScenarios(),
		startRuleScenarios(), wordingRuleScenarios(),
		namespaceOutageScenarios(),
		reopenScenarios(), jobLongScenarios(), scaleZeroScenarios(),
		pageUnchangedScenarios(),
		firstRolloutScenarios(), commandCallScenarios(),
		{ingressTwoMissing()},
		usageHistoryScenarios(), nodeOOMScenarios(),
		selfCreatedScenarios(), fixRolloutScenarios(),
		oomVerdictScenarios(), namespaceDeleteScenarios(),
		namespaceBootstrapScenarios(),
		nameMatchScenarios(), namedMissingScenarios(),
		addressCallScenarios(),
		probeThrottleScenarios(),
		kwatchViewScenarios(), escalationScenarios(),
		crashReplaceScenarios(), metricsBlipScenarios(),
		digestFlapScenarios(), deprecatedAPIScenarios(),
		upgradeReadinessScenarios(),
		controlPlaneLoadScenarios(),
		serviceCallScenarios(), evidenceGapScenarios(),
		metricEvidenceScenarios(),
		chainScenarios(), impactScenarios(),
		rolloutHoldScenarios(), releaseFailedScenarios(),
		baselineScenarios(),
		counterfactualScenarios(), revisionDiffScenarios(),
		ackScenarios(), recurringScenarios(),
		configVersionScenarios(), wakeScenarios(), ongoingScenarios(),
		archScenarios(), archSplitScenarios(), ipScenarios(),
		preemptionScenarios(),
		graceKillScenarios(),
		flappingScenarios(), missingServiceScenarios(),
		livenessStartScenarios(),
		livenessCascadeScenarios(),
		stuckScenarios(),
		replacedFindingScenarios(), sandboxBlipScenarios(),
		upstreamReasonScenarios(), warningHealthyScenarios(),
		crashCycleScenarios(), nodeChurnScenarios(),
		dependencyRemovedScenarios(), unsaidLookupScenarios(),
		ownServiceScenarios(),
		morningSandboxScenarios(),
		nodeStartScenarios(),
		ambiguousScenarios(), reachScenarios(), groupingScenarios(),
		detectionAScenarios(),
		detectionBScenarios(),
		pagingScenarios(),
		rcaPathScenarios(),
		rcaEvidenceScenarios(),
		adversarialScenarios(),
		// Added last so the staging day keeps every earlier
		// scenario's place.
		backendNotReadyScenarios(), attachmentDetachScenarios(),
		inUseDeleteScenarios(), livenessKindScenarios(),
		releaseRescheduledScenarios(), transientStartScenarios(),
		oldProblemScenarios(), scalingWaveScenarios(), hpaNoReadyScenarios(),
		configExposureScenarios(), pullSecretAbsentScenarios(),
		batchNormalScenarios(), statefulSetScaleScenarios(),
		coldStartScenarios(),
		cpuCappedScenarios(), pullQPSScenarios(), releaseCheckScenarios(),
		probeAnswerScenarios(), nodeAbsorbScenarios(),
		helmScenarios(), memoryContextScenarios(),
		releaseUndoScenarios(), finalizerOldScenarios(),
		changeSourceScenarios(), helmWorkloadScenarios(),
		helmOldScenarios(),
		nodeRemovalTieScenarios(), expectedChurnScenarios(),
		gapSchedScenarios(), gapNodeAScenarios(), gapNodeBScenarios(),
		gapStorageScenarios(), gapStartScenarios(), gapSpecScenarios(),
		gapClusterScenarios(),
		gap2Scenarios(), gap3Scenarios(),
		gap4aScenarios(), gap4bScenarios(),
		gap5aScenarios(), gap5bScenarios(), gap67Scenarios(),
		gap10Scenarios(), netpolAcmeScenarios(),
		gap17Scenarios(), gap24Scenarios(),
		removedControllerScenarios(), removedInstallScenarios(),
		slowRecurrenceScenarios(), poolLateOnsetScenarios(),
		selectorPoolScenarios(), initCrashPageScenarios(),
		registryUnexplainedScenarios(),
		negativeQuotaScenarios(), negativePolicyScenarios(),
		negativeMeshPolicyScenarios(),
		negativeNodeScenarios(),
		negativeWorkloadScenarios(),
		negativeReleaseScenarios(),
		negativeGroupScenarios(),
		negativeCertificateScenarios(),
		backendsPinnedScenarios(), pinRuleScenarios(),
		weightSurvivorScenarios(),
		provisionerOrderScenarios(), dependencyProbeScenarios(),
		deadRuleScenarios(),
		webAScenarios(), webBScenarios(), liveScenarios(),
		liveCallScenarios(), initMemoryScenarios(),
		hpaBackendLateScenarios(), ownStatefulSetScenarios(),
		nodeReplacedScenarios(), oomLongRunScenarios(),
		nodeLookalikeScenarios(), textLookalikeScenarios(),
		ruleEvidenceScenarios(),
		operatorRowScenarios(), storageRowScenarios(),
		webhookNodeDatingScenarios(),
		detectorHoldScenarios(),
	} {
		out = append(out, group...)
	}
	return out
}

// generate records a scenario into a log. suffix makes every name unique
// when the scenario runs as one instance of many.
func (s scenario) generate(start time.Time, suffix string) replay.Log {
	c := newCluster(start, suffix)
	s.build(c)
	return c.log()
}
