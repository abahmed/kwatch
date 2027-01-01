# Kubernetes coverage

This page is generated from code by `go run ./cmd/coveragedocs`;
do not edit it by hand. It lists which Kubernetes resources kwatch watches
and how, and which failure modes the detectors can raise. For how findings
become incidents, see [architecture](./architecture.md).

## Resources

Watch modes: `full` keeps the whole object, `hashed` keeps a content hash, `status` keeps status only, `metadata` keeps metadata only, `excluded` is not watched.

| Kind | Group | Watch mode |
|:--|:--|:--|
| APIService | apiregistration.k8s.io | status |
| BackendTLSPolicy | gateway.networking.k8s.io | status |
| CSIDriver | storage.k8s.io | metadata |
| CSINode | storage.k8s.io | metadata |
| CSIStorageCapacity | storage.k8s.io | metadata |
| CertificateSigningRequest | certificates.k8s.io | status |
| ClusterRole | rbac.authorization.k8s.io | status |
| ClusterRoleBinding | rbac.authorization.k8s.io | status |
| ClusterTrustBundle | certificates.k8s.io | metadata |
| ConfigMap | core | hashed |
| ControllerRevision | apps | status |
| CronJob | batch | full |
| CustomResourceDefinition | apiextensions.k8s.io | status |
| DaemonSet | apps | full |
| Deployment | apps | full |
| DeviceClass | resource.k8s.io | metadata |
| DeviceTaintRule | resource.k8s.io | status |
| EndpointSlice | discovery.k8s.io | full |
| Endpoints | core | excluded |
| Event | core | full |
| Event | events.k8s.io | excluded |
| FlowSchema | flowcontrol.apiserver.k8s.io | status |
| GRPCRoute | gateway.networking.k8s.io | status |
| Gateway | gateway.networking.k8s.io | status |
| GatewayClass | gateway.networking.k8s.io | status |
| HTTPRoute | gateway.networking.k8s.io | status |
| HorizontalPodAutoscaler | autoscaling | full |
| IPAddress | networking.k8s.io | metadata |
| Ingress | networking.k8s.io | full |
| IngressClass | networking.k8s.io | metadata |
| Job | batch | full |
| KwatchConfig | kwatch.abahmed.dev | excluded |
| Lease | coordination.k8s.io | metadata |
| LeaseCandidate | coordination.k8s.io | metadata |
| LimitRange | core | full |
| ListenerSet | gateway.networking.k8s.io | status |
| MutatingAdmissionPolicy | admissionregistration.k8s.io | status |
| MutatingAdmissionPolicyBinding | admissionregistration.k8s.io | metadata |
| MutatingWebhookConfiguration | admissionregistration.k8s.io | full |
| Namespace | core | full |
| NetworkPolicy | networking.k8s.io | full |
| Node | core | full |
| PersistentVolume | core | full |
| PersistentVolumeClaim | core | full |
| Pod | core | full |
| PodDisruptionBudget | policy | full |
| PodGroup | scheduling.k8s.io | status |
| PodTemplate | core | metadata |
| PriorityClass | scheduling.k8s.io | metadata |
| PriorityLevelConfiguration | flowcontrol.apiserver.k8s.io | status |
| ReferenceGrant | gateway.networking.k8s.io | status |
| ReplicaSet | apps | full |
| ReplicationController | core | status |
| ResourceClaim | resource.k8s.io | status |
| ResourceClaimTemplate | resource.k8s.io | metadata |
| ResourceQuota | core | full |
| ResourceSlice | resource.k8s.io | metadata |
| Role | rbac.authorization.k8s.io | status |
| RoleBinding | rbac.authorization.k8s.io | status |
| RuntimeClass | node.k8s.io | metadata |
| Secret | core | hashed |
| Service | core | full |
| ServiceAccount | core | full |
| ServiceCIDR | networking.k8s.io | status |
| StatefulSet | apps | full |
| StorageClass | storage.k8s.io | full |
| StorageVersionMigration | storagemigration.k8s.io | status |
| TCPRoute | gateway.networking.k8s.io | status |
| TLSRoute | gateway.networking.k8s.io | status |
| UDPRoute | gateway.networking.k8s.io | status |
| ValidatingAdmissionPolicy | admissionregistration.k8s.io | status |
| ValidatingAdmissionPolicyBinding | admissionregistration.k8s.io | metadata |
| ValidatingWebhookConfiguration | admissionregistration.k8s.io | full |
| VolumeAttachment | storage.k8s.io | full |
| VolumeAttributesClass | storage.k8s.io | metadata |
| VolumeSnapshot | snapshot.storage.k8s.io | status |
| VolumeSnapshotClass | snapshot.storage.k8s.io | status |
| VolumeSnapshotContent | snapshot.storage.k8s.io | status |
| Workload | scheduling.k8s.io | metadata |

