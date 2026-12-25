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

Kwatch runs one replica with the `Recreate` strategy. State lives in a bbolt
file on a PVC mounted at `/var/lib/kwatch`. A Kubernetes Lease is used only as
a lock: it stops two processes from writing the volume at once. Only the Lease
holder claims the state file, with an epoch counter kept in the file itself,
so a process whose claim was superseded cannot overwrite newer state. There
is no second Pod and no failover by default; if the Pod or its node fails,
Kubernetes restarts it and Kwatch resumes from the volume. Scaling the
Deployment up does not add failover, because the extra Pods only wait for the
lock or the volume. Pro adds it with [standby replicas](#standby-replicas).

The lock matters even with one replica because two Kwatch processes can
still exist for a short time: a node cut off from the network keeps its old
Pod running while Kubernetes starts a new one elsewhere, and a Pod stuck in
`Terminating` or a manual restart can overlap the next one. The process that
loses the Lease stops sending and stops writing, so alerts are never sent
twice and the state file has one writer. Some names still say "leader"
(`KWATCH_LEADER_ELECTION_NAME`, the `<id>-leader` Lease, the
`*-leader-election` Role and the `kwatch_leadership_*` metrics); they are
kept so existing installs and dashboards keep working, and all refer to this
state lock.

### Standby replicas

`--set standby.replicas=1` (Pro) adds a pod that keeps a live copy of the
state on its own volume and takes over when the first one is gone. It needs a
second node to be useful. What it does is in
[Architecture](./architecture.md#standby-replicas).

- **Cost:** one more volume of `persistence.size` and one more pod. The
  standby watches nothing, so the API server sees one small Lease read about
  every 5 seconds.
- **Check it:** `kwatch_standbys_synced` is the number of standbys with a full
  copy. When none has one for a while, kwatch reports itself degraded
  (`standby_missing`) and tells your alert channel.
- **Upgrade:** `helm upgrade` as usual. The old pods keep watching until a new
  one has the state. With one standby, a new version that cannot start leaves
  no kwatch once `standby.handoverSeconds` is over; roll back then. With two or
  more, the rollout stops at the first standby that does not become ready.
- **Uninstall:** the last pod may stay for `standby.handoverSeconds`, waiting
  for a successor.
- **Turn it off:** set `standby.replicas` to 0. The first pod goes on from its
  own volume. Do it while `kwatch_standbys_synced` is above 0, so that volume
  is up to date.
- **NetworkPolicy:** the chart's policy opens port 8063 between kwatch's own
  pods. With a policy of your own, allow the same.

The rest of this section describes kwatch without standbys.

### Planned restart: on the same node or another

An upgrade, a config change or a drain stops the Pod (within
`terminationGracePeriodSeconds`, 60 by default: the outbox and the state
file are flushed first) and the `Recreate` strategy then starts the next
one. On the same node the volume stays attached and the gap is the stop
plus the start. On another node the `ReadWriteOnce` volume must detach
from the old node, once it is unmounted, and attach to the new one; the
storage driver decides how long that takes, usually under a minute. The
replacement Pod shows `ContainerCreating` meanwhile; once it runs, kwatch
keeps quiet about its own pods' volume wait for its first 10 minutes.

A zonal disk (EBS, Persistent Disk, Azure Disk) cannot leave its zone:
the PersistentVolume's own node affinity keeps the Pod in that zone, so
no extra pinning is needed, but when no node in that zone can take the
Pod (all cordoned, tainted or scaled down) kwatch stays `Pending` until
one can. Keep at least one schedulable node in the volume's zone, or use
a regional disk class where the cloud offers one.

### Node failure: the real monitoring gap

A crashed or unreachable node is the slowest case, because Kubernetes, not
Kwatch, decides when the Pod may start elsewhere:

1. **Node detection and eviction, about 70 to 80 seconds.** The node
   controller marks the node `NotReady` after roughly 40 seconds without a
   heartbeat, and the default `not-ready`/`unreachable` toleration of 300
   seconds is shortened by the chart's `defaultTolerations`
   (`tolerationSeconds: 30`), so the Pod is marked for deletion about 70 to
   80 seconds after the crash.
2. **Volume force-detach, up to about 6 minutes more.** A `ReadWriteOnce`
   volume stays attached to the dead node until the attach-detach controller
   gives up waiting for the kubelet to unmount it. That timeout is 6 minutes
   by default (`maxWaitForUnmountDuration`). Until the volume detaches, the
   replacement Pod stays in `ContainerCreating`.
3. **Startup**, then readiness within the targets above.

Plan for up to about 7 to 8 minutes without monitoring after a hard node
failure. An external dead man's switch (the Pro heartbeat integration) is the
only signal during that window.

To shorten the gap once you know the node is really down (powered off, not
just partitioned), taint it out of service:

```sh
kubectl taint nodes <node> node.kubernetes.io/out-of-service=nodeshutdown:NoExecute
```

Kubernetes then deletes the Pods on that node at once and detaches their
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
`/readyz`, `/availabilityz`, `/health`, and `/metrics` (Pro: Community
answers it with an empty `404`); `/status` is added
only when `healthCheck.statusEndpoint` is true (default false, 404 otherwise)
and is Pro: Community answers it with `402`, and `/health` stays available.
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
(license and telemetry), `api.github.com` (update check) and HTTPS providers,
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
and `autoDependencies` endpoint, the `app.proxyURL` port, and heartbeat or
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
most 5000 containers are saved, the most recently read first; a record
expires 24 hours after the container's last reading, and a container
that left the cluster is dropped once the inventory has synced. A file
written before this bucket existed opens normally with no history. When
the stored history cannot be read, the session neither restores nor
saves it, so a read error never replaces it with an empty one. It is
part of the kubelet stats poller, so it runs only where that does
(`core.nodes.usage`, Pro).

### CPU and probes

The default CPU request is 100m with a 500m limit, so a burst of events
(for example a nightly node scale-up) is not throttled. The liveness and
readiness probes wait 3 seconds for an answer and tolerate 3 failures in a
row. A `startupProbe` on `/healthz` (every 10 seconds, 30 failures allowed)
gives a cold start up to 300 seconds before the liveness probe begins.

### Node autoscalers

kwatch holds one state file under one lock, so evicting its Pod to repack
or scale down nodes costs a restart and a gap in monitoring; the restart
resumes from the state volume. The chart's default `podAnnotations` and the
raw manifest set the plain annotation
`cluster-autoscaler.kubernetes.io/safe-to-evict: "false"`, which asks the
cluster autoscaler not to scale down the node the Pod runs on. They do
**not** set `karpenter.sh/do-not-disrupt`: that annotation blocks
Karpenter's consolidation of the Pod's node for as long as the Pod runs,
and a long-lived kwatch Pod showed hundreds of `DisruptionBlocked` events on
a staging cluster. To ask Karpenter to leave the Pod alone anyway, set
`podAnnotations."karpenter.sh/do-not-disrupt": "true"`; to let the cluster
autoscaler scale its node down, set the `safe-to-evict` annotation to `null`.

The chart ships no PodDisruptionBudget. On a one-Pod Deployment,
`minAvailable: 1` would block every drain of the node it runs on, while
`maxUnavailable: 1` allows the single eviction a drain needs. If you want a
budget (for example to keep a drain from evicting kwatch together with other
workloads you protect), create it yourself; kwatch itself uses only the
Kubernetes API and the kubelet.

### Webhooks that change the Pod

The installer, the raw manifest and the chart guide label kwatch's
namespace for the `restricted` Pod Security level. A mutating
admission webhook that adds something that level refuses (a `hostPath`
volume, a privileged or root init container, an added capability)
makes every new kwatch Pod fail admission. Tracing and APM
agents injected into every Pod, some log shippers and some service meshes
do this. The Pod already running is not affected, so nothing shows until
the next restart, upgrade or node drain; then the ReplicaSet reports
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
  upgrades keep it. A label added to the Deployment by hand can be lost
  at the next upgrade.
- Otherwise exclude kwatch's namespace in the webhook's own
  configuration.

### Memory

The default memory limit is 512Mi. kwatch sets the Go soft memory limit
(`GOMEMLIMIT`) to 90% of the container limit, read from the
`KWATCH_MEMORY_LIMIT` downward-API variable, so the garbage collector works
harder before the kernel would kill the Pod. An explicit `GOMEMLIMIT` always
wins. Two tests back the numbers on this page. `TestMemoryBudgetLargeCluster`
loads 5,000 simple pods and 500 nodes (with the flight recorder writing to a
real state file) and measured about 47 MiB of live heap; it fails above
54 MiB of live heap or 175 MiB of peak heap. `TestMemoryBudgetTwentyThousandPods`
(below) measures realistic pods. Real pods are bigger than the simple ones,
so size from the realistic figure.

Size the limit from the number of pods. Measured with realistic pods (three
containers, 45 environment variables, six volumes, probes, managed fields;
`TestMemoryBudgetTwentyThousandPods`, run with `KWATCH_MEMORY_20K=1`), kwatch
holds about 24 KB of live heap per pod: about 8 KB in the informer cache and
16 KB in the model, which keeps one entity per pod and per container. Plan
for twice the live heap, so the garbage collector has room and a burst of
events does not reach the limit.

| Pods | Live heap (about) | Memory limit (raise the request with it) |
|------|-------------------|------------------------------------------|
| up to 2,000 | 60 MiB | `512Mi` (chart default) |
| 5,000 | 140 MiB | `512Mi` (chart default) |
| 10,000 | 270 MiB | `768Mi` |
| 20,000 | 460 MiB | `1Gi` (`1280Mi` for pods with larger specs) |

The chart's default request is 128Mi (limit 512Mi), kept low so upgrades
with an older 128Mi limit still work; kwatch normally uses more, so set the
request to 256Mi or more, with the limit, on bigger clusters.

**Size by watched kinds too.** Besides pods, kwatch runs one informer per
watched resource kind, and each one costs goroutines and an informer cache.
Goroutines are about 100 plus about 10 per watched kind: a cluster watching
234 kinds runs about 2,450. The heap is driven by those caches (the objects
of every kind), so a cluster with many kinds, many custom resources, or many
ConfigMaps, Secrets and ReplicaSets needs more than its pod count says. On a
cluster watching 234 kinds the pod ran at 371Mi of the 512Mi limit: Go about
290 MiB and about 80 MiB of state file pages. Use a `768Mi` limit (and a
`384Mi` request) for more than 200 watched kinds or a very large cluster.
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

The default 512Mi holds about 5,000 realistic pods with room to spare and
about 8,000 at the edge (twice the live heap, about 410 MiB, leaves little
for the items below); beyond that, raise `resources.requests.memory` and
`resources.limits.memory` together.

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
| up to 2,000 | `128Mi` | `512Mi` (default) |
| 5,000 | `256Mi` | `512Mi` (default) |
| 8,000 | `384Mi` | `768Mi` (`512Mi` is the edge) |
| 10,000 | `512Mi` | `768Mi` |
| 20,000 | `768Mi` | `1Gi` (`1280Mi` for larger specs) |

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
restart the Deployment yourself after editing it.

## Health and readiness

- `/healthz` reports process liveness. On the leader it fails once the
  pipeline loop made no progress for 5 minutes, so the kubelet restarts a
  hung process.
- `/readyz` reports whether required monitoring infrastructure is ready.
- `/availabilityz` reports whether the Pod is participating in the application
  lifecycle and is used for Deployment rollouts. It is not monitoring
  readiness.
- `/health` reports optional monitor degradation and safe reason codes.
- `/status` (Pro, opt-in, `healthCheck.statusEndpoint`) shows open incidents and
  what kwatch cannot see. Its gaps include crash output from pod logs (when
  `pods/log` is refused) and `dashboard links in alerts` with `off: <reason>`
  when alerts carry no dashboard link. At a start the address is not known
  until the Ingresses and HTTPRoutes are listed and applied to kwatch's
  model: until then nothing is logged or shown as off, and the first
  message that links to the dashboard waits for them, at most 10 seconds.

kwatch starts with the edition its last session ran when the state file
says it was Pro and the cached lease is still within its grace, so a Pro
installation builds its components once at start instead of starting as
Community and rebuilding. When the license then changes the edition (a key
added, removed, expired or revoked, or a first activation), kwatch
rebuilds in the same process.
The old health listener keeps answering `/healthz` (and reports not ready)
until the new generation has built everything slow and takes the port over,
so the kubelet's liveness probe (45 seconds of tolerance once the startup
probe has passed) never sees a
closed port for more than the moment of the hand-over. A configured license
key adds a `license` component to `/health`: `running` while Pro is active,
`degraded` with `license_invalid`, `license_expired`, `license_revoked` or
`license_conflict` when the key cannot run Pro (kwatch then runs Community
and says why in one log warning and one notice), and `waiting` with
`license_pending` before the first answer.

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
new generation with the same edition instead of exiting. The new generation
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
Lease, also when an edition change was asked for at the same time (an HTTP
send still in flight cannot be fenced by the state file). Second, when a
step fails in a way waiting cannot fix: an invalid configuration, any other
error from a session start or a running required component, or a startup
API error that is not retried (see
[API server outage](#api-server-outage)).

The deployment provides a 60-second termination grace period. A required
component failure (delivery or the pipeline) or an internal stall makes the
Pod unready immediately, before any shutdown work, then cancels the active
session and lets Kubernetes restart it. The heartbeat monitor pings only
while monitoring is ready, so an external dead man's switch notices a Pod
that is up but not monitoring.
Optional component failures remain visible as bounded degraded health states and use
bounded restart backoff; they do not create synthetic incidents.

On Pro, after a restart the pipeline restores open incidents from the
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
The saved history, the fingerprints and the changes made while kwatch was
down are Pro: Community restores only the incidents it announced and starts
from a fresh baseline.

In every edition, a Secret or ConfigMap whose data was edited before Kwatch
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

Pro also saves its detection clocks with the fingerprints (every 5 minutes
and at shutdown, one value of the state bucket): when each bad state a
check waits out began, its tracked readings, and the start, recent changes
and first sighting of the values of the objects that fail, are waited out
(a check still counting down on them) or changed in the last hour, and of
the owners of failing pods and the versions those own (ReplicaSets and
ControllerRevisions). After a downtime of five minutes or less a
value that comes back unchanged keeps its saved start, so a wait due before
the restart is due on time. A value that changed meanwhile, or a longer
downtime, starts again (`detection clocks not restored` with the `gap`).
`restored detection clocks` logs how many `onsets` and `entities` came
back. The export is bounded to 4096 onsets and 32768 attribute clocks: on a
cluster of about 3,000 objects it is typically a few hundred kilobytes
(the objects changed in the last hour), and at most about 3 MiB. Baselines keep the restarts of the last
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

**One message per restart (Pro).** A restart sends at most one message,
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
| `leader_handoff` | another kwatch took over | it lost the API server or the state lock |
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
pages and resolves are still sent and chat and ticket threads continue. Their records carry their own version: a record in a layout the new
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
| Changes | 7 days after the entry time, and at most 8 MiB |
| Timeline | 7 days after the entry time, and at most 32 MiB (about 100,000 entries). The size cap can come first: a cluster that writes an entry every second or two, or that wakes up with hundreds of workloads, keeps hours, not 7 days. Incident records live in their own bucket and are not affected |
| Flight recording | 48 hours, and at most 64 MiB (see "Capturing an incident") |
| Evidence | 30 days, and at most 128 MiB |
| Resolved incidents | 7 days after resolution |
| Baselines | Dropped 7 days after their workload is gone (checked every 10 minutes) |
| Delivery outbox | Until a provider accepts the job; at most 2048 jobs, none older than 24 hours at restore |
| Send trail | The 512 incidents told most recently, 16 delivery attempts each (the newest, plus the first one a channel accepted); the trail of an incident whose record is gone is deleted at the next start |
| Usage history | 24 hours after the container's last reading; at most 5000 containers, the most recently read |
| Open incidents, fingerprints, state, threads | No expiry |

**Size cap.** The logical size of the store (the bytes of keys and values) is
capped at 512 MiB by default; evidence may use at most 128 MiB of it. Over the
cap, the compactor deletes the oldest entries first across evidence,
timeline, changes, and resolved incidents, but always keeps at least a quarter
of the cap for history. Open incidents, baselines, fingerprints, state,
threads and the outbox are never evicted; if they alone keep the store over
the cap, `/health` shows the degraded `state-store-size` component with reason
`storage_over_cap`, and monitoring continues. Retention and caps are fixed
defaults in this release. Retention deletes are counted by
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
- **Not covered.** The start-up edition check and the last-good overlay peek at
  the file without the key, so with encryption on they read as unavailable and
  fall back (the edition settles once the leader holds the key). Values are not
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
space for it, up to the file size, and removes it after):

```sh
kubectl exec -n kwatch deploy/kwatch -- \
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
rest to stdout. Point your log tool's severity at the `level` field; the
Pro audit log has the same `level` and a `message` field.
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
was told" on the dashboard) is saved, while the dashboard runs (Pro with
`dashboard.enabled`), by the outbox writer with its own batches and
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

Kwatch serves no diagnostic endpoints and writes nothing to the cluster except
its own Lease, the license instance Secret (`kwatch-license-instance`, only
when a license key is configured: kwatch updates its instance key there, and
a `deactivated-at` field appears when the license is deactivated from the
installer's License / Pro menu) and
SelfSubjectAccessReviews for its permission audit (not persisted). The
license Secret grant is `get` and `update` on that one name, and the audit
checks it when a key is set. Secret values are only hashed, and evidence is redacted before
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

**Dashboard link.** With the Pro dashboard on and exposed by an Ingress or
HTTPRoute in kwatch's namespace, alert messages link to it (see "Link to
the dashboard" in [providers](providers.md)), so the dashboard's host name
reaches every provider that receives a message. The link carries no token;
opening it still needs a dashboard sign-in. To keep the host name out of
alerts, expose the dashboard some other way (port-forward, a
LoadBalancer Service) or from another namespace.

**Anonymous usage stats are on by default.** An official build sends one request
to `https://api.kwatch.dev/telemetry/heartbeat` shortly after startup and
then at most once every 7 days. The body is exactly
`{"cluster_uuid": "<installation ID>", "kwatch_version": "<version>"}`.
The installation ID is a UUID derived from a salted SHA-256 hash of the
`kube-system` namespace UID (a random UUID if that cannot be read) and kept in
the state file; the UID itself is never sent. The salt is the telemetry's
own: the ID cannot be matched to the license's cluster ID. Installs that
upgraded from a build that shared the salt get a new telemetry ID once. No cluster name, resource, configuration, log line or
incident is sent. Failures are retried after 1, 5, 15, 30 and then 60 minutes,
each attempt times out after 3 seconds, and a failure never affects
monitoring. The request goes through the configured outbound client
(`app.proxyURL`, `app.caBundlePath`), so egress policies and proxies apply to
it like any other outbound call. To turn it off, set `telemetry.enabled:
false` or the environment variable `KWATCH_TELEMETRY` to `false`; development
builds and CI environments never send it. Startup logs one line naming the
endpoint and whether telemetry is enabled or skipped, and
`kwatch_telemetry_*` metrics count attempts, successes, retries and failures.
Air-gapped clusters should disable it, or the attempts will fail and retry.

**Pro installs make one more call to `api.kwatch.dev`.** The license check
(activation, then a renewal about once a day) sends the hashed license cluster ID,
the license ID, the kwatch version and the node count. Nothing else is sent;
to know when kwatch stops, use the dead man's switch
(`heartbeatMonitor.url`). If kwatch.dev can't be reached, Pro keeps working for up to 7 days after
the last successful check, then falls back to Community; monitoring
continues. The Community edition makes no license call without a key. The license, telemetry and update-check calls use
the configured proxy and CA bundle but **always verify TLS**:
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
cannot tell you about it, so the heartbeat (Pro; the dead man's switch,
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

1. **kwatch says when it is degraded** (both editions, on by default).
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
   changes (Pro, where the channel threads; Community sends the opening
   and the close only), at most once per 10 minutes: a reason that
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
2. **The heartbeat says when kwatch is down** (Pro,
   `heartbeatMonitor`). A kwatch that is stopped, crashing, cut off
   from the API server or unable to deliver anything cannot say so
   itself; only the absence of its pings can. `/health`, `/api/status`
   and the dashboard's kwatch page always show the `heartbeat`
   component: `off` with `heartbeat_not_configured` (Pro, not set up)
   or `heartbeat_pro_only` (Community), `running` with the last ping,
   or `degraded` with `heartbeat_failed` and why. Not set up is
   information and leaves `/health` `ok`. On Community, watch the pod
   from outside instead, for example an alert in your own monitoring
   when the kwatch Deployment has no ready replica.
3. **Metrics alerts** (Pro, optional), below.

kwatch exposes its own health as metrics on `/metrics`, which is a Pro
endpoint (Community answers 404). Any monitoring system that reads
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
  `rbac.mode=full` to watch custom resources and kinds added later.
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
  `kube-system`, and in kwatch's own namespace the Lease writes and `get`
  on pods (restart evidence for the previous kwatch Pod).
- `least-privilege` grants an explicit `list`/`watch` set derived from
  `kube.SourceAccess()` (typed sources, audited dynamic kinds, CRDs,
  Leases, ControllerRevisions and RBAC objects) plus the optional Gateway
  API and volume snapshot groups. Kinds outside that set are not watched:
  they appear as permission-denied in `/health` coverage, and detectors that
  need them stay silent. Custom resources are not covered. Those kinds are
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

The Community edition keeps the Secret watch too: it runs no detector on
Secrets, but its root-cause engine reads Secrets (and every other typed
kind) to say that a Secret a failing pod references does not exist. Set
`watch.secrets: false` to give up that Secret read access and that part of
the explanation. The startup log says so.

In both modes the state lock Role grants `get` and `update` only on
kwatch's own Lease (`resourceNames`); `create` cannot be limited by name in
Kubernetes RBAC and is granted on Leases in kwatch's namespace.

Architecture tests keep the least-privilege rules equal to `SourceAccess()`
and assert that `full` is read-only.

`/health` publishes a bounded `coverage` object: watches by mode (`full`,
`hashed`, `status`, `metadata`), the number of kinds skipped by the watch
budget, the unavailable count, at most 50 unavailable kinds with a reason
(`permission_denied`, `api_unavailable`, `cache_sync_failed`,
`cache_sync_timeout`, `cache_sync_pending`, `handler_panics`,
`watch_budget_exceeded`, `object_cap_reached`, `disabled_by_config`,
`unknown`), a `reasons`
count per reason, `optional` (the `permission_denied` kinds kwatch's
checks do not need, each also marked `optional: true`), and whether the
last discovery was complete. Dynamic kinds
that are skipped, unavailable, or over their object cap are listed too.
The dashboard's `GET /api/coverage` gives the same state with names: the
namespaces in and out of the namespace scope, every typed watch and
whether it synced, the kinds kwatch cannot read and why, and when the
sources first synced (see "Watch coverage" in `dashboard.md`).

A dynamic kind over its object cap stays watched, but objects beyond the cap
are cached only as a small stub (name, namespace, UID, resource version), so
informer memory stays bounded. Stubs are never observed; when room frees up,
the object's next update brings it in in full. The Event informer lists only
`type=Warning` events, the only Events kwatch uses.
Coverage never affects readiness. `CoverageCatalog()` lists every built-in
kind of Kubernetes v1.35/v1.36, the Gateway API and snapshot groups with the
mode the plan must assign, and a test fails if a kind is dropped.

Size CPU, memory, worker counts, queue capacity, and resync intervals for the
cluster size and enabled monitors. The chart defaults are suitable for small
installations only; large clusters require load testing before increasing
worker counts.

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
