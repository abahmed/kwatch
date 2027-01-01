# Feature and Kubernetes permission matrix

The deployment ClusterRole is read-only for observed resources. It also grants
the narrowly scoped `create` operation required for RBAC self-checks.
The namespaced roles are limited to the state lock Lease in the kwatch namespace,
`get` on pods in that namespace (restart evidence), read access to the
control-plane Leases in `kube-system`, the KwatchConfig overlay, the key
Secrets by name, the replica grants on kwatch's own StatefulSet, pods and
claims by name, and, only when a license key is configured, `get` and
`update` on the one license instance Secret.
Use this matrix when disabling features for a least-privilege deployment.

| Feature | API resources | Access |
| --- | --- | --- |
| Core Pod/workload monitoring | Pods, events, deployments, ReplicaSets, DaemonSets, StatefulSets, Jobs, CronJobs | list/watch |
| Node and cluster resources | Nodes, leases, ResourceQuotas, LimitRanges | list/watch |
| Namespaces | Namespaces | get/list/watch |
| Single-object reads | Nodes (restart evidence, kubelet address) | get |
| Network and admission | Services, EndpointSlices, Ingresses, NetworkPolicies, webhook and admission policy resources | list/watch |
| Storage and PVC | PersistentVolumeClaims, PersistentVolumes, StorageClasses, VolumeAttachments, VolumeSnapshots (and their contents and classes) | list/watch |
| Kubelet stats and logs | `nodes/stats`, `nodes/metrics` (read from each kubelet directly), `pods/log` | get |
| Container usage without the kubelet | `pods` in `metrics.k8s.io` (metrics-server), read only when a kubelet cannot be | list |
| API server and metrics | non-resource URLs `/readyz`, `/metrics` and `/version`; APIService `v1beta1.metrics.k8s.io`, Services, EndpointSlices | get (URLs); list/watch |
| Finalizer handler evidence | Roles, RoleBindings, ClusterRoles, ClusterRoleBindings | list/watch |
| RBAC health | SelfSubjectAccessReviews | create |
| CRD overlay | KwatchConfig in the kwatch namespace (a Role), CustomResourceDefinitions | list/watch |
| State lock | Lease in the kwatch namespace | create; get/update on kwatch's Lease name only |
| License instance key | Secret `kwatch-license-instance` in the kwatch namespace (Role `<release>-license`, rendered only with a license key) | get/update on that name only |
| Digest key | Secret `kwatch-digest-key` in the kwatch namespace (Role `<release>-digest-key`), the key for the hashes of Secret and ConfigMap values; kept off the state volume | get/update on that name only |
| State encryption key | Secret `kwatch-state-key` in the kwatch namespace (Role `<release>-state-key`), the key for encrypting the state file when `state.encryption.enabled` is on; kept off the state volume | get/update on that name only |
| Built-in classes read through the dynamic source | PriorityClasses, RuntimeClasses, IngressClasses, ReplicationControllers | list/watch |
| Restart evidence | Pods in the kwatch namespace | get |
| Control-plane health | scheduler and controller-manager Leases in `kube-system` | get |
| Replicas | kwatch's own StatefulSet and its pods `<name>-0` to `<name>-9` in the kwatch namespace (Role `<release>-replicas`) | get on the StatefulSet; patch on those pods (the `kwatch.dev/role` label, `replica.roleLabel`) |
| Standby repairs | kwatch's own pods `<name>-0` to `<name>-9` and claims `data-<name>-0` to `data-<name>-9` (Role `<release>-replica-disks`, left out with both repairs off) | delete on those names only |
| Replica CA | Secret `kwatch-replica-ca` in the kwatch namespace (Role `<release>-replica-ca`), the private CA of the replica port | get/update on that name only |


Roles, RoleBindings, ClusterRoles and ClusterRoleBindings are watched as full
objects (the API server sends their rules), but kwatch keeps only the custom
API groups a role may update or patch and the ServiceAccounts a binding grants
it to. That is how it tells which workload serves a stuck finalizer's API
group; it never keeps resource names, other subjects or Secret data. Without
the permission, a stuck finalizer is still reported, but no workload is named
as its controller by the roles it runs with.

Endpoints are not in the least-privilege list: kwatch reads EndpointSlices
instead. Some kinds are reached only through dynamic discovery, so they need
`rbac.mode: full` and are not covered in the least-privilege mode: ServiceCIDRs,
IPAddresses, Workloads, PodGroups, PodTemplates, CSIDrivers, CSINodes,
CSIStorageCapacities, VolumeAttributesClasses, ClusterTrustBundles,
LeaseCandidates, ResourceClaimTemplates, ResourceSlices, DeviceClasses,
DeviceTaintRules and StorageVersionMigrations. In the least-privilege mode
`/health` coverage shows them as `permission_denied`; that is expected, not a
fault, and the dashboard counts them, with custom resources, as optional. The Gateway API kinds UDPRoute, BackendTLSPolicy and ListenerSet are in
the least-privilege role. An architecture test keeps the chart's
least-privilege role equal to what the source code reads. The list of every
kind and its watch mode is in [Kubernetes coverage](./kubernetes-coverage.md).
The chart's default `rbac.mode` is `least-privilege`: it grants `list` and
`watch` on the per-kind rows above and, with `rbac.tools: true` (the default),
on the custom resources of the [tools](./kubernetes-coverage.md#tools) kwatch
reads. Other custom resources are not watched and show as `permission_denied` in the `/health` coverage, marked
optional (kwatch logs one INFO line about them after its first discovery,
and the install notes say so; health is not degraded for them).
The raw `deploy/deploy.yaml` carries the same least-privilege list, and
`deploy/deploy-no-secrets.yaml` drops Secrets from it (it also sets
`KWATCH_WATCH_SECRETS=false`). `rbac.mode: full` grants `list` and `watch`
on every resource instead, and still grants `get` only on the single-object
resources listed. `rbac.mode: full` together with `watch.secrets: false` is
least-privilege: RBAC cannot remove Secrets from a wildcard. A KwatchConfig
overlay needs only the namespaced Role.

Secret read access is on by default because missing Secret references and
certificate expiry need it. **By default kwatch's ServiceAccount can read
every Secret in the cluster**; kwatch keeps only hashes, but the permission
exists in both RBAC modes (`rbac.mode: full` also grants every other kind).
Set `watch.secrets: false` to remove every Secret permission; those checks
then report that they cannot verify. `rbac.mode: least-privilege` alone does
not remove it. The chart prints this warning on install and kwatch logs it
once at startup.  The one Secret permission that stays with `watch.secrets: false` is
the license instance key.

Any custom RBAC profile must be validated with `kubectl auth can-i` in the
target cluster.

The raw manifest and Helm chart must keep the lock, state volume, probe,
and security-context settings equivalent. This page is guidance;
rendered manifests and the checked-in RBAC rules are the executable source of
truth.