Helm's release Secrets (type `helm.sh/release.v1`) are left out of the Secret watch and watched for their labels only (`metadata`), never their payload; with `watch.secrets: false` they are not watched either.

## Tools

kwatch reads these tools when they are installed, as evidence for its own incidents; a tool's object also alerts when it reports that it fails. `/health` lists the installed ones under `coverage.tools` as `read`, or `not_readable` when kwatch's role cannot list their kinds. The default role grants read-only list/watch on the kinds below; `rbac.tools=false` leaves them out. Gatekeeper constraints have a kind per template, which no fixed role can name: they are read with `rbac.mode=full`. A metrics or log backend kwatch found but may not read without credentials is listed as `needs_config` (see `observability` in the configuration).

| Tool | API group | What kwatch reads |
|:--|:--|:--|
| Argo CD | argoproj.io | the workloads each application manages; the commits each application deployed; whether each application is failing |
| Argo Rollouts | argoproj.io | whether each rollout is failing; whether each analysisrun is failing |
| AWS Controllers for Kubernetes | services.k8s.aws | the secret or configmap each fieldexport makes |
| cert-manager | cert-manager.io | the secret each certificate makes |
| Chaos Mesh | chaos-mesh.org | the pods each chaos experiment acts on |
| CloudNativePG | postgresql.cnpg.io | whether each cluster is failing |
| Config Connector | iam.cnrm.cloud.google.com | the secret each iamserviceaccountkey makes |
| Contour | projectcontour.io | whether each httpproxy is failing |
| Crossplane | pkg.crossplane.io | the secret each object of any group that names one in spec.writeConnectionSecretToRef makes |
| Elastic Cloud on Kubernetes | elasticsearch.k8s.elastic.co | whether each elasticsearch is failing |
| Elastic Cloud on Kubernetes (Kibana) | kibana.k8s.elastic.co | whether each kibana is failing |
| External Secrets Operator | external-secrets.io | the secret each externalsecret makes |
| Flagger | flagger.app | whether each canary is failing |
| Flux (HelmRelease) | helm.toolkit.fluxcd.io | the Helm release each helmrelease installs; the source each helmrelease reads; the chart versions each helmrelease deployed |
| Flux (Kustomization) | kustomize.toolkit.fluxcd.io | the commits each kustomization deployed |
| Flux (sources) | source.toolkit.fluxcd.io | the repository each gitrepository names |
| Karpenter | karpenter.sh | whether each nodepool is failing; whether each nodeclaim is failing |
| KEDA | keda.sh | whether each scaledobject is failing; whether each scaledjob is failing |
| Kyverno | kyverno.io | the policy its refusals name |
| Longhorn | longhorn.io | whether each volume is failing |
| MongoDB Community Operator | mongodbcommunity.mongodb.com | whether each mongodbcommunity is failing |
| OPA Gatekeeper | templates.gatekeeper.sh | the policy its refusals name |
| Percona Server for MongoDB Operator | psmdb.percona.com | whether each perconaservermongodb is failing |
| Percona XtraDB Cluster Operator | pxc.percona.com | whether each perconaxtradbcluster is failing |
| Postgres Operator | acid.zalan.do | whether each postgresql is failing |
| Rook Ceph | ceph.rook.io | whether each cephcluster is failing |
| Sealed Secrets | bitnami.com | the secret each sealedsecret makes |
| Secrets Store CSI driver | secrets-store.csi.x-k8s.io | the secretproviderclass each pod volume names |
| system-upgrade-controller | upgrade.cattle.io | the nodes each upgrade plan acts on |
| tofu-controller | infra.contrib.fluxcd.io | the secret each terraform makes |
| Traefik | traefik.io | the services each ingressroute routes to; the services each ingressroutetcp routes to; the services each ingressrouteudp routes to |
| Traefik (legacy API) | traefik.containo.us | the services each ingressroute routes to; the services each ingressroutetcp routes to; the services each ingressrouteudp routes to |
| Vault Secrets Operator | secrets.hashicorp.com | the secret each vaultstaticsecret makes; the secret each vaultdynamicsecret makes; the secret each vaultpkisecret makes |

