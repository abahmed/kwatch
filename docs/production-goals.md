# Production goals

This page states what kwatch must achieve in production. Operators use it to
know what to expect. Contributors use it as the bar for every change.

## Mission

kwatch runs as one leading pod in the cluster, with optional standbys
that keep a copy of its state. It understands every resource and sends one
clear, correct, narrative message per real incident:

- what broke;
- why, with the evidence;
- the impact;
- the next step, with read-only `kubectl` suggestions. Anything that
  changes the cluster is labeled as a change.

There are no user commands or APIs. The only endpoints are `/healthz`,
`/readyz`, `/availabilityz`, `/health`, and `/metrics`, plus the read-only
`/status` view when `healthCheck.statusEndpoint` is turned on (off by
default).

Kwatch reports failures that happened, never predictions. Findings about
what could fail later (a quota near its
limit, version skew, a large etcd database, deprecated API use) are
advisory: they appear only as context inside a real incident and never
produce a message of their own, not even a digest line.
`docs/architecture.md` and the `Finding.Advisory` comment say the same,
and the staging day measures it with advisory states among its non-events.

## Alert-quality gates

CI measures these on synthetic replay and labeled scenarios with
`make alert-quality-gate`, part of `make verify`. Current numbers are in
[internal/scenarios/SCORECARD.md](../internal/scenarios/SCORECARD.md).

| Goal | Target |
| --- | --- |
| Correct root cause, labeled scenarios | at least 90% |
| Correct root cause, held-out scenarios | at least 80% |
| Wrong high-confidence root | at most 5% of high-confidence cases, labeled and held-out together, gated once there are at least 20 |
| Wrong root stated at likely confidence (0.50) or higher, labeled scenarios | 0 (a count, so one wrong answer cannot hide among many right ones) |
| Wrong root in the first message of a labeled scenario | 0, even when a later message corrects it (a scenario whose story is a revision says so in its label) |
| A labeled scenario that passed | keeps passing (per-scenario ratchet) |
| Answer stability and honesty (cause changes per incident, wrong cause told at any time, wrong before right, time to the first correct cause, coverage and selective accuracy) | none worse than the recorded baseline, and a better number must update it (stability ratchet) |
| Calibration, high confidence | right 80% to 100% of the time, gated at 10 or more cases |
| Calibration, likely confidence | right 50% to 95% of the time, gated at 10 or more cases |
| Messages per incident | p95 at most 3, most at most 5 |
| Messages per day, scheduled-operations replay | at most 4 on the busiest day (the noise budget) |
| Time to first message, page tier | at most 2 minutes from the first failure observation |
| Time to first message, notify tier | at most 5 minutes from the first failure observation (aim: p95 at most 3 minutes) |
| Notifications caused by non-events | 0 (successful rollouts, scaling, drains within budget, Jobs completing, a healthy CronJob, and advisory states: a quota used exactly with nothing refused, pods throttled but ready, a budget that allows no disruption beside nothing that needs one) |
| Notifications in the busiest hour | at most 30, a sanity ceiling |
| Unchanged updates | 0% |
| Re-created incidents | at most 5% |
| Repeated recoveries | 0 |
| Pages per outage | at most one per labeled root (a scenario may label more) |
| Incidents left open after their members moved | 0 |
| Recoveries said while members still fail | 0 |
| Storm of 1,000 failing pods from one cause | at most 3 messages in 2 minutes |
| Storm of 1,000 failing pods from several causes | at most one message per cause plus 3 in 2 minutes |
| A healthy node with a crashing app | never blames the node |

A root is judged at every message, not only in the final state. Each
labeled scenario lists the roots it may state (its root, its other
roots and the unrelated incidents it names); the first message may state
one of those or no cause at all, which says the cause is unknown. A hedge
that names a rival counts as stating the rival too, and so does a message
sentence that names an entity as the cause, so a label's must-not-blame
list is checked against the rival and the text as well as the root. Time
to the first message that states the right root is reported with the
slowest scenarios. A right root found by falling back to the failing
entity with no stated cause is counted apart from one found with a
stated cause, and the ratchet holds a root found with a cause to stating
one, at its confidence level or higher. The labels and the ratchet are
described in [add a labeled scenario](./contributing-scenario.md).

