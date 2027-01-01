# How kwatch works

This page is for operators who want to know what kwatch does with their
cluster, and for contributors who are about to change it. For installation
use the [interactive manager](./kwatch-sh.md); for settings use the
[configuration reference](./configuration.md). The bar kwatch must meet is in
[production goals](./production-goals.md).

kwatch does not forward Kubernetes events to chat. It keeps a model of the
whole cluster, finds what is unhealthy, works out a small set of causes
that explain it, and sends one short message per incident. A node that runs out of
memory and takes forty pods with it is one incident that names the node.

## The pipeline

```text
 Kubernetes API   kubelet stats   probes   pod logs
        │ observations (one common format)
        ▼
 ┌─────────────────────── internal/pipeline ───────────────────────────┐
 │  decision loop (one goroutine, no I/O)                              │
 │                                                                     │
 │  inventory ─► detection ─► rootcause/explain ─► incident            │
 │  objects      health +      chosen causes        settle, update,    │
 │  links        failure mode  that cover the       resolve, flapping  │
 │  changes      per object    failures                  │             │
 │                                                       ▼             │
 │                                       notification/compose          │
 └───────┬───────────────────────────────────────────────┬─────────────┘
         │ bounded workers                               │ Message
         ▼                                               ▼
   investigation (logs, scheduler text)        delivery manager
   storage writer (about once a second)        retries, pacing, fallback
         │                                               │
         ▼                                               ▼
   state.db (bbolt, one file)                  providers (alert/*)
```

One goroutine, the engine loop in `internal/pipeline`, owns every decision.
Sources submit observations from any goroutine into a bounded queue. The loop
applies them to the inventory in order, asks the detectors about each touched
object, solves root cause once for the whole batch, and ticks the incident
lifecycles. Slow work never runs on the loop. Log reads and other
investigations run on a bounded worker pool with deadlines. Storage writes go
to one writer that batches the latest snapshot. Delivery has its own queues.
Every loop iteration reports progress, so a stuck loop shows up as a stall and
Kubernetes restarts the pod. Each iteration also publishes one read-only view
of the incidents (`incident.View`, swapped in whole); every dashboard endpoint
reads that view, so its answers of one moment agree and no request waits for
the loop or copies the incidents. The loop's helpers live in subpackages of
`internal/pipeline`: `announce` (summary, digest, roll-up, outage),
`coverage` and `investigate`.

Each stage is its own package, and the arrow is also the import direction.
[Contributor architecture](./contributor-architecture.md) lists the packages
and the rules. [The life of an incident](./incident-lifecycle.md) walks
through settle, announce, updates, reminders, resolve and reopen.

## The four concepts

| Concept | Meaning | Code |
| --- | --- | --- |
| Object | Anything with identity: every Kubernetes object, plus virtual ones such as a registry, cluster DNS, a zone, a node pool or the API server. Identity is group, kind, namespace and name. | `inventory.Entity`, `inventory.EntityID` |
| Link | A typed, directed relation between objects: owned-by, runs-on, selects, references, mounts, routes-to, serves, pulls and a few more. Links say how failure can travel. | `inventory.RelationType`, `explain.LinkType` |
| Health | The state a detector computes for an object: healthy, degraded, failing or unknown, plus a short failure mode such as `CrashLoop` or `MemoryPressure`, and when it started. | `detection.Finding` (`Health`, `Mode`, `Since`) |
| Change | A recorded edit to an object: what changed, which tool or GitOps app changed it, when. Status churn is not a change. | `inventory.Change` |

Unknown is a real state. An object kwatch cannot observe (no permission, API
not served, cache not synced) is unknown. Unknown never causes a blame and
never lets an incident resolve.

## One incident, from crash to message

A bad release of `api` in namespace `shop` makes its pods crash. This is
the `bad-rollout` scenario in `internal/scenarios`.

1. **A change is recorded.** Someone sets a new image on the Deployment. The
   Deployment schema in `inventory/kube` diffs the two versions, sees that
   `spec.template` changed, and the model keeps a `Change` with the actor and
   revision. A status-only update would record nothing.
2. **The pod crashes.** The pod informer delivers the new pod. `PodSchema`
   turns it into an observation with the container's restart count and waiting
   reason. The source calls `Engine.Submit`.
3. **The loop applies it.** `Engine.drain` folds the observation into the
   `Model` and returns the touched objects.
