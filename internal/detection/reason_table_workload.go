package detection

import (
	"github.com/abahmed/kwatch/internal/detection/reasons"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// workloadReasons lists the workload, autoscaler, job and resource reasons.
// An entry marked trial() is new in the unreleased version and waits for
// the digest until it is promoted (docs/contributing-detector.md).
var workloadReasons = []ReasonInfo{
	reason(reasons.ProgressDeadlineExceeded, ModeRolloutStuck),
	reason(reasons.DeploymentUnavailable, ModeUnavailable),
	// Someone paused it on purpose and replicas keep serving: worth a
	// look in the digest, never an interruption.
	reason(reasons.DeploymentPausedEdit, ModePausedEdit).digest().trial(),
	reason(reasons.DeploymentReplicaFailure, ModeReplicaFailure),
	reason(reasons.ReplicaSetFailure, ModeReplicaFailure),
	reason(reasons.DaemonSetUnavailable, ModeUnavailable),
	reason(reasons.DaemonSetMisscheduled, ModeDaemonSetMisscheduled).
		digest(),
	reason(reasons.StsUnavailable, ModeUnavailable),
	// A pod made by hand holds the name its controller needs.
	reason(reasons.PodNameTaken, ModeNameTaken).digest().trial(),
	reason(reasons.ScalingDisabled, ModeScalingDisabled),
	reason(reasons.FailedGetResourceMetric, ModeScalingNoMetrics).digest().
		shown(kube.KindHPA),
	reason(reasons.FailedComputeMetricsReplicas, ModeScalingNoMetrics).
		shown(kube.KindHPA),
	reason(reasons.FailedGetScale, ModeScalingTargetMissing).shown(kube.KindHPA),
	// A condition reason only: the matching event is FailedRescale.
	reason(reasons.FailedUpdateScale, ModeScalingUpdateFailed),
	reason(reasons.HPAInvalidSelector, ModeScalingInvalidSelector).digest(),
	reason(reasons.HPAMaxedOut, ModeScalingMaxedOut).causeOnly(),
	reason(reasons.HPAScalingError, ModeScalingError),
	// A scale target that does not exist and a Ready node whose kubelet
	// kwatch cannot reach are worth a look; whatever fails because of
	// them is the incident.
	reason(reasons.HPATargetMissing, ModeScalingTargetMissing).digest(),
	reason(reasons.WorkloadNeverReady, ModeNeverReady),
	reason(reasons.ReadinessFlapping, ModeReadinessFlapping),
	reason(reasons.ReplicasFlapping, ModeReplicasFlapping).digest().
		trial(),
	reason(reasons.KubeletUnreachable, ModeKubeletUnreachable).digest(),
	reason(reasons.KwatchNetworkRestricted, ModeKwatchNetwork),
	reason(reasons.JobRunningLong, ModeJobRunningLong),
	reason(reasons.ScaledToZeroRouted, ModeScaledToZero),
	reason(reasons.JobFailed, ModeJobFailed),
	reason(reasons.JobDeadlineExceeded, ModeJobFailedDeadline),
	reason(reasons.JobBackoffLimitExceeded, ModeJobFailedBackoffLimit),
	reason(reasons.JobSuspended, ModeSuspended),
	reason(reasons.JobSchedulingBlocked, ModeJobSchedulingBlocked).trial(),
	reason(reasons.CronJobSuspended, ModeSuspended),
	reason(reasons.CronJobNotScheduled, ModeNotScheduling),
	reason(reasons.CronJobInvalidSchedule, ModeInvalidSchedule),
	reason(reasons.PdbViolation, ModeDisruptionBudget),
	reason(reasons.ImageDigestDrift, ModeImageDrift),
	reason(reasons.ReleaseRegression, ModeReleaseRegression),
	reason(reasons.LogErrorBurst, ModeErrorBurst),
	reason(reasons.LogCallsFailing, ModeLogCallFailing),
	reason(reasons.SharedServiceErrors, ModeSharedBackendErrors),
	// Pods stay Ready: worth a look, never a page.
	reason(reasons.LogServiceMissing, ModeLogServiceMissing).digest().
		trial(),
	reason(reasons.LeaseStale, ModeLeaseStale),
	reason(reasons.HelmReleaseFailed, ModeHelmReleaseFailed),
	reason(reasons.HelmReleaseStuck, ModeHelmReleaseStuck),
	reason(reasons.DeprecatedAPIInUse, ModeDeprecatedAPI),
	reason(reasons.APIServerErrors, ModeAPIServerErrors),
	reason(reasons.CoreDNSServfail, ModeDNSServfail),
	reason(reasons.ServiceAddressWrong, ModeServiceAddress),
	reason(reasons.CoreDNSSlow, ModeDNSSlow).digest().trial(),
	reason(reasons.NodePLEGSlow, ModePLEGSlow),
	// Evictions are the kubelet doing its job; the evicted pods are
	// the incidents. Idle objects are clutter, not failures.
	reason(reasons.NodeEvicting, ModeEvicting).digest(),
	reason(reasons.NodeConditionPrefix, ModeNodeCondition),
	reason(reasons.ServiceUnused, ModeUnused).digest(),
	reason(reasons.ClaimUnused, ModeUnused).digest(),
	reason(reasons.RiskPrefix, ModeRisk),
	reason(reasons.RiskNoReadinessProbe, ModeRiskNoReadinessProbe),
	reason(reasons.RiskNoMemoryLimit, ModeRiskNoMemoryLimit),
	reason(reasons.RiskMutableImageTag, ModeRiskMutableImageTag),
	reason(reasons.RiskSingleReplica, ModeRiskSingleReplica),
	reason(reasons.StatefulSetRolloutStuck, ModeStatefulSetRolloutStuck),
	reason(reasons.DaemonSetRolloutStuck, ModeStatefulSetRolloutStuck),
	reason(reasons.CronJobMissedRuns, ModeScheduleMissed),
	reason(reasons.CronJobBlocked, ModeScheduleBlocked),
	reason(reasons.CronJobRepeatedFailure, ModeScheduleRepeatedFailure),
	reason(reasons.CronJobLastRunFailed, ModeScheduleLastRunFailed),
	reason(reasons.CronJobNoRecentSuccess, ModeScheduleNoRecentSuccess),
	reason(reasons.LoadBalancerSyncFailed, ModeLoadBalancerSyncFailed),
	reason(reasons.IngressTLSSecretMissing, ModeIngressTLSSecretMissing),
	reason(reasons.IngressTLSNameMismatch,
		ModeIngressTLSNameMismatch).digest(),
	reason(reasons.IngressClassMissing, ModeIngressClassMissing),
	reason(reasons.PriorityClassMissing, ModeReferencePriorityClassMissing),
	reason(reasons.RuntimeClassMissing, ModeReferenceRuntimeClassMissing),
	// A budget selecting no pods protects nothing, but on a cluster that
	// scales workloads to zero it is the normal night: a digest line.
	reason(reasons.PdbSelectsNothing, ModeBudgetSelectsNothing).digest(),
	reason(reasons.PdbOverlap, ModeBudgetOverlap),
	reason(reasons.PdbSyncFailed, ModeBudgetSyncFailed),
	reason(reasons.PdbBlocksDrain, ModeBudgetBlocksDrain),
	reason(reasons.PodBlocksDrain, ModePodBlocksDrain).digest().trial(),
	reason(reasons.ResourceClaimUnallocated, ModeDeviceUnallocated),
	reason(reasons.FailedPrepareDynamicResources, ModeDevicePrepareFailed).
		event(Critical),
	reason(reasons.VolumeDetachFailure, ModeVolumeDetachFailed),
	reason(reasons.VolumeAttachWaiting, ModeVolumeAttachWaiting),
	reason(reasons.VolumeMultiAttach, ModeVolumeMultiAttach),
	reason(reasons.ProvisioningFailed, ModeVolumeProvisioningFailed).
		event(Warning),
	reason(reasons.FailedMapVolume, ModeVolumeMapFailed).event(Critical),
	reason(reasons.CertificateDenied, ModeCertificateDenied),
	reason(reasons.CertificateNotIssued, ModeCertificateNotIssued),
	reason(reasons.CRDNotEstablished, ModeCRDNotEstablished),
}