The scorecard also measures how stable and honest the stated causes are,
over every message of the labeled scenarios. A cause is told when a
message states it as the cause (a hedge, or a candidate kwatch could not
confirm, is not told). The report gives the cause changes of one incident
(most and mean), the scenarios that told a wrong cause at any time and
those that told one before the correct one, the time from the first
failure to the first correct told cause (p50 and p95), and coverage next to
accuracy: the share of root cases answered with one cause, hedged, or left
as "not found", with the accuracy of the answered ones. Coverage is two numbers: the root
cases where the cause is upstream and found, and the ones rooted in the
workload itself, counting how many of those give a concrete failure (a
quoted error, or no "cause not found" sentence). Messages with a class-level
"Likely cause:" line and messages that state the object's own condition are
counted apart and are not in the answered share. A score within 1e-9 of a
confidence limit counts as on it. It also scores a
trivial rule that blames the entity with the most failing findings, to show
how hard the scenarios are. The stability numbers are held by
`internal/scenarios/testdata/stability.txt`: a worse number fails the gate,
and so does a better one until the file records it.

The gates must also be able to see the engine get worse. A mutation test
switches the specificity scorer, every veto and the counterfactual checks
off in turn (`explain.Ablation`), replays a few scenarios that depend on
each, and fails unless some gate fails.

Calibration is two-sided: overconfidence and underconfidence both fail
the gate. The confidence levels are bucket boundaries chosen once from
the labeled scenarios only (`scorecard.CalibratedHigh`) and committed as
constants; the scorecard prints what the method gives for the current
labeled set next to the committed value. Time to first message is
measured on the simulated clock of the replay, for each labeled
scenario that notifies or pages. The latency targets were set to two
minutes (page) and five minutes (notify) on 2026-10-01 by the
maintainers' decision; they leave room for the detectors' grace periods
plus the settle.

The noise budget bounds what a cluster on a schedule costs its team in
chat. The scheduled-operations replay is a week of a cluster whose apps
scale to zero and whose pool nodes are removed every evening, and whose
nodes join and apps scale up (failing their readiness probes for a few
minutes) every morning; one morning an app stays at zero and another
crash-loops with a cause of its own. The gate counts every chat message
(incident messages and summaries) of its busiest calendar day. The
target was set on 2026-11-24 from the measured busiest day, 3
messages, plus one message of margin, so one extra announcement shows as
a failure; the staging cluster of rc.1, which follows the same
schedule, sent about 55 a day. It is never raised to fit a change: a
change that needs more messages for this week is a regression. The
report also shows the headroom left on "Messages per incident (most)",
whose current value sits at its limit of 5.
Each new detection reason starts on trial and waits for the digest for
one release (see the [detector guide](./contributing-detector.md)), so
a new detector cannot spend this budget before real clusters have shown
it is worth an interruption.

The held-out scenarios are written from descriptions of Kubernetes
failures and are never used to tune the engine. A held-out miss is
reported, not fixed by changing rules, weights, tiers or labels to fit
it; fixing the failure needs its own labeled scenario first. Held-out
results are scored and reported separately from the labeled set.

Once held-out scenarios have been looked at to find the generic gap
behind a miss, they are no longer held out. They move into the labeled
set under their own names, and the same number of fresh held-out
scenarios, for other failures, are written with their labels fixed
before they are first replayed. The first rotation, on 2026-10-01, is
recorded in the scorecard.

## Intelligence without feedback

kwatch does not learn from user feedback. It reasons from the cluster:

- Causes need evidence, and negative evidence counts against them.
- A greedy, evidence-weighted set cover picks causes that explain the
  symptoms; strong evidence can beat a cause that merely covers more.
- Causes are re-verified continuously, and outcomes are confirmed before
  an incident resolves.
- Baselines and recurrence memory separate normal from new.
- Unknown never blames anything and never resolves an incident.

## Coverage