4. **A detector sets health.** `detection.Registry.Evaluate` runs the
   detectors for the container. `detectors.Container` returns a finding with
   reason `CrashLoopBackOff`, severity critical and evidence (the last
   error). `Classify` fills in health `failing` and mode `CrashLoop`. The `Tracker` compares it with the last result and
   reports a raised transition.
5. **Root cause is solved once.** `explain.Explain` groups the failing objects
   into connected areas. For each area it walks links upstream from every
   failure (container, pod, ReplicaSet, Deployment, node), keeps only
   candidates that are unhealthy or changed inside the causal window, and
   scores them. The Deployment changed just before the first crash, only
   new-revision pods fail, and old pods on the same node are fine. The
   `rollout` row of the propagation table matches, evidence adds up, and set
   cover picks the Deployment as the one cause. The node is not blamed.
6. **The incident manager decides.** `incident.Manager.Apply` attaches the
   findings to an incident rooted at the Deployment. Its tier is page. The
   incident settles for 15 seconds (75 for lower tiers, and for a burst of
   three or more incidents settling at once) so late failures join
   it, then `Tick` returns an announce decision.
7. **Investigation joins in.** When the incident opened, a worker read a short
   log excerpt, redacted. If it arrives within a short wait it is attached;
   otherwise the message goes without it. A roll-up member gets it in one
   introduction of its own once it is in (`pipeline/introduce.go`), and a
   cause found after the reads is confirmed over them when the message is
   written.
8. **The note is written.** `compose.Writer` turns the facts into sentences:
   what broke and why, what changed and which tool made the change, the one
   or two facts that prove it, who is affected, and one `kubectl`
   suggestion. A read-only suggestion stands as it is; one that changes the
   cluster, such as a rollback, is marked "(changes the cluster)". The
   result is one
   `notification.Message`.
9. **Delivery sends it.** The sink in `internal/app` records an audit entry
   and calls `NotifyIncident`. The delivery manager queues the message per
   provider, retries and paces it, and the provider adapter renders it.

When the Deployment's pods stay healthy for the hold time (three minutes), the
manager resolves the incident and the writer says who fixed it, for example
that someone rolled back.

```text
🟠 api in shop (prod-eu-1): rollout 14 restarted 4 times in its first 2
minutes; rollout 13 did not restart. The previous image was
registry.example.com/api:2.2. Its dependents failed soon after it
changed. Rolling back fixes it (changes the cluster): kubectl rollout
undo deployment/api -n shop --to-revision=13
```

## Where root cause comes from

How failure spreads is data, not code. `internal/rootcause/explain/table*.go`
holds the propagation table. Each row says that a cause in some modes, through
one link, explains effects in some modes, with a prior belief:

```text
node-not-ready      node: NotReady  runs-on  pod: NotReady, Evicted ...  0.8
rollout             changed spec    owns     pod: CrashLoop, NotReady    0.7
certificate-expired secret: Cert.Expired uses pod that shows TLS errors  0.8
```

Scorers then add or subtract evidence: temporal order, coverage, healthy
siblings elsewhere, an error that names the candidate, recent change, shared
node or zone, baseline deviation. Every weight is in `weights.go` with the
reason for its value. Each contribution carries a code and its numbers
(`rootcause.ProofCode`), and the incident keeps the cause as a
`rootcause.CauseRecord` with its row and mode: messages are written from
those fields, never from the solver's trace text. Below the confidence floor the cause is stated as
unknown. A cause above the floor is named only when it is confirmed
(`rootcause.Confirmed`): at "likely" or "high", or at "possible" with no
close rival and at least `rootcause.MinCorroboration` piece of evidence
beyond its rule (a counterfactual check or a supporting proof). Otherwise
the message states the symptom, says "kwatch could not confirm a cause",
lists what kwatch checked, and names the candidate (or both candidates of
a tie) only in its closing line, as a possibility; the incident keeps the
cause, so the dashboard and the scorecard still see it. A lead that only
states what was seen (the subject failing on its own, a zone or pool
failing as a whole, a denied request, a shared failure signature) is not
affected. The solver is a pure function of a snapshot: no clock, no I/O.