Any other custom resource is read too when its CRD declares a printer column named Status, State, Phase, Health or Ready that points under `.status`: a value of Failed, Failure, Error, Errored, Degraded, Invalid, CrashLoopBackOff, Unhealthy, red or HEALTH_ERR counts as not ready, with the sibling Message or Reason column as the explanation. A kind that reports a Ready condition, or has an entry above, is read from that instead.

## Failure modes

Health is taken from the severity each detector assigns: warning is degraded, critical is failing; `varies` means the severity depends on the observation.

| Mode | Health | Reasons | Detectors |
|:--|:--|:--|:--|
| APIServer.Errors | varies | `APIServerErrors` | `controlplane` |
| APIServer.Throttling | degraded | `APIServerThrottling` | `control_plane_load` |
| APIServiceUnavailable | varies | `APIServiceFailure` | `custom` |
| ActiveProbe | failing | `ActiveProbeFailure` | `active_probe` |
| ActiveProbe.Latency | varies | `ActiveProbeLatency` | `active_probe` |
| Admission.FailingOpen | degraded | `WebhookFailingOpen` | `webhook_calls` |
| Admission.Rejected | varies | `PodAdmissionRejected` | `pod_admission` |
| AttachFailed | failing | `VolumeAttachmentFailure` | `policy` |
| BackendMissing | failing | `IngressBackendNotFound` | `network` |
| BackendsDegraded | degraded | `ServiceBackendsDegraded` | `network` |
| Budget.BlocksDrain | degraded | `PdbBlocksDrain` | `budget_drain` |
| Budget.Overlap | degraded | `PdbOverlap` | `budget` |
| Budget.SelectsNothing | degraded | `PdbSelectsNothing` | `budget` |
| Budget.SyncFailed | degraded | `PdbSyncFailed` | `condition_rules` |
| CPUHigh | degraded | `ContainerCPUUsageHigh` | `resources` |
| CPUThrottled | degraded | `ContainerCPUThrottled` | `cpu_capped`, `resources` |
| CRD.NotEstablished | degraded | `CustomResourceDefinitionNotEstablished` | `condition_rules` |
| CSRFailed | varies | `CertificateSigningRequestFailure` | `custom` |
| Cert.Expired | degraded | `TLSCertExpired` | `config` |
| Cert.Expiring | varies | `TLSCertExpiring` | `cert_expiring` |
| Certificate.Denied | degraded | `CertificateSigningRequestDenied` | `custom_kinds` |
| Certificate.NotIssued | varies | `CertificateSigningRequestNotIssued` | `custom_kinds` |
| ClaimFailed | varies | `PersistentVolumeClaimFailure`, `ResourceClaimFailure` | `condition_rules`, `custom`, `storage` |
| Cluster.VersionSkew | degraded | `ClusterVersionSkew` | `version_skew` |
| Completed | varies | `Completed`, `PodCompleted` | - |
| Condition | varies | `ConditionFailure` | - |
| Config.ServiceAddress | degraded | `ServiceAddressWrong` | `service_address` |
| CrashLoop | failing | `CrashLoopBackOff` | `container`, `container_crashloop_run`, `container_memory_repeat` |
| CrashLoop.Liveness | failing | `LivenessKilled` | `container_liveness` |
| CreateError | failing | `CreateContainerError` | `container` |
| CreateError.Config | failing | `CreateContainerConfigError` | `container` |
| Creating | varies | `ContainerCreating` | - |
| DeadlineExceeded | varies | `DeadlineExceeded` | - |
| DeprecatedAPI | degraded | `DeprecatedAPIInUse` | `deprecated_api` |
| Device.PrepareFailed | failing | `FailedPrepareDynamicResources` | `event`, `event_storage` |
| Device.Unallocated | degraded | `ResourceClaimUnallocated` | `custom_kinds` |
| Disk.ContainerGCFailed | degraded | `ContainerGCFailed` | `event`, `event_kubelet` |
| Disk.EvictionThreshold | degraded | `EvictionThresholdMet` | `event`, `event_kubelet` |
| Disk.FreeSpaceFailed | degraded | `FreeDiskSpaceFailed` | `event`, `event_kubelet` |
| Disk.ImageGCFailed | degraded | `ImageGCFailed` | `event`, `event_kubelet` |
| DiskPressure | varies | `DiskPressure` | `condition_rules` |
| DisruptionBudget | degraded | `PdbViolation` | `policy` |
| Draining | degraded | `NodeDraining` | `node` |
| EphemeralStorageHigh | varies | `ContainerEphemeralStorageUsageHigh` | `resources` |
| Error | varies | `Error` | `container`, `exit_codes` |
| ErrorBurst | degraded | `LogErrorBurst` | `log_errors` |
| Etcd.Large | degraded | `EtcdDatabaseLarge` | `control_plane_storage` |
| Evicted | varies | `Evicted` | `pod_evicted_clean`, `pod_failed` |
| Evicting | degraded | `NodeEvicting` | `kubelet_health` |
| Exit.Aborted | varies | `ContainerExitAborted` | `exit_codes` |
| Exit.BusError | varies | `ContainerExitBusError` | `exit_codes` |
| Exit.CommandNotFound | varies | `ContainerExitCommandNotFound` | `exit_codes` |
| Exit.FloatingPoint | varies | `ContainerExitFloatingPoint` | `exit_codes` |
| Exit.IllegalInstruction | varies | `ContainerExitIllegalInstruction` | `exit_codes` |
| Exit.Killed | varies | `ContainerExitKilled` | `container_memory_repeat`, `exit_codes` |
| Exit.NotExecutable | varies | `ContainerExitNotExecutable` | `exit_codes` |
| Exit.Segfault | varies | `ContainerExitSegfault` | `exit_codes` |
| Failed | varies | `PhaseFailed`, `PodFailed` | `generic`, `pod_failed` |
| Filesystem.Usage | varies | `NodeFilesystemUsageCritical`, `NodeFilesystemUsageHigh` | `usage` |
| FlowControl | varies | `APIPriorityAndFairnessFailure` | `custom` |
| Heartbeat.Stale | degraded | `NodeHeartbeatStale` | `node_health` |
| HelmRelease.Failed | varies | `HelmReleaseFailed` | `helm_release` |
| HelmRelease.Stuck | varies | `HelmReleaseStuck` | `helm_release` |
| Hook.PostStart | failing | `PostStartHookError` | `container` |
| Hook.PreStart | failing | `PreStartHookError` | `container` |
| ImageDrift | varies | `ImageDigestDrift` | `image_drift` |
| ImagePull | failing | `ErrImagePull`, `ImagePullBackOff` | `container` |
| ImagePull.Inspect | failing | `ImageInspectError` | `container` |
| ImagePull.InvalidName | failing | `InvalidImageName` | `container` |
| ImagePull.NeverPull | failing | `ErrImageNeverPull` | `container` |
| ImagePull.Registry | failing | `RegistryUnavailable` | `container` |
| Ingress.ClassMissing | degraded | `IngressClassMissing` | `ingress` |
| Ingress.TLSNameMismatch | degraded | `IngressTLSNameMismatch` | `ingress_tls_names` |
| Ingress.TLSSecretMissing | degraded | `IngressTLSSecretMissing` | `ingress` |
| InitError | varies | `InitContainerError` | `container`, `container_memory_repeat` |
| InitWaiting | degraded | `InitContainerWaiting` | `init_wait` |
| Initializing | varies | `PodInitializing` | - |
| Inodes.Usage | varies | `NodeInodesUsageCritical`, `NodeInodesUsageHigh` | `usage` |
| InvalidLimitRange | degraded | `LimitRangeInvalid` | `namespace` |
| InvalidPolicy | varies | `AdmissionPolicyInvalid` | `custom` |
| InvalidPolicy.Binding | varies | `AdmissionPolicyBindingInvalid` | `custom` |
| InvalidPolicy.Mutating | varies | `MutatingAdmissionPolicyInvalid` | `custom` |
| InvalidPolicy.Security | degraded | `PodSecurityPolicyInvalid` | `namespace` |
| InvalidSchedule | degraded | `CronJobInvalidSchedule` | `schedule` |
| JobFailed | varies | `JobFailed` | `workload` |
| JobFailed.BackoffLimit | varies | `JobBackoffLimitExceeded` | `workload` |
| JobFailed.Deadline | varies | `JobDeadlineExceeded` | `workload` |
| JobRunningLong | degraded | `JobRunningLong` | `job_runtime` |
| JobSchedulingBlocked | degraded | `JobSchedulingBlocked` | `condition_rules` |
| Killed.GracePeriod | degraded | `PodKilledAtGrace` | `pod_grace_kill` |
| KubeProxy | degraded | `KubeProxyFailing` | `node_proxy` |
| Kubelet.Unreachable | degraded | `KubeletUnreachable` | `kubelet_health` |
| Kwatch.NetworkRestricted | degraded | `KwatchNetworkRestricted` | `active_probe` |
| Latency.APIServer | degraded | `APIServerLatency` | `controlplane` |
| Latency.APIServer.Reads | varies | `APIServerReadsSlow` | `control_plane_load` |
| Latency.APIServer.Writes | varies | `APIServerWritesSlow` | `control_plane_load` |
| LeaseStale | degraded | `LeaseStale` | `lease` |
| LoadBalancer.SyncFailed | degraded | `LoadBalancerSyncFailed` | `loadbalancer` |
| LoadBalancerPending | degraded | `LoadBalancerProvisioning` | `loadbalancer_wait` |
| LogCallFailing | degraded | `LogCallsFailing` | `log_calls_failing` |
| LogServiceMissing | degraded | `LogServiceMissing` | `log_missing_service` |
| MemoryHigh | varies | `ContainerMemoryUsageHigh` | `resources` |
| MemoryOvercommitted | degraded | `NodeMemoryOvercommitted` | `node_commitment` |
| MemoryPressure | varies | `MemoryPressure`, `NodeMemoryPressure` | `condition_rules` |
| Misscheduled | degraded | `DaemonSetMisscheduled` | `daemonset_misscheduled` |
| Missing.ConfigMap | varies | `ProjectedConfigMapMissing` | `config` |
| Missing.Secret | varies | `ProjectedSecretMissing` | `config` |
| Missing.ServiceAccount | varies | `ServiceAccountMissing` | `config` |
| NameTaken | degraded | `PodNameTaken` | `pod_name_taken` |
| Network.CNINotReady | varies | `NodeCNINotReady` | `node_health` |
| Network.Conflict | varies | `NodePodNetworkConflict` | `node_health` |
| Network.IPExhausted | varies | `NodePodIPExhausted` | `node_health` |
| NetworkErrors | varies | `NodeNetworkErrors` | `resources` |
| NetworkPolicy | degraded | `RestrictiveNetworkPolicy` | `network` |
| NetworkUnavailable | failing | `NetworkUnavailable` | `condition_rules` |
| NoEndpoints | failing | `ServiceNoEndpoints` | `network`, `service_selector` |
| Node.Condition | varies | `NodeCondition.` | `node_conditions`, `node_signal_events` |
| NotReady | varies | `ContainersNotReady`, `NodeNotReady`, `NotReady` | `node`, `pod` |
| NotReady.Never | varies | `WorkloadNeverReady` | `workload_never_ready` |
| NotReconciling | degraded | `CustomResourceFailure`, `GenerationLagging` | `custom`, `generic` |
| NotScheduling | degraded | `CronJobNotScheduled` | `schedule` |
| OOMKilled | failing | `OOMKILLED`, `OOMKilled` | `container`, `container_crashloop_run`, `container_memory_repeat`, `container_memory_unrecorded` |
| PIDPressure | varies | `PIDPressure` | `condition_rules` |
| PLEGSlow | degraded | `NodePLEGSlow` | `kubelet_health` |
| PausedEdit | degraded | `DeploymentPausedEdit` | `workload_paused` |
| Pending | degraded | `PhasePending`, `PodPending` | `generic`, `pod` |
| Pending.ImagePull | varies | `ImagePullSlow` | `pod` |
| Pod.BlocksDrain | degraded | `PodBlocksDrain` | `pod_drain_blocked` |
| PortMismatch | failing | `IngressBackendPortMissing`, `ServicePortMismatch` | `ingress_ports`, `service_ports` |
| Preempted | degraded | `PodPreempted` | `pod_preempted` |
| Preempted.Repeatedly | degraded | `PodPreemptedRepeatedly` | `pod_preemption` |
| PressureStall | degraded | `NodePressureStall` | `node_stall` |
| Probe.Liveness | varies | `LivenessProbeFailed` | `container_probe` |
| Probe.Readiness | varies | `ReadinessProbeFailed` | `container_probe` |
| Probe.Readiness.Flapping | degraded | `ReadinessFlapping` | `workload_flapping` |
| Probe.Startup | varies | `StartupProbeFailed` | `container_probe` |
| QuotaExhausted | degraded | `ResourceQuotaExhausted` | `policy` |
| Reference.PriorityClassMissing | varies | `PriorityClassMissing` | `references` |
| Reference.RuntimeClassMissing | varies | `RuntimeClassMissing` | `config`, `references` |
| ReleaseRegression | degraded | `ReleaseRegression` | `release_watch` |
| ReplicaFailure | varies | `DeploymentReplicaFailure`, `ReplicaSetFailure` | `condition_rules` |
| RequestsFailing | degraded | `GatewayRequestsFailing` | `gateway_requests` |
| RequestsSlow | degraded | `ServiceSlow`, `ServiceSlowUnexplained` | `slow_requests` |
| Resize.Deferred | degraded | `PodResizeDeferred` | `condition_rules` |
| Resize.Error | degraded | `PodResizeError` | `condition_rules` |
| Resize.Infeasible | degraded | `PodResizeInfeasible` | `condition_rules` |
| Resolution.Servfail | varies | `CoreDNSServfail` | `controlplane` |
| Resolution.Slow | degraded | `CoreDNSSlow` | `dns_answers` |
| Restarting | degraded | `HighRestartCount` | `container` |
| Risk | varies | `Risk.` | - |
| Risk.MutableImageTag | varies | `Risk.MutableImageTag` | `risk` |
| Risk.NoMemoryLimit | varies | `Risk.NoMemoryLimit` | `risk` |
| Risk.NoReadinessProbe | varies | `Risk.NoReadinessProbe` | `risk` |
| Risk.SingleReplica | varies | `Risk.SingleReplica` | `risk` |
| Rollout.Stuck | degraded | `DaemonSetRolloutStuck`, `StatefulSetRolloutStuck` | `rollout`, `rollout_daemonset` |
| RolloutStuck | varies | `ProgressDeadlineExceeded` | `condition_rules` |
| RuntimeErrors | varies | `NodeRuntimeErrors` | `resources` |
| Scale.Flapping | degraded | `ReplicasFlapping` | `replicas_flapping` |
| ScaledToZero | varies | `ScaledToZeroRouted` | `scaled_to_zero` |
| Scaling.Disabled | varies | `ScalingDisabled` | - |
| Scaling.Error | varies | `HPAScalingError` | `hpa` |
| Scaling.InvalidSelector | varies | `HPAInvalidSelector` | `hpa` |
| Scaling.MaxedOut | varies | `HPAMaxedOut` | `hpa` |
| Scaling.NoMetrics | varies | `FailedComputeMetricsReplicas`, `FailedGetResourceMetric` | `hpa` |
| Scaling.TargetMissing | degraded | `FailedGetScale`, `HPATargetMissing` | `hpa`, `hpa_target` |
| Scaling.UpdateFailed | varies | `FailedUpdateScale` | `hpa` |
| Schedule.Blocked | degraded | `CronJobBlocked` | `schedule_history` |
| Schedule.LastRunFailed | degraded | `CronJobLastRunFailed` | `schedule_last_run` |
| Schedule.Missed | degraded | `CronJobMissedRuns` | `schedule_history` |
| Schedule.NoRecentSuccess | degraded | `CronJobNoRecentSuccess` | `schedule_stale` |
| Schedule.RepeatedFailure | degraded | `CronJobRepeatedFailure` | `schedule`, `schedule_history` |
| SchedulingGated | degraded | `SchedulingGated` | `pod` |
| SharedBackendErrors | degraded | `SharedServiceErrors` | `log_shared_service` |
| SnapshotFailed | varies | `VolumeSnapshotFailure` | `custom` |
| Stalled.Disk | degraded | `ContainerDiskStalled` | `container_stalled` |
| Stalled.Memory | degraded | `ContainerMemoryStalled` | `container_stalled` |
| StatusUnknown | degraded | `PodStatusUnknown` | `pod` |
| Storage.ObjectsHigh | degraded | `StorageObjectsHigh` | `control_plane_storage` |
| StuckDeleting | degraded | `NamespaceStuckTerminating`, `NodeStuckTerminating`, `PodStuckTerminating`, `StuckDeleting` | `generic`, `namespace_stuck`, `node`, `pod` |
| Suspended | varies | `CronJobSuspended`, `JobSuspended` | `schedule` |
| Unavailable | varies | `DaemonSetUnavailable`, `DeploymentUnavailable`, `StsUnavailable` | `workload` |
| Unavailable.APIServer | varies | `APIServerUnavailable` | `controlplane` |
| Unavailable.ControllerManager | varies | `ControllerManagerUnavailable` | `controlplane` |
| Unavailable.CoreDNS | varies | `CoreDNSUnavailable` | `controlplane` |
| Unavailable.Etcd | varies | `EtcdUnavailable` | `controlplane` |
| Unavailable.Scheduler | varies | `SchedulerUnavailable` | `controlplane` |
| Unschedulable | degraded | `FailedScheduling`, `Unschedulable` | `pod` |
| Unused | degraded | `ClaimUnused`, `ServiceUnused` | `network`, `storage` |
| UnusualEvent | varies | `UnusualEvent.` | - |
| Volume.AttachWaiting | varies | `VolumeAttachWaiting` | `event_storage` |
| Volume.DetachFailed | degraded | `VolumeDetachFailure` | `quota_attach` |
| Volume.MapFailed | failing | `FailedMapVolume` | `event`, `event_storage` |
| Volume.MultiAttach | varies | `VolumeMultiAttach` | `event_storage` |
| Volume.ProvisioningFailed | degraded | `ProvisioningFailed` | `event`, `event_storage` |
| VolumeFailed | failing | `PersistentVolumeFailure` | `storage` |
| VolumeFull | varies | `VolumeUsageHigh` | `usage` |
| VolumeFull.Inodes | varies | `VolumeInodesHigh` | `usage` |
| Waiting.Unknown | varies | `UnknownWaiting.` | - |
| Webhook.BackendMissing | degraded | `WebhookBackendNotFound` | `conversion_backend`, `policy` |
| Webhook.NoEndpoints | varies | `WebhookNoEndpoints` | `conversion_backend`, `policy` |
| Webhook.Rejecting | degraded | `WebhookRejecting` | `webhook_calls` |
| Webhook.Slow | varies | `WebhookSlow` | `webhook_calls` |

Restarts Kubernetes makes on purpose are not crashes. A native sidecar (an init container with `restartPolicy: Always`) is reported as a sidecar, never as a pod stuck in init, and while it runs within its startup probe's budget its Pending pod is starting. An exit that a container's own restart rule (`restartPolicyRules`, operator `In`) restarts is no crash loop unless the container keeps ending that way within seconds of each start. A crash loop is judged by the container's own run lengths, not a fixed back-off, so a kubelet with a short `crashLoopBackOff.maxContainerRestartPeriod` reads the same.
