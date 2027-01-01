# ⚙️ Configuration reference

Every kwatch configuration option, monitor, and endpoint in one place. For the 60-second
install and a quick overview, see the [README](../README.md).

Sensitive values must reference a mounted file with the exact form
`${file:/absolute/path}`. kwatch rejects plain provider credentials, heartbeat
URLs, and environment substitutions for those fields. The
interactive installer stores the files in a Kubernetes Secret.

> **The good news: you probably don't need this page.** Every option below has a safe
> default and works out of the box. Use this reference when you want to *change* something —
> fewer alerts, a different channel, a custom message — or when a term in an alert confuses
> you. After editing your `config.yaml`, run `kwatch lint` (add `--check` to also verify
> credentials for providers that support checks).
>
> A key kwatch does not recognize — a typo or an option removed in this release — does
> not stop startup. kwatch logs one warning per such key, naming the line in your file
> and the full path of the key (for example `line 4: app.clusterNmae`), so check the
> startup log after an upgrade. `kwatch lint --strict` rejects them instead.
> `activeProbeMonitor.recoveryThreshold` was removed (a probe resolves on its first
> success) and is now reported this way.
> Provider options are checked the same way against the provider catalog: an
> unknown `alert.<provider>` key logs a warning with its path and, for an
> obvious typo, a suggestion (`alert.slack.webhok ...; did you mean
> "webhook"?`). `kwatch lint` also warns, without failing, when no alert
> provider is configured.
>
> Alert reasons that nothing raises any more (`ContainerCannotRun`, `Killed`,
> `DeploymentProgressingFalse`, `DeploymentAvailableFalse`,
> `StatefulSetConditionFailure`, `DaemonSetConditionFailure`, `ResourceHigh`
> and `ResourceCritical`) still load, but a rule that names one matches
> nothing. kwatch warns about each at startup and in `kwatch lint`, and
> `kwatch lint --strict` fails.
>
> LINE Notify was removed: LINE shut the service down on 2025-03-31. An
> `alert.line` section is ignored, and kwatch logs a warning at startup.

## 🗺️ Find what you need