A change is evidence only when it can have caused the failure, so the
solver reads three guards before it believes one. A change made after a
failure began (a fix attempt) is not a cause of that failure; a node's own
conditions are exempt, since they are written as it breaks. A dependency
that is blamed only because it changed, with no error naming it and no
error of the kind it produces, is capped below "likely" when the failures
quote a defect of the program's own code (a nil dereference, an index out of
range). Rows that read a setting or a probe also need the failure to be the
kind that setting causes: a probe-port mismatch needs a probe that could
not connect at all (connection refused, no route; a probe that got an HTTP
status reached something listening, so an undeclared port is no proof:
`probe_refused.go`), a NetworkPolicy needs a connection error, an RBAC change needs a
"forbidden" error naming the pod's own ServiceAccount and is never a
creation. A container whose last run ended with an error after a fatal
line at start (an unhandled exception, a panic, an invalid or missing
setting, "exec format error", a cloud API refusing the program's identity
or finding none, such as `AccessDenied`, "not authorized to perform",
`PERMISSION_DENIED`, `AuthorizationFailed`, `NoCredentialProviders` or
`WebIdentityErr`, and "read-only file system": `explain.FatalStartLine`,
a line naming a dependency it could not reach excepted) had already failed when a probe killed it: the probe
budget and liveness rows are not tried for it, so the cause is the rollout
that shipped it, when one did, or the workload on its own, and does not
flip between evaluations. The record keeps the line (`SharedError`) for the
message to quote. "exec format error" on a node of a known architecture is
named outright in the lead, with or without a release
(`compose/arch_lead.go`): "can't run: its image … is not built for this
node's CPU (arm64)", or "can't run on arm64 node n1: … not built for that
CPU" while replicas on nodes of another CPU run fine.

A crash loop's return within `CrashLoopGap` (10 minutes, the kubelet's
back-off reset) while the workload's containers crash is the same failure
(`incident/crash_gap.go`): a revive, recurrence or reopen then counts no
flap cycle, and a revive keeps its settle clock, so a loop whose runs
outlast the settle is still told on time and never reads as flapping. A workload blamed for its own setting gets no credit for
its own pods failing, and its own name in its own log lines is not an error that
"mentions it".

When nothing upstream shows a fault, the engine still has four things to
say, in this order of strength:

1. **A probed dependency.** Pods relate to the endpoints outside the cluster
   that their environment names (`postgres://db.example.com:5432/...` becomes
   the `external-endpoint` `db.example.com:5432`; only host and port are
   kept). With `autoDependencies` on, kwatch dials them, and a dependency
   that refuses connections is the cause of the pods that call it.
2. **The same error.** Three or more workloads that began failing within
   thirty minutes with the same normalized error line (times, IDs, addresses
   and numbers replaced; see `docs/incident-lifecycle/examples.md`) share a
   virtual `failure-signature` cause (`shared-failure-signature` row, prior
   0.55). It is the weakest named row, so a probed dependency or any better
   cause wins, and one message says the shared error is the cause.
3. **What the failures share.** Three or more workloads failing within ten
   minutes on one healthy node, where most pods on that node fail, make the
   node a suspect (`shared-node` row, pseudo mode `SharedFactor`). It is
   capped below "likely": nothing is known to be wrong with it. An
   unchanged shared image, ConfigMap, Secret or ServiceAccount is weak
   evidence and is not suspected.
4. **What was checked.** The solver records the upstream objects it reached
   that showed nothing wrong (`Trace.Checked`), and the message says "Its
   node, image and configuration are healthy and unchanged, so nothing
   outside it points to a cause", followed by the quoted crash output.

Two kinds of finding are not failures. A *symptom* (a Deployment below its
replicas) restates its pods' failures and never leads a message. An
*advisory* finding (`Finding.Advisory`: no readiness probe, no memory
limit, a `latest` tag, a single replica) is configuration advice: it never
opens an incident, is never announced on its own, joins the incident of a real failure of the same
workload, and adds one sentence when the failure shows what the risk cost.

A failure can also travel. Once a cause is chosen, `explain/chain.go`
extends it down the failure chain: postgres OOM-killed, then the API that
calls it not ready, then the Service in front of the API with no endpoints.
A step joins two failing workloads or Services and needs evidence: a pod that
is not ready (or whose error names the Service) and calls a Service with no
ready endpoint, the failing pods behind a Service with no ready endpoint, or a
route that sends traffic to such a Service. The effect must begin after its
cause (strictly for a call), within the causal window, and a healthy step ends
the chain, as does a workload with a change or a failure of its own. A chain
runs at most `ChainMaxHops` (3) steps from what the cause explains directly
and trusts each step `ChainDecay` (0.9) times the one before. It adds derived
coverage (like the summary of a pod), so the failures of every step are one
incident rooted at the first one. The chain is `Cause.Hops` (and
`Trace.Chain`), and the message ends with "Chain: postgres (10:00) → api
(10:01) → service api (10:01)."

