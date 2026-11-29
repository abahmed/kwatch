# Announce

Part of [The life of an incident](../incident-lifecycle.md).

When the settle is over the incident becomes `Open` (or `Flapping`, if the
same root has recovered `FlapCycles` times within `FlapWindow`) and the
decision is `Announce`. The tier decides the audience: page, notify or
digest (`policy.go`). A page that follows another page of the same failure
within `RepageWindow` is held at notify, so one flapping outage does not
page again and again (a flapper that keeps coming back reaches the pagers once
more, see [Reopen](./reopen.md)) (`isPage` and `reachedPaging` in `flags.go` say what
counts as a page). After the announcement the tier only falls when
nothing but digest findings is left, never from a page (see
[Updates](./updates.md)).

## Who is paged: user impact

A page interrupts someone at any hour, so it needs a critical member and
one of the rules in `pageRules` (`page_rules.go`). Each rule is a way users
feel the failure:

1. **Users lose traffic.** A Service that users reach from outside has no
   ready backend: an Ingress or Gateway route sends traffic to it, or it is
   a LoadBalancer or NodePort Service (`traffic-lost`,
   `exposed-service-lost`; `trafficLost` in `graph.go`).
2. **A user-facing workload has no replica left.** Every replica of a
   Deployment, StatefulSet or DaemonSet that such a Service selects is not
   ready (`last-replica-down`; `servingDown` in `serving.go`). A workload
   that only other workloads call, behind a ClusterIP Service, is internal:
   when it fails, the workloads that need it show the user impact and are
   judged instead, and the incident notifies.
3. **A cluster-critical component is down.** Cluster DNS, the API server and
   etcd, the scheduler, the controller manager, a fail-closed admission
   webhook that blocks every create (it must have refused a request:
   a `failed calling webhook` event or the API server's fail-closed
   call metrics; until then it notifies once and waits for the digest,
   see `idle_webhook.go`), or a node, which takes its capacity and
   its network plugin with it (`node-lost`). Before a refusal the
   webhook's rules decide what that one notification says
   (`detectors/webhook_reach.go`, `kube.ClosedRuleReach`): when they
   cover create or update of a resource with an object that exists now
   (scope, namespace selector and object selector applied as far as the
   model holds labels), it says those creates and updates are rejected
   right now; when every rule covers only resources with no object, such
   as custom resources whose definition is gone, it makes no notification
   and is a digest line; when kwatch cannot tell (a resource it does not
   watch, a selector on labels it does not hold, a rule for other
   operations), it says so. A webhook that ignores failure stays a digest
   line whatever its rules cover.

One page stands for the problems of its own namespace. A roll-up or an
outage message of several page-tier incidents pages the first of each
namespace and holds the others at notify (`holdCoveredPages`); a page of
another namespace is another team's outage and is never held. A
node outage page is held only beside a page of the same story, that is the
same namespace and settle window, or the same chain (`pagedBeside`).

A Deployment whose ready replicas still cover what it wants, from a
previous ReplicaSet, while the pods of its new one fail, is a rollout that
cannot start, not an outage (`Incident.PreviousServes`, `serving_ease.go`).
It notifies, and an incident that paged for a real outage falls back to
notify once nothing pages any more and the previous version serves again
(`easePage`); a new outage pages through the usual raise. The fall-back
owes the providers that keep alerts by key one update, reason `tier
lowered` (`loweredStep`), sent once and not held by `MaterialGap`: "service-a in
shop is no longer urgent: the previous version serves again; only the new
rollout fails". It is paging-only (`PagingOnly`), so chat is not told; when
other news is due at the same time it is one material update to every
provider instead. PagerDuty takes it as a trigger with the same dedup key
and severity `warning`: the alert is updated, but PagerDuty keeps the
urgency of the incident it opened (its Events API cannot lower it).
Opsgenie updates the open alert's priority to P3, its message and its
description. The other paging providers get it like any update; issue
trackers and the keyed structured receivers (webhook, n8n, Zapier, AWS
SNS, Splunk HEC) record it with the incident key. Its
lead says "the new version (api:2.3) can't start; the previous version is
still serving", with the fatal line its containers stopped with when they
did.

kwatch's own pods waiting for their volume (`VolumeAttachWaiting`,
`VolumeMultiAttach`) within `OwnStartWindow` (10 minutes) of its start are
its own restart moving a ReadWriteOnce volume between nodes: they are
silent (`own_start.go`, `Config.OwnNamespace` from `POD_NAMESPACE`). A wait
that outlasts the window is told as usual.

Everything else that is critical notifies; what is only worth knowing waits
for the digest. The rules live in code and are listed here, so change both
together. A repeat of a page that just resolved is held at notify.

## Behavior against the workload's own normal

The inventory keeps a rolling baseline for each workload (its top owner)
over the last seven days (`inventory/baseline*.go`, stored in the
`baselines` bucket): restarts per hour, how long its pods take to become
ready, the largest container memory per hour, and Warning events per hour
by reason. It uses robust statistics (the median and the median absolute
deviation, or the p95) and judges nothing until a statistic has ten
samples, so a new workload is never judged. A new pod template starts the
memory statistic again, because new code has new memory; the restart and
readiness statistics carry on so a bad release is judged against what came
before it. Baselines describe the past only; kwatch never forecasts.

Detectors compare current behavior with that normal and set
`Finding.Normal`:

- `Unusual`: far above the normal range. The message quotes it ("That is
  unusual for this workload: restarts 12×/h vs a usual 0.1×/h"), and
  restarts from a workload that never restarts are never written off as
  known or routine (`unusual.go`).
- `Usual`: inside the normal range, such as a worker that always restarts
  twice an hour. Only three findings may be excused this way: the plain
  "keeps restarting" finding, memory near (but below the critical level of)
  its limit, and a pod still starting inside its workload's usual readiness
  time. They go to the digest with the baseline shown. A crash loop, an OOM
  kill, a failing start or a Critical finding is never excused, and once the
  workload has been down past the boot window (`persistent`) nothing is.

## Rollouts that are progressing

While a Deployment's Progressing condition says its rollout is under way
(`ReplicaSetUpdated`, `NewReplicaSetCreated`, `FoundNewReplicaSet`) or a
StatefulSet rolling update moved within `DefaultRolloutStuck`, the
"replicas not ready" finding is held (`detectors/rollout_hold.go`), and a
young pod's readiness-probe failures wait for its start budget. Nothing
else is held: a new pod that crashes or cannot start has container
findings of its own, a stalled rollout is `ProgressDeadlineExceeded` (or
the StatefulSet's own stuck finding), and a pod that stays unready past its
start budget is reported as before. A Deployment's hold ends at the latest
`rolloutHoldMax` (30m) after its newest ReplicaSet was created. Release
watch (`release_watch.go`) still compares the new revision's restarts with
the old one's, and the node boot grace (`boot.go`) is separate: both can
apply to one pod.

---

Previous: [Finding and settling](./settle.md) | Next: [Updates](./updates.md)
