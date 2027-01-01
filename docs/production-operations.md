# Production operations

This page describes the supported operating model for Kwatch. It is an
operations reference, not a promise of high availability.

## Operating model

Requirements: Kubernetes 1.23 or newer; on older clusters HPA,
PodDisruptionBudget, CronJob and EndpointSlice checks may be unavailable.
Those kinds are read through `autoscaling/v2`, `policy/v1`, `batch/v1` and
`discovery.k8s.io/v1`; an older server that does not serve them reports them
as `api_unavailable` in watch coverage, and kwatch logs one warning at start.
The chart does not block an install on an older cluster.

kwatch runs as one StatefulSet, `kwatch` (the chart names it after the
release). The pod that holds a Kubernetes Lease leads: it watches the
cluster, decides, sends alerts and writes the state, a bbolt file on its
own claim mounted at `/var/lib/kwatch` (`data-kwatch-0`, `data-kwatch-1`,
...). Every other pod is a standby: it watches nothing, keeps a live copy
of the leader's state on its own claim and takes over when the leader
stops or its node fails. One replica, the default, is a leader alone, and
then there is no failover: if the pod or its node fails, Kubernetes starts
it again and kwatch resumes from its volume. Standbys are added under
[Replicas](#replicas).

Only the Lease holder claims the state file, with an epoch counter kept in
the file itself, so a process whose claim was superseded cannot overwrite
newer state. The Lease matters even with one replica, because two kwatch
processes can still exist for a short time: a node cut off from the
network can keep its old pod running, and a pod stuck in `Terminating` or
a manual restart can overlap the next one. The process that loses the
Lease stops sending and stops writing, so alerts are never sent twice and
the state file has one writer. `KWATCH_LEADER_ELECTION_NAME`, the
`<id>-leader` Lease, the `*-leader-election` Role and the
`kwatch_leadership_*` metrics all name this Lease.

### Replicas

Add a standby with Helm or, with the release manifests, with
`kubectl scale`:

```sh
helm upgrade kwatch kwatch/kwatch -n kwatch --reuse-values --set replicas=2
# or, with the release manifests:
kubectl -n kwatch scale statefulset kwatch --replicas=2
```

The release manifests set no replica count, so applying them again keeps
yours. With Helm, a `kubectl scale` lasts until the next `helm upgrade`
unless `replicas` is `null`. At most 10: the grants for the role label and
the repairs name ordinals 0 to 9. A standby needs a node of its own to be
of use, and a zone of its own to outlast a zone outage (see
[Zones](#zones)).

- **Cost:** one more pod and one more volume of `persistence.size` (2Gi in
  the manifests). A standby watches nothing, so the API server sees one
  small Lease read about every 5 seconds per standby.
- **Check it:** `kubectl -n kwatch get pods -L kwatch.dev/role` names the
  leader and the standbys. On the leader, `kwatch_replicas_expected` is
  the number of standbys that should run (the replica count less one) and
  `kwatch_standbys_synced` the number that have the whole state. When
  standbys should run and none has had the whole state for a minute,
  kwatch reports itself degraded (`standby_missing`) and tells your alert
  channel. With one replica nothing is expected and nothing is reported.
- **Readiness:** the readiness probe is `/availabilityz`. The leader is
  ready once it holds the Lease. A standby is ready only while its copy is
  caught up: connected to the leader and in sync within the last 30
  seconds. Until then it answers `catching up: N changes behind`. A pod
  counts as available 10 seconds after it is ready
  (`replica.minReadySeconds`). A rolling update or a drain therefore moves
  on only when a copy can take over.
- **Remove a standby:** set `replicas` back, or scale down. The
  StatefulSet removes the highest ordinal first. When that pod leads, a
  standby with its copy takes over, as on any planned stop. The claim of a
  pod scaled away stays, and is used again when you scale up. Delete
  `data-kwatch-<n>` yourself when you do not need it, once a pod that
  stays leads.
- **Pause kwatch:** scale to 0. The claims stay, so kwatch goes on from
  its saved state when you scale back. With
  `replica.pvcRetentionScaled: Delete` (manifests:
  `persistentVolumeClaimRetentionPolicy.whenScaled: Delete`) a pod that is
  scaled away takes its claim along, and scaling to 0 deletes the state.
- **Upgrade:** `helm upgrade`, or `kubectl apply` of the new manifest. The
  StatefulSet replaces one pod at a time, from the highest ordinal down,
  and waits until each new pod is ready and available. With one replica
  the pod stops and the next one starts on the same claim, as in a
  planned restart. With standbys the lead moves as pods are replaced: a
  standby with the whole state takes it at once, and one still on the
  older version leaves a free Lease for 15 seconds to one on the newest,
  so the lead moves fewer times. `kwatch.sh` updates one pod first and
  rolls back by itself when that pod does not become ready.
- **A version that does not start:** with one replica no kwatch runs
  until you roll back. With standbys the rollout stops at the first pod
  that does not become ready, and the other pods go on. Roll back with
  `helm rollback` or `kubectl -n kwatch rollout undo statefulset/kwatch`.
  If a pod stays on the bad version after that, delete it: the StatefulSet
  starts it again on the restored version.
- **Uninstall:** the claims go with the StatefulSet, and with them the
  state: incidents, history and baselines. To keep them, set
  `replica.pvcRetention: Retain` first (manifests:
  `persistentVolumeClaimRetentionPolicy.whenDeleted: Retain`). Kubernetes
  before 1.27 always keeps the claims. The last pod may stay up to
  `replica.handoverSeconds` (90 seconds), waiting for a successor.
- **NetworkPolicy:** the chart's and the manifests' policy opens port 8063
  between kwatch's own pods. With a policy of your own, allow the same.
- **Kubernetes 1.23 to 1.26:** these versions do not know the claim
  retention policy and the PodDisruptionBudget's
  `unhealthyPodEvictionPolicy`. The chart leaves both out there and
  `kwatch.sh` removes them; with the manifests, delete both fields before
  you apply (the manifest's comments say where).

#### Moving from v2.0

v2.0 ran kwatch as a Deployment on the claim `kwatch-data`, with optional
standbys in a second StatefulSet, `kwatch-standby`. This release moves it
into the StatefulSet `kwatch` in place: the StatefulSet's pods copy the
state from the running kwatch, then the lead moves to them. Nothing is
lost before the old pods are deleted, and the old claim stays as the copy
to roll back to.

**With `kwatch.sh`** the move is part of the normal upgrade. It keeps a
copy of the old objects, carries over your resources, placement, storage
class and size, keeps the pod count (the standbys plus one), and resumes
where it stopped when it is run again. It offers to delete `kwatch-data`
after seven days.

**With the release manifests** (release and namespace `kwatch`):

1. Keep a copy of the old objects:

   ```sh
   kubectl -n kwatch get deployment kwatch -o yaml > kwatch-v2.0.yaml
   # With v2.0 standbys only:
   kubectl -n kwatch get statefulset kwatch-standby -o yaml \
     > kwatch-standby-v2.0.yaml
   ```

2. Make the changes you made to the v2.0 Deployment (resources, node
   selector, tolerations, affinity) and to its claim (storage class, size)
   in this release's manifest: the claim template cannot change once the
   StatefulSet exists. On Kubernetes 1.23 to 1.26 delete the two fields
   the manifest's comments name.
3. Apply it. The StatefulSet starts one pod beside the Deployment. That
   pod waits, and copies the state once the running kwatch serves it.

   ```sh
   kubectl apply -f deploy.yaml
   ```

4. Without v2.0 standbys, put the Deployment into replica mode on this
   release's image, so that it serves its state. The patch is published
   with the release. Skip this step with v2.0 standbys: their kwatch
   already serves it.

   ```sh
   kubectl -n kwatch patch deployment kwatch \
     --patch-file legacy-deployment-patch.yaml
   kubectl -n kwatch rollout status deployment kwatch --timeout=10m
   ```

   The patch also sets this release's resource limits. If you gave kwatch
   higher ones, write yours into the patch file first.

5. With v2.0 standbys, keep the pod count: scale to the standbys plus one.

   ```sh
   kubectl -n kwatch scale statefulset kwatch --replicas=2
   ```

6. Wait until every StatefulSet pod is ready. A ready pod has the whole
   state; a large state takes longer to copy.

   ```sh
   kubectl -n kwatch rollout status statefulset/kwatch --timeout=15m
   ```

   If it does not get there, stop and read
   `kubectl -n kwatch logs kwatch-0`. Nothing is lost yet. To go back,
   delete the StatefulSet (its claims go with it) and undo the patch of
   step 4 with `kubectl -n kwatch rollout undo deployment kwatch`.

7. Hand the lead over. A planned stop of the old pods waits until a
   StatefulSet pod has their state.

   ```sh
   kubectl -n kwatch delete deployment kwatch --cascade=foreground
   # With v2.0 standbys only:
   kubectl -n kwatch delete statefulset kwatch-standby \
     --cascade=foreground
   ```

8. Check that a StatefulSet pod leads:

   ```sh
   kubectl -n kwatch get lease kwatch-leader \
     -o jsonpath='{.spec.holderIdentity}{"\n"}'
   kubectl -n kwatch get pods -L kwatch.dev/role
   ```

9. With v2.0 standbys, delete what they left:

   ```sh
   kubectl -n kwatch delete service,networkpolicy kwatch-standby \
     --ignore-not-found
   kubectl -n kwatch delete pvc -l app.kubernetes.io/name=kwatch-standby
   ```

A 1.x install saved no state, so there is nothing to copy: delete its
Deployment first, then the old Lease
(`kubectl -n kwatch delete lease kwatch-leader --ignore-not-found`), then
apply this release's manifest. With the old Lease still there, the new pod
waits 10 minutes for a copy of the state before it leads.

Nothing writes `kwatch-data` any more. Keep it while you may roll back,
then delete it: `kubectl -n kwatch delete pvc kwatch-data`.

**With Helm**, `helm upgrade` makes the move in two upgrades. The first
keeps the v2.0 Deployment, on the new image and in replica mode, beside
the StatefulSet, whose pods copy its state. The second, once a
StatefulSet pod is ready, deletes the Deployment, and the lead moves to
the StatefulSet. With the default `migration.legacyDeployment: auto` the
chart looks the Deployment up, so the same `helm upgrade` run twice is
enough. To choose each step yourself:

```sh
helm upgrade kwatch kwatch/kwatch -n kwatch --reuse-values \
  --set migration.legacyDeployment=true --wait --timeout 15m
helm upgrade kwatch kwatch/kwatch -n kwatch --reuse-values \
  --set migration.legacyDeployment=false --wait --timeout 15m
```

The v2.0 values keep working: `standby.replicas: N` gives `N + 1` pods,
and `standby.port` and `standby.handoverSeconds` stand in for
`replica.port` and `replica.handoverSeconds`; the install notes print a
deprecation line. The claim `<fullname>-data` stays
(`helm.sh/resource-policy: keep`) as the copy to roll back to; delete it
once you no longer need it. With `persistence.existingClaim` or
`persistence.emptyDir` there is no copy step: the StatefulSet's one pod
takes the volume over in one upgrade, like a restart.

**With `helm template`, Argo CD or Flux**, the chart cannot look the
Deployment up. Set `migration.legacyDeployment: true` for one sync, wait
until a StatefulSet pod is ready, then remove the value and sync again.
When your tool does not prune, delete the Deployment yourself with
`--cascade=foreground`. A tool that prunes may delete the old claim as
well; it is only the copy to roll back to.

Automation that names `deployment/kwatch` (`kubectl rollout restart`,
`kubectl logs`, `kubectl exec`) needs `statefulset/kwatch` or a pod name
instead.

#### Rolling back to v2.0

`kwatch.sh` rolls back without losing state: it starts a v2.0 Deployment
in replica mode that copies the current state first, then removes the
StatefulSet.

By hand, going back means the v2.0 Deployment on its old claim
(`kwatch-data`, or `<fullname>-data` with Helm). That claim holds the
state as it was when the Deployment was deleted. kwatch resumes from that
copy: incidents and history since then are missing, open problems are
announced again once, and changes made since may be told again. If the
claim is gone, v2.0 starts with an empty state.

- **Helm:** `helm rollback kwatch <revision> -n kwatch`, with the last
  v2.0 revision from `helm history kwatch -n kwatch`.
- **Manifests:** delete the StatefulSet, then apply the v2.0 manifest. The
  StatefulSet's claims go with it, and with them the newer state.

  ```sh
  kubectl -n kwatch delete statefulset kwatch --cascade=foreground
  kubectl apply -f deploy.yaml   # the v2.0 manifest
  # Objects only this release uses:
  kubectl -n kwatch delete service kwatch-replicas
  kubectl -n kwatch delete poddisruptionbudget kwatch
  kubectl -n kwatch delete role,rolebinding kwatch-replicas \
    kwatch-replica-disks
  ```

#### Growing the disks

Each pod's claim comes from the StatefulSet's claim template, which
cannot change once the StatefulSet exists. A `helm upgrade` with another
`persistence.size` or `persistence.storageClass` fails and prints these
steps instead. `kwatch.sh` does them for you.

When the StorageClass allows expansion (`allowVolumeExpansion: true`),
grow every claim, then create the StatefulSet object again with the new
size. The pods keep running:

```sh
for n in 0 1; do   # one claim per pod
  kubectl -n kwatch patch pvc "data-kwatch-$n" \
    -p '{"spec":{"resources":{"requests":{"storage":"4Gi"}}}}'
done
kubectl -n kwatch delete statefulset kwatch --cascade=orphan
# Then apply the manifest with the new size in volumeClaimTemplates,
# or: helm upgrade ... --set persistence.size=4Gi
```

Some storage drivers finish the resize only when the pod starts again;
`kubectl -n kwatch get pvc` shows `FileSystemResizePending` then.

When the class cannot expand, create the StatefulSet object again the same
way, then give each standby a new claim, one at a time: delete its claim
and its pod (`kubectl -n kwatch delete pvc data-kwatch-1 --wait=false`,
then `kubectl -n kwatch delete pod kwatch-1`). The pod comes back on a new
claim and copies the state; wait until it is ready before the next one.
Do the leader last: its pod hands over before it stops. With one replica,
scale to two first and back to one at the end.

#### Zones

The pods spread over zones and nodes where the cluster has room
(`replica.topologySpread`: `topologySpreadConstraints` with
`ScheduleAnyway`, never a reason to stay `Pending`). A standby helps
against a node failure only on another node, and against a zone outage
only in another zone. A zonal disk keeps its pod in its zone, so once a
claim is made the pod stays in that zone.

With two or more replicas, when every placed replica runs in one zone,
`/status` and the dashboard's kwatch page say so, for example: "All 2
replicas run in zone us-east-1a, the cluster's only zone; a zone outage
stops kwatch." To move a standby to another zone where nodes have room,
delete its claim and its pod: it comes back on a new claim and copies the
state.

#### What kwatch changes in its own namespace

With replicas, kwatch writes to its own pods. Every grant names its
objects, in kwatch's namespace only (the chart prefixes the Roles with the
release name):

- **`kwatch-replicas`:** `get` on its own StatefulSet, for the replica
  count and the revision being rolled out, and `patch` on the pods
  `kwatch-0` to `kwatch-9`, for the label `kwatch.dev/role` (`leader` or
  `standby`). Only the Lease holder writes the labels; a pod that follows
  again labels itself `standby`.
- **`kwatch-replica-disks`:** `delete` on the pods `kwatch-0` to
  `kwatch-9` and the claims `data-kwatch-0` to `data-kwatch-9`, for the
  repairs below.
- **`kwatch-replica-ca`:** `get` and `update` on the Secret
  `kwatch-replica-ca`, the private CA the pods prove themselves to each
  other with. Always shipped.

The leader repairs two ways a standby gets stuck that Kubernetes does not
undo on its own. A standby's disk holds only a copy, so a repair costs a
fresh copy and nothing else:

- **Disk replacement** (on by default, after 10 minutes): a standby stays
  `Pending` because its volume is tied to another zone or node (the
  scheduler reports a `volume node affinity conflict`), or it is scheduled
  but its volume stays attached elsewhere (a `FailedAttachVolume` event
  with `Multi-Attach`). The leader deletes that standby's claim, then its pod;
  the StatefulSet makes both again and the pod copies the state. A standby
  that waits for a cordoned node keeps its disk when the disk is local to
  that node: the scheduler then only says the node is unschedulable, and a
  cordon is often maintenance. It starts again once the node is
  uncordoned. If the node does not come back, delete the claim and the pod
  yourself (`kubectl -n kwatch delete pvc data-kwatch-1 --wait=false`, then
  `kubectl -n kwatch delete pod kwatch-1`).
- **Force delete** (off by default, after 5 minutes): a standby is still
  `Terminating`, past its grace period and the threshold, on a node that
  has been `NotReady` longer than the threshold. The leader deletes it
  with no grace period, so the StatefulSet can start it again. Turn it on
  only where failed nodes do not come back: a node that was only cut off
  may still run the old pod.

A repair touches only a pod of kwatch's own StatefulSet below the replica
count, never the Lease holder, and never the claim of a v2.0 install
(`kwatch-data`) or a `persistence.existingClaim`. One runs at a time, at
most once per pod in 15 minutes, and each delete is bound to the UID it
saw. Each repair is an Event on the StatefulSet (`ReplicaDiskReplaced`,
`ReplicaPodForceDeleted`) and counts in `kwatch_replica_repairs_total`. A
write the API refuses degrades `/health` (`replica_role_label` with
`role_label_forbidden`, `replica_repair` with `replica_repair_forbidden`)
and never stops kwatch. A pod above ordinal 9, which the grants do not
name, is refused the same way.

To turn them off:

| Duty | Helm value | Manifest variable | Grant you can remove then |
|:--|:--|:--|:--|
| Role label | `replica.roleLabel: false` | `KWATCH_REPLICA_ROLE_LABEL=false` | the `patch` rule on pods in `kwatch-replicas` |
| Disk replacement | `replica.replaceStuckDisks.enabled: false` | `KWATCH_REPLICA_DISK_REPLACE=false` | the claims rule in `kwatch-replica-disks` |
| Force delete | `replica.forceDeleteStuck.enabled` (off by default) | `KWATCH_REPLICA_FORCE_DELETE` (`false` by default) | |

The chart leaves out what it no longer needs: the `patch` rule without the
role label, and `<release>-replica-disks` with both repairs off. With the
manifests, edit or delete those Roles and their RoleBindings yourself.
`dashboard.service.leaderOnly` and `alertmanager.service.leaderOnly`
select on the role label, so keep it on to use them.

### Planned restart: on the same node or another

An upgrade, a config change or a drain stops a pod within
`terminationGracePeriodSeconds`: 150 by default, 60 to stop (the outbox
and the state file are flushed first) plus 90 for a leader to wait for a
standby.

With standbys, a stopping leader stays until a standby has the whole
state, at most `replica.handoverSeconds` (90 seconds), then leaves. That
standby takes the free Lease at once and leads from its own disk, so no
volume moves. The gap is its start: it lists the cluster before it is
ready. A leader alone does not wait.

With one replica, the StatefulSet starts the next pod on the same claim
once the old one is gone. On the same node the volume stays attached and
the gap is the stop plus the start. On another node the `ReadWriteOnce`
volume must detach from the old node, once it is unmounted, and attach to
the new one; the storage driver decides how long that takes, usually under
a minute. The replacement pod shows `ContainerCreating` meanwhile; once it
runs, kwatch keeps quiet about its own pods' volume wait for its first 10
minutes.

A zonal disk (EBS, Persistent Disk, Azure Disk) cannot leave its zone:
the PersistentVolume's own node affinity keeps each pod in its claim's
zone, so no extra pinning is needed, but when no node in that zone can
take the pod (all cordoned, tainted or scaled down) it stays `Pending`
until one can. Keep at least one schedulable node in each claim's zone, or
use a regional disk class where the cloud offers one. A standby stuck this
way gets a new claim from the leader (see the disk replacement above).

### Node failure: the real monitoring gap

**With a standby on another node**, kwatch keeps watching. The lost
leader stops renewing the Lease. A standby with the whole state takes it
once it expires (30 seconds after the last renewal; standbys check every
5 seconds), leads from its own disk, lists the cluster and is ready. No
volume has to move. The old pod stays `Terminating` on the lost node: a
StatefulSet never starts a second pod with the same name while the first
one exists, so that replica is missing until the node answers again, the
Node object is deleted, or the pod is deleted by force (the leader does it
with `replica.forceDeleteStuck`). When the pod starts again and cannot use
its old claim, the disk replacement gives it a new one.

**With one replica**, Kubernetes, not kwatch, decides when the pod may
start again:

1. **Node detection and eviction, about 70 to 80 seconds.** The node
   controller marks the node `NotReady` after roughly 40 seconds without a
   heartbeat, and the default `not-ready`/`unreachable` toleration of 300
   seconds is shortened by the chart's `defaultTolerations`
   (`tolerationSeconds: 30`), so the pod is marked for deletion about 70
   to 80 seconds after the crash.
2. **The pod object goes away.** The pod stays `Terminating` on the lost
   node, and the StatefulSet starts the next `kwatch-0` only once it is
   gone: when the kubelet answers again, when the Node object is deleted
   (a cloud provider deletes the Node of an instance that no longer
   exists; node autoscalers delete the nodes they remove), or when someone
   deletes the pod by force. Until then no kwatch runs.
3. **Volume force-detach, up to about 6 minutes more.** A `ReadWriteOnce`
   volume stays attached to the dead node until the attach-detach
   controller gives up waiting for the kubelet to unmount it. That timeout
   is 6 minutes by default (`maxWaitForUnmountDuration`). Until the volume
   detaches, the replacement pod stays in `ContainerCreating`.
4. **Startup**, then readiness within the targets above.

Plan for at least 7 to 8 minutes without monitoring after a hard node
failure, and longer while the lost node is neither back nor deleted. An
external dead man's switch (the heartbeat) is the only signal during that
window. A standby on another node removes most of it.

To shorten the gap once you know the node is really down (powered off, not
just partitioned), taint it out of service:

```sh
kubectl taint nodes <node> node.kubernetes.io/out-of-service=nodeshutdown:NoExecute
```

Kubernetes then deletes the pods on that node at once and detaches their
volumes without the 6-minute wait. Remove the taint after the node is
repaired or deleted. Never apply it to a node that might still be running:
it removes the volume protection described below.

### Volume requirements

The state volume must be **`ReadWriteOnce` block storage** (for example a
cloud disk such as EBS, Persistent Disk, or Azure Disk, or a local volume).
Do not use NFS, EFS, CephFS, Azure Files, or any `ReadWriteMany` class.

Fencing relies on the volume: the Lease and the epoch in the state file stop
an old process from writing after it lost the Lease, but only RWO attach
exclusivity guarantees that a process on a partitioned node cannot reach the
same file at all. With a shared file system two Pods on two nodes can open the
file at once, and bbolt file locks are not reliable over network file
systems, so the state file can be corrupted.

**The claim stays `Pending`.** With a `WaitForFirstConsumer` StorageClass
the claim is provisioned for the node the scheduler picked for the Pod. When
the class's CSI driver is registered on only some nodes (for example the
driver's DaemonSet does not run on an architecture or node group), a Pod
placed on a node without it never gets a volume, and the claim's events say
`no topology key found for node <name>`. Either keep kwatch on nodes the
driver serves, with a node affinity on the driver's own topology label (the
label exists only where the driver is registered; any CSI driver has one),
or use an `emptyDir`. With the chart:

```yaml
affinity:
  nodeAffinity:
    requiredDuringSchedulingIgnoredDuringExecution:
      nodeSelectorTerms:
        - matchExpressions:
            - key: <the driver's topology key>   # e.g. topology.ebs.csi.aws.com/zone
              operator: Exists
```

`kubectl get csinodes -o yaml` lists each node's drivers and their topology
keys. Both installers handle this case before it fails: `helm install` and
`helm upgrade` look the driver up and add that affinity when
`persistence.pinToStorageDriverNodes` is true (the default; offline renders
such as `helm template` or Argo CD cannot look it up and take
`persistence.storageDriverTopologyKey` instead), and `kwatch.sh` checks the
driver's node coverage before applying and pins the Pod the same way. The
raw `deploy/deploy.yaml` cannot ask the cluster; add the affinity by hand.

Initial operating targets are: readiness within 120 seconds after a healthy
startup and graceful shutdown within 45 seconds. These are SLO targets for
capacity planning and alerting, not guarantees. Queue limits and configured
worker counts remain the authority for memory and delivery capacity.

Use the published image digest for production deployments. Version tags and
chart versions must refer to the same release. Kwatch serves only `/healthz`,
`/readyz`, `/availabilityz`, `/health`, and `/metrics` ; `/status` is added
only when `healthCheck.statusEndpoint` is true (default false, 404 otherwise).
It has no profiling endpoints to protect. `/status` is read-only and lists
object names (workloads, nodes, budgets, webhooks) to anyone who can reach the
health port, so do not expose that port outside the cluster; read it with
`kubectl port-forward`. With the NetworkPolicy on, the health port (including
`/metrics` and `/status`) is reachable only from pods in the release namespace,
from the node ranges in `networkPolicy.kubeletCIDRs`, and from the peers you
list in `networkPolicy.healthIngressFrom`.

The Helm chart renders a NetworkPolicy by default, and `deploy/deploy.yaml`
ships the same policy. Opt out with `networkPolicy.enabled: false` (or delete
the policy from the raw manifest); add your own egress rules with
`networkPolicy.extraEgress`. With the default
`networkPolicy.allowDefaults: true` it admits the health port to its own
namespace, to the `networkPolicy.kubeletCIDRs` nodes and to the scrapers in
`networkPolicy.healthIngressFrom` (a list of `namespaceSelector`,
`podSelector` or `ipBlock` peers, for example your Prometheus namespace). Most
network plugins always let a node reach its own pods, so kubelet probes work
without more (Kubernetes does not let a NetworkPolicy block a pod's own
node); if yours enforces policy on node traffic, set `kubeletCIDRs`.
It allows egress to DNS, to TCP 443 on any address for `api.kwatch.dev`
(license), `api.github.com` (update check) and HTTPS providers,
to TCP
`networkPolicy.apiServerPorts` (443 and 6443) on any address, which covers the
Kubernetes API server and HTTPS notification providers, and to the kubelet on
every node (`networkPolicy.kubeletPort`, default 10250) for node stats. Set
`networkPolicy.kubeletCIDRs` to your node address ranges to limit the kubelet
rule. Providers on other ports need their port in
`networkPolicy.extraEgressPorts`, for example SMTP (25, 465 or 587) for the
email provider, or a custom webhook or self-hosted server on a non-443 port.
It also opens TCP `networkPolicy.dnsMetricsPort` (default 9153) to the cluster
DNS pods in `kube-system` for the DNS request and SERVFAIL rates.
TCP `networkPolicy.kubeProxyHealthPort` (default 10256, `0` omits it) is open
to the nodes for the health page of kube-proxy, under the same
`networkPolicy.kubeletCIDRs` limit.
`networkPolicy.apiServerPorts` must list at least one port, because an empty
egress port list would admit all egress.

In-cluster traffic is open on every port (`networkPolicy.allowClusterEgress`,
on by default), so receivers and probe targets that run in the cluster work
without extra rules. The defaults do not cover what your own configuration
makes kwatch dial outside the cluster:
active probe targets (`http`, `tcp`, `dns`), every `autoServices` Service
and `autoDependencies` endpoint, the port of an `app.proxyURL` given as a `${file:}` reference (the port of a plain URL is opened), and heartbeat or
provider URLs on a port other than 443. With the policy enabled they fail
(for example, active probes report every target down) until you open them
with `networkPolicy.extraEgressPorts`, a precise `networkPolicy.extraEgress` rule,
or, when you accept unrestricted egress from the pod,
`networkPolicy.allowProbeEgressAll: true`. `helm install` prints a warning
when the policy is on and active probes or a proxy are configured. Add
`ingress` or `egress` rules for anything else. The policy is disabled by default: the API server address,
the kubelet port and the alert providers differ per cluster, a policy that
misses one silently stops monitoring or alerting, and existing installations
must not lose connectivity during an upgrade.

### Kubelet stats

Node, container and volume usage (`/stats/summary`, `/metrics/cadvisor`,
`/metrics`) is read directly from each node's kubelet over HTTPS, at the
node's `InternalIP` (else its `ExternalIP`, else its `Hostname`) and the
port in
`status.daemonEndpoints.kubeletEndpoint.Port` (default 10250). kwatch sends
its ServiceAccount token and verifies the kubelet serving certificate with
the cluster CA, which works when kubelet serving certificates are signed by
it (for example with `serverTLSBootstrap`). For kubelets with self-signed
serving certificates set `kubelet.insecureSkipVerify: true` in the mounted
configuration; it cannot be set from a KwatchConfig. RBAC grants `get` on
`nodes/stats` and `nodes/metrics`; `nodes/proxy` is not needed. The kwatch Pod
must reach every node on the kubelet port: allow it in any NetworkPolicy or
firewall in front of the nodes. A node whose kubelet cannot be reached only
loses usage attributes; readiness is not affected.

Reachability is visible as the optional `/health` component `kubelet-stats`:
`degraded` with `kubelet_unreachable` (no node answered),
`kubelet_certificate_unverified` (they answer with certificates the cluster CA
did not sign, the kind and kubeadm default), `kubelet_metrics_api_only` (the same,
while metrics-server gives container CPU and memory instead; disk, volume and
pressure readings still need the kubelet),
`kubelet_partially_unreachable` (some nodes failed, or the round ran out of
time), `optional_permission_denied` (a kubelet answered 401 or 403), or
`source_not_configured`. A node's kubelet counts as unreachable only after
it failed two polls in a row, and never while the node is settling: less
than ten minutes old (its kubelet may still be starting, for example
without its serving certificate yet) or cordoned and on its way out. A
refusal (401 or 403) counts at once. Failed reads are counted by
`kwatch_kubelet_stats_failures_total` and logged at most once every 10
minutes, with one log line on recovery. Each round starts at the first node
the previous round did not reach, so a slow round never starves the same
nodes.

The poller keeps each container's usage history: the memory working set
and CPU use (millicores) peak of every clock hour of the last 24 hours,
and the memory of the run before the last restart. The container carries
the peaks as `memory.peak.24h.bytes` and `cpu.peak.24h.milli`. The
history is saved in the state file's `usage` bucket at most every 5
minutes and when kwatch stops, and loaded when the poller starts, so a
restart of kwatch does not lose the peaks that explain an OOM kill. At
most 40,000 containers are saved (about 2.7 KiB each at most): first the
containers an open incident is about, then those that restarted, then
the most recently read. A pod created again under its name starts a new
history. A record expires 24 hours after the container's last reading,
and a container that left the cluster is dropped once the inventory has
synced. A file
written before this bucket existed opens normally with no history. When
the stored history cannot be read, the session neither restores nor
saves it, so a read error never replaces it with an empty one. It is
part of the kubelet stats poller, so it runs only where that does
(`core.nodes.usage`).

### CPU and probes

The default CPU request is 100m with a limit of 1 CPU, so a burst of
events (for example a nightly node scale-up) is not throttled. The liveness and
readiness probes wait 3 seconds for an answer and tolerate 3 failures in a
row. A `startupProbe` on `/healthz` (every 10 seconds, 30 failures allowed)
gives a cold start up to 300 seconds before the liveness probe begins.

### Node autoscalers

With one replica, kwatch holds one state file under one lock, so evicting
its pod to repack or scale down nodes costs a restart and a gap in
monitoring; the restart resumes from the state volume. With standbys an
eviction moves one pod, and when that pod leads, a standby takes over. The
chart's default `podAnnotations` and the raw manifest set the plain
annotation `cluster-autoscaler.kubernetes.io/safe-to-evict: "false"`,
which asks the cluster autoscaler not to scale down the node the pod runs
on. The chart drops it from two replicas on; with the manifest, delete it
yourself when you run standbys. They do
**not** set `karpenter.sh/do-not-disrupt`: that annotation blocks
Karpenter's consolidation of the Pod's node for as long as the Pod runs,
and a long-lived kwatch Pod showed hundreds of `DisruptionBlocked` events on
a staging cluster. To ask Karpenter to leave the Pod alone anyway, set
`podAnnotations."karpenter.sh/do-not-disrupt": "true"`; to let the cluster
autoscaler scale its node down, set the `safe-to-evict` annotation to `null`.

The chart and the manifests ship a PodDisruptionBudget, `kwatch`, with
`maxUnavailable: 1`. With one pod it still allows the single eviction a
drain needs; with standbys a drain evicts one pod at a time. A pod that is
not ready, such as a standby still catching up, never blocks a drain
(`unhealthyPodEvictionPolicy: AlwaysAllow`, Kubernetes 1.27 and newer).

### Webhooks that change the Pod

The installer, the raw manifest and the chart guide label kwatch's
namespace for the `restricted` Pod Security level. A mutating
admission webhook that adds something that level refuses (a `hostPath`
volume, a privileged or root init container, an added capability)
makes every new kwatch Pod fail admission. Tracing and APM
agents injected into every Pod, some log shippers and some service meshes
do this. The Pod already running is not affected, so nothing shows until
the next restart, upgrade or node drain; then the StatefulSet reports
`FailedCreate` with `violates PodSecurity "restricted:latest"` and no
kwatch Pod exists. kwatch cannot report its own absence: only the
heartbeat can (see "Alerting on kwatch itself").

To check, list the events in kwatch's namespace:

```sh
kubectl -n kwatch get events --field-selector reason=FailedCreate
```

To fix it, keep the namespace `restricted` and take kwatch out of the
webhook's reach. kwatch needs nothing injected:

- Find the selectors the webhook uses with
  `kubectl get mutatingwebhookconfigurations -o yaml`
  (`objectSelector` and `namespaceSelector`).
- If it has a Pod opt-out label, set it with the chart's `podLabels`, so
  upgrades keep it. A label added to the StatefulSet by hand can be lost
  at the next upgrade.
- Otherwise exclude kwatch's namespace in the webhook's own
  configuration.

### Memory

The default memory limit is 768Mi. kwatch sets the Go soft memory limit
(`GOMEMLIMIT`) to 90% of the container limit, read from the
`KWATCH_MEMORY_LIMIT` downward-API variable, so the garbage collector works
harder before the kernel would kill the Pod. An explicit `GOMEMLIMIT` always
wins. Two tests back the numbers on this page. `TestMemoryBudgetLargeCluster`
loads 5,000 simple pods and 500 nodes (with the flight recorder writing to a
real state file) and measured about 51 MiB of live heap; it fails above
54 MiB of live heap or 190 MiB of peak heap. `TestMemoryBudgetTwentyThousandPods`
(below) measures realistic pods. Real pods are bigger than the simple ones,
so size from the realistic figure.

Size the limit from the number of pods. Measured with realistic pods (three
containers, 45 environment variables, six volumes, probes, managed fields;
`TestMemoryBudgetTwentyThousandPods`, run with `KWATCH_MEMORY_20K=1`), kwatch
holds about 24 KB of live heap per pod just after start: about 8 KB in the
informer cache and 16 KB in the model, which keeps one entity per pod and
per container. Plan for twice the live heap, so the garbage collector has
room and a burst of events does not reach the limit.

| Pods | Live heap just after start (about) | Memory limit (raise the request with it) |
|------|-------------------|------------------------------------------|
| up to 2,000 | 60 MiB | `768Mi` (chart default) |
| 5,000 | 140 MiB | `768Mi` (chart default) |
| 10,000 | 270 MiB | `768Mi` (chart default) |
| 20,000 | 477 MiB (measured) | `1280Mi` |

**Hours of churn grow the model.** Deleted pods leave tombstones, and
baselines and notes build up, for hours after a start. In a three-hour run
at 15,000 pods and 3,000 Deployments the model's live heap went from
190 MiB after 20 minutes to 269 MiB after three hours (41% more), with
about 127 MiB of informer cache on top: about 395 MiB, so twice that is
more than the default 768Mi. The informer cache does not grow with churn,
so the whole live heap grows by about a quarter. The table above is
measured just after start: after hours of churn, the default `768Mi`
suits about 8,000 realistic pods and `1280Mi` about 15,000. Size from the
`self-health` heap line after a day on the real cluster.

**Sizing presets.** The chart's `profile` sets requests and limits in one
value, and the Go soft limit (90%) follows each limit:

| `profile` | Memory request | Memory limit | Suits |
|-----------|----------------|--------------|-------|
| `small` | `128Mi` | `256Mi` | Under 100 watched kinds and 1,000 pods |
| `standard` | `512Mi` | `768Mi` | About 10,000 pods just after start, 8,000 after hours of churn |
| `large` | `768Mi` | `1280Mi` | About 20,000 pods just after start, 15,000 after hours of churn |

The chart's default request is 128Mi (limit 768Mi), kept low so upgrades
with an older 128Mi limit still work; kwatch normally uses more, so set the
request to 256Mi or more, with the limit, on bigger clusters.

**Size by watched kinds too.** Besides pods, kwatch runs one informer per
watched resource kind, and each one costs goroutines and an informer cache.
Goroutines are about 100 plus about 10 per watched kind: a cluster watching
234 kinds runs about 2,450. The heap is driven by those caches (the objects
of every kind), so a cluster with many kinds, many custom resources, or many
ConfigMaps, Secrets and ReplicaSets needs more than its pod count says. On a
cluster watching 234 kinds the pod ran at 371Mi: Go about 290 MiB and about
80 MiB of state file pages. Keep at least the default `768Mi` limit, and use a
`384Mi` request, for more than 200 watched kinds or a very large cluster.
Read the kind count from the `self-health` line's goroutines and from the
kwatch page ("Watching N of N resource types").

The table counts pods because they dominate, but kwatch also holds the
other objects it watches. They add to the live heap on top of the per-pod
figure: ConfigMaps and Secrets are cached as hashes of their data (a few
hundred bytes to a few KB each, whatever their size), ReplicaSets and
EndpointSlices grow with the number of Deployments, Services and endpoints,
and every other watched kind (Jobs, PersistentVolumeClaims, Ingresses,
custom resources up to the per-kind and total object caps) costs about the
same as a small pod entry. A cluster with a few thousand ConfigMaps and
Secrets and many old ReplicaSets can need noticeably more than its pod count
suggests, so read the live heap from the `self-health` line after a day on
the real cluster before trusting the table.

**The working set is more than the Go heap.** `kubectl top` and the
dashboard's Resources card show the container's working set, which adds
to the Go runtime's memory (`goHeldMiB` in the `self-health` line: the
heap, goroutine stacks and the runtime's own structures it holds and has
not given back) the pages of the
state file kwatch has read. bbolt maps the whole file into memory, and
reading it (restoring incidents at start, the compactor's passes) brings
those pages in; they count toward the container's memory although the
kernel can drop them under pressure, so they do not cause an out-of-memory
kill on their own. A cluster with a 102 MiB Go heap and a 178 MiB state
file showed a 366 MiB working set: about 150 MiB of the file plus the Go
runtime's memory. Keeping the file small keeps that part small: the
compactor rewrites the file while running when most of it is free pages,
or when it is at least twice the data it holds (keys written in no
particular order leave pages about half full; a rewrite packs them), so
a file like that one, holding 75 MiB of data, shrinks to about half its
size. A copy that would not make the file smaller (records of about one
page each fill their pages) is dropped and logged once, and the next
rewrite waits until the file is twice the size that copy had. When
sizing, add the state file's size (the Resources card or the `state
compaction pass` line, `fileBytes`) to the heap figure below.

**The page cache is counted but reclaimable.** The kernel counts the state
file's cached pages in the container's working set, and drops them under
pressure before it kills anything. A working set near the limit is therefore
not by itself a problem. Alert on Go memory (`goHeldMiB` in the
`self-health` line, or the Go heap series), not on the working set: the
working set includes the cache and will sit high on a busy cluster. Do
not alert on `goReservedMiB`: it is the address space the runtime ever
reserved (Go's `Sys`), including heap already returned to the system.
It is not resident, never shrinks, and often reads well above the
working set (449 MiB beside a 229 MiB working set and a 70 to 86 MiB
live heap on a cluster watching 234 kinds).

**State file size.** Three sizes differ. The logical size is the key and
value bytes the compactor measures (`logicalBytes`, with `<bucket>Bytes` for
each bucket in the `state compaction pass` line). The file is larger: bbolt
keeps free pages and half-full pages inside it (`freeBytes`), and a file
stable at about twice its data is normal until the online rewrite packs it
(it runs when free pages are most of the file or the file is at least twice
its data and 64 MiB more; log level 2 says why a rewrite is "not due"). Under
churn the timeline is held at its 32 MiB cap, so its window is set by that
cap, not by the 7 days: `oldestTimelineAge` in the same line is how far back
it reaches right now, and it is shorter than 7 days on a busy cluster.

The default 768Mi holds about 10,000 realistic pods just after start
(twice the live heap, about 540 MiB, leaves room for the items below) and
about 8,000 after hours of churn; beyond that, raise
`resources.requests.memory` and `resources.limits.memory` together.

**What the heap figure does not include.** Add these on top:

- The state file's pages the kernel keeps in memory (the working set the
  kubelet counts), up to the size of the file. Not measured as a fixed
  number: it depends on how large the file grows.
- The flight recorder's and incident evidence's buffers (log excerpts and
  captured events). The 5,000-pod test includes the recorder's queue, but
  not the evidence of a large outbreak. Not measured.
- Many watched resource types, and large objects (big pod specs, many
  ConfigMaps, ReplicaSets and custom resources). Each weighs more than the
  per-pod figure. Not measured beyond the 20,000-pod test.

Starting points, from the measured 24 KB per pod plus the extras above
(only the 5,000 simple-pod and 20,000 realistic-pod rows were measured; the
others are computed):

| Realistic pods | Memory request | Memory limit |
|----------------|----------------|--------------|
| up to 2,000 | `128Mi` | `768Mi` (default) |
| 5,000 | `256Mi` | `768Mi` (default) |
| 8,000 | `384Mi` | `768Mi` (default) |
| 10,000 | `512Mi` | `768Mi` (default) |
| 20,000 | `768Mi` | `1280Mi` |

These are starting points: measure with the `self-health` heap line and the
container's working set (`kubectl top`, or the dashboard's Resources card),
then adjust. Pods with many containers, large environment lists or many
volumes weigh more.
Every 30
minutes kwatch logs a `self-health` line with the Go heap in use, the
number of goroutines and the sizes of its bounded in-memory maps, so slow
growth shows in the logs before the limit does. Its `stackInuseMiB`
(goroutine stacks), `heapIdleUnreleasedMiB` (free heap not yet returned
to the system) and `gcSysMiB` (the collector's metadata) explain most of
the gap between the heap and `goHeldMiB`. The line's `goroutines` grows
with the watched resource types: each one runs its own watch, about 9
goroutines in client-go (reflector, its resync timer, the watch stream
and its HTTP/2 stream, the event queue and one handler), so about 2,450
goroutines for 234 kinds is normal and stays flat.

The chart takes the container and probe port from `config.healthCheck.port`
(default 8060) and refuses to render with `config.healthCheck.enabled: false`,
because the probes need the health server. With `configSecretName`, keep
`config.healthCheck.port` in the chart values equal to the port in the
Secret. The Secret's `config.yaml` replaces the chart's `config` (they are
not merged). The chart restarts the Pod on a Secret change only when it can
read the Secret through Helm `lookup`, which needs a live cluster; offline
renders (`helm template`, `--dry-run`, Argo CD) cannot see the Secret, so
restart kwatch yourself after editing it
(`kubectl -n kwatch rollout restart statefulset/kwatch`).

## Health and readiness

- `/healthz` reports process liveness. On the leader it fails once the
  pipeline loop made no progress for 5 minutes, so the kubelet restarts a
  hung process.
- `/readyz` reports whether required monitoring infrastructure is ready.
- `/availabilityz` is the readiness probe of the StatefulSet's pods: the
  leader is ready once it holds the Lease, and a standby only while its
  copy is caught up with the leader (`catching up: N changes behind`
  otherwise). Rolling updates and drains wait for it. It is not monitoring
  readiness.
- `/health` reports optional monitor degradation and safe reason codes.
- `/status` (opt-in, `healthCheck.statusEndpoint`) shows open incidents and
  what kwatch cannot see. Its gaps include crash output from pod logs (when
  `pods/log` is refused) and `dashboard links in alerts` with `off: <reason>`
  when alerts carry no dashboard link. At a start the address is not known
  until the Ingresses and HTTPRoutes are listed and applied to kwatch's
  model: until then nothing is logged or shown as off, and the first
  message that links to the dashboard waits for them, at most 10 seconds.

kwatch watches a cluster only with a valid license. With a cached lease or its
grace it starts at once and renews in the background. When the license then
changes (a key added or removed, a first activation, a refusal or a lease that
ended), kwatch starts or stops watching in the same process.
The old health listener keeps answering `/healthz` (and reports not ready)
until the new generation has built everything slow and takes the port over,
so the kubelet's liveness probe (45 seconds of tolerance once the startup
probe has passed) never sees a
closed port for more than the moment of the hand-over. The
`license` component on `/health` is `running` with a valid lease and
`degraded` or `waiting` with a reason otherwise (see "License" in
[configuration](./configuration.md#-license)). While kwatch does not watch the
cluster, `/readyz` and `/availabilityz` answer 503 and the pod is not ready.

`/health` reasons come from a fixed vocabulary; raw errors stay in the logs.
The ones an operator meets most often are `component_stalled` (a required
component stopped reporting progress), `component_failed` and
`component_stopped`, `permission_denied` and `optional_permission_denied`,
`api_unavailable` and `optional_api_unavailable`, `cache_sync_pending`,
`cache_sync_timeout` and `cache_sync_failed`, `handler_panics` (the event
handler of a watched kind keeps panicking, so its objects are not reaching
the model), `watcher_failed`,
`persistence_restore_failed`, `storage_reset`, `storage_over_cap`,
`trail_restore_failed`, `persistence_write_failed`,
`heartbeat_failed`, `config_overlay_invalid`, and, in the `coverage` object,
`permission_denied`, `api_unavailable`, `cache_sync_failed`,
`cache_sync_timeout`, `cache_sync_pending`, `handler_panics`,
`disabled_by_config`, `watch_budget_exceeded`, `object_cap_reached` and
`unknown`. The earlier names `sync_timeout` and `budget_exceeded` are still
read on input and shown under the new ones. Two optional components are
easy to meet: `pod-logs` (`optional_permission_denied` while the API refuses
`pods/log`, so crash output is not shown) and `usage-history`
(`persistence_restore_failed` or `persistence_write_failed` when the saved
container usage history cannot be read or written; nothing is lost but the
usage peaks across a restart). The `delivery-outbox` component also reports
`trail_restore_failed` when the saved send trail could not be read back. The
[configuration reference](./configuration.md#-health-reasons) lists all of
them with their meaning.

An absent optional Kubernetes API is reported as degraded and does not create a
synthetic incident. `/readyz` succeeds only when the Pod holds the Lease, has
claimed the state file, every source finished its initial list, and delivery is
running. Readiness is withdrawn again while a required source (Pods, Nodes) is
unavailable, for example after its permission is revoked, and returns when it
recovers; this does not restart the Pod. A source counts as listed only once
kwatch has processed every object of its initial list.

Source health is reported from the start, every 30 seconds, not only after
the initial list: a required kind that is forbidden or not served never
finishes listing, and `/health` shows `source-<resource>` as degraded with
its reason (`permission_denied`, `api_unavailable`, `cache_sync_pending`)
while `/readyz` stays failing. Once a kind has synced, a watch that keeps
failing is shown too: when no list or watch got through for two minutes,
`source-<resource>` degrades with `cache_sync_failed` until a list or watch
succeeds again. That is a health signal only; readiness does not change.

Readiness waits for the optional kinds as well as the required ones, but
not without bound: after two minutes (`DefaultOptionalSyncTimeout`, the
same as the readiness target above) an optional kind that has not listed is
reported as `cache_sync_timeout` and kwatch becomes ready without it. A
kind the API refuses (forbidden, not served) does not hold readiness at
all. The first alerts of a cold start do not wait for the optional kinds
either: the startup hold ends when Pods and Nodes have listed, and a kind
that lists later is compared with the saved state when it does. The two
minutes are not configurable.

## Shutdown and recovery

Kwatch gives its components a bounded shutdown window. On termination
readiness drops at once, the sources stop with the engine, the final incident
snapshot is written, queued alerts are sent (or dead-lettered once the drain
deadline passes, keeping their outbox records for the next start), provider thread IDs from those last sends are saved, and the
state file is closed. If the Lease was lost instead, nothing more is sent:
queued alerts are dead-lettered, because this Pod no longer holds the Lease
and must not send; their outbox records stay, so the next session sends them. If a dependency does not stop within its deadline,
Kwatch records a shutdown timeout and exits rather than waiting forever.

**A lost Lease rejoins in the same process.** When the Lease is lost while
kwatch is running (the API server was unreachable for longer than the renew
deadline, for example), the session ends as above and kwatch then builds a
new generation instead of exiting. The new generation
goes through a fresh election, checks that the Lease names this Pod and
claims the state file with a new epoch, exactly as a start does, so it
either leads again or waits as a standby when another Pod took the Lease.
The old health listener keeps answering `/healthz` until the new one takes
the port; `/health` shows `leader-election` as `degraded` with
`leadership_lost`, and `/readyz` stays failing until the Pod leads and has
synced again. `kwatch_leadership_rejoins_total` counts the rejoins. The
same rejoin follows a Lease lost while the new session is still starting,
and a session start that fails on an API server outage (5xx, 429, timeouts,
refused or reset connections) or finds the Lease already naming another Pod;
each such start that fails in a row doubles the wait before the next rejoin,
from 1 to 30 seconds, and the error is logged and shown on the `state`
component. kwatch still exits with code 1, and Kubernetes restarts it, in
two cases. First, whenever it cannot prove the old session stopped: the
session did not end within its shutdown budget, the state file was not
released, or delivery did not stop within its drain deadline after a lost
Lease, also when a license change was asked for at the same time (an HTTP
send still in flight cannot be fenced by the state file). Second, when a
step fails in a way waiting cannot fix: an invalid configuration, any other
error from a session start or a running required component, or a startup
API error that is not retried (see
[API server outage](#api-server-outage)).

The pod gets a 150-second termination grace period: 60 seconds to stop,
plus 90 (`replica.handoverSeconds`) for a leader to stay until a standby has
its state. A required
component failure (delivery or the pipeline) or an internal stall makes the
Pod unready immediately, before any shutdown work, then cancels the active
session and lets Kubernetes restart it. The heartbeat monitor pings only
while monitoring is ready, so an external dead man's switch notices a Pod
that is up but not monitoring.
Optional component failures remain visible as bounded degraded health states and use
bounded restart backoff; they do not create synthetic incidents.

After a restart the pipeline restores open incidents from the
state file, so they are not announced again, and waits until its model is
rebuilt before it may recover a restored incident, so detectors can re-raise
their findings: the required sources synced plus a two-minute settle (one
detection pass and the first kubelet-stats and log rounds), and for each
incident every kind it reads synced and no wait still counting on its objects.
Ten minutes from the sync bound the wait when a kind never syncs. Once every source
has finished its initial list, Kwatch compares the saved object fingerprints with
the live cluster and records changes made while it was down, so root-cause
analysis can still find a rollout that happened during the gap. Kubernetes
Events that expired while Kwatch was unavailable cannot be reconstructed.

A Secret or ConfigMap whose data was edited before Kwatch
started is not lost either: the informer keeps the time of the last edit
of its data (one short annotation on the cached object, never a value, key name or
user), and once the sources have synced Kwatch records it as a change
made at that time by "unknown (edited before kwatch started)", so a
pod that failed on that edit is blamed on it. It is recorded only when
nothing already holds a change to that object at or after the edit, and
when a pod that reads the object was running before the edit and no pod of
another owner started after it (a rollout since the edit is as likely the
cause). An object that was only created, or whose edit time is not known,
gets nothing.

kwatch also saves its detection clocks with the fingerprints (every 5 minutes
and at shutdown, one value of the state bucket): when each bad state a
check waits out began, its tracked readings, when each failure read from
an event began (an event listed again after a restart begins at its last
sighting), and the start, recent changes
and first sighting of the values of the objects that fail, are waited out
(a check still counting down on them) or changed in the last hour, and of
the owners of failing pods and the versions those own (ReplicaSets and
ControllerRevisions), and of the EndpointSlices of failing Services, which
date since when each is empty. After a downtime of five minutes or less a
value that comes back unchanged keeps its saved start, so a wait due before
the restart is due on time. A value that changed meanwhile, or a longer
downtime, starts again (`detection clocks not restored` with the `gap`).
`restored detection clocks` logs how many `onsets` and `entities` came
back. The export is bounded to 4096 onsets, 4096 failure starts, which
never take an onset's place, and 32768 attribute clocks: on a
cluster of about 3,000 objects it is typically a few hundred kilobytes
(the objects changed in the last hour), and at most about 4 MiB. Baselines keep the restarts of the last
hour (at most 64 per workload), and an incident record keeps how much of its
timeline the last delivered message covered and the risks it was saved
with, so the first update after a restart tells only what is new.

The crash-log lines kept as evidence (at most 256 containers of 50
redacted lines, read in the last 24 hours) are one more value of the
state bucket, `crashlogs.kept`. The crash-log round saves it every 5
minutes when it changed and at shutdown, and restores it when it starts;
lines older than 24 hours, or not shaped like a fresh read, are dropped
then. It is typically a few kilobytes per failing container and at most
about 3.5 MiB. A value that does not decode restores nothing; when the
state file cannot be read the session does not overwrite it either.

**One message per restart.** A restart sends at most one message,
once the restored incidents' findings are back (about two minutes after the
sources synced, at most ten). It carries the gap after a long downtime (the
gap report: how long nothing was watched, what changed and what crashed
meanwhile), the restored incidents that are news, and how many ongoing ones
are unchanged ("12 ongoing issues unchanged", with the dashboard address when
there is one). A restored incident is news when nobody was told about it yet
or its findings are now louder than the tier it was told at; a problem found
after the restart that was failing since before it is news too. Incidents
told before and unchanged are counted, never listed again, and the message's
tier and severity come from the news alone, so a page that was told days ago
does not make a restart message critical. With no gap worth reporting and no
news, nothing is sent: a quiet restart stays quiet, and only the audit log
(`delivery: quiet restart`) and the dashboard's kwatch page record it. A
restored incident that a listing or roll-up only named, and that never had a
message of its own, gets one introduction of its own once its findings are
back, threaded under the listing like a roll-up's introduction. The startup
marker remembers that it was introduced, with the fingerprint it told, until
the incident is over, so it is sent once, not again after later restarts,
and never pages by itself. The risks a digest already named are remembered
the same way and are not named again after a restart.
**Restart reasons.** When kwatch is asked to stop (SIGTERM) it notes,
from what it already holds in memory and without another API call,
whether its own node was cordoned, being deleted, NotReady or tainted
as going away (cordon, cluster autoscaler, Karpenter, cloud termination
notices), and whether its own pod had a `DisruptionTarget` condition.
The next start compares that and the previous pod, node, version and
configuration with its own, and asks the API about the previous pod only
when it was replaced. The dashboard's kwatch page and `/api/status`
(`self.lastStop`, `self.restarts`, with `text` in plain words) show:

| Reason | Shown as | When |
|:--|:--|:--|
| `graceful_shutdown` | normal restart | stopped on a signal with nothing else to explain it, such as a deleted pod |
| `deployment_rollout` | a new version or new settings rolled out | the version, the configuration file or the pod template changed |
| `node_disruption` | its node was drained, shut down or removed | its node was cordoned, deleted, NotReady or tainted as going away, or the pod moved to another node with nothing else changed |
| `eviction` | evicted from its node | the pod was evicted or preempted (its `DisruptionTarget` condition, or the old pod left with reason `Evicted`) |
| `oom_killed` | ran out of memory | the previous container was OOM killed |
| `leader_handoff` | another kwatch took over | it lost the API server or the state lock, or another pod of its StatefulSet led in between |
| `internal_failure` | kwatch stopped on an internal error | a required part failed, or it crashed |
| `api_unavailable` | could not reach the Kubernetes API | the restart could not be explained because the API did not answer |
| `unknown` | unknown reason | nothing says |

Crash-log reads (the previous run's output of a crashed container, and the
current output of a running container whose probe gets an HTTP error
status) back off for 5 minutes after the API refuses `pods/log`, and a
refusal never becomes an incident: `/health` shows `pod-logs` degraded and
`/status` lists the gap.
Detectors keep a stale Lease or a CronJob that did not run as it was (they
neither raise nor resolve `LeaseStale` or `CronJobNotScheduled`) while the
data they read is stale.

The state file is created with owner-only permissions and can be removed to
reset Kwatch: it then starts cold and sends one startup summary. Store failures are
reported through health diagnostics.

## Storage

The state file `/var/lib/kwatch/state.db` holds one bucket per data class:
incidents, changes, baselines, evidence, timeline, object
fingerprints, lifecycle state, provider thread IDs, the delivery outbox, the
send trail behind the dashboard's "Who was told", the flight recording,
and the container usage history (see "Kubelet stats").
Every write,
including compaction, first checks the store's claim epoch, so a process that
lost the Lease cannot write or delete anything.

**Schema changes migrate the store.** A release that changes the file's
layout bumps its schema version and ships a migration step from the
previous version (`internal/storage/migrate.go`). When the file is older
and every step from its version to the current one exists, kwatch copies
it to `state.db.pre-migration-v<old version>` (when the volume has room
for twice its size; only the latest copy is kept), then runs the steps
and the version bump in one write transaction at open: the file is either
fully migrated or left as it was. The log says `state store migrated`
with `fromVersion` and `toVersion`, and nothing is reset.

**Otherwise the store resets.** When the file is newer than the release
(a downgrade), older than the first migration step, its migration fails
(`reason` `migration_failed`; the transaction rolled back, so the file set
aside is the one before the migration) or bbolt cannot read it, Kwatch
renames it to `state.db.corrupt.<UTC time>` (the newest two copies are kept,
older ones are deleted; a copy larger than a quarter of the volume limit is
deleted at once), creates a fresh store, and continues: it starts cold and
sends one startup summary. The delivery outbox and the thread IDs are copied into the
fresh file after a schema change and, best effort, after an unreadable or
corrupt file too (records and buckets that still read are carried, the
rest are skipped; a file bbolt cannot open carries nothing), so queued
pages and resolves are still sent and chat and ticket threads continue.
With state encryption, a record is carried only when the configured key
opens it: it stays encrypted, or is written plain while encryption is
being turned off. Their records carry their own version: a record in a layout the new
release does not know is dropped and counted by the outbox drop metric.
Everything else is rebuilt from the cluster, so open incidents are
re-announced once. The log line `state store reset` shows `carriedRecords` and `skippedRecords`. A locked or otherwise unknown open error does not reset; startup
fails instead. The event is logged with the old
version and reason and appears on `/health` as the degraded `state-store`
component with reason `storage_reset`; it does not affect readiness. The
`kwatch_storage_resets_total` metric counts it by reason (`schema_mismatch`,
`unreadable`).
A file locked by another process or on an inaccessible volume is not reset;
startup fails and is retried by Kubernetes.

**Rolling back to an older release.** If the state file was written by a
newer release, the older one does not try to read it. It keeps that file
next to the new one as `state.db.corrupt.<UTC time>`, untouched, and
starts a fresh file. Only the queued alerts (outbox) and the chat and ticket
thread IDs come across. Open incidents, history, baselines and evidence are
not carried: kwatch rebuilds the picture from the cluster and announces
the open incidents again once. The log line `state store reset: the old
file was kept` names the copy in `keptAs`, and
`kwatch_storage_resets_total{reason="schema_mismatch"}` goes up by one. The
newest two copies stay (see above), so roll back and forward only a few
times before you copy one off the volume if you want to keep it. Going
forward again later does not bring the old history back by itself: the
newer release migrates the fresh file. To read the kept copy, copy it off
the volume and open it with a tool for bbolt files.

A single record that cannot be decoded is skipped, counted
(`kwatch_storage_corrupt_records_total`), and logged once per bucket per
start. It never stops startup. An undecodable outbox record can never be sent,
so it is deleted at start and logged with its key.

**Retention.** A background compactor runs every 15 minutes in the active
session, off the decision path, in transactions of at most 500 entries. It
stops within one transaction on shutdown or loss of the state lock.

| Data | Retention |
| --- | --- |
| Changes | 7 days after the entry time, and at most 32 MiB. A cluster of 15,000 pods writes about 1 MB an hour, so the cap holds about 30 hours there |
| Timeline | 7 days after the entry time, and at most 32 MiB. The size cap can come first: a cluster that writes an entry every second or two, or that wakes up with hundreds of workloads, keeps hours, not 7 days (about 2 hours at 15,000 pods, which write about 17 MB an hour). Incident records live in their own bucket and are not affected |
| Flight recording | 48 hours, and at most 64 MiB, which is about 12 hours at 15,000 pods (see "Capturing an incident") |
| Evidence | Not written: an incident's log excerpts and termination messages are part of its incident record and stay as long as the incident. `state.retention.evidence` is still accepted but changes nothing |
| Resolved incidents | 7 days after resolution |
| Baselines | Dropped 7 days after their workload is gone (checked every 10 minutes) |
| Delivery outbox | Until a provider accepts the job; at most 2048 jobs, none older than 24 hours at restore |
| Send trail | The 512 incidents told most recently, 16 delivery attempts each (the newest, plus the first one a channel accepted); the trail of an incident whose record is gone is deleted at the next start |
| Usage history | 24 hours after the container's last reading; at most 5000 containers, the most recently read |
| Open incidents, fingerprints, state, threads | No expiry |

**Size cap.** The logical size of the store (the bytes of keys and values) is
capped at 512 MiB by default. Over the cap, the compactor deletes the oldest
entries first across the timeline, changes and the flight recording, but
always keeps at least a quarter of the cap for history. Open incidents,
baselines, fingerprints, state,
threads and the outbox are never evicted; if they alone keep the store over
the cap, `/health` shows the degraded `state-store-size` component with reason
`storage_over_cap`, and monitoring continues. `state.maxSizeMiB` sets the
cap, and the timeline, change and flight recording caps in the table follow
it in proportion (`1024` keeps twice their bytes); `state.retention` sets
the retention of changes, the flight recording and resolved incidents. Both
need a restart. Retention deletes are counted by
`kwatch_storage_expired_total` and size-cap deletes by
`kwatch_storage_evicted_total`.

**Physical size.** Every compactor pass logs `state compaction pass` with
`fileBytes`, `freeBytes` (free pages inside the file), `logicalBytes` and the
live bytes of the timeline, evidence and incidents, and publishes the file
size and free pages as `kwatch_storage_file_bytes` and
`kwatch_storage_free_bytes`. When free pages are at least 64 MiB and half of
the file, the same pass rewrites the file while running: it copies the live
data to `state.db.compact` and renames it over the original, which pauses
writes (never the decision loop) for about a second per 50 MiB of live data
and is counted by `kwatch_storage_rewrites_total`. It needs the same free
space as the startup copy and is skipped without it. A file left by an older
release is trimmed and rewritten by the first pass after the upgrade. At open
the whole file is read once, front to back, before its pages are checked, so
a slow network volume is not read page by page at random.

bbolt reuses freed space but never shrinks its file, so the
file is larger than the live data, and the volume fills with file bytes, not
logical bytes. The cap therefore also applies to the file: when the file is
clearly past the cap, the compactor lowers its logical target by the excess so
the freed pages are reused and the file stops growing. When the file is more
than a quarter past the cap at startup, Kwatch copies the live data into
`state.db.compact` and renames it over the original before it claims the
store. The copy runs only when the volume has free space for the live data
plus a 64 MiB margin; otherwise it is skipped and logged, and the original file
is used. If the copy fails, the original file is also used unchanged. No
backup of the old file is kept. The default 2Gi volume holds the file, which
is rewritten once it is more than a quarter past the cap, and the temporary
copy.

**emptyDir volumes.** The kubelet evicts a Pod whose `emptyDir` passes its
`sizeLimit`, and the file system reports the node's disk, not that limit. With
`persistence.emptyDir=true` the chart sets `sizeLimit` from
`persistence.emptyDirSizeLimit` (default 2Gi) and passes the same value as
`KWATCH_VOLUME_LIMIT`, so the free-space check for the startup copy uses the
real limit. An `emptyDir` loses all state when the Pod is rescheduled; use it
only for evaluation.

### Encrypting the state file

kwatch runs once per cluster. Its key Secrets `kwatch-digest-key` and
`kwatch-state-key` have fixed names and are kept on uninstall, so a reinstall
under the same release name picks up the same keys. Helm refuses a different
release name in that namespace while the old Secrets exist; add
`--take-ownership` to adopt them and keep the encrypted state readable.

Set `state.encryption.enabled: true` (chart: `config.state.encryption.enabled`)
to encrypt the state file at rest. Every stored value is sealed with
AES-256-GCM; the timestamp header stays readable so retention and the size cap
work without the key. The key is generated into the Secret `kwatch-state-key`
in kwatch's namespace, which the installer manifests and the chart ship empty
with a Role limited to `get` and `update` on that one name. The key is never on
the state volume, so a copy of the volume cannot be read.

- **Turning it on** encrypts the existing file during the next compaction pass,
  in small transactions, with no downtime. New writes are sealed at once.
- **Turning it off** writes the values back plain in the same way. The key must
  still be in the Secret until the pass finishes; kwatch then forgets it.
- **Keep the Secret.** The chart keeps it on `helm uninstall`. Without its key
  an encrypted file cannot be opened.
- **Failures stop the start, never fall back to plaintext.** If encryption is on
  and the Secret cannot be read or written, kwatch exits with
  `state encryption key unavailable ... refusing to store state in plaintext`.
  A file encrypted with another key, or with no key available, stops with
  `state file was encrypted with a different key` or `state file is encrypted
  but no encryption key is available`; `/health` shows the state store as
  failed. A single value that fails authentication (tampering or damage) is
  skipped and counted like any corrupt value.
- **Cost.** Sealing a 2 KiB value adds microseconds; a write is dominated by
  the disk sync (about 38 ms either way in the benchmark, within noise). The
  first pass over a file rewrites every value: about 3 s for 5,000 values of
  2 KiB on a laptop.
- **Not covered.** The last-good overlay peek reads the file without the
  key, so with encryption on it reads as unavailable and falls back. Values are not
  bound to their bucket and key.

## Capturing an incident

Kwatch always keeps a flight recording: the observations its sources hand
the pipeline (what the scenario library replays), sanitized when written,
in the `flight` bucket of the state file. It is a ring: batches older than
48 hours go, and past 64 MiB the compactor drops the oldest first, so a
busy cluster keeps fewer hours, never more bytes. There is no setting; it
is part of the state file's 512 MiB logical cap and only ever evicted
first. A repeat of an unchanged state is skipped (and recorded again every
10 minutes), and batches are compressed, so a typical cluster keeps the
whole 48 hours in far less than the cap. Recording never delays the
pipeline: a full queue (8192 entries) drops the oldest and a failed write
is dropped, both logged at `-v=2`. Memory is bounded by that queue and
20,000 remembered states, about 10 MiB at most.

**What is in it.** Names, namespaces, UIDs, actors, GitOps applications,
event sources, images and label values are salted hash pseudonyms
(`pod-` style names such as `name-468f1de69a`), the same everywhere, so
owners, selectors and rollouts still line up. Reason codes, numbers,
booleans and times are kept.

Free text (a crashed container's first error line, Warning event
messages, condition and termination messages, probe and volume errors,
change causes) is kept **scrubbed**, because most causes are read from
it, so a replay of the export sees the same evidence kwatch saw:

- credentials are removed, as everywhere kwatch keeps text;
- an object or namespace name gets the same pseudonym inside the text as
  everywhere else, whatever its case and next to any punctuation
  (`volume_name`, `pvc/name`), so "dial tcp name-3f1c…:9000" still names
  that Service;
- a name right after a Kubernetes kind is hidden even when kwatch never
  saw the object (`configmap "service-c-config" not found`, `Secret
  db-creds`, `deployments.apps "api"`), with the pseudonym the object
  gets if it appears later; so are the object and namespace labels of a
  cluster DNS name;
- container images, email addresses and outside host names
  (`docs.example.com`, `DB01.Corp.Example.COM`, `db-1.corp-internal`)
  get pseudonyms of their own; Kubernetes' own domains
  (`node.kubernetes.io/not-ready`) and cluster DNS suffixes stay;
- everything else stays as written: the words of the error, codes,
  numbers, IP addresses, ports, versions, file names (`main.go`) and code
  names (`app.ConfigError`, `Main.run`);
- each text is cut to 512 bytes.

Changed field values (an edited environment variable, say) are never kept
as text: a setting may hold a secret no pattern recognises. Scrubbing is a
pattern match, not a guarantee: a plain word that is also a name kwatch
never saw as an object or after a kind word, a dotted name written like
code (a type, `Db.Example.Error`, or a type and a method,
`Service-c.corp`), a host whose last label is also a file extension
(`mycorp.sh`), and names shorter than 3 characters stay. A namespace
or object named like a common word (`default`, `app`, `api`) stays a
word in text unless a kind word names it. Read an export before sharing
it. To drop
all free text as before, set `persistence.flightRecorderText: false` in the
Helm values (or `KWATCH_FLIGHT_TEXT=false` on the container); recordings
made either way load the same. A Secret keeps only numbers,
booleans and times; its key names, types and digests are hashed. The salt
is random, created once and kept in the state file; it is never exported.
The state file itself still holds real names (incidents, changes), so
treat it as before; the exported file is the one to share.

**Export a window.** The state file is locked while kwatch runs, so the
command reads a copy of it, taken next to the output file (it needs free
space for it, up to the file size, and removes it after). Run it in the
leading pod: `kwatch-0` with one replica, else the pod
`kubectl -n kwatch get pods -L kwatch.dev/role` shows as `leader` (or the
Lease holder):

```sh
kubectl exec -n kwatch <pod> -- \
  kwatch replay-export --since 2h --out /var/lib/kwatch/incident.jsonl
kubectl cp kwatch/<pod>:/var/lib/kwatch/incident.jsonl ./incident.jsonl
```

`--since` and `--until` take a duration back from now (`2h`, `30m`) or an
RFC 3339 time; `--state` names another state file (default
`$KWATCH_DATA_DIR/state.db`). The log starts at `--since`, with the latest
state of every object seen before it written first, so a replay begins
from the cluster as it was. A copy taken while kwatch writes can fail to
open; run the command again. The export is the log format of
`internal/replay` and the scenarios, nothing else.

**Turn it into a scenario.**

1. Copy the file to `internal/scenarios/testdata/recorded/<name>.jsonl`.
2. Write `<name>.expect.json` next to it, before replaying it, in the
   format of `docs/contributing-scenario.md`: the `root` that a person who
   knows the cluster would blame, written with the pseudonyms the log uses
   (look the entity up in the log: `grep -m1 '"kind":"deployment"'`), its
   `tier`, a `maxMessages` budget and `mustNotBlame`.
3. Run `make alert-quality`. The case appears under "Recorded scenarios",
   scored and never tuned against: a miss is reported, not fixed by
   changing rules to fit the file. The recorded accuracy gate is
   informational until ten recorded cases exist.

**Cause self-check.** When an incident resolves, kwatch notes whether
recovery followed a change to the cause it named (the cause entity changed
or recovered before the members recovered), a change to something else
nearby, or no change. Counts are kept per rule for 7 days (at most 48
rules, a few kilobytes) in the state file, and `/status` shows, per rule,
"cause confirmed by the fix in 3 of 4 resolved incidents (last 7 days)"
(`causeChecks` in the JSON). It is display only: it never changes a
confidence, a tier or a message. Incidents superseded by a revised cause
are not counted.

**Likely wrong causes.** An incident whose recovery followed a change to
something other than the cause it named (the "something else changed"
count) is also kept by name: at most 50 over the same 7 days, saved with
the counts. `/status` lists them under "Likely wrong causes" with the rule,
the entity blamed, what changed instead and the `kwatch replay-export
--since … --until …` window (10 minutes either side of the incident); the
dashboard's kwatch page shows the same list with the full command while
the recording still holds it (48 hours). Export one, label the cause a
person would blame, and add it under "Turn it into a scenario" above. Like
the counts, the list is display only: it never changes a confidence, a
tier or a message.

## Log streams and format

kwatch writes INFO and WARNING lines to stdout and ERROR and FATAL lines to
stderr, in klog's text format (`I1109 12:00:00.000000 1 file.go:56] "msg"
key=value`). Container log collectors mark everything on stderr as an error,
so only real errors show up as errors.

Set `KWATCH_LOG_FORMAT=json` (or `app.logFormatter: json`; the variable wins)
for one JSON object per line instead. The fields are `ts` (RFC 3339 with
nanoseconds), `level` (`info`, `warning` or `error`), `msg`, `caller`
(`file.go:56`) and every key/value pair of the line. Errors go to stderr, the
rest to stdout. Point your log tool's severity at the `level` field; the audit log has the same `level` and a `message` field.
The audit log also has a `severity` field: the incident's severity, not the
line's. Datadog reads `severity` before `level` by default, so a resolved
critical incident shows as critical there; add a Status Remapper on
`level` to the pipeline that receives kwatch logs.

## Auditing incidents from the logs

Every lifecycle step is one default-level log line with
`component="incident"`, the incident ID, its root and its tier, so what
kwatch decided can be followed from the logs alone:

| Line | `operation` | Extra fields |
|:--|:--|:--|
| `incident opened` | `open` | `reason`, `sendsAt` |
| `incident resolved` | `resolve` | `reason`, `lasted`, `quiet` |
| `incident reopened` | `reopen` | `times`, or `from` for a superseded one |
| `incident flapping` | `flap` | `cycles`, `what` |
| `incident page held: failing again` | `hold` | `times` |
| `incident tier changed` | `tier` | `from`, `to`, `why` |
| `incident paged: keeps coming back` | `page` | `reason`, `repeats` |
| `incident cause changed` | `cause` | `from`, `to`, `why` |
| `incident cause revision not sent` | `revise` | `why` |
| `incident superseded` | `supersede` | `by`, `root` |
| `incident supersede cancelled` | `supersede` | `by`, `why` |
| `incident acknowledged` | `ack` | `on`, `by` |
| `incident acknowledgement removed` | `ack` | |

Every tier change after an incident opened is logged, whatever made it:
new members, a reopen lowering a page to a notification, a held page
released, a page held for its sibling, a tier lowered to the digest or
raised past boot. Only a settling incident (its tier is in its `incident
opened` line) and a restored one still in its restore grace do not log.

Each incident keeps its last 50 timeline events. Past that, an event
already reported that a later event repeats (same text, same member) is
folded into the later one, which counts it (`repeats` in the dashboard
API), so a failure that keeps coming back cannot push out the start of
the story; only without such repeats do the oldest events go.

An announcement the configured scope drops (namespaces, reasons,
silences) is logged once as `incident not announced: out of scope`
(`component="pipeline"`), so a filtered-out failure leaves a trace.
While such an incident keeps failing, the scope is asked again at most
every 30 seconds; when it allows the incident (a maintenance window ended,
a silence expired) the incident is announced then and logged as `incident
back in scope: announced` (`component="incident"`).

The dashboard logs sign-in, sign-out and every failed request (`401`,
`403`, `429`, `5xx`) at the default level; successful reads, which an
open page makes every few seconds, only at `-v=2`. Wrong passwords and
tokens are limited per client (10 a minute); behind a trusted proxy
only the client the proxy names is limited, and 100 failures through
one proxy in a minute log `many dashboard sign-in failures through one
proxy` once, without refusing anyone (`docs/dashboard.md`, "Access and
limits").

A kind counts as synced for the detectors only once its first list is
in the model, so the first seconds after a start do not report listed
objects as missing. A detector that needs a kind not synced yet keeps
its earlier findings instead of clearing them. A custom-kind run that
finished failed (one recording `status.finishedAt` or
`status.completionTime`, such as an Argo Workflow) goes to the digest a
day after it ended; a long-lived object in a failed phase stays a
warning.

## Delivery guarantee

Delivery is at least once, not exactly once. A delivery is written to the
persisted outbox when a provider queue accepts it, and removed when the
provider (or its fallback) accepted it or it was dead-lettered. After a
restart or crash the next session re-queues what is left, oldest first,
before any new work. The outbox keeps at most 2048 jobs and drops a job older
than 24 hours at restore, so a message is not lost across a restart within
those bounds. A send that was interrupted mid-request may repeat after the
restart, because Kwatch cannot know whether the provider received it. If the
outbox cannot be read at startup, delivery still works but without crash
protection, and `/health` shows the degraded `delivery-outbox` component with
reason `persistence_restore_failed`. Watch
`kwatch_delivery_outbox_dropped_total`,
`kwatch_delivery_outbox_write_failures_total` and
`kwatch_delivery_dropped_total`.

The send trail (what became of each incident's messages, shown as "Who
was told" on the dashboard) is saved, while the dashboard runs (`dashboard.enabled`), by the outbox writer with its own batches and
loaded at the next start, so a restart keeps it; without the dashboard
nothing reads it and it stays in memory only. It is
bounded like the in-memory trail (512 incidents, 16 attempts each), and
a trail whose incident is no longer in the state file is deleted at
load. A file written before this bucket existed opens normally and
starts with an empty trail; the bucket is not carried across a store
reset. A failed trail write is logged (`write delivery trail`) and
retried with the next batch; it never affects delivery.

Startup summaries and plain notices (startup, upgrade, test) are information:
paging providers (PagerDuty, Opsgenie, Squadcast, GoAlert, Zenduty,
incident.io, iLert, SIGNL4) and issue trackers (GitHub, GitLab, Gitea, Jira,
ClickUp, ServiceNow) do not receive them, because nothing would close the alert or issue
they open. Splunk On-Call, Alerta, Sensu Go, Datadog, New Relic, SNS and
Splunk HEC receive them as informational.

## After a crash

The state file is a transactional database, so a kill (SIGKILL, OOM, node
loss) at any moment leaves a file that opens at the next start. What is
guaranteed, and tested by killing a real process in the middle of each write:

- **Incident records, change store, digest state.** Every write is one
  transaction: it is there whole or not at all. A write that finished before
  the kill is there. Open incidents come back open; at most the last moment
  of changes before the kill is lost.
- **Online file rewrite.** The rewrite copies the live data to
  `<state file>.compact` and renames the copy over the file. A kill during
  the copy leaves the original whole. The leftover copy is never read: the
  next claim of the file deletes it before free space is measured, so it
  does not count against the volume. The copy is opened before the
  rename, so a copy that cannot be opened leaves the original in use. A
  kill after the rename leaves the new, whole file.
- **Messages.** A crash between a provider accepting a message and the outbox
  forgetting it sends that message again once at the next start, with the
  same conversation key and alert key, so a thread or a paging alert takes it
  as the same one. It is not marked as a repeat, and a second restart sends
  nothing. A message queued but not yet sent is sent after the restart.

A file that cannot be read at all is replaced by an empty one (see
[Storage](#storage)); that is a reset, not a crash outcome.

## Security and data sent out

Kwatch serves no diagnostic endpoints. Besides SelfSubjectAccessReviews
for its permission audit (not persisted), it writes only in its own
namespace, and only objects it names:

- its own Lease;
- the Secrets it keeps keys in, with `get` and `update` on each name only:
  the license instance Secret `kwatch-license-instance` (kwatch updates its
  instance key there, and a `deactivated-at` field appears when the license
  is deactivated from the installer's License menu; the audit checks this
  grant when a key is set), `kwatch-digest-key`, `kwatch-state-key` (with
  state encryption on) and `kwatch-replica-ca`;
- with replicas, its own pods: the leader sets their `kwatch.dev/role`
  label and deletes the claim and pod of a stuck standby, with an Event on
  its StatefulSet for each repair (see
  [What kwatch changes in its own namespace](#what-kwatch-changes-in-its-own-namespace));
- one Event when no alert destination is configured.

Secret values are only hashed, and evidence is redacted before
it is stored or rendered. Provider credentials come from mounted files, never
from plain configuration.

**Provider destinations.** Alert providers never send to a cloud
instance-metadata address. The check runs on the URL host before any
I/O and again, at dial time, on the address being connected, so a name
that resolves (or later rebinds) to one is refused too; the connection
to a configured proxy is not checked. The list is shared
(`internal/cloudmeta`): the link-local ranges 169.254.0.0/16 (which
holds 169.254.169.254) and fe80::/10, fd00:ec2::254, 100.100.100.200,
the names `metadata.google.internal` and `metadata.goog`, and any of
these addresses in IPv4-mapped or NAT64 (`64:ff9b::/96`) form. The
addresses are the same ones `KwatchConfig` probe targets refuse. A
mistyped or hostile webhook URL therefore cannot read the node's cloud
credentials. Private and in-cluster
addresses are allowed; see "How providers work" in
[providers](providers.md).

**Dashboard link.** With the dashboard on and exposed by an Ingress or
HTTPRoute in kwatch's namespace, alert messages link to it (see "Link to
the dashboard" in [providers](providers.md)), so the dashboard's host name
reaches every provider that receives a message. The link carries no token;
opening it still needs a dashboard sign-in. To keep the host name out of
alerts, expose the dashboard some other way (port-forward, a
LoadBalancer Service) or from another namespace.

**The only call to kwatch.dev is the license check** (activation, then a
renewal about once a day). It sends the hashed license cluster ID, the license
ID, the kwatch version and the node count. Nothing else is sent; to know when
kwatch stops, use the dead man's switch (`heartbeatMonitor.url`). If
`api.kwatch.dev` can't be reached, kwatch keeps watching until its lease ends (about 60 to
90 days after the last contact while kwatch is free), plus 4 days of grace. The license and update-check calls use the configured proxy
and CA bundle but **always verify TLS**:
`app.insecureSkipTLSVerify` applies to alert providers only.

## Outages and capacity

### API server outage

kwatch holds a state lock (a Lease) and must renew it through the API
server. When the API server is out long enough that the lock cannot be
renewed, kwatch deliberately stops sending: with the lock lost, another
process could hold the state file, and only one writer may send. It then
rejoins the election in the same process (see
[Shutdown and recovery](#shutdown-and-recovery)) instead of restarting, so
it leads again as soon as the API server is back, with no CrashLoopBackOff
delay. Alerts that were queued stay in the outbox and are sent once the API
server is back and kwatch holds the lock again. During the outage kwatch
cannot tell you about it, so the heartbeat (the dead man's switch,
`heartbeatMonitor`) is the only alarm. Configure it; see
[Heartbeat Monitor](./configuration.md#-heartbeat-monitor-dead-mans-switch).
Set it, and `app.clusterName`, in every environment, staging included, so
each cluster is named in alerts and has its own dead man's switch.
The gap is reported after the fact in the one restart message.

The startup `KwatchConfig` list is the one API call a start needs before it
serves. While the API server is unreachable (5xx, 429, timeouts, refused or
reset connections) it is retried, each attempt limited to 15 seconds, with
waits from 1 second doubling to 30. A first start retries for about 4
minutes, under the 300-second startup probe, and then exits with code 1 as
before. A rejoin retries until a stop, while the old health listener keeps
answering and `/health` shows `leader-election` with `api_unreachable`. On
a first start a Forbidden or Unauthorized answer fails at once; a rejoin
retries them for about 5 minutes, since an authentication or authorization
webhook can still be down as the API server comes back, and then exits with
code 1. NotFound means the CRD is not
installed: a first start takes it at once, a rejoin only after it lasted
about 45 seconds. Either way a NotFound does not clear the last
`KwatchConfig` that applied cleanly; only an empty list (the object was
deleted) does.

Kubernetes API and provider outages are otherwise handled through bounded retries and
degraded status. Delivery queues are bounded; sustained saturation coalesces or
summarizes notifications and can drop them, so operators should alert on queue saturation, terminal
delivery failures, and dead letters.

### Alerting on kwatch itself

Three layers, each for what the one before cannot see:

1. **kwatch says when it is degraded** (on by default).
   When one of its own parts stays degraded for 10 minutes, kwatch
   sends one low-priority message to its channels, for example "kwatch
   is degraded: it cannot read usage from some nodes' kubelets since
   10:12 UTC. What this means: ... What to do: ...". It covers the
   kubelet reads, a kind the API refuses or stops serving, a watch that
   keeps failing, pod logs refused, the state file (reset, over its
   cap, not writable), an alert channel that cannot be reached, refuses
   or throttles kwatch, heartbeat pings that fail, API server
   throttling, an optional part that keeps failing, decisions that wait
   more than 10 seconds on average, and unsent alerts that do not drain
   for 10 minutes. The message is updated in place when what is wrong
   changes (where the channel threads), at most once per 10 minutes: a reason that
   keeps flipping waits, and the next update or the close carries the
   newest one. One "kwatch is back to normal after 25 min" follows the
   recovery. There is at most one open message per part,
   at most 6 new ones per UTC day, and the open ones are kept in the
   state file, so a restart neither repeats one nor closes it early.
   An optional permission you never granted (for example `get` on
   `pods/log`) sends nothing: it is refused from the first check, so
   leaving it out was your choice, and `/health` and the dashboard
   still list what is skipped. One kwatch could use and then lost
   (refused after a read that worked) is told like any other part.
   Which parts worked once is kept in the state file, so it survives
   restarts, and a state reset starts fresh. Normal states send
   nothing: a short restart, an optional API that
   is not installed, a kind turned off in the configuration, a first
   sync still running, a heartbeat not set up, a lost lock, the license
   and a refused `KwatchConfig` (those two have notices of their own).
   The message never pages: paging tools and issue trackers skip it.
   Its route reason is `kwatch_degraded` and its severity `info`, so a
   provider route can send it to one channel only, or leave it out;
   `app.disableSelfAlerts: true` turns it off.
2. **The heartbeat says when kwatch is down** (`heartbeatMonitor`). A kwatch that is stopped, crashing, cut off
   from the API server or unable to deliver anything cannot say so
   itself; only the absence of its pings can. `/health`, `/api/status`
   and the dashboard's kwatch page always show the `heartbeat`
   component: `off` with `heartbeat_not_configured` (not set up), `running` with the last ping,
   or `degraded` with `heartbeat_failed` and why. Not set up is
   information and leaves `/health` `ok`.
3. **Metrics alerts** (optional), below.

kwatch exposes its own health as metrics on `/metrics`. Any monitoring system that reads
Prometheus metrics and evaluates Prometheus-style rules can alert on them.
Worth alerting on:

- kwatch absent: it is not scraped, so it is not watching the cluster.
- Decision lag: `kwatch_pipeline_decision_lag_seconds` p99 is high.
- Dropped alerts: `kwatch_delivery_dropped_total` rose.
- Queue or outbox full: the saturation and drop counters rose.
- Outbox not draining: `kwatch_delivery_outbox_depth` stays above 0.
- Heartbeat failures: `kwatch_heartbeat_failures_total` rose.
- State file reset: `kwatch_storage_resets_total` rose.
- Kubelet stats failures: `kwatch_kubelet_stats_failures_total` rose.
- Leadership flapping: `kwatch_leadership_rejoins_total` failed or high.

Example, adjust thresholds and the `job` label to your scrape job:

```yaml
groups:
  - name: kwatch
    rules:
      - alert: KwatchAbsent
        expr: absent(up{job="kwatch"} == 1)
        for: 10m
      - alert: KwatchDecisionLagHigh
        expr: >-
          histogram_quantile(0.99, sum by (le) (rate(
          kwatch_pipeline_decision_lag_seconds_bucket[10m]))) > 5
        for: 15m
      - alert: KwatchDeliveryDropped
        expr: increase(kwatch_delivery_dropped_total[15m]) > 0
      - alert: KwatchDeliveryQueueSaturated
        expr: >-
          increase(kwatch_delivery_queue_saturated_total[15m]) > 0
          or increase(kwatch_delivery_pending_dropped_total[15m]) > 0
          or increase(kwatch_delivery_outbox_dropped_total[15m]) > 0
      - alert: KwatchOutboxNotDraining
        expr: min_over_time(kwatch_delivery_outbox_depth[30m]) > 0
      - alert: KwatchHeartbeatFailing
        expr: increase(kwatch_heartbeat_failures_total[30m]) > 0
      - alert: KwatchStateFileReset
        expr: increase(kwatch_storage_resets_total[1h]) > 0
      - alert: KwatchKubeletStatsFailing
        expr: increase(kwatch_kubelet_stats_failures_total[30m]) > 0
        for: 30m
      - alert: KwatchLeadershipFlapping
        expr: >-
          increase(kwatch_leadership_rejoins_total{result="failed"}[1h]) > 0
          or
          increase(kwatch_leadership_rejoins_total{result="success"}[1h]) > 3
```

## RBAC mode and watch coverage

The chart value `rbac.mode` selects the cluster read access:

- `least-privilege` is the chart default and the list in the raw
  `deploy/deploy.yaml`; see below. Set
  `rbac.mode=full` to watch every custom resource and kinds added later.
- `full` (the chart with `rbac.mode: full`) grants
  `list` and `watch` on every resource in every API group, so the dynamic
  source can watch any built-in or custom kind, including CRDs installed
  later. `get` is granted only on namespaces, nodes, `nodes/stats`,
  `nodes/metrics` and `pods/log`; a wildcard `get` would also match `pods/exec` and similar
  subresources. Secret values are covered by the grant but are hashed in
  the informer transform and never stored. The only other grants are the
  audit's `selfsubjectaccessreviews` create, the `/readyz`, `/metrics` and
  `/version` non-resource URL reads, `get` on `nodes` (restart evidence and kubelet
  addresses), `get` on the scheduler and controller-manager Leases in
  `kube-system`, and in kwatch's own namespace the Lease writes, `get`
  on pods (restart evidence for the previous kwatch Pod), the key Secrets
  by name, and the replica grants by name (see
  [What kwatch changes in its own namespace](#what-kwatch-changes-in-its-own-namespace)).
- `least-privilege` grants an explicit `list`/`watch` set derived from
  `kube.SourceAccess()` (typed sources, audited dynamic kinds, CRDs,
  Leases, ControllerRevisions and RBAC objects) plus the optional Gateway
  API and volume snapshot groups. Kinds outside that set are not watched:
  they appear as permission-denied in `/health` coverage, and detectors that
  need them stay silent. With `rbac.tools: true` (the default) the role also
  reads the custom resources of the [tools](./kubernetes-coverage.md#tools)
  kwatch knows; other custom resources are not covered. Those kinds are
  optional: the role leaves them out on purpose. After the first complete
  discovery kwatch logs one INFO line ("optional kinds not watched: ...;
  set rbac.mode=full to watch them", with the count and the first names)
  and health stays as it is. Only when a refused kind is one kwatch's
  checks need (the role was trimmed) does it log a warning ("N kinds not
  watched (permission_denied), M of them needed by kwatch's checks: ...",
  the needed kinds first), and `/health` shows a `coverage` component
  degraded with `permission_denied` while staying available. RBAC can
  change while kwatch runs: each later discovery is judged again, a needed
  kind newly refused logs the warning once, and when every needed kind is
  watched again kwatch logs "kinds kwatch's checks need are watched
  again" and `coverage` returns to running. A change of the optional
  kinds alone is logged at verbosity 2 only. `/health`
  coverage marks each optional kind `optional: true` and counts them in
  `optional`. The dashboard counts
  those kinds as optional, not as a fault, and its "Permission to add"
  rules ask for `list` and `watch` only. Both modes can
  read Secrets (hashed) unless `watch.secrets` is false. The chart notes say
  the same at install time.

A discovered kind named like a credential (its resource name holds
token, password, credential, authcode, authrequest, apikey, accesskey,
privatekey or signingkey) is watched for metadata only in every mode, so
the API server never sends kwatch its contents, and the dashboard never
suggests a rule for it.

Discovered kinds the API refuses with a permission error are retried at the
30-minute rediscovery, each retry being one denied LIST in the API audit
log. A kind refused again waits longer before the next try (the next pass,
then after 1, 3 and at most 7 skipped passes, so at most four hours), and a
restart tries at once. The log has one line listing the refused kinds,
and a new line only when that list changes; a kind being retried counts
as refused until its watch syncs. Unchanged passes log at verbosity 2.

Set the chart value `watch.secrets: false` (or `watch.secrets: false` in
the configuration) to run without any Secret access. The chart then grants
no Secret permission in either mode; because RBAC cannot remove one
resource from a wildcard, `rbac.mode=full` uses the explicit
least-privilege list in that case and custom kinds outside it are not
watched. kwatch starts no Secret watch, `/health` coverage lists `secrets`
with the reason `disabled_by_config` without degrading health, and checks
that need Secrets (missing Secret references, certificate expiry) report
that they cannot verify instead of guessing. The chart also passes
`KWATCH_WATCH_SECRETS=false`, so the setting holds when `config.yaml` comes
from your own Secret.


## Release verification

Release evidence includes a source mapping, image digest, checksums, and image
signature/provenance. Verify the release assets before upgrading and deploy the
image by digest when the platform supports it. Do not reuse a release tag for a
different image.

Kind and live-cluster validation belongs to CI or an operational milestone. A
local unit-test pass does not prove RBAC, API outage, provider outage, or
upgrade recovery behavior.

The `E2E` workflow (`.github/workflows/e2e.yml`) runs nightly on `main`, on
manual dispatch, and on pull requests labeled `e2e`. Its operational job runs
a disposable Kind cluster for each combination of `rbac.mode` (`full`,
`least-privilege`) and `watch.secrets` (`true`, `false`). It verifies chart
installation, effective ServiceAccount permissions, health probes and
metrics, Lease handover, restart, Helm upgrade and rollback retention, a Pod
event burst, and recovery after restarting the disposable control-plane node.
Its scenarios job runs the semantic suite under `test/e2e`. An API-only
outage, a real provider outage, and large-cluster capacity still require an
operational environment because Kind cannot reproduce every production
network and scale condition.

For a local run with Docker, Kind, kubectl, and Helm installed:

```sh
docker build -t kwatch:ci .
kind create cluster --name kwatch-ops
# KWATCH_RBAC_MODE and KWATCH_LOAD_COUNT are variables of the test script
# only; the kwatch binary never reads them.
KWATCH_RBAC_MODE=least-privilege KWATCH_WATCH_SECRETS=false \
  KWATCH_LOAD_COUNT=100 make verify-operational
```

The script loads the image into the cluster named by `KIND_CLUSTER_NAME`
(default `kwatch-ops`).

### CI and release gates

| Workflow | When | What it gates |
|:--|:--|:--|
| `CI` (`ci.yml`) | every pull request and push to `main` | `make ci`; the image build, `version --json` smoke test, Trivy scan and cross-compile; the Kind CRD lifecycle when `deploy/` or `api/` change |
| `Security and supply chain` (`security.yml`) | pull requests, `main`, weekly | `govulncheck` and module verification; SBOMs on `main` and weekly; a weekly Trivy re-scan of the latest released image digest |
| `E2E` (`e2e.yml`) | nightly, `e2e` label, dispatch | Kind scenarios and the operational matrix |
| `CodeQL Advanced` (`codeql.yml`) | pull requests and `main` (workflows), weekly (Go) | static analysis |
| `OpenSSF Scorecard` (`scorecard.yml`) | `main`, weekly | repository security posture |

Required checks for pull requests to `main` are `Verify`, `Image`,
`Chart lifecycle`, `Go dependency scan` and `Analyze (actions)`.
`Image` and `Chart lifecycle` are skipped when their inputs did not
change, and a skipped job counts as passing. The ruleset is kept in
`.github/rulesets/main-branch.json`; apply it under Settings → Rules →
Rulesets → New ruleset → Import a ruleset, or with
`gh api -X POST repos/OWNER/REPO/rulesets --input
.github/rulesets/main-branch.json`. Remove the old `Check` required
status check when you apply it.

The `Release` workflow refuses to tag a commit unless `CI` and `Security and
supply chain` succeeded on `main` for that exact commit. Stable and patch
releases also need a full `E2E` run (run name `E2E full`, the nightly run or
an unfiltered dispatch) on that commit; an rc pre-release skips E2E, so the
E2E gate applies when the rc is promoted to stable.
`Publish` then builds the release image, scans it with Trivy before anything
is pushed, pushes the multi-platform image, moves `latest` for stable
releases, and signs and attests the digest.

Trivy fails on HIGH and CRITICAL findings. Unfixed findings in base OS
packages are ignored; Go module findings are not. Any other exception goes
in `.trivyignore` with an expiry, following
[vulnerability exceptions](./vulnerability-exceptions.md).