Four more sources of cause sit beside the table, each read through one
entry point and each silent when it has nothing:

- **The workload's own log.** When every pod of a workload fails and the
  quoted log line is about its own setup (`log-names-own-setup`: an invalid
  setting, a port already in use, a failed migration, a library missing from
  the image), the line is a likely cause, never a high one. The kubelet's own
  answer to a container start (an image that runs as root under
  `runAsNonRoot`, a missing ConfigMap or image) is read the same way. A line with upstream words (refused, timeout, tls,
  auth, a remote address) is not read this way, a unit that disagrees with
  the others cancels it, and an upstream change or rollout still wins. A
  warning or info line is not read, and a setup line explains only a run
  that stopped within five minutes of its start. The invalid-setting class
  is not read while Secrets or ConfigMaps are unreadable.
- **A dependency's load.** A metrics backend can add evidence about the
  workload behind a Service that failing pods call (`MetricEvidence`, read
  by the `metrics` scorer and the `called-service-backends-saturated` row).
  It lifts a cause, capped below high, or lowers one whose error rate stayed
  normal; a signal already high before the incident, or no metric, changes
  nothing. The engine never queries the backend.
- **Node events.** Node problem detector events with no condition, and a
  kernel OOM of the node that no container kill explains, become
  `NodeCondition.<reason>` findings of the node (`node_signal_events`); clock
  events are advisory.
- **Kinds kwatch cannot read.** A candidate whose every cover rests on a row
  that needs a kind kwatch does not sync (`hiddenUpstream` table) is capped
  below the floor and the area names the kind. The failures it covered stay
  under their root, and the page tier follows the observed outage, not the
  held cause.

A cause can also arrive too late. Once an incident has been announced, a
cause that began more than ten minutes afterwards (`Cause.Began`) does not
take it over: people were told about something that cause cannot have
caused, so the incident keeps its root and the new cause explains only the
new failures.

## Release reports

`internal/release` keeps a verdict for every rollout of a Deployment,
StatefulSet or DaemonSet. A release is a change of the pod template in
the change journal (`inventory.Change`); a replica, pause or label change
is none, kwatch's own workload is left out, and only watched namespaces
count. Every 15 seconds the dashboard's runner (`dashboard.RunReleases`)
reads the journal, each workload's rollout status (updated, ready and
available replicas, the observed generation, the Deployment's
`ProgressDeadlineExceeded`) and the incidents, and judges each release
until its verdict is final: rolling, watching (15 minutes after the
rollout, as the release watch), healthy, regressed (the release watch's
finding), failed (an issue people were told of about the workload, or a
stall: a Deployment's progress deadline, or a StatefulSet or DaemonSet
with no replica updated or ready for 15 minutes unless it waits for
people with `OnDelete` or a partition, while replicas are ready), down (no ready replica), replaced, or
unknown (seen more than 30 minutes late). It only reads and sends nothing:
a release that goes wrong is reported by its incident.

How to undo a release follows what deploys it, from the GitOps marker the
change journal already records (`kube.GitOpsApp`): a revert in Git for
Argo CD and Flux, since a rollback in the cluster would be overwritten by
the next sync; `helm rollback` in the release's namespace for a Helm
release (`meta.helm.sh/release-name`; a `helm.sh/chart` label alone is no
release); `kubectl rollout undo` otherwise, offered as a command only on
the workload's newest release. The issue's steps and its message use the same rule
(`compose/managed_undo.go`).

A rollback is offered only to a revision kwatch has evidence served: a
ready replica or pod of it now, or kwatch's memory of seeing it serve.
kwatch remembers, per Deployment, StatefulSet and DaemonSet, the last 5
revisions (ReplicaSet or ControllerRevision names) it saw ready while
they were current, for 30 days; the memory is saved with the workload's
last healthy time, survives a restart and goes when the workload is
deleted. So a revision that served before a completed rollout scaled it
to zero is still a rollback target. A release whose previous version
fails the same way (a pod of the earlier ReplicaSet, or for a
StatefulSet or DaemonSet of the earlier ControllerRevision, crashes on
its own) is not blamed, and no rollback is offered.