| You want to... | Read |
| --- | --- |
| Choose where alerts go | [Channels](https://kwatch.dev/docs/channels) |
| Watch only some namespaces | [Namespace filters](#-filter-by-namespace) |
| Stop a known, intentional alert | [Silences](#-silences--stop-the-noise) |
| Deliver an incident more or less loudly | [Severity](#-severity) |
| Add a fix link to an alert | [Runbooks](#-custom-message-templates) |
| Store credentials safely | [Secret-backed credentials](#-secret-backed-credentials-are-required) |

### 🧭 A safe way to change settings

1. Change one setting at a time.
2. Run `kwatch lint`.
3. Apply the configuration and watch the Pod rollout.
4. Send a test alert if you changed a provider.

The sections below are grouped by the problem you want to solve. You do not
need to read the full page from top to bottom.

## 🔧 General

Decide **what** to watch and **how often**. These are the knobs most people change first —
narrowing the watch list and turning off the noisy reasons.

| Parameter | What it does |
|:---|---|
| `resyncSeconds` | How often informers re-list everything (default: 300). It is a safety net for lost watch events, not the detection path; `0` turns it off, and any other value must be at least 30 so a typo cannot re-list every object every second |
| `rootcause.logLines` | Name a likely cause from the last error line when no other signal names one (default: `true`). The cause is worded as likely and shows the line it was read from. It never changes a cause another signal names. `false` turns it off |
| `certExpiryDays` | How many days before its end a TLS certificate in a Secret that nothing renews is reported (default: 14). It is a low finding for the daily summary: the certificate is not managed by cert-manager, or its cert-manager Certificate is missing, not Ready or has been renewing for over an hour, and a pod or Ingress uses it. The finding states the end date and what renews it. `0` turns it off |
| `oldProblemDays` | How old, in days, a problem that was already there when kwatch first saw it must be to count as old (default: 30). An old low problem (one that would only reach the digest: a Job that failed long ago, an expired certificate nothing uses) opens no issue; the dashboard overview counts it as an old problem not shown. An old problem that needs attention (an issuer that has been failing for months) is lowered to Low, and its issue says why. An issue kwatch opened before the rule, or kept from before a restart, whose every failure is such an old low problem is closed without a message and counted with the old problems: an object is never both an issue and an old problem. A new failure, a new onset or a finding that gets worse opens or raises the issue as usual; a critical one, or one that loses users traffic, is never lowered. `0` turns it off |
| `namespaces` | 🔽 Deliver only incidents in these namespaces — or use `!kube-system` to deliver *everything except* it |
| `namespaceSelector` | 🏷️ Pick namespaces by K8s label selector (use *instead of* `namespaces`, not with it). |
| `reasons` | 🔽 Deliver only these reasons — or exclude some with `!` (e.g. `reasons: ["!Started"]`). |
| `runbooks` | 📚 Map a reason to a URL; it is added to the next steps of every matching incident. |
| `severityByReason` / `severityByOwnerKind` | 🎯 Change how loudly an incident is delivered (see [Severity](#-severity)). Keys match case-insensitively. |
| `maintenance.enabled` | ✅ Honor maintenance annotations (default: true). |
| `maintenance.annotation` | Annotation used to mark deliberate maintenance (default: `kwatch.dev/maintenance`) |
| `maintenance.untilAnnotation` | Optional RFC3339 expiry annotation (default: `kwatch.dev/maintenance-until`) |
| `ignore*` fields | 🔕 Deprecated filters (`ignoreContainerNames`, `ignorePodNames`, `ignoreContainerMessages`, `ignoreNodeReasons`, `ignoreNodeMessages`) — each becomes one silence rule; use `silences` below |

kwatch always watches every supported resource. `namespaces`, `namespaceSelector`,
`reasons` and `silences` only filter what is **delivered**: an incident is
delivered while at least one finding it explains is in scope and not silenced.
Objects without a namespace (Nodes, PersistentVolumes, webhooks, CRDs,
PriorityClasses) are always inside the namespace filters, because their
failure reaches every namespace; use `reasons` or `silences` to quiet them.
State lives on a small disk (a PVC), not in ConfigMaps.

#### 🔽 Filter by namespace

```yaml
# Watch only these namespaces
namespaces:
  - default
  - production

# Or exclude some (can't mix both).
# Quote every "!" entry: a bare !name is a YAML tag, not a string.
namespaces:
  - "!kube-system"
  - "!monitoring"
```

#### 🔽 Filter by reason

```yaml
# Only these reasons are delivered
reasons:
  - CrashLoopBackOff
  - ImagePullBackOff

# Or exclude some
reasons:
  - "!Started"
  - "!Killing"
```

#### 🔧 Maintenance mode

Annotate an object (or a namespace) when a deliberate change should not notify:

```yaml
maintenance:
  enabled: true
  annotation: kwatch.dev/maintenance
  untilAnnotation: kwatch.dev/maintenance-until
```

Use `kwatch.dev/maintenance: "true"` (`true`, `1`, `yes` or `on`, case
insensitive; any other value such as `false`, `0`, `no` or `off` does not hold),
or set the until annotation to an RFC3339 time such as `2026-08-31T23:00:00Z`.
When both are set, the until time bounds the hold: after it passes the object
is no longer held. An annotated workload holds what it runs: a
Deployment's ReplicaSets, pods and containers, a CronJob's Jobs and their
pods (the owner chain, up to four owners). An incident is not delivered
when all of its findings are on annotated objects, on objects an annotated
object owns, or on objects in annotated namespaces. An
incident that also has a finding on an unannotated object is still delivered.
Invalid expiry values are ignored rather than suppressing incidents.
A failure that is still there when the hold ends (the until time passes, or
the annotation is removed) is announced then, within seconds, as a new
incident would be.

#### 🙋 Acknowledging an incident

Tell the thread you are on it, from the terminal:

```sh
kubectl annotate deploy/api kwatch.dev/ack="looking into it"
```

Put `kwatch.dev/ack` on the incident's root object or on any object that
fails in it. kwatch posts one update in the incident's thread,
`Acknowledged on deployment/api: "looking into it"`, and stops reminding
(including the page reminder) while the annotation is there. News still
goes out, and so does the resolve. Remove the annotation
(`kubectl annotate deploy/api kwatch.dev/ack-`) and kwatch posts
`Acknowledgement removed` and resumes its reminders.

- An incident that comes back within the repage window is the same
  incident and stays acknowledged.
- A notification that comes back soon after its recovery was told waits
  an hour of health before it says "healthy again". The same failure
  coming back in that hour continues the incident without a new message; a
  failure of another kind is told as "failing again". A page waits 30
  minutes.
- An incident that keeps coming back (three told returns in a row, each
  within the repage window) is told once in its thread, `keeps coming back:
  3rd time in 2h`, and falls to the digest: each later return is a short update in the same
  thread ("failing again: 4th time in 2h", no page, no mention, no new
  message at the top of the channel), and the digest lists it as ongoing
  ("keeps coming back: 4 times in 2h"). Its recovery, after an hour of
  health, and any new cause are posted in the thread. A page is not
  lowered this way.
- The annotation acknowledges the incident it was written for. One that
  was already on the object before a new incident opened is ignored for
  that incident: it is announced, reminds and pages as usual. To
  acknowledge the new incident, change the note or remove the annotation
  and set it again. Remove the annotation once the incident is over.
- The note is quoted as one line, without credentials, up to 200 bytes.
  kwatch does not say who set it: Kubernetes records the tool that wrote
  an object, not the person.
- kwatch only reads objects; the annotation needs no extra permission.

#### Which rule wins

For each issue, kwatch applies these in order:

1. `namespaces`, `namespaceSelector`, `reasons`, `silences` and
   maintenance: an issue they leave out is not sent, whatever else
   says.
2. Acknowledgement (`kwatch.dev/ack`): a sent issue stops reminding,
   and its news still goes out.
3. Routes: where each message that is sent goes.

An incident people were already told about keeps its end. If a silence,
a maintenance annotation or an acknowledgement holds it back afterwards, its
recovery is still posted in the same thread, and says what held it back:
`api in shop is healthy again (it was silenced at 14:10 UTC).`,
`(it was under maintenance at 14:10 UTC)` or
`(it was acknowledged: "looking into it")`. The time is when kwatch first saw
the hold, and is left out when kwatch restarted since. An incident nobody
was told about stays quiet through its recovery. The resolve closes the
alert a paging provider opened, as for any incident.

## 📱 App settings

Small but useful global options — mostly about **what alerts say** and how kwatch
talks to the outside world.

| Parameter | What it does |
|:---|---|
| `app.proxyURL` | 🔗 Proxy for outgoing HTTP requests. An invalid URL fails startup. A URL with credentials (`http://user:pass@host`) must be an absolute `${file:/path}` reference |
| `app.clusterName` | 🏷️ Name shown in alerts so you know which cluster. It is also part of the alert id that paging and issue providers use: set it on every cluster that sends to the same account. Without it kwatch reads the name from its nodes when they all carry one (the node label `alpha.eksctl.io/cluster-name`, the node label or annotation `cluster.x-k8s.io/cluster-name`, a `kubernetes.io/cluster/<name>` label, or a custom `clusterName` in the kube-system `kubeadm-config` ConfigMap), using only what its role already reads. It never guesses: nodes that disagree, or a value that is not plainly a name (AKS's `kubernetes.azure.com/cluster` is a resource group, GKE has no name label, kubeadm's default is `kubernetes`), give no name. A name you set always wins. The kwatch health page shows the name and where it came from, or a notice when there is none. A detected name is only shown (messages, the dashboard, self-alerts); it never becomes part of an alert id or issue marker, so ids do not change when detection starts or stops. Without a name you set, kwatch warns at start and keys new alerts by the cluster's own identity |
| `app.disableStartupMessage` | Silence the "kwatch is alive" welcome message |
| `app.environment` | What the cluster is for: `production` (default) or `non-production`. `non-production` caps every incident at Needs attention for the whole cluster: nothing pages, and the alert level says "Not paged: non-production cluster". Use it for staging and development clusters. Any other value fails startup. |
| `app.logFormatter` | Log format: `text` (default) or `json`. `json` writes one JSON object per log line; in both formats INFO and WARNING go to stdout and ERROR to stderr. `KWATCH_LOG_FORMAT` overrides it. Only `json` (any letter case) switches the format; any other value is not an error and keeps the text format |
| `app.insecureSkipTLSVerify` | 🔓 Skip TLS verification on outbound HTTP to **alert providers** (default: false). It never applies to kwatch's own calls: the license server and the update check always verify TLS (they still use `app.proxyURL` and `app.caBundlePath`) |
| `app.caBundlePath` | 📜 Path to a PEM CA bundle for outbound HTTP. A missing or invalid bundle fails startup |
| `app.hideProHints` | No longer used. Accepted and ignored, with one log line |
| `app.disableSelfAlerts` | Stop the messages kwatch sends about itself when one of its own parts stays degraded for 10 minutes (default: false, so they are sent). They are low priority, never page, never report an optional permission you never granted (only one lost after it worked), carry the route reason `kwatch_degraded` (severity `info`) so a route can send them to one channel or leave them out, and are capped at 6 a day; see "Alerting on kwatch itself" in production-operations.md |
| `app.gitOpsLinks` | The web address of one application per GitOps tool (`argocd`, `flux` or `helm`), with `{app}` where its name goes, so messages and the dashboard link a change to the application that deployed it; see "Links to where a change came from" below |
| `app.communityProvider` | No longer used: every configured provider gets the alerts. Accepted and ignored, with one log line |

The startup message and the upgrade notice are each a single plain sentence
with one status emoji and no links, for example `🟡 kwatch v1.2.0 started.` and
`🟡 kwatch v1.3.0 is available; this cluster runs v1.2.0.`. A restart after an
internal failure, after a gap in monitoring, or after a state reset uses 🟠 and says which period
went unwatched. When there are problems that were already there at startup,
one startup summary lists them, page-tier problems included; the paging
tools and issue trackers below receive each page-tier announcement on its
own instead, since they never receive summaries. Problems that start at the
same moment are announced the same way: two or more announcements made in
one pass go as one roll-up that names them, each problem then gets its own
message when it changes or resolves, and the roll-up closes once all of
them have. Summaries and plain
notices are information,
not incidents: PagerDuty, Opsgenie, Squadcast, GoAlert, Zenduty, incident.io,
Rootly, iLert and SIGNL4 (paging) and GitHub, GitLab, Gitea, Jira, ClickUp and
ServiceNow (issue trackers) do not receive them, because nothing would ever close the alert or
issue they would open. Splunk On-Call, Alerta, Sensu Go, Datadog, New Relic,
SNS and Splunk HEC receive them as informational.

## 🔌 Kubelet and watched resources

| Parameter | What it does |
|:---|---|
| `kubelet.insecureSkipVerify` | 🔓 Skip kubelet serving certificate verification for direct node stats reads (default: false). Set it only when kubelet serving certificates are self-signed rather than signed by the cluster CA. **Risk:** kwatch sends its ServiceAccount token to every kubelet it reads, so with verification off a compromised or impersonated node could capture that token. kwatch logs a warning at startup when this is on. Mounted configuration only; a KwatchConfig cannot set it |
| `watch.secrets` | 🔐 Watch Secrets (values are hashed, never stored; default: true). `false` stops the Secret watch, lists Secret as `disabled_by_config` in `/health` coverage and makes checks that need Secrets report that they cannot verify. The Helm value `watch.secrets` also removes Secret RBAC |
| `watch.configmaps` | 🗂️ Watch ConfigMaps (values are hashed; host and endpoint values are kept for dependency checks; default: true). `false` stops the ConfigMap watch, lists ConfigMap as `disabled_by_config` in `/health` coverage and makes checks that need ConfigMaps report that they cannot verify, like `watch.secrets: false`. The Helm value `watch.configmaps` also removes ConfigMap RBAC |

kwatch reads node stats directly from each kubelet over HTTPS (node
`InternalIP`, else `ExternalIP`, else `Hostname`; kubelet port, default
10250), so the kwatch Pod must reach
every node on that port. It needs `get` on `nodes/stats` and `nodes/metrics`;
`nodes/proxy` is not used or granted. If you use a NetworkPolicy, allow egress
to TCP 10250 on the nodes (the chart's opt-in policy does this through
`networkPolicy.kubeletPort` and `networkPolicy.kubeletCIDRs`).

### 🔎 What kwatch reads by itself

These need no setting and nothing to install. Each is used when it is there
and silent when it is not; a read that is refused or blocked drops only the
findings that need it.

| Source | What kwatch learns from it |
|:---|---|
| kube-proxy's health page on every node (TCP 10256) | A node whose kube-proxy stopped or no longer updates its rules, where later Service changes are lost |
| Metrics of the cluster DNS pods (TCP 9153) | Slow answers, `SERVFAIL` rates, and a resolver DNS forwards to that is slow or fails its health check |
| Metrics of ingress and gateway pods (ingress-nginx, Traefik, Istio and Envoy Gateway) | How many requests to a Service fail and how long they take. Failed requests become an alert only when no pod is behind the Service, or when they began right after the gateway's configuration was edited |
| Metrics of databases, caches and queues: the exporters of MySQL, PostgreSQL, Redis, MongoDB and Kafka, and RabbitMQ's own page | Why a store turns its callers away: it is read-only, or its connections or memory are used up, a save or replica link failed, or publishers are held back. It raises no alert by itself; it is used only when a caller fails with that same refusal |
| Routes in the ConfigMap of a gateway run as a plain workload (nginx, HAProxy, Caddy, Spring Cloud Gateway) | Which Services the gateway sends traffic to, so a routed workload at zero replicas is reported as one behind an Ingress is. Only the Service names are kept |
| Policies of Istio, Linkerd and Cilium | Whether a written rule denies a call that fails. Only a rule that denies that exact call is named; anything kwatch cannot decide is left out |
| KEDA triggers, and queue names in plain environment values and flags | Which queue a workload reads, so its backlog can be looked up in the metrics backend below |

When a call to a Service fails, kwatch also tests the path to it once from its
own Pod: the name, the Service's address, and up to four of its Ready pods.
Each test is one DNS lookup or one TCP connection that sends nothing. It is
skipped when a NetworkPolicy restricts one of those pods, or when the Service
has the `kwatch.dev/skip-probe: "true"` annotation.

With a NetworkPolicy of your own, allow egress to TCP 10256 on the nodes (the
chart's policy does this through `networkPolicy.kubeProxyHealthPort`) and to
the metrics ports of your gateway and exporter pods.

## 💓 Health checks

Endpoints kwatch serves so you can see it's alive and grab Prometheus metrics. These five
(plus the opt-in `/status`) are the only HTTP endpoints; there are no profiling or test-alert endpoints.

| Parameter | What it does |
|:---|---|
| `healthCheck.enabled` | ✅ Health endpoints (default: true) |
| `healthCheck.port` | Port to serve health on (default: 8060) |
| `healthCheck.statusEndpoint` | Serve the read-only `/status` view (default: false; `/status` is 404 otherwise). Needs `healthCheck.enabled`. Not available in `KwatchConfig`. |
| `healthCheck.metricsToken` | Bearer token `/metrics` requires (`Authorization: Bearer <token>`); use a `${file:/path}` reference or `KWATCH_METRICS_TOKEN`. Empty leaves `/metrics` open. `/healthz`, `/readyz` and `/health` stay open. `/health` shows a short reason code per degraded component, never error text or object names |
| `state.retention.incidents` | How long a resolved incident is kept (default `168h`, range `1h` to `2160h`). Restart to change; not available in `KwatchConfig` |
| `state.retention.changes` | How long change records are kept (default `168h`, range `24h` to `720h`) |
| `state.retention.evidence` | No longer used: an incident's log excerpts and termination messages are part of its record and stay as long as the incident (`state.retention.incidents`). Still accepted and checked (`1h` to `2160h`) so older configs load |
| `state.retention.recording` | How long the flight recording is kept (default `48h`, range `1h` to `336h`) |
| `state.encryption.enabled` | Encrypt the state file at rest (default `false`). Values are sealed with AES-256-GCM; the key is generated into the Secret `kwatch-state-key` in the kwatch namespace, never on the state volume. Enabling encrypts the existing file during the next compaction pass (within minutes); disabling writes it back plain and needs the key still in the Secret. If the Secret cannot be used, or the key is missing or wrong for an encrypted file, kwatch stops with a clear error and `/health` reports the state store as failed; it never falls back to plaintext. Restart to change |
| `state.maxSizeMiB` | Size the state file is kept under (default `512`, range `256` to `16384`). The timeline, change and flight recording caps follow it in proportion: `1024` keeps twice their default bytes. The file may reach a quarter more before a rewrite, which needs the same space again, so keep it at or under a quarter of the volume (`1024` needs `4Gi`) |

**Endpoints:**
- `GET /healthz` — ✅ Liveness
- `GET /readyz` — ✅ Readiness. Ready when the state lock holder has restored
  its on-disk state, configured required sources, and synchronized
  required informer caches. Optional API absence remains degraded and does not
  fail readiness. An unrecoverable required startup or cache failure causes the
  active process to stop so Kubernetes can restart or replace it.
- `GET /status` — only with `healthCheck.statusEndpoint: true`. Read-only;
  plain text, or JSON with `?format=json`.
  It lists open incidents with root object names and cause lines, control
  plane, upgrade readiness, zone health and what kwatch cannot see. It uses no
  new RBAC, writes nothing and never shows Secret values. It has no
  authentication and shows object names (workloads, nodes, PDBs, webhooks) to
  anyone who can reach the health port, so keep that port cluster-internal
  (the chart's NetworkPolicy admits it from any source by default, so narrow
  it with a policy of your own) and read it through
  `kubectl -n kwatch port-forward statefulset/kwatch 8060:8060`. With
  standbys, forward to the leading pod instead (`pod/<name>`; see
  `kubectl -n kwatch get pods -L kwatch.dev/role`): only the leader shows
  the replicas.
- `GET /availabilityz` — ✅ The readiness probe of the StatefulSet's pods.
  The leader passes once it holds the state lock; a standby only while its
  copy is caught up with the leader (in sync within the last 30 seconds),
  and answers `catching up: N changes behind` otherwise. A pod that runs
  without standbys and still waits for the state lock passes too.
- `GET /health` — JSON containing overall status, state lock status, component
  states, and bounded degradation reasons.
- `GET /metrics` — 📊 Prometheus-format metrics . It does not require Prometheus to be installed. Every series has a production writer; labels are a fixed, bounded set.

| Metric | Type | Labels | Meaning |
|:---|:---|:---|:---|
| `kwatch_incidents_total` | counter | `action` = `announce`, `update`, `resolve` | Incident lifecycle decisions |
| `kwatch_incidents_open` | gauge | none | Incidents not yet resolved |
| `kwatch_investigations_total` | counter | `result` = `done`, `skipped`, `late`, `timeout` | Announcement investigations (log excerpts and similar evidence) by outcome |
| `kwatch_unexplained_total` | counter | `kind` = `event`, `incident` | Failures kwatch could not explain: Warning events whose reason it has no entry for, and incidents whose cause is not clear; the reasons are in /status |
| `kwatch_panics_recovered_total` | counter | `stage` = `detector`, `incident`, `compose`, `announce`, `background` | Panics contained on the decision path, or in a background worker (storage writers, probes, watchers); the affected entity, area or round is skipped and monitoring continues |
| `kwatch_delivery_notifications_total` | counter | none | Notification attempts |
| `kwatch_delivery_dropped_total` | counter | none | Notifications no provider accepted: dead-lettered, failed with no fallback left, dropped by a full queue, or dropped before delivery started |
| `kwatch_delivery_retries_total` | counter | none | Delivery retry attempts |
| `kwatch_delivery_terminal_errors_total` | counter | none | Deliveries that failed with no fallback left |
| `kwatch_delivery_dead_letters_total` | counter | none | Dead-lettered deliveries |
| `kwatch_delivery_resolves_lost_total` | counter | none | Resolves given up on (dead-lettered, expired or dropped by a full queue); the alert they would have closed may stay open |
| `kwatch_delivery_queue_saturated_total` | counter | none | Delivery queue saturation events |
| `kwatch_delivery_pending_dropped_total` | counter | none | Notifications dropped before delivery started (pending queue full, or shutdown before start) |
| `kwatch_delivery_budget_folded_total` | counter | none | Notifications folded into the overflow digest by the hourly budget |
| `kwatch_delivery_digest_skipped_total` | counter | none | Overflow digests not sent because the provider skips plain messages |
| `kwatch_delivery_queue_depth` | gauge | `provider` = configured provider name | Jobs waiting in that provider's delivery queue |
| `kwatch_delivery_outbox_depth` | gauge | none | Persisted delivery jobs not yet delivered or given up |
| `kwatch_standbys_synced` | gauge | none | Standby replicas that have the whole state; 0 on a standby |
| `kwatch_replicas_expected` | gauge | none | Standby replicas that should run beside the leader: its StatefulSet's replica count less one; 0 on a standby |
| `kwatch_replica_repairs_total` | counter | `action` = `disk_replaced`, `pod_force_deleted` | Stuck standbys the leader repaired: a claim and pod deleted so the StatefulSet makes both again, or a pod stuck stopping on a failed node deleted at once |
| `kwatch_delivery_unconfirmed_total` | counter | none | Notifications sent before a connected standby confirmed them |
| `kwatch_delivery_deferred_total` | counter | none | Jobs left in the outbox at shutdown for the next session |
| `kwatch_tracker_untracked_total` | counter | none | Issue creates whose response did not name the new issue, so the issue cannot be closed on resolve |
| `kwatch_pipeline_decision_lag_seconds` | histogram | none | Time from an observation batch being submitted until its decisions are applied |
| `kwatch_delivery_outbox_dropped_total` | counter | none | Persisted delivery jobs dropped by the outbox size or age bound |
| `kwatch_delivery_outbox_write_failures_total` | counter | none | Failed writes of the persisted delivery outbox |
| `kwatch_audit_dropped_total` | counter | none | Audit entries dropped because the audit queue was full |
| `kwatch_pipeline_observations_total` | counter | none | Observations the sources submitted to the decision loop |
| `kwatch_pipeline_steps_total` | counter | none | Decision loop iterations completed |
| `kwatch_pipeline_last_step_timestamp_seconds` | gauge | none | Unix time the decision loop last completed an iteration |
| `kwatch_license_state` | gauge | `state` = `no_key`, `invalid`, `pending`, `active`, `grace`, `ending`, `refused`, `expired` | 1 for the current licensing state, 0 for the others (leader only) |
| `kwatch_license_expiry_timestamp_seconds` | gauge | none | License expiry as a Unix timestamp; 0 without a license |
| `kwatch_license_renewals_total` | counter | `result` = `success`, `rejected`, `error` | License activation and renewal attempts |
| `kwatch_edition_rebuilds_total` | counter | `result` = `success`, `retry`, `failed` | In-process rebuilds after the license started or stopped monitoring: success once the new generation serves, retry per transient step retry, failed when a rebuild gave up and the process exits |
| `kwatch_leadership_rejoins_total` | counter | `result` = `success`, `failed` | In-process rejoins of leader election after the Lease was lost: success once the new generation serves, failed when the rejoin gave up and the process exits |
| `kwatch_heartbeat_failures_total` | counter | none | Heartbeat pings that failed or were rejected |
| `kwatch_kubelet_stats_failures_total` | counter | none | Kubelet stats summary reads that failed, one per node per round |
| `kwatch_api_pressure` | gauge | none | 1 while the API server throttles or slows kwatch (three HTTP 429s, reads of one object by name over 5s or client-side limiter waits over 1s within a minute; lists, watches, log reads and the leader election's Lease calls are not timed, because they are long on a large cluster without any pressure) and optional work waits (log sampling, the dynamic kinds' safety-timer rediscovery); 0 after two quiet minutes. `/health` shows the `api-pressure` component degraded (`rate_limited`) and `/status` a reduced-coverage gap meanwhile |
| `kwatch_api_pressure_signals_total` | counter | `signal` (`throttled`, `slow`, `limiter`) | Signs of API server pressure kwatch saw |
| `kwatch_storage_resets_total` | counter | `reason` = `schema_mismatch`, `unreadable`, `migration_failed` | State files set aside (or deleted) and recreated at open |
| `kwatch_storage_corrupt_records_total` | counter | none | Stored values skipped because they did not decode |
| `kwatch_storage_expired_total` | counter | none | Stored entries deleted by retention |
| `kwatch_storage_evicted_total` | counter | none | Stored entries deleted to meet the size cap |
| `kwatch_storage_rewrites_total` | counter | none | Times the state file was rewritten while running to shrink it |
| `kwatch_storage_file_bytes`, `kwatch_storage_free_bytes` | gauge | none | State file size and its free pages, after the last compactor pass |
| `kwatch_storage_write_failures_total` | counter | none | Pipeline storage batches with at least one failed write |
| `kwatch_informer_handler_panics_total` | counter | none | Recovered informer handler panics |
| `kwatch_optional_api_unavailable_total` | counter | none | Optional APIs missing at watcher setup |
| `kwatch_watcher_syncs_total`, `kwatch_watcher_sync_failures_total` | counter | none | Dynamic watcher cache syncs and failures |
| `kwatch_component_degradations_total` | counter | none | Optional component degradations |
| `kwatch_component_stalls_total`, `kwatch_component_unexpected_stops_total` | counter | none | Required component stalls and unexpected stops |
| `kwatch_shutdown_timeouts_total` | counter | none | Component shutdown timeouts |
| `kwatch_source_unavailable_total` | counter | none | Required monitor sources unavailable |
| `kwatch_leadership_acquisitions_total`, `kwatch_leadership_losses_total`, `kwatch_leader_takeovers_total` | counter | none | State lock transitions |
| `kwatch_rendered_details_omitted_total` | counter | none | Provider detail sections omitted by bounds |
| `kwatch_redacted_values_total` | counter | none | Sensitive values redacted before rendering |
| `kwatch_redacted_entropy_total` | counter | none | Values redacted only because they looked like random secrets |

The process also exposes the standard Go runtime and process collectors.

Informer caches trim Kubernetes `managedFields` metadata at ingestion time to
reduce memory on apply-heavy clusters: only the entry of the most recent
writer is kept (plus the most recent spec writer when that is a different
entry), without its field sets. kwatch uses it to name the tool that made a
change (for example `argocd-controller` or `kubectl-client-side-apply`) and
to link an object to the manager that owns its spec. Labels, annotations, spec,
status, resource versions, and deletion metadata remain intact.

> **Know when alerts are being lost.** A notification that no provider accepted is
> counted in `kwatch_delivery_dropped_total`. Alert on the counter: it is the difference
> between "no incidents" and "no deliveries". Queued deliveries are also kept in a
> persisted outbox (at most 2048 jobs, none older than 24 hours); the two
> `kwatch_delivery_outbox_*` counters show when it drops a job or cannot write.

### 📬 Delivery behavior

- **Retries.** A transient failure (network error, timeout, 5xx, rate
  limit) is retried with the provider's backoff for up to 24 hours through
  the persisted outbox, then dropped and counted. A permanent rejection is
  not retried.
- **Provider health.** Each provider reports a `provider-<name>` component
  on `/health` with `provider_unavailable`, `provider_rejected` or
  `provider_rate_limited`. The `kubelet-stats` and `config-overlay`
  components report their own reasons (see below).
- **Hourly budget.** Each provider announces at most
  `alert.<provider>.hourlyBudget` new conversations per hour (integer >= 0,
  default 60, `0` means unlimited). Announcements over the budget, and the
  later updates and resolve of a folded conversation, are summarized in one
  overflow digest instead of one message each. Updates and resolves of
  announced conversations are never counted. There is no global default;
  set it per provider.
- **Routing.** A provider's `routes` (namespaces, severities, reasons, owners;
  reasons compare ignoring case) decide which incidents it is sent. A
  conversation then stays with the providers that received its
  announcement: every later update and the resolve go to exactly those
  providers, even though a resolve names no reasons. After a restart,
  when delivery has forgotten who was told, a resolve is judged on the
  parts of its route it carries. Startup summaries, roll-ups, namespace
  outage messages, restored-incident summaries and digests match a
  provider's route when the route would match at least one problem they
  name. The closing messages of those carry no problems and follow the
  summary they close. Plain notices go to every provider.
- **Routing by owner.** Label or annotate a workload, or its namespace,
  with `kwatch.dev/owner: service-b`, and give a provider a route for it:

  ```yaml
  alert:
    slack:
      webhook: https://hooks.slack.com/services/T000/B000/service-b
      routes:
        - owners: ["service-b"]
    pagerduty:
      routingKey: "..."
      routes:
        - owners: ["platform"]
        - severities: ["critical"]   # no owner asked: the default route
  ```

  An incident's owner is the value on its root (the label first, then the
  annotation), else on what owns the root, up the owner chain (so a failing
  Pod takes its Deployment's), else on the root's namespace. An incident
  with no owner goes only to routes that do not list `owners`, the default
  routes. A route that lists `owners` still needs every other field it sets
  (namespaces, severities, reasons) to match. A provider with no routes
  still gets everything. Owners compare ignoring case. A conversation stays
  with the providers that heard its announcement, even if the owner is
  edited later. Digests, roll-ups and summaries match when one problem
  they name matches.
- **kwatch's messages about itself** (a part of kwatch degraded, and
  back to normal) carry the reason `kwatch_degraded`, severity `info`
  and no namespace or owner: a route with `reasons: [kwatch_degraded]`
  takes them, and a provider whose routes all name other reasons or
  severities does not get them. Paging providers and issue trackers
  never get them, whatever their routes.
- **Pages are never folded.** Page-tier messages (route severity
  `critical`) and the resolves of paged incidents are exempt from the
  hourly budget, because a pager skips the overflow digest and a folded
  page would reach nobody.
- **Fallbacks.** A fallback is not used for what only the primary can do:
  a pager or issue tracker keeps being retried for the opening and
  resolve of an alert, and a paging provider is never the fallback for a
  plain notice or summary, which it would silently skip. A fallback that
  is itself rate limited or backed off is not waited for: the alert is
  retried on the primary and reaches the fallback once its wait ends.
- **Rate limits and waits.** A `Retry-After` on a 429 or 503 is honored.
  A 429 without one backs off exponentially (5 s doubling to 5 min, with
  jitter) instead of retrying every few seconds.
- **Evidence policy.** Text a pod wrote (quoted errors, log lines)
  is shown with credentials removed; there is no switch to show them.
  Private addresses (`10.x`, `172.16-31.x`, `192.168.x`, `100.64.0.0/10`,
  `169.254.0.0/16`, `fc00::/7`, `fe80::`) are shown too, in log lines, events
  and termination messages alike: a pod or service IP is no secret and helps
  debugging. (Only the read-only `/status` report masks them.) When kwatch
  knows what an IPv4 address belongs to, it adds the owner after it, as in
  `dial tcp 10.0.3.4:5432 (db/postgres): connection refused`: the Service
  (ClusterIP), Pod (pod IP) or Node (InternalIP). Credentials are always
  redacted. Resolves and pages go ahead of routine messages in a provider's
  queue.
- **Digest wording.** The digest says how many notifications were folded,
  counted per reason (the most common reasons first, the rest as
  "+N other kinds"), so a channel never receives a bare update for an
  incident it was not told about. Providers that skip plain messages skip
  the digest (`kwatch_delivery_digest_skipped_total`).
- **Opened and resolved.** An incident that opens and resolves before its
  announcement is sent is delivered as one combined "opened and resolved"
  message instead of two.
- **Broken provider config fails startup.** A provider that is configured
  but cannot be constructed makes kwatch refuse to start (and
  `kwatch lint` fail) instead of running with alerts going nowhere.
- **Roots.** Failures of an external endpoint several workloads depend on,
  and errors shared by several workloads, are reported as their own root
  cause, with the affected workloads folded into one incident.
- **Paging keys.** Paging providers (and Alerta) use a stable
  deduplication key made of the root and the mode (`kwatch-<cluster>-`
  followed by root and mode), so the same problem maps to the same alert
  after a state store reset and is resolved rather than duplicated.

### 🩺 Health reasons

`/health` reports each component with a state and a reason from a fixed
vocabulary; raw errors stay in the logs. A reason that is not in this list is
reported as `component_failed`.

| Reason | Meaning |
|:---|---|
| `component_failed` | A component failed for a reason that has no more specific code |
| `component_stalled` | A required component stopped reporting progress |
| `component_stopped` | A component stopped unexpectedly |
| `timeout`, `canceled` | A component call hit its deadline, or was canceled |
| `cache_sync_pending`, `cache_sync_timeout`, `cache_sync_failed` | An informer cache is still syncing, did not sync in time, or failed to sync |
| `source_not_configured` | A source was not configured before it was needed |
| `permission_denied` | A required permission is missing |
| `optional_permission_denied` | An optional permission is missing; readiness is not affected. The `pod-logs` component reports it while the API refuses `pods/log`, so crash output is not shown |
| `api_unavailable` | A required API is not available |
| `api_unreachable` | The API server did not answer the startup call; reported by the `leader-election` component while a rejoin retries it |
| `optional_api_unavailable` | An optional API (for example Gateway API or the `KwatchConfig` CRD) is not installed |
| `watcher_failed` | A dynamic watcher failed |
| `persistence_restore_failed` | Saved state could not be read back, for example the delivery outbox |
| `persistence_write_failed` | Saved state could not be written; reported by the `usage-history` component (the container usage history) and the delivery outbox |
| `trail_restore_failed` | The saved send trail ("Who was told") could not be read back; reported by the `delivery-outbox` component |
| `standby_missing` | Standbys should run (two or more replicas) and none has had a full copy of the state for a minute; reported by the `standby` component. Never with one replica |
| `replica_ca_unavailable` | The replica CA Secret `kwatch-replica-ca` could not be read or written while no standby should run, so the pod runs alone without serving its state; reported by the `standby` component |
| `role_label_forbidden` | The API refused a write of the `kwatch.dev/role` label (the grant is missing, or the pod is above ordinal 9); reported by the `replica_role_label` component. Roles are not affected |
| `role_label_removed` | A `kwatch.dev/role` label the leader wrote is gone from the same pod, so something in the cluster strips it; reported by the `replica_role_label` component |
| `replica_repair_forbidden` | The API refused a repair of a stuck standby (deleting its pod or claim); reported by the `replica_repair` component |
| `storage_reset` | The state file had another schema version with no migration, failed its migration or was unreadable, and was set aside as `state.db.corrupt` and recreated |
| `storage_over_cap` | Data that is never evicted keeps the state store over its size cap |
| `provider_unavailable` | The `provider-<name>` component could not reach its provider (transient failures; the job stays queued) |
| `provider_rejected` | The `provider-<name>` component's provider refused a message permanently, for example a revoked token |
| `provider_rate_limited` | The `provider-<name>` component's provider is rate limiting kwatch |
| `heartbeat_failed` | A heartbeat ping failed or was rejected |
| `heartbeat_not_configured` | The `heartbeat` component is `off`: `heartbeatMonitor` is not set up. Information only: `/health` stays `ok` |
| `kubelet_unreachable`, `kubelet_partially_unreachable` | The `kubelet-stats` component could reach no node's kubelet, or only some of them, in the last stats round; only usage attributes are affected |
| `config_overlay_invalid` | The `KwatchConfig` overlay is invalid; kwatch runs on the mounted configuration (`config-overlay` component), or the watcher rejected an edit without restarting (`crd-watcher` component) |
| `leadership_lost`, `shutdown` | Why the state lock was lost or the process ended; the `leader-election` component reports `leadership_lost` while kwatch rejoins the election |

The vocabulary also allows `source_configuration_failed`, `discovery_failed`,
`provider_shutdown_timeout` and `rate_limited`.

The `coverage` object in `/health` lists resource kinds that are not watched,
each with one of `permission_denied`, `api_unavailable`, `cache_sync_failed`,
`cache_sync_timeout`, `cache_sync_pending`, `handler_panics`,
`disabled_by_config` (for example Secrets with `watch.secrets: false`),
`watch_budget_exceeded`, `object_cap_reached` or `unknown`. The names
`sync_timeout` and `budget_exceeded` of earlier versions are still accepted
on input and shown as `cache_sync_timeout` and `watch_budget_exceeded`. Its
`reasons` field counts kinds per reason, so the counts stay complete when the
kind list is cut at 50. `optional` counts the `permission_denied` kinds that
kwatch's checks do not need (custom resources and other kinds outside the
least-privilege role), and each such kind is marked `optional: true`; the
list keeps the needed kinds first.

## 🔐 Kubernetes permissions and graceful degradation

kwatch never needs write access to monitored workloads. The chart value
`rbac.mode` selects how the read-only ClusterRole is built:

| Mode | What it grants |
|:---|---|
| `full` (opt in with the chart value `rbac.mode: full`) | `list` and `watch` on every resource in every API group, so any built-in kind and any CRD, including ones installed later, can be watched |
| `least-privilege` (chart default, and the raw `deploy/deploy.yaml`, which has the same list; `deploy/deploy-no-secrets.yaml` is the same without Secrets) | An explicit `list`/`watch` set for the kinds kwatch understands, including the built-in PriorityClass, RuntimeClass, IngressClass and ReplicationController. Kinds outside it are reported as `permission_denied` in `/health` coverage, detectors that need them stay silent, and custom resources are not covered. After the first complete discovery kwatch logs one INFO line naming them, as optional; only a refused kind kwatch's checks need logs a warning and shows a degraded-but-available `coverage` component in `/health`, judged again whenever discovery sees the refused kinds change (a warning once per change; `running` again once they are granted). The chart notes say so at install |

In both modes:

- `get` is granted only where kwatch reads a single object: `namespaces`,
  `nodes`, `nodes/stats`, `nodes/metrics` and `pods/log`. There is no wildcard
  `get`, which would also match subresources such as `pods/exec`.
- `get` on the non-resource URLs `/readyz`, `/metrics` and `/version` lets
  kwatch read the API server's health, request counters and version (for
  version skew).
- `get` on `leases` in `kube-system` is granted by a namespaced Role, so
  kwatch can see whether the scheduler and controller-manager are alive.
- `list` and `watch` on `kwatchconfigs` (only when the CRD overlay is
  enabled) is a namespaced Role in kwatch's own namespace, rendered in
  both `least-privilege` and `full` modes (in `full` mode it repeats what
  the wildcard already allows, which is harmless).
- `get` on `pods` is granted only in kwatch's own namespace, to explain why
  the previous kwatch Pod restarted.
- The replica grants name their objects, in kwatch's own namespace: `get`
  on its own StatefulSet and `patch` on its pods `<name>-0` to `<name>-9`
  (the `kwatch.dev/role` label), `delete` on those pods and their claims
  `data-<name>-0` to `data-<name>-9` (the repairs of a stuck standby), and
  `get` and `update` on the Secret `kwatch-replica-ca`. See "What kwatch
  changes in its own namespace" in production-operations.md for what they
  do and how to turn them off.
- `get` and `update` on Leases are limited by name to kwatch's own state lock
  Lease; `create` is granted on Leases in kwatch's namespace because RBAC
  cannot limit it by name.
- `create` on `selfsubjectaccessreviews` lets kwatch audit its own
  permissions.
- `get` and `update` on the one Secret `kwatch-license-instance` in kwatch's
  own namespace (a Role named `<release>-license`), where kwatch keeps its
  license instance key. The chart renders that Role and the Secret only when
  a license key is configured (`license.key`, `license.existingSecret` or
  `license.instanceSecret: true`); the permission audit checks it when a key is
  set. It is independent of `rbac.mode` and `watch.secrets`.
- Secrets are covered by the grant but their values are hashed in the
  informer transform and never stored.

**Secrets: the trade-off.** Watching Secrets is on by default, so by
default kwatch's ServiceAccount can read every Secret in the cluster. The
chart prints a warning after install and kwatch logs one INFO line at
startup while Secrets are watched. `rbac.mode: least-privilege` alone does
not remove the access; only `watch.secrets: false` does. It lets kwatch
notice that a Pod references a missing Secret, that a changed Secret
(by value hash, never by value) may explain a restart, and that a
certificate Secret has expired. The
cost is RBAC: the default chart
grant lets the kwatch ServiceAccount `list` and `watch` Secrets in every
namespace, so anyone who can run code as that account, or who can read its
token, can read Secret values through the API. kwatch itself keeps only
hashes, but the permission exists. Helm release Secrets (type
`helm.sh/release.v1`) are large and often hold rendered values; a field
selector `type!=helm.sh/release.v1` keeps them out of the watch where the
Secret informer supports it. To opt out entirely, set `watch.secrets: false`
(see below) or export `KWATCH_WATCH_SECRETS=false`; the chart then also
removes every Secret permission.

Set `watch.secrets: false` (chart value and configuration field) to run
without any Secret permission. kwatch then starts no Secret watch, lists
`secrets` as `disabled_by_config` in the `/health` coverage without degrading
health, and checks that need Secrets (missing Secret references, certificate
expiry) report that they cannot verify. Because RBAC cannot remove one
resource from a wildcard, the chart uses the explicit least-privilege list in
that case, even in `full` mode: `rbac.mode=full` together with
`watch.secrets: false` is least-privilege, and the chart notes say so.

Optional sources are reported as `optional_api_unavailable` or
`optional_permission_denied` when an API is not served or a permission is
missing; kwatch continues with the remaining
sources. Metrics API evidence, Prometheus, a service mesh, and a
cloud-provider API are not required for core Kubernetes object monitoring.
See [Production operations](production-operations.md#rbac-mode-and-watch-coverage)
for the full list.

The interactive `kwatch.sh` manager downloads the matching
`deploy/feature-catalog.tsv` from the installed release and caches it in a
separate ConfigMap. Run `kwatch.sh features` (or choose **Show capabilities**)
to see the available IDs, dependencies, and plain-language descriptions;
the catalog is informational and does not change runtime behavior.

Guided notification setup uses `deploy/provider-catalog.tsv`. It covers every
supported provider and documented provider field, and marks every credential
field as Secret-backed. It can also describe provider-specific choice groups,
conditional fields, and at-least-one or exactly-one destination groups (for example, one
authentication method requiring a channel). The installer interprets those
relationships generically, so adding a new provider does not require
provider-specific shell logic. Provider credentials never appear in the
general configuration catalog.

Missing optional endpoints and permissions are visible on `/health` as
degraded components or in its `coverage` object, without becoming fabricated
incidents.

## 🖥️ Dashboard and investigation

The read-only dashboard is off by default. It runs on its own
listener, never on the health port. Everything about reaching it from outside
(Ingress, sign-in, links in alerts) is in [providers](./providers.md) and
[production operations](./production-operations.md).

| Option | Default | What it does |
|:---|:---|:---|
| `dashboard.enabled` | `false` | Serves the dashboard |
| `dashboard.port` | `8061` | The dashboard port |
| `dashboard.trustedProxies` | `[]` | CIDRs or addresses of the proxies that end TLS in front of kwatch. `X-Forwarded-For` and `X-Forwarded-Proto` count only from them; any entry (or own TLS) makes the dashboard https only |
| `dashboard.tlsCertFile`, `dashboard.tlsKeyFile` | empty | Make kwatch serve TLS on the dashboard port itself. Set both or neither |
| `dashboard.sessionLifetime` | `12h` | How long a sign-in lasts, from sign-in, as a duration between `15m` and `168h` (7 days). A value outside that range, or not a duration, is a configuration error |
| `dashboard.signInHelp` | empty | Plain text the sign-in page shows above the link "How to get the password", for example where your team keeps the password. It is shown as text (escaped, never HTML); line breaks are kept. At most 500 characters, no control characters |
| `dashboard.auth.allow.emails`, `.domains`, `.groups` | empty | Who may sign in with `oidc` or `proxy`: email addresses, email domains, provider groups. Any match lets a person in; with oidc or proxy enabled and no entry kwatch does not start |
| `dashboard.auth.sessionLifetime` | empty | Ends a single sign-on session sooner than `dashboard.sessionLifetime`, as a duration between `15m` and `168h`. A person disabled at the provider keeps their session until it ends, so a short value bounds that. The password's sessions are not affected |
| `dashboard.auth.password.enabled` | `true` | The shared password sign-in. `false` is allowed only with `oidc` or `proxy` enabled; the API token is not affected |
| `dashboard.auth.oidc.*` | off | OpenID Connect sign-in with Authorization Code and PKCE: `enabled`, `name` (the button), `issuer`, `clientID`, `clientSecret` (a `${file:/path}` reference), `redirectURL` (ends in `/auth/oidc/callback`), `scopes`, `emailClaim`, `nameClaim`, `groupsClaim`, `hostedDomain` (Google: the token's `hd` claim must be this Workspace domain). An `email_verified` of `false` (also the text `"false"`) is refused. Pro |
| `dashboard.auth.proxy.*` | off | Take the user from a trusted authenticating proxy (needs `dashboard.trustedProxies`): `enabled`, `mode` (`assertion` or `header`), `header`, `jwksURL` or `keyURL`, `issuer`, `audience`, `signer`, claim names, `nameHeader`, `groupsHeader`, `secretHeader` and `secret` (a shared secret the proxy sends; `${file:/path}`). Header mode needs every `dashboard.trustedProxies` entry to be a single address (`/32`, `/128`); a header with more than one value is refused; with `keyURL` (AWS ALB) `audience` (the client ID) is required. Pro |
| `investigation.logs` | `true` | Reads container logs as evidence (redacted, bounded). `false` reads no log at all, and the dashboard shows the log section as turned off |
| `investigation.sampleLogs` | `true` | Samples a bounded slice of the log (the last 2 minutes, one pod per workload, 6 reads per 30 seconds and one more for every 8 workloads past 48, up to 40) of Running and Ready pods and reports a burst of errors new against the workload's own earlier windows (`LogErrorBurst`: at least 20 error lines in the window, at least 5 times the earlier rate per window with that rate counted as at least 8, so a quiet service needs 40 lines, and at least 10 minutes of earlier windows). A window judged a burst is left out of the baseline of the windows after it, so an error storm that goes on stays a burst instead of raising its own bar; once the quiet windows of the last hour cover less than 10 minutes, the storm's rate is the workload's new normal and every window counts again. In a large cluster, where a workload's turn comes round less often, its last 5 quiet windows are kept however old. The windows of a workload with a burst or a failing call are kept in the state file, so after a restart a storm that goes on stays a burst and a failing call keeps its start. Only error-level lines count: a line that states a level (`level=`, JSON `level`/`severity`, klog `I`/`W`/`E`/`F`, or `INFO`/`DEBUG`/`ERROR` tokens) must be error, fatal, panic or critical, and a line with no level counts when it looks like an error, ignoring empty fields such as `error=null`. You can mute just this finding with `reasons: ["!LogErrorBurst"]` or a silence instead of turning sampling off. The same samples report, as a low finding listed in the daily summary (`LogServiceMissing`), a workload whose log keeps failing to resolve a name shaped like a Service of the cluster (`name`, `name.namespace`, `name.namespace.svc…`) when no such Service exists in a namespace that does: the name must show in at least 3 sampled windows spread over at least 20 minutes, it clears when the Service appears or the lookups stop for 30 minutes, and a similar existing Service name is given as a hint. The samples also report, as `LogCallsFailing`, a workload whose log starts reporting calls that time out or are refused (`dial tcp … i/o timeout`, `connection refused`) while every pod stays Ready: the newest window and the one before it must show the same call (the same line or address), over at least 2 minutes, after at least 3 windows that did not, so a service that always logs such errors stays quiet. When a NetworkPolicy blocks that call, or was created lately and selects the workload's pods, the policy is named as the cause. It never pages and reads no more logs. Reads nothing when `investigation.logs` is `false`. A refused log read pauses it quietly for 5 minutes |
| `redact.entropy` | `true` | Redacts tokens that look random, such as keys in formats no pattern knows, always. The names of the objects an issue is about (a generated name such as `csi-` and a hash can look random) stay readable in kwatch's own titles, causes, steps and account of it, never in log lines or evidence. `KWATCH_REDACT_ENTROPY=false` turns it off |
| `redact.allow` | `[]` | Patterns (matched against a whole token) whose tokens the entropy rule keeps; they never override a key or format rule |
| `redact.extraPatterns` | `[]` | Your own patterns as `name` and `pattern` pairs (at most 20, 200 characters each); every match is redacted and group 1 stays visible. A bad pattern stops startup |

Single sign-on is described in [dashboard](./dashboard.md#single-sign-on).

The bearer token and the sign-in password are not in the file. The chart
ships the Secret `<release>-dashboard` empty and kwatch fills both values
the first time it starts (`KWATCH_DASHBOARD_SECRET` names it); with your own
Secret they come from `KWATCH_DASHBOARD_TOKEN` and
`KWATCH_DASHBOARD_PASSWORD`. With neither, kwatch logs a warning and
refuses every dashboard request with 401.

Release reports need no setting either. The dashboard's Releases page
lists every rollout of a Deployment, StatefulSet or DaemonSet with its
verdict; a healthy release sends no message and is not added to the
digest, and one that goes wrong is reported by the issue it causes. They
need no extra permission and follow the namespace scope. See
the dashboard's Releases page.

### Metrics and log backends

With `investigation` on, kwatch can read the history your cluster already
keeps, read-only, when it builds an incident's evidence. Two APIs are
supported: the Prometheus HTTP API (Prometheus, Thanos, Mimir, Cortex,
VictoriaMetrics) and the Loki API. They add these sections to the report,
each only when the backend returned something:

- **Memory, from metrics.** For a container killed or evicted for memory:
  the working set over the hour before the incident opened (start, peak and
  when, the last value, and whether it rose steadily, jumped or stayed
  flat). It reads `container_memory_working_set_bytes`.
- **CPU throttling, from metrics.** For a crash or a failing probe: the
  share of CPU periods that were throttled over the last 30 minutes, shown
  only when it reached 5%. It reads `container_cpu_cfs_throttled_periods_total`
  and `container_cpu_cfs_periods_total`.
- **Volume use, from metrics.** For a volume-full incident: used against
  capacity over 6 hours, from `kubelet_volume_stats_used_bytes` and
  `kubelet_volume_stats_capacity_bytes`.
- **Dependency load, from metrics.** For an incident whose pods call a
  Service of the cluster: the workload behind that Service, measured in the
  incident window against the two hours before it. Per signal, the first
  query that returns data decides: the 5xx share and the p95 duration of
  `http_requests_total`, `http_server_requests_seconds_count` and the
  matching duration histograms; CPU throttling; memory against its limit;
  connections against their maximum (gauges named like `*_connected_clients`
  or `*_max_connections`, then `process_open_fds` against
  `process_max_fds`); and restarts. A signal that is high in the window and
  was not before it is recorded as evidence about that workload. It adds
  a cause for callers that fail on a Service whose pods are all ready, and
  raises a cause that already blames the workload, never to high on its own;
  a measured error rate or duration that stayed normal lowers a cause that
  blames it. A signal that was already high before the incident, or a
  backend with no such metric, changes nothing: no backend never lowers a
  confidence. At most 2 workloads and 16 queries per investigation.
- **Queue backlog, from metrics.** For a workload whose configuration or
  KEDA trigger names a queue, topic or consumer group: the messages waiting,
  those not acknowledged and the number of consumers. It reads
  kafka_exporter, Burrow and the RabbitMQ Prometheus plugin.
- **Logs, from the log backend.** The lines of an incident's pods in the
  10 minutes before it opened and the 2 after, for pods kwatch can no
  longer read: the pod is gone and no lines were kept of its failed runs,
  or live log reads are not available. When the incident names a workload
  as its root, the failure lines of one of its pods too. The lines are
  redacted and capped like a container log, and nothing is read when
  `investigation.logs` is `false`.

| Option | Default | What it does |
|:---|:---|:---|
| `observability.disabled` | `false` | Turns off detection and every read of both backends |
| `observability.metrics.url` | empty | Base URL of the metrics API, for example `http://prometheus.monitoring.svc:9090`. Empty looks for one in the cluster |
| `observability.metrics.pathPrefix` | empty | Path before the API; Mimir and Cortex use `/prometheus` |
| `observability.metrics.tenant` | empty | Sent as `X-Scope-OrgID` |
| `observability.metrics.tokenFile` | empty | Path of a mounted file with a bearer token, read on every request |
| `observability.logs.url`, `.pathPrefix`, `.tenant`, `.tokenFile` | empty | The same four, for Loki |
| `observability.logs.labels.namespace`, `.pod`, `.container` | empty | The stream labels of a pod's logs when kwatch cannot tell them from `/loki/api/v1/labels`. Set namespace and pod together |

With no URL, kwatch looks at the Services of the namespaces it watches for
the usual names (`prometheus-operated`, `*-prometheus`, `thanos-query`,
`vmsingle-*`, `vmselect-*`, Mimir's gateway and query-frontend, `loki-gateway`,
`loki`) and uses one only after a cheap read answers
(`/api/v1/status/buildinfo`, `/loki/api/v1/labels`) without credentials. It
never guesses a token or a tenant: a backend that answers 401 or 403 is
listed under `coverage.tools` as `needs_config`, and kwatch reads nothing
from it until `tokenFile` or `tenant` is set. Without namespace access to
the backend's Service, set the URL.

Every read is a GET with a 2 second timeout, a 1 MiB response limit, at
most 20 series, 400 points and 200 lines, and never follows a redirect.
At most four reads run at once across all incidents. kwatch needs network
access to the backend: with the chart's NetworkPolicy, allow the port with
`networkPolicy.extraEgress`.

## 🌱 Environment variables

kwatch reads these variables. The chart and `deploy/deploy.yaml` set the ones
they need; set the others yourself when you run the binary another way.
Booleans accept `true`/`false`, `1`/`0`, `on`/`off` and `yes`/`no` in any
letter case; an empty value counts as unset, and any other text fails startup
(except `SKIP_UPGRADE_CHECK`, where it is logged and ignored). The
`KWATCH_REPLICA_*` switches take the same words, and their durations are
Go durations such as `10m`; for these, any other value is logged and the
default kept.

| Variable | What it does |
|:---|---|
| `CONFIG_FILE` | Path of the mounted `config.yaml`. Unset runs on the built-in defaults; set to a missing file stops startup |
| `KWATCH_WATCH_SECRETS` | `false` stops the Secret watch (see Kubernetes permissions); `true` leaves the file's setting alone |
| `KWATCH_WATCH_CONFIGMAPS` | `false` stops the ConfigMap watch (see `watch.configmaps`); `true` leaves the file's setting alone. It can only turn watching off; the chart sets it from `watch.configmaps` |
| `KWATCH_LOG_FORMAT` | `json` (any letter case) writes logs as one JSON object per line (see Production operations, "Log streams and format"); overrides `app.logFormatter` when not empty. Unset, `text` or any other value is not an error and keeps klog's text lines |
| `KWATCH_CRD_ENABLED` | Overrides `crd.enabled` in both directions; the chart sets it from `config.crd.enabled` |
| `KWATCH_TELEMETRY` | No longer used: kwatch sends no usage stats. Accepted and ignored |
| `KWATCH_CLUSTER_CHECKINS` | Deprecated and ignored (cluster check-ins were removed); logs a notice when set |
| `KWATCH_DASHBOARD_ENABLED` | Overrides `dashboard.enabled` in both directions; the chart always sets it |
| `KWATCH_DASHBOARD_TRUSTED_PROXIES` | Comma-separated list that overrides `dashboard.trustedProxies` in both directions; the chart always sets it |
| `KWATCH_DASHBOARD_PORT` | Overrides `dashboard.port`; a value that is not a port is warned about and the file's setting stays |
| `KWATCH_DASHBOARD_TLS_CERT`, `KWATCH_DASHBOARD_TLS_KEY` | Override `dashboard.tlsCertFile` and `dashboard.tlsKeyFile` |
| `KWATCH_DASHBOARD_SESSION_LIFETIME`, `KWATCH_DASHBOARD_SIGNIN_HELP` | Override `dashboard.sessionLifetime` and `dashboard.signInHelp` when set; the chart sets them from `dashboard.sessionLifetime` and `dashboard.signInHelp` |
| `KWATCH_DASHBOARD_OIDC_CLIENT_SECRET`, `KWATCH_DASHBOARD_PROXY_SECRET` | Override `dashboard.auth.oidc.clientSecret` and `dashboard.auth.proxy.secret` when set |
| `KWATCH_DASHBOARD_TOKEN` | The dashboard bearer token (API requests); the chart fills it from a Secret |
| `KWATCH_DASHBOARD_PASSWORD` | The dashboard sign-in password; the chart fills it from a Secret |
| `KWATCH_DEPLOYMENT_NAME` | The name of kwatch's own StatefulSet (default `kwatch`); the dashboard Service is `<name>-dashboard`, which is how kwatch finds the Ingress or HTTPRoute that exposes it. The chart sets it |
| `KWATCH_LICENSE_KEY` | The kwatch license key. Wins over `license.key`; the chart fills it from a Secret |
| `SKIP_UPGRADE_CHECK` | A true value turns the update check off, like `upgrader.disableUpdateCheck` |
| `KWATCH_DATA_DIR` | Directory of the state file (default `/var/lib/kwatch`) |
| `KWATCH_VOLUME_LIMIT` | Size limit of the data volume as a Kubernetes quantity such as `2Gi`; the chart sets it for `emptyDir`. An unreadable value fails startup |
| `KWATCH_MEMORY_LIMIT` | Container memory limit in bytes (the chart sets it from the limit); kwatch sets the Go soft limit to 90% of it. Not a positive number fails startup. An explicit `GOMEMLIMIT` wins |
| `KWATCH_INSTALLATION_ID` | Names this installation; the state lock Lease is `<id>-leader` |
| `KWATCH_LEADER_ELECTION_NAME` | Exact name of the state lock Lease. With `POD_NAME` set, this or `KWATCH_INSTALLATION_ID` is required, so two installations never share a Lease |
| `POD_NAME` | The Pod's name, used as the state lock identity (falls back to the host name) and to explain the previous Pod's restart |
| `POD_NAMESPACE` | The namespace kwatch runs in: its Lease, `KwatchConfig` and own-namespace reads (falls back to `kwatch`) |
| `POD_UID`, `NODE_NAME` | Recorded in the runtime session, to tell a drained or lost node, an eviction or a rollout from a plain restart or a crash (see "Restart reasons" in production-operations.md) |
| `POD_IP` | The pod's address (`status.podIP`). Set, it puts the pod in replica mode: it serves its state as the leader or copies it as a standby. The chart and the manifests always set it |
| `KWATCH_POD_INDEX` | The pod's ordinal in its StatefulSet, from the `apps.kubernetes.io/pod-index` label (Kubernetes 1.28 and newer). Empty before that: kwatch reads the ordinal from the pod name |
| `KWATCH_POD_REVISION` | The pod's `controller-revision-hash` label. During a rolling update a standby still on an older revision leaves a free Lease for 15 seconds to one on the newest |
| `KWATCH_REPLICA_PORT` | Port the pods copy the state over, with mutual TLS (default `8063`) |
| `KWATCH_STOP_WAIT_SECONDS` | How long a stopping leader may stay until a standby has its state, in seconds (the chart sets it from `replica.handoverSeconds`, 90; unset is 0). The grace period must hold it on top of the normal stop |
| `KWATCH_REPLICA_ROLE_LABEL` | `false` stops the `kwatch.dev/role` label on kwatch's pods (default `true`) |
| `KWATCH_REPLICA_DISK_REPLACE`, `KWATCH_REPLICA_DISK_REPLACE_AFTER` | Whether the leader replaces the claim of a standby stuck on a volume it cannot attach (default `true`), and after how long (default `10m`, at least `1m`) |
| `KWATCH_REPLICA_FORCE_DELETE`, `KWATCH_REPLICA_FORCE_DELETE_AFTER` | Whether the leader force-deletes a standby stuck terminating on a node that is not ready (default `false`), and after how long (default `5m`, at least `1m`) |
| `KWATCH_STANDBYS`, `KWATCH_STANDBY` | Settings of the v2.0 manifests, still read. `KWATCH_STANDBYS` is the standby count kwatch uses when it cannot read its StatefulSet. `KWATCH_STANDBY` marks a v2.0 pod: `false` the first pod, `true` a standby. A pod with `KWATCH_STANDBY` set runs no role label and no repairs |

## 🔑 License

kwatch watches a cluster only with a valid license. Without a key the pod
runs, is not ready and says why on `/health`. With a key, the leader replica
activates it against `https://api.kwatch.dev` (HTTPS egress, through
`app.proxyURL` and `app.caBundlePath` like other outbound calls) before it
builds its components, then renews it daily. The lease is cached in the state
file and in the Secret `kwatch-license-instance`, so a restart, a lost volume
or a short outage does not stop kwatch. The signed lease says
until when kwatch may watch without the server: while kwatch is free, about 60
to 90 days after the last contact. An expired lease gets 4 days of grace.
The local clock is tracked and persisted, so setting it back never extends a
lease, and a key extended on the server keeps working past its own expiry.

| Parameter | What it does |
|:---|---|
| `license.key` | The license key. Use `${KWATCH_LICENSE_KEY}`; the `KWATCH_LICENSE_KEY` variable wins over the file. The key is never logged, only the masked license ID. Spaces and line breaks inside the key are removed when the configuration loads, so a pasted or wrapped key still works. A key written as text in the file (not through `${...}` or the variable) is warned about at startup: a ConfigMap is readable by anyone who can read ConfigMaps. A `KwatchConfig` cannot set it |

**What stops monitoring.** Only two things: a lease and its grace that ended
without a renewal, or a signed refusal from the license server (released,
revoked, in use on another cluster, replaced key, ended, unknown license, or a
cluster registered to another account). kwatch checks the signature of a
refusal against the signing keys compiled into the binary. A server that is
down, slow or answers without a valid signature changes nothing.

After a refusal a running kwatch keeps watching for 7 more days and says so in
your alert channels on day 0, day 3 and day 6; the date survives restarts. A
lease that cannot be renewed is announced 7 and 3 days before kwatch would
stop. When the license is renewed, kwatch starts watching again by itself.

`/health` shows a `license` component with one of these reasons:

| Reason | Meaning |
|:---|---|
| `license_no_key` | No license key; kwatch does not watch |
| `license_invalid` | The key cannot be read or its signature is wrong; kwatch does not watch |
| `license_pending` | No answer from the license server yet; kwatch does not watch until it has a first lease |
| `license_refused` | The server refused the license; kwatch does not watch |
| `license_ending` | The server refused the license; kwatch keeps watching until its 7 days end |
| `license_expired` | The lease and its grace ended without a renewal; kwatch does not watch |
| `license_not_renewed` | The lease could not be renewed lately; kwatch keeps watching |

While kwatch does not watch, `/readyz` and `/availabilityz` answer 503, so the
pod is not ready and `kubectl rollout status` waits.

If the system clock stepped forward and was corrected, the license server's
signed time in a newer lease pulls the local clock guard back. A signing key
is named by a key id (`kid`); a rotation ships the new key id in a new release
while keys signed under the old one keep verifying, so there is nothing to
configure.

kwatch keeps its instance key in the Secret `kwatch-license-instance` in its
own namespace (the chart's RBAC names that one Secret). `/status` shows a
License section, and the installer's **License** menu shows the state.
Removing the key there (and uninstalling) releases the cluster, so the license
can move to another one; the running leader notices through the
`deactivated-at` field of that Secret and stops watching.


### Removed: cluster check-ins

kwatch no longer sends cluster check-ins. `clusterCheckins` and
`KWATCH_CLUSTER_CHECKINS` are still accepted, ignored, and logged once as
deprecated; remove them. kwatch talks to `api.kwatch.dev` only for the daily
license renewal. To learn when kwatch itself stops, use the dead man's
switch: `heartbeatMonitor.url` pings your own monitoring on a schedule.

## 🔄 Upgrader

At startup kwatch quietly asks "is there a newer version?" and mentions it. Turn it off if
you manage updates yourself (e.g. you pin images).

| Parameter | What it does |
|:---|---|
| `upgrader.disableUpdateCheck` | 🔕 Don't check for new kwatch versions |
| `upgrader.notifyProviders` | 📬 Names of configured alert providers (keys under `alert`) that receive the update notice, for example `[email]`. Empty (the default) sends it to every provider. A name that is not a configured provider is a validation error |

### Removed: usage stats

kwatch no longer sends anonymous usage stats. `telemetry.enabled` and
`KWATCH_TELEMETRY` are still accepted, ignored, and logged once.

---

## 📊 Monitors

kwatch always watches every supported resource; there are no per-resource monitor
switches. Two optional checks have their own settings: active probes and the
heartbeat.

### 🌐 Active Probes


Besides your own probes, kwatch reads the API server's `/metrics` and the
cluster DNS pods' metrics port (9153). Both are optional: without access to
them only those findings are dropped.

Active probes are opt-in and target only endpoints explicitly listed by the
operator by default. Set `autoServices: true` to probe ClusterIP Services
from inside the kwatch Pod: one TCP connection per Service, to its first
advertised port. HTTP is not used, and at most 200 Services are probed per
round, so a large cluster cannot turn probing into a scan. A target must fail
`failureThreshold` consecutive checks before alerting; it resolves on the
first successful check.

Set `autoDependencies: true` to probe the dependencies outside the cluster
that pods are configured to call: kwatch reads host and port from environment
values that look like a URL or a `host:port` (user names, passwords and paths
never leave the value) and opens a TCP connection from its own Pod. A
dependency that refuses connections is then named as the cause of the pods
that call it, with the probe as proof.

Two more settings read what the same connection shows, always from kwatch's
own Pod, whose network path and trust store may differ from the app's:

- `dependencyTLS: true` starts a TLS handshake over the connection, only on
  ports that speak TLS from the first byte (443, 465, 636, 853, 993, 995,
  5671, 6380 and 8443). kwatch sends the ClientHello and reads the answer; it
  sends no application bytes and no credentials, and closes at once. An
  expired certificate or one for another host name fails the probe and is
  named as the cause. A certificate from an authority kwatch does not know is
  only blamed when the callers' own errors say the same, worded "from
  kwatch".
- `dependencySlowMs` (default 1000, 0 turns it off) is the connect time past
  which a dependency counts as slow. A slow dependency is blamed only when
  the failing pods of at least two workloads time out calling it, worded
  "from kwatch's pod". A dependency whose probe connects normally is not
  blamed: the failure is then more likely in the app itself.

A dependency whose address is private (a database in the same network) is
never dialled, for either check.

Explicit `http`, `tcp`, and `dns` targets are the recommended low-noise mode.
`autoServices` is opt-in. It reads Services from kwatch's in-memory
inventory, so it adds no API requests.

| Parameter | What it does |
|:---|---|
| `activeProbeMonitor.enabled` | ✅ Run configured application probes (default: false) |
| `activeProbeMonitor.intervalSeconds` | ⏱️ Seconds between probe rounds (default: 30) |
| `activeProbeMonitor.timeoutSeconds` | ⏱️ Timeout for each probe (default: 5) |
| `activeProbeMonitor.failureThreshold` | 🔁 Consecutive failures before alerting (default: 3) |
| `activeProbeMonitor.autoServices` | 🔗 Probe each ClusterIP Service's first TCP port automatically, at most 200 per round (default: false) |
| `activeProbeMonitor.excludeNamespaces` | 🚫 Namespaces `autoServices` and `autoDependencies` skip entirely |
| `activeProbeMonitor.autoDependencies` | 🔌 Probe the endpoints outside the cluster that pod environments name, over TCP (default: false) |
| `activeProbeMonitor.dependencyTLS` | 🔐 Also handshake TLS, with no application bytes, with the dependencies on a TLS port (default: false) |
| `activeProbeMonitor.dependencySlowMs` | 🐢 Connect time in milliseconds past which a dependency counts as slow; 0 turns it off (default: 1000) |
| `activeProbeMonitor.http` | 🌐 Explicit HTTP targets with optional status and latency limits |
| `activeProbeMonitor.tcp` | 🔌 Explicit TCP targets |
| `activeProbeMonitor.dns` | 🔎 Explicit DNS targets |

> ⚠️ **`autoServices` and NetworkPolicy.** Auto-probing opens a real TCP
> connection to every Service port in scope, from kwatch's own pod. In a
> namespace with default-deny ingress that does not admit kwatch, every
> Service there is reported as `ActiveProbeFailure` while being perfectly
> healthy. Two escape hatches: list the namespace in
> `activeProbeMonitor.excludeNamespaces`, or annotate the individual Service
> with `kwatch.dev/skip-probe: "true"`. Explicitly configured `http`, `tcp` and
> `dns` targets are never filtered by either — you asked for those by name.

> ⚠️ **Outbound NetworkPolicy.** The chart's default egress policy opens
> every port to pods in the cluster, so in-cluster receivers and probe targets
> work as is, and it opens the port in `app.proxyURL` (not of a `${file:}`
> reference: set `networkPolicy.proxyPort` for that). Probes, `autoServices`,
> `autoDependencies` and providers on an address outside the cluster and a port other than 443 make
> kwatch dial addresses the default policy does not open. With
> `networkPolicy.enabled=true` they fail until you open them
> (`networkPolicy.extraEgressPorts`, `networkPolicy.egress`, or
> `networkPolicy.allowProbeEgressAll`); see the chart README. The default
> policy does open the cluster DNS metrics port (9153) in `kube-system`.

```yaml
activeProbeMonitor:
  enabled: true
  intervalSeconds: 30
  timeoutSeconds: 5
  failureThreshold: 3
  autoServices: false
  http:
    - name: public-api
      url: https://api.example.com/ready
      expectedStatus: 200
      latencyWarningMs: 500
      latencyCriticalMs: 2000
  tcp:
    - name: postgres
      address: postgres.database.svc:5432
  dns:
    - name: cluster-dns
      host: kubernetes.default.svc
```

### 💓 Heartbeat Monitor (dead man's switch)

| Parameter | What it does |
|:---|---|
| `heartbeatMonitor.enabled` | Send pings to a health-check URL (default: false) |
| `heartbeatMonitor.interval` | ⏱️ Seconds between pings (default: 300; `0` means the default, otherwise at least 30) |
| `heartbeatMonitor.url` | 🔗 Secret-backed `${file:/absolute/path}` heartbeat URL |

If kwatch stops or crashes, the external monitor stops getting pings and pages you. 🔔
`/health` (and the dashboard's kwatch page) always shows the `heartbeat`
component and a `heartbeat` object: `state` is `not_configured`,
`pro_only`, `waiting` (no ping sent yet), `ok` (with `lastPing`) or
`failing` (with `lastFailure`, `failure` `unreachable` or `rejected`, and
`httpStatus`). It never shows the URL.
A failed ping is retried after 10 seconds, doubling up to 60 seconds, instead of
after a whole interval.

### 🎯 Severity


Every incident carries a severity, shown as the color of its headline, and you control it.
Severity decides how loudly it is delivered. The values `severityByReason` and
`severityByOwnerKind` accept are `critical`, `high`, `medium`, `warning` and
`normal`, compared case-insensitively; any other value fails startup.

| Severity | Delivery | Headline |
|:--|:--|:--|
| `critical` | Pages | 🔴 |
| `high` | Notifies | 🟠 |
| `medium` / `warning` | Notifies | 🟠 |
| `normal` | Goes to the digest: one 🟡 message every 30 minutes lists the low-priority problems that opened or resolved | 🟡 |

Without an override, kwatch derives the tier itself: an incident with a critical finding
pages only when users feel it, that is when it also matches a page rule: a Service
that users reach (Ingress, Gateway route, LoadBalancer or NodePort) lost its backends,
the last replica of a user-facing workload is down, or a cluster-critical component
(a lost node, the API server, cluster DNS) is down; otherwise it notifies.
An incident made only of informational or digest-only findings goes to the
digest: it is not announced on its own, one digest message every 30 minutes
lists what opened and what resolved, and it is announced at once if it gets
worse. Paging tools and issue trackers never receive digests.

Objects a removed or scaled-to-zero operator left behind (webhooks that
call its gone Service, its expired certificates, objects stuck on its
finalizers) are one low issue rooted at that operator, "Leftovers of a
removed or stopped controller (N objects)", not one issue per object; a
leftover that blocks requests keeps its own issue and tier. Sharing a
namespace is not enough to join: an object joins when it is named after
the operator or its Service, carries the same
`app.kubernetes.io/instance`, `app.kubernetes.io/part-of` or Helm release
(`meta.helm.sh/release-name`), or is the Secret cert-manager injects the
webhook's CA from. Two operators in one namespace are two issues. An
object stuck on the same finalizer as one already in an issue joins that
issue at once. Problems that were already old when kwatch first saw
them follow `oldProblemDays`.

Every message starts with exactly one status emoji and no other: 🔴 page,
🟠 notify, 🟡 low, ✅ resolved, ⚪ stopped watching while still not
healthy (the alert closes, nothing was fixed). Red is reserved for
incidents that page.

Set `app.environment: non-production` on a staging or development cluster
and nothing in it pages: an incident that would page is delivered as Needs
attention, and its alert level says "Not paged: non-production cluster".

While the cluster visibly scales (at least 3 nodes, or a fifth of its
nodes if that is more, added or removed within 10 minutes, such as a
nightly shutdown or a morning wake), an incident made only of what
scaling causes by itself (pods waiting for a node or starting on a new one,
pods evicted or lost with a removed node, a node being removed, a node just
added for its first 5 minutes, and the workloads short of ready pods
meanwhile) waits until no node was added or removed for 5 minutes and 5
more have passed, before its first message. The wait is at most 30 minutes
from when the failure began, and at most 15 when users lose traffic or a
user-facing workload has no ready replica. If it still fails then, it is
told and pages when it calls for a page; if it cleared, it closes without a
message. Only failures tied to the scaling wait: behind each there must be
a pod that has no node yet, is on a node that was removed, is being removed
or was just added, or was created since the scaling began. Crash loops, OOM
kills, failed image pulls, failures that began more than 10 minutes before
the scaling and failures a change caused are never held. The issue says
"Paging held: cluster is scaling" meanwhile. The wait survives a restart of
kwatch.

| Parameter | What it does |
|:---|---|
| `severityByOwnerKind` | Set severity per resource type, e.g. `StatefulSet: "high"` |
| `severityByReason` | Set severity per reason, checked first, before owner kind, e.g. `OOMKilled: "high"` |

Keys match case-insensitively (`DaemonSet`, `daemonset` and `DAEMONSET` are the same
key). Defaults come from the built-in rules for each reason. An override replaces the
built-in tier of an incident; when several of an incident's findings match, the loudest
tier wins.

### 🔇 Silences — stop the noise

In plain words: if a rule matches a finding, that finding is ignored. Build rules from anything on the finding: namespace, reason, pod
name pattern, container name, container message, Event message, or node.

```yaml
silences:
  - namespaces: ["kube-system", "monitoring"]
  - reasons: ["BackOff"]
  - podNamePatterns: ["my-fancy-pod-.*"]
```

Each rule can also filter by `containerNames`, `containerMessages`,
`eventMessages`, `nodeReasons`, and `nodeMessages` (message substrings). A
rule matches a finding only when every field it sets matches. An incident is
delivered while at least one finding it explains is in scope and not silenced,
so silencing a symptom never hides a root cause that affects other workloads.
Message matchers search the finding summary and its evidence, which includes
the Event message for Event-backed findings. The deprecated top-level `ignore*`
fields map onto these rules. A rule must set at least one field: an empty rule
(`- {}`) would silence everything, so kwatch rejects it at startup.

For example, suppress a noisy transient cache-sync error while keeping other
`CreateContainerConfigError` incidents visible:

```yaml
silences:
  - eventMessages:
      - "failed to sync configmap cache"
```

The match is a case-sensitive substring of an attached Event message. It
silences the finding backed by that Event.

### 📝 Custom message templates


In plain words: if the default alert text isn't yours, write your own. `templates` maps a
reason to a Go `text/template` used by plain-text providers. The template receives
`.Message` and `.Text`; rich providers ignore it.

```yaml
templates:
  CrashLoopBackOff: "{{ .Text }} (see the runbook)"
```

A provider can override the global `templates` for itself with
`alert.<provider>.templates`, a map of the same shape. A template that does
not parse is a configuration error: startup and `kwatch lint` both report it.

### 📚 Runbooks


`runbooks` maps a reason to a URL that is added to the next steps of every incident with that reason.
Each value must be an absolute `http` or `https` URL; startup and `kwatch lint` reject anything else.

```yaml
runbooks:
  OOMKilled: https://wiki.example.com/runbooks/oom
```

### 🔗 Links to where a change came from

When kwatch blames or lists a change, it
links it to its source using only what the objects already carry:

- **GitOps application**: the app kwatch finds on the object (Argo CD's
  `argocd.argoproj.io/instance` label or tracking id, Flux's
  `kustomize.toolkit.fluxcd.io/name` or `helm.toolkit.fluxcd.io/name` label,
  Helm's `meta.helm.sh/release-name` annotation). It is named always and
  linked only when `app.gitOpsLinks` gives that tool's web address.
- **Commit**: the `org.opencontainers.image.source` (an `https` repository
  address without credentials) and `org.opencontainers.image.revision` (a
  commit SHA or a tag) annotations, on the workload or its pod template,
  as CI or GitOps pipelines often set them. A commit is linked only on
  github.com, gitlab.com and bitbucket.org, whose page addresses are known;
  on any other host the repository is linked and the revision is shown as
  text. A value that is not valid is ignored. `deployment.kubernetes.io/revision`
  and `app.kubernetes.io/version` are not commits and are never read as one.
  An SSH repository address (`git@host:org/repo.git` or
  `ssh://git@host/org/repo`) is read as the `https` address of the same host
  and path.
- **Deployed commit**: when the object carries no commit and an Argo CD
  Application deployed it, the revision and repository from the
  Application's `status.history` entry whose deploy was running when the
  change was made. kwatch needs read access to `applications.argoproj.io`.
- **Image** (dashboard only): linked to its page on Docker Hub or Quay; any
  other registry is shown as text.

`app.gitOpsLinks` maps a tool (`argocd`, `flux` or `helm`) to the web address
of one application, with `{app}` where the application's name goes. Each value
must be an absolute `http` or `https` address containing `{app}`; startup and
`kwatch lint` reject anything else. Without it, the application is named
without a link.

```yaml
app:
  gitOpsLinks:
    argocd: https://argocd.example.com/applications/{app}
    flux: https://gitops.example.com/kustomizations/{app}
```

A message shows the links on one line of its own, after the text
("Source: Argo CD app shop · commit 1a2b3c4"); providers without links write
each as "label: address", and the short note never carries one.

### 🔐 Secret-backed credentials are required

The base config is often a ConfigMap. ConfigMaps are readable by anyone with `get` access to
the namespace and are not encrypted at rest by default, so a provider credential written there
is a credential anyone in the namespace can take.

Put `config.yaml` and each credential in the same Kubernetes Secret. For
example, `config.yaml` contains only the reference:

```yaml
alert:
  slack:
    webhook: "${file:/config/slack-webhook}"
```

Create the Secret without putting the credential on a command line or in a
manifest:

```bash
kubectl -n kwatch create secret generic kwatch-config \
  --from-file=config.yaml \
  --from-file=slack-webhook
```

Mount that Secret at `/config` and set `CONFIG_FILE=/config/config.yaml`.
When `CONFIG_FILE` is set but the file does not exist (for example the Secret
has no `config.yaml` key), kwatch refuses to start and logs the path, instead
of running with defaults and no providers. Without `CONFIG_FILE` kwatch uses
the built-in defaults.
`${VAR}` remains available for non-sensitive settings only. Sensitive settings
accept absolute `${file:/path}` references exclusively.

`${VAR}` is expanded in every string value, including silence patterns and
message substrings, and an unset variable stops startup. To keep a literal
`${NAME}` (for example in a `containerMessages` substring), write `$${NAME}`.

If a token has ever been committed to a ConfigMap, rotate it — it should be treated as
disclosed, not merely moved.

### 🛡️ Kubernetes operational hardening

The shipped manifests and chart run kwatch as a non-root user with a read-only
root filesystem, disabled privilege escalation, all Linux capabilities dropped,
and the `RuntimeDefault` seccomp profile. The namespace manifest also requests
the Kubernetes `restricted` Pod Security profile. State is written to a claim per pod mounted at `/var/lib/kwatch`; kwatch runs as one
StatefulSet whose Lease holder leads. The ClusterRole remains read-only; the
only writes are in kwatch's own namespace, by name (see "Security and data
sent out" in production-operations.md).

Keep the Secret protected with least-privilege RBAC, enable encryption at rest
for Secrets in the API server/etcd, and rotate provider credentials if access
is suspected. Rotating an external Secret should be followed by a rollout
restart of kwatch (`kubectl -n kwatch rollout restart statefulset/kwatch`) so
the mounted files are refreshed.

The last two controls are cluster-operator responsibilities, not application
settings. For a self-managed control plane, configure an
`EncryptionConfiguration` with a newly generated key on the API server, enable
the API server's encryption-provider flag, restart the API server safely, and
verify that Secret reads still work. For a managed Kubernetes service, use its
provider-specific "encryption at rest" setting. Never commit the encryption
config or key to this repository. After installing kwatch, verify the namespace
labels and workload posture with your cluster's policy tooling, then rotate
provider credentials after any suspected exposure.

### 📝 Audit log

In plain words: for every incident decision (announced, updated, resolved, skipped),
kwatch writes one structured JSON line — feed it to your log pipeline if you want a
searchable history of everything it decided. `kwatch-scorecard` reads this log.

| Parameter | What it does |
|:---|---|
| `auditLog.enabled` | Write one structured JSON entry per incident decision (default: true) |
| `auditLog.output` | Destination: `stdout` (default) or a file path |

Each line has `message` (one short sentence built from the other fields,
such as `deployment/service-a in prod: alert updated (still open)`) and `level`
(`info` for the digest and silent tiers, `warning` for notify, `error` for
page), so a log tool shows a readable row and can filter by level.

A line also records what people were told to run. `steps` lists the steps
of the message, each with a `kind` (`read-only` for a command that changes
nothing, `changes the cluster` for one that does, `advice` for a step with
no command) and its `command` (or, for advice, its `text`). They are
redacted like the message itself, at most 8 are listed, each cut at 300
characters, and `stepsMore` counts the ones left out. `readSteps` still
counts the read-only commands, for older readers.

kwatch reports what is happening, not what could happen. A workload with no
readiness probe or memory limit, an image tag that can change or a single
replica is never listed in the digest or `/status`, and is never an incident
on its own; when a failure of that workload shows what it cost, the failure's
message says so. The digest does name, once each, workloads whose pods run but
never become ready while others serve.

kwatch also remembers what people have already heard:

- A problem you were told about at least twice over a day (the same failure)
  goes to the digest when it recurs. Page-tier problems are still paged.
- A failure that recurs on a regular rhythm (three or more times in a day at
  steady intervals) is recognized, stated once ("fails every ~40 minutes")
  and then goes to the digest.
- An incident that stays open gets one "still open" update per week.
- A resolve message names what the incident was blamed on.
- Pods starting on a node younger than ten minutes get five extra minutes
  before they, or their workload, are reported.

Every decision is recorded when it is made, including the ones people hear
through another message: `delivery` is `digest`, `roll-up` or `startup
summary` when the decision was held for that message, `paging` when only
paging tools and issue trackers receive it, and absent for a message of its
own.

The open incidents can be rebuilt from the log: an incident is open from
its first line until a `resolved` line, and open again after a later line.
Every incident that has a line gets a closing line when it closes, also
when no message was sent: such a line has `delivery` `unannounced` and its
reason in `decisionReason` (`settled before alerting`, `moved before
alerting`, `superseded by revised cause`, `listed under old problems`,
`merged into another incident`). A resolve into another incident (moved,
superseded, handed over) names that incident's ID in `into`. A reopen that
has sent no message yet is an `update` line with `delivery` `unannounced`
and `decisionReason` `reopened`. Once a UTC day, and at each start, one
`summary` line with `decisionReason` `open incidents` lists the IDs of
every open incident that has lines in `open` (sorted, at most 500) and
counts them all in `openCount`, so an incident that has been quiet for
weeks can still be confirmed open. The digest's `items` list only the
incidents it names, so they are no open list.

The audit log is not kept in the state file, so it has no retention period of
its own. On `stdout`, retention is whatever your log collector keeps. A file
output is bounded at 10 MiB: kwatch then renames it to `<path>.1`, replacing
the previous backup, so at most about 20 MiB of audit history stays on disk.
Ship the file to a collector if you need longer history.

### 📋 CRD — configuration overlay with automatic restart

In plain words: instead of editing the base config and restarting, you can store
non-sensitive configuration in a small custom resource. Provider settings
and heartbeat URLs are forbidden in `KwatchConfig`; they
remain in the mounted Secret. The overlay is applied at startup. When the `KwatchConfig` changes,
the watcher restarts kwatch so the complete configuration is rebuilt consistently. It is off in
the generic binary defaults when no CRD is installed. The Helm chart installs the CRD and enables
it by default; the interactive installer does the same. Manual deployments must install the CRD
before enabling it.

The chart passes `config.crd.enabled` to the container as `KWATCH_CRD_ENABLED`
(`true` or `false`), which overrides `crd.enabled` in the mounted file, so the
setting also holds when you bring your own Secret with `configSecretName`.
kwatch reads that Secret at start, so a change needs a restart. The chart
rolls the pod for you only where Helm `lookup` can read the Secret; in an
offline render (`helm template`, Argo CD) it hashes just the Secret's name, so
restart the Deployment, change a checksum value you set in `podAnnotations`,
or run a reloader.

**Environment booleans.** `KWATCH_WATCH_SECRETS` and
`KWATCH_CRD_ENABLED` accept `true`/`false`,
`1`/`0`, `on`/`off` and `yes`/`no` in any letter case; an empty value counts
as unset. Any other text does not stop kwatch: startup logs a warning naming
the variable and the value is ignored, never read as "on". The safe side
wins: a bad `KWATCH_WATCH_SECRETS` stops the Secret watch, and a bad
`KWATCH_CRD_ENABLED` keeps the file's `crd.enabled`. `KWATCH_WATCH_SECRETS` can only turn the watch off:
`true` leaves `config.yaml`'s setting alone.

The CRD schema rejects values kwatch would reject: `resyncSeconds` must be
`0` or at least `30`, `app.logFormatter` must be `text` or `json`, and
`heartbeatMonitor.interval` must be `0` (the default) or at least `30`.
`healthCheck` is not part of the
schema and a `KwatchConfig` cannot set it: the probes and the chart depend on
the health server, so it is configured in the mounted configuration only. The
CRD is cluster-wide and shared by every release; see the chart README for
`crd.install` when you run more than one release.

A `KwatchConfig` may set only the fields of the CRD schema: `namespaces`,
`reasons`, `namespaceSelector`, the `ignore*` lists, `silences`,
`resyncSeconds`, `severityByOwnerKind`, `severityByReason`,
`activeProbeMonitor`, `templates`, `runbooks`, `clusterCheckins` (ignored),
`crd.enabled`, `telemetry.enabled` (ignored), `auditLog.enabled`,
`upgrader.disableUpdateCheck`, `heartbeatMonitor.enabled` and `interval`,
`maintenance.*` and `app.clusterName`, `app.environment`,
`app.disableStartupMessage` and `app.logFormatter`. Anything else kwatch knows (the license, `healthCheck`,
`watch.secrets`, `app.proxyURL`, the TLS settings, `alert` and the rest) is
refused and the overlay is treated as invalid, so the rule holds even for an
object that was not pruned by the CRD schema. An overlay can turn the
update check off but never back on, and its
`activeProbeMonitor` targets may not be literal loopback, link-local,
cloud metadata, unspecified or multicast addresses, or `localhost`, unless
the mounted configuration lists the same target. The metadata addresses
are the shared list the delivery transport refuses (`internal/cloudmeta`):
169.254.0.0/16 (which holds 169.254.169.254), fe80::/10, fd00:ec2::254,
100.100.100.200, and any of them in IPv4-mapped or NAT64 (`64:ff9b::/96`)
form. A DNS name is accepted, but kwatch resolves it when it probes and
refuses the connection when any answer is such an address. (Alert
providers check the same list, plus the names `metadata.google.internal`
and `metadata.goog`, on the URL host and on the address being connected
at dial time; the connection to a configured proxy is exempt.)
Ordinary private addresses (`10.x`, `172.16-31.x`, `192.168.x`,
`100.64.0.0/10`, `fc00::/7`) are allowed, so a `http` or `tcp` target added
by a `KwatchConfig` can probe an in-cluster Service by name or ClusterIP.

An invalid overlay never crash-loops kwatch. The watcher checks an edited
`KwatchConfig` against the mounted configuration before it restarts: an
invalid edit is rejected, logged with reason `config_overlay_invalid`, and
kwatch keeps running on its current configuration until the next edit. If the
overlay is already invalid at startup, kwatch logs the error and runs on the
last `KwatchConfig` spec that applied cleanly (kept in the state file; the
mounted configuration alone when there is none, or when that spec no longer
passes today's rules). A `KwatchConfig` that was deleted clears the kept spec,
so a later invalid one never brings an old spec back. `/health` shows the
degraded `config-overlay` component with reason `config_overlay_invalid`
(readiness is not affected), and one notice goes to your alert providers per
refused spec. Every valid edit still restarts kwatch to apply it. An overlay cannot turn Secret watching back on when
`KWATCH_WATCH_SECRETS=false`.

| Parameter | What it does |
|:---|---|
| `crd.enabled` | Watch `KwatchConfig` CRs and restart kwatch when the overlay changes (default: false for the binary; true in Helm and the interactive installer) |

```yaml
apiVersion: kwatch.abahmed.dev/v1beta1
kind: KwatchConfig
metadata:
  name: kwatch-config
  namespace: kwatch
spec:
  resyncSeconds: 600
  silences:
    - namespaces: ["kube-system"]
```

`v1beta1` is the current API version. Objects written as `v1alpha1` keep working and are served as `v1beta1`, but `v1alpha1` is deprecated; change `apiVersion` to `kwatch.abahmed.dev/v1beta1` when convenient.