- Every listable Kubernetes resource, plus Gateway API and snapshots.
- Any CRD, through generic health and link handling.
- Every known failure mode maps to a health mode.

## Scale

- 5,000 simple pods and 500 nodes within the default 768Mi memory limit
  (the Go memory limit is set at 90% of it). Tests assert a live heap of
  at most 54 MiB and a peak of at most 190 MiB; the measured live heap is
  about 51 MiB. Realistic pods weigh about 24 KB each just after start,
  so the default 768Mi holds about 10,000 of them; hours of churn grow
  the heap by about a quarter, which leaves room for about 8,000. The
  heap excludes the state file's cached pages, the flight recorder's
  and evidence buffers, and extra resource types. The sizing table is in
  docs/production-operations.md.
- Decisions are fresh: at 5,000 pods, the p99 time from an observation
  being submitted to its decisions being applied is at most 2 seconds
  in-process. Production exports it as
  `kwatch_pipeline_decision_lag_seconds`.
- No I/O on the decision loop.
- The store is capped at 512 MiB of logical data (`state.maxSizeMiB`;
  the timeline, change and flight recording caps follow it), history is
  kept at most 7 days by default, and the file size is held to the same
  cap.

## Reliability

- One StatefulSet with one leader under a Lease. This is not HA;
  `replicas: 2` or more adds standbys that take over. Without them, a
  restart on the same node, with a gap of 1 to 2 minutes, is accepted. A
  restart on another node adds the move of the `ReadWriteOnce` volume
  (detach, then attach: usually under a minute, longer on some storage
  drivers). A hard node failure adds the wait until the lost pod is gone
  (its node answers again or is deleted) and up to about 6 minutes of
  force-detach; see "Node failure" in docs/production-operations.md.
- A warm restart in the middle of an incident announces it no second
  time, and queued outbox messages are sent once after a restart.
- No lost messages across restarts: delivery is at least once through a
  persisted outbox (at most 2048 jobs, none older than 24 hours). A rare
  duplicate is possible, because a send interrupted mid-request may repeat.
- Queued alerts are sent or dead-lettered at shutdown, within the 60-second
  grace period; whatever is still queued stays in the outbox for the next
  start.
- A stale writer is fenced.
- A corrupt record is skipped.
- An older file is migrated in place, in one transaction, after a backup
  copy; a newer file, an older one without a complete chain of
  migrations, a failed migration or an unreadable file causes a reset
  (the old file is kept as `state.db.corrupt`).

## Security

- Secrets are only ever seen as hashes.
- All evidence is redacted.
- RBAC is read-only, with a least-privilege mode.
- kwatch writes nothing to the cluster except its own Lease and
  SelfSubjectAccessReviews for its permission audit (not persisted).

## Messages

- Sentences are built dynamically from the facts of the case.
- One status emoji everywhere: 🔴 page, 🟠 notify, 🟡 low, ✅ resolved,
  ⚪ stopped watching while still not healthy.
- No labels or sections, and no links except the optional "Open in dashboard" link when the dashboard is reachable.
- The startup and upgrade notices are single sentences. Summaries and plain
  notices are not sent to PagerDuty, Opsgenie, GoAlert, Zenduty, Squadcast,
  SIGNL4, iLert, incident.io, GitLab, Gitea, GitHub, Jira, ClickUp or
  ServiceNow, because nothing would close what they open. Splunk On-Call, Alerta, Sensu Go,
  Datadog, New Relic, SNS and Splunk HEC receive them as informational.

## Code quality

- One vocabulary: inventory, detection, rootcause, incident,
  notification/compose, delivery, driven by the pipeline.
- A `doc.go` in every package.
- Rules are data, not branching code.
- Small functions, within the limits in `AGENTS.md`.

## Out of scope for now

- User feedback and learning from it.
- LLMs.
- Alertmanager integration.
- Team routing and escalation.
- Periodic digest batching and quiet hours. Digest-tier findings exist and
  are currently delivered as individual low-severity messages.
- Ack and snooze inbox.
- Shadow mode.
- User APIs and CLI.
- Self-health incidents.