## How kwatch watches

Sources turn Kubernetes objects into observations. Each kind has a schema in
`internal/inventory/kube` that extracts identity, attributes and links and
diffs versions into changes. Every resource the cluster serves that supports
list and watch is discovered at start and again when CRDs or APIServices
change. A watch mode bounds the memory per kind:

| Mode | What is kept | Used for |
| --- | --- | --- |
| `full` | The typed object, trimmed, with a kind-specific schema | Pods, nodes, workloads, services, storage, policy |
| `status` | Metadata, status and a small subset of spec | Custom resources and other kinds with status; ControllerRevisions keep only metadata and their revision number |
| `metadata` | Name, labels, owners, generation, finalizers | Leases, RBAC |
| `hashed` | Metadata plus a hash of the data | Secrets and ConfigMaps |

There is a resource budget, a per-kind object cap and an overall object cap.
A kind kwatch cannot watch is reported in `/health` with a bounded reason code.

Workloads carry a `template.calls` attribute: the Services and external
endpoints their pod template's environment names, as sorted entity keys.
It changes only when the template does, never as pods come and go. A call
that disappears from it is recorded in the change journal as a "no longer
calls" change, so a message can say that a link ended.
[Kubernetes coverage](./kubernetes-coverage.md) lists every kind and its mode.

Other sources feed the same observation format: kubelet statistics read
directly from each node's kubelet on port 10250 (RBAC `nodes/stats` and
`nodes/metrics`, not `nodes/proxy`), API server and control-plane probes,
optional active probes, and on-demand log excerpts. A source that cannot read a resource
makes that object unknown. It never creates or resolves an incident.

### What kwatch cannot see: a hang without a readiness probe

kwatch reads what Kubernetes reports; it does not call applications on
its own unless active probes are configured. A container that starts and
then hangs (it never listens, or listens and never answers) is seen as
follows:

| The workload has | What Kubernetes reports | What kwatch sees |
| --- | --- | --- |
| A readiness probe | The pod not ready | Not ready, a Service without ready endpoints, a workload never ready: an incident with the probe's failure |
| Only a liveness probe | Restarts after failed liveness checks | Liveness kills and the crash loop: an incident |
| No probe at all | The pod **Ready** as soon as the container runs | Nothing failing on the workload itself |

In the last case kwatch still finds it when:

- other workloads log errors calling it (connection refused, timeouts):
  the called-backend rules name it as the cause of their failures;
- active probes are on (`activeProbeMonitor`): an explicit `http` or
  `tcp` target, or `autoServices`, which opens a TCP connection to each
  Service's first port. A TCP probe sees a port that is not listening; a
  program that listens and never answers needs an explicit `http` target.

Otherwise the hang is not seen. The only sign kwatch gives ahead of it is
the advisory `Risk.NoReadinessProbe` ("Its containers have no readiness
probe"), listed in the digest. kwatch does not guess a hang from silence
(no log lines, no traffic): that would alert on every quiet worker. The
fix is a readiness probe on the workload.

## Storage

State is one bbolt file, `state.db`, on the volume at `/var/lib/kwatch`. It has
one bucket per data class:

| Bucket | Holds | Kept |
| --- | --- | --- |
| `incidents` | The latest record per incident ID | Resolved ones for 7 days |
| `changes` | Full change records (actor, fields, revision, times) of workloads, config, services, policy and nodes, in one time-ordered stream | 7 days, at most 32 MiB (about 30 hours at 15,000 pods); the last 24 hours reload at start |
| `baselines` | Rolling per-workload statistics over 7 days: restarts, readiness, memory, Warning events | Dropped 7 days after the workload is gone |
| `evidence` | Nothing writes it: an incident's log excerpts and termination messages are part of its incident record | Empty; `state.retention.evidence` changes nothing |
| `timeline` | Health transitions, changes, events, decisions | 7 days, at most 32 MiB: whichever limit is reached first, so a busy cluster keeps less than 7 days (about 2 hours at 15,000 pods). The objects of open incidents are held: the cap evicts other objects' entries first, then thins the middle of a held object (an old stretch keeps one entry per hour), and keeps its first 8 and newest 32 entries and its decision times to the end; those decision times also outlive the 7 days while the incident is open |
| `fingerprints` | Last seen digest per object | No expiry |
| `state` | Cluster identity, version, startup markers (with the pending digest and what digests listed in full today), each workload's last healthy time and the revisions it was seen serving, the flight recorder's pseudonym salt, and the 7-day counts behind the cause self-check and the unexplained list in `/status` | No expiry; a healthy time lasts 7 days, a served revision 30 days (5 per workload, dropped when the workload is deleted); the counts hold 7 days |
| `flight` | The flight recorder: sanitized, compressed batches of what the sources observed (names hashed; log error lines, event and condition messages kept scrubbed unless `KWATCH_FLIGHT_TEXT=false`), exported with `kwatch replay-export` | 48 hours, at most 64 MiB (about 12 hours at 15,000 pods) |
| `threads` | Provider thread IDs, so updates stay in one conversation | No expiry |
| `outbox` | Delivery jobs not yet accepted by a provider | Until accepted; at most 2048 jobs, none older than 24 hours |
| `trails` | Per incident, what became of its messages at each provider (the dashboard's "Who was told"). Written only while the dashboard runs (`dashboard.enabled`) | The 512 incidents told most recently, 16 attempts each (the newest, plus the first one a channel accepted); a trail whose incident record is gone is deleted at the next start |
| `usage` | Per container, its memory and CPU history of the last 24 hours (for the dashboard) | 24 hours after the container's last reading; the writer bounds the entry count |

A compactor off the decision loop enforces retention and a total size cap of
512 MiB of logical data (keys and values), of which the timeline may use
32 MiB, the changes 32 MiB and the flight recording 64 MiB; `state.maxSizeMiB`
sets the total, and those three caps follow it in proportion. When
most of the file is free pages, the compactor rewrites the file while running
(a copy of the live data renamed over the original; writes wait about a
second), so the file follows its content down.
Only history is evicted, oldest first (the timeline holds the story of open
incidents longer, see above); open incidents, baselines, fingerprints,
state, threads and the outbox are never evicted. Usage history is not evicted by size either: it expires 24 hours after the last reading. The file itself is larger than
its logical data, because bbolt keeps freed pages. When the file is more than a
quarter past the cap, the compactor lowers its target by the excess, and the
next start rewrites the file by copying the live data, if the volume has room
for the copy plus a 64 MiB margin. On an `emptyDir` volume the chart passes the
real size limit (`KWATCH_VOLUME_LIMIT`), so that room is judged against the
limit and not against the node's disk. The default 2Gi volume fits the file and
the temporary copy. Only the Lease holder opens the file for writing, and every
write checks a claim epoch, so a process that lost the Lease cannot overwrite
newer state.

A restart restores the last 24 hours of change records (the newest 1024) and
each workload's last healthy time into the model, before the sources report,
with the original actors and times. The comparison of fingerprints with the
cluster then adds only what the records do not explain: a change the records
hold for the same object and class, made after the snapshot, wins over
"changed while kwatch was down". A state file without these records restores
as before. Records carry a version, and one of a newer version is skipped.


Migration: an older file with a complete chain of migration steps
(`internal/storage/migrate.go`) is converted in place at open, in one
transaction with the version bump, after a backup copy. Reset: if the file
is newer, has no complete chain, fails its migration or bbolt cannot read
it, kwatch renames it to `state.db.corrupt.<UTC time>` (the newest two
copies are kept) and starts fresh. Only structural errors reset: a locked or inaccessible file
fails startup instead. The reset is logged and shown in `/health`. A single
record that does not decode is skipped and counted. To reset by hand, stop kwatch and delete
`state.db`; the next start
repeats the startup summary and relearns baselines.

## Endpoints

kwatch serves six endpoints and no others on its health port. There are no
diagnostic or profiling endpoints. The optional read-only dashboard is served
on its own port (off by default); see [Dashboard](./dashboard.md).

| Endpoint | Meaning |
| --- | --- |
| `/healthz` | Liveness: the process is alive; on the leader it fails after 5 minutes without pipeline loop progress. |
| `/readyz` | Monitoring readiness: this pod holds the Lease, claimed the state file, finished the initial list of every required source, and delivery is running. |
| `/availabilityz` | The readiness probe: the leader once it holds the Lease, a standby only while its copy is caught up with the leader (in sync within the last 30 seconds). Rolling updates and drains wait for it. Not monitoring readiness. |
| `/health` | Optional component state and safe reason codes (unwatched kinds, a failed reset, missing permissions). |
| `/status` | Read-only "what is wrong right now": incidents, control plane, upgrade readiness, zones, coverage gaps, the per-rule cause self-check and what kwatch could not explain. Text, or JSON with `?format=json`. |
| `/metrics` | Prometheus metrics with bounded labels. |

## One StatefulSet: a leader and standbys

kwatch runs as one StatefulSet. Each pod has its own claim
(`data-<name>-0`, `data-<name>-1`, ...), and `replicas` is the only count:
one replica is a leader alone.

- **One pod decides.** The pod that holds the Lease, the leader, watches
  the cluster, decides and sends. The application supervisor starts the
  components when the pod holds the Lease and stops them when it is lost.
  A required component that fails or stalls removes readiness and the pod
  restarts. A standby watches nothing: it reads the Lease every few
  seconds and little else.
- **The state is fenced.** Only the Lease holder claims the state file,
  with an epoch counter kept in the file itself, so a process that lost
  the Lease cannot overwrite newer state. The Lease is needed even with one
  replica, because an old pod on a node cut off from the network can run
  beside its replacement for a while; see
  [Production operations](./production-operations.md#operating-model).
- **What is copied.** Every write to the leader's state file is numbered
  and sent to the standbys as it was made: puts, deletes and sequences,
  never decisions to repeat. A new standby first gets the whole file and a
  checksum.
- **Who takes over.** The Lease carries the leader's address and its term.
  A standby that has everything may take a free Lease at once; one on an
  older revision of the StatefulSet leaves it for 15 seconds to one on the
  newest, so a rolling update moves the lead fewer times. One that lacks
  the newest changes leaves it to a better one for a minute, and one that
  has nothing for ten, then leads and logs what may be missing. A pod
  alone (no standby should run and no other kwatch pod exists) takes at
  once a Lease that a replica held before. A new leader's term is above
  every earlier one, and changes of an older term are refused.
- **Ready means caught up.** The readiness probe, `/availabilityz`, passes
  for the leader once it holds the Lease and for a standby only while its
  copy is in sync, so a rolling update or a drain moves on only when a
  copy can take over.
- **Before a send.** The outbox record is on the leader's disk and on one
  standby's, or a second has passed; `kwatch_delivery_unconfirmed_total`
  counts the latter. Delivery stays at least once.
- **A planned stop.** The leader leaves once a standby has everything; a
  leader alone does not wait. A stopping standby stays if nobody leads,
  takes over, and leaves when a new pod has caught up.
  `replica.handoverSeconds` bounds the wait.
- **A pod that comes back** follows the new leader and takes its state.
  Changes it had not passed on before it failed are dropped. There is no
  automatic switch back.
- **The leader looks after the others.** It keeps the label
  `kwatch.dev/role` (`leader` or `standby`) on the pods, replaces the claim
  of a standby stuck on a volume it cannot attach, and, when turned on,
  force-deletes a standby stuck on a failed node. It warns when two or more
  replicas all run in one zone. These duties only inform or repair
  standbys: a refused write degrades health and changes no role.
- **The dashboard and the Alertmanager receiver** answer on every pod: a
  standby passes requests on to the leader with the client's address.

The pods talk over one port with mutual TLS. Each makes its own certificate
from a private CA in the `kwatch-replica-ca` Secret. If that Secret cannot
be used while no standby should run, the pod runs alone and reports
`replica_ca_unavailable`.

## Delivery guarantee

Delivery is at least once, not exactly once. Every queued delivery is written
to the persisted outbox (`outbox` bucket) when a provider queue accepts it and
removed when that provider, or its fallback, accepted it or it was
dead-lettered. After a restart or a crash the next session re-queues what is
left, oldest first, before any new work. The outbox keeps at most 2048 jobs;
past that the oldest job loses its crash protection (it is still sent in this
session), and a job older than 24 hours is dropped at restore. So a message is
not lost across a restart, within those bounds. A send that
was interrupted mid-request may be repeated, because kwatch cannot know
whether the provider received it. If the state lock is lost, nothing more is
sent. Drops are counted by `kwatch_delivery_outbox_dropped_total` and
`kwatch_delivery_dropped_total`.
