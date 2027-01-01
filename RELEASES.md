# Releasing kwatch

## Unreleased

### Highlights

- **Kubernetes 1.38.** kwatch is built on the 1.38 libraries and knows its new Warning events and pod rejections. A Job whose controller creates no pods because its scheduling objects are missing or invalid is listed in the digest.

- **One kwatch, registered with an email address.** There is one product with everything in it: every detector, the dashboard, every alert channel and root causes with the command to run. It is free during early access, with no credit card required. The installer registers the cluster; kwatch watches a cluster only with a valid license, and a pod without one is not ready and says why on `/health`. A license server that is down or slow never stops kwatch before its signed lease ends, and your alert channels hear days ahead when something needs attention.

- **A license check before anything changes.** `helm install` and `helm upgrade` check the license with a small Job first, so a wrong key stops the upgrade and the running kwatch stays. Turn it off with `license.check.enabled: false` where hooks do not fit, for example in GitOps.

- **Works behind a proxy with the network policy on.** The chart opens the port in `app.proxyURL`, so the license check and alerts get through a proxy on any port. Set `networkPolicy.proxyPort` when the URL is a `${file:}` reference.

- **Nothing sent but the license check.** The weekly usage stats are gone. `telemetry.enabled`, `KWATCH_TELEMETRY`, `app.communityProvider` and `app.hideProHints` are still accepted, ignored and logged once.

- **Thousands of identical failures no longer slow kwatch down.** A pod its node rejects at admission is recreated about every second, so one mistake can leave thousands of failed pods. kwatch now studies a sample of failures that are the same in every way and applies what it finds to the rest, so its analysis keeps up and none of them counts as healthy. A restart with many open problems no longer waits for the dashboard address.

- **More failures told with their cause.** A crash in the program's own code, an image that is not built for the node's CPU, a seccomp profile that is not on the node, and a store that answers that it is out of memory or connections are named in the message. The creation of a database is no longer blamed for callers it refuses later. One-line channels such as ntfy show the cause too, also when two problems start at the same moment.

- **A pod that waits for its volume says so.** Once the scheduler has chosen a node, a pod whose volume is not ready is no longer reported as "not looked at by the scheduler", and a claim whose volume cannot be made is told once, not again when it is still waiting two minutes later.

- **The error and the memory kill are told whole.** A one-line message that had room for only the start of an error now drops its introduction and quotes the error to its end, so "java.lang.OutOfMemoryError: Java heap space" is no longer cut. An init container killed for its memory limit keeps that cause when Kubernetes records its next kill as a plain exit code 137. When Kubernetes records only the 137, kwatch reads the pod's own memory peak from the kubelet and names the limit in the first message if the container reached it.

- **A new workload caught by someone else's Service is named.** When a new Deployment carries the labels an older Service selects and does not listen on its port, part of the calls to that Service is refused. The callers' message now names the new Deployment and what to change. A program that only prints that its port is already in use has that line quoted, and a CronJob whose failure was told no longer sends a second message to say it has not succeeded since. An edit made between a CronJob's last good run and its next one stays the cause of the runs that fail after it. When a cause comes back with another object, such as a second claim for the same missing storage class, the message tells that object's own failure instead of "failing again".

- **A certificate for another host is found.** When an Ingress serves a host with a certificate that is for other names, the digest says so. A certificate nothing renews that ends within three days is a notification instead of a digest line.

- **A release that stops its new pod from starting is named as the cause.** When only the newest revision's pod stays Pending, is rejected by the kubelet, cannot mount a volume or cannot be started by the runtime, while the previous revision serves and none of its pods fails, the message now blames the release instead of saying the cause was not found. A container of an evicted pod is no longer blamed on a rollout, and neither is an object whose creates fail because a webhook could not be called. A crash that quotes a failed memory allocation on a node under memory pressure is blamed on the node when the same revision runs on other nodes.

- **A down dependency is named for the pods that wait on it, not the autoscaler.** When kwatch's own probe of a database or other endpoint outside the cluster fails, and pods configured to call it keep running but turn unready (their readiness checks time out), that endpoint is the cause, for the pods and for their workload short of ready replicas. An autoscaler at its maximum is then not blamed: "raise maxReplicas" is no longer advised while the workload it scales is configured to call a dependency that does not answer. A new release's pod that stays unready while the previous release's pods, calling the same endpoint, stay ready is the release's, not the endpoint's. The first workload that fails on such an endpoint is news: its incident gets an update, "now also affecting worker in orders: it has only 4 of 8 replicas ready." While cluster DNS fails, an endpoint whose probe fails on its own name lookup joins the cluster DNS incident instead of an alert of its own, and is never blamed for the pods that call it: kwatch never reached it.

- **A failing certificate is named for the Ingress that waits for it.** When an Ingress, or any other object, waits for a TLS Secret that a Certificate or a similar tool object should make, and that object reports why it cannot (a certificate authority that refuses the order, for example), that object is named as the cause: its incident gets an update that the Ingress is affected, instead of a separate "secret does not exist" alert. Any object a cause reaches through a dependency is told once it joins; an Ingress without its TLS Secret is told as it is: "Ingress shop serves HTTPS with the controller's default certificate: its TLS Secret shop-tls does not exist." A Pod Security refusal of a part no template declares now blames a mutating webhook only when it is the only one called for those pods; with several, the namespace's level stays the cause.

- **Quieter incidents that keep coming back.** A failure that returns a third time in a row within the repage window says once, in its thread, that it keeps coming back, then falls to the digest: each later return is a short update in the same thread (no page, no new message at the top) and a line of the digest, and it resolves after an hour of health. A new cause, or a failure worse than a notification, alerts as before; a page is not lowered. See [reopen and supersede](docs/incident-lifecycle/reopen.md).

- **What became of a fix, only when something changed.** Ten minutes after a rollout, a rollback or a config edit made to fix an open incident, kwatch compares how the workload fails now with how it failed before. The same failure sends nothing; the next reminder says it did not recover after that change. A new failure sends one update with the new error, its likely cause and the command to run next. When it recovers, the resolve says "Recovered 2 minutes after rollout 15" in place of "Fixed by rollout 15", and calls a rollback a rollback when the old values are back. See [updates](docs/incident-lifecycle/updates.md).

- **kwatch remembers the last time.** When a failure from the last 30 days comes back, the first alert says whether it left the same error, what it recovered after last time, and who undid that change if someone did. A reminder of an incident that only partly recovered names the workloads that are healthy again and the ones that still fail.

- **No "healthy again" just before it fails again.** A notification that came back soon after its recovery was told now waits an hour of health, not 30 minutes, before it says "healthy again": a failure back every 25 to 40 minutes stays one open incident instead of a "healthy again" and a "failing again" each time. The same failure coming back in that hour says nothing new; a failure of another kind is told as "failing again". A page still waits 30 minutes. See [the resolve hold](docs/incident-lifecycle/resolve.md).

- **A failure that is never fixed costs one digest line a day.** An incident that keeps coming back inside its resolve hold for a day gets one digest line, "keeps coming back: 90 times in one day", never a message that interrupts. A failure that comes back more slowly, every couple of hours, no longer posts a digest for each return and its recovery: once a digest listed it, its returns ride along with a digest that goes out anyway, at most one a day of its own, and their recoveries are left out. An open problem the digest listed that keeps coming back unchanged also opens at most one digest of its own a day, not one every six hours. A new cause, a page and the final recovery are told as before.

- **A notification nobody fixed is in the daily digest.** A notification that stays failing, such as a crash loop at startup, used to be told once and reminded a week later, with nothing in between. Now each day the digest lists it as one line, "mailer in shop keeps crashing; still failing, for three days now", next to the other ongoing problems and capped with them. It never interrupts: it rides along a digest that goes out anyway, and when none is pending it opens one digest at most in 24 hours. Pages, acknowledged, silenced and out-of-scope incidents, and incidents in a maintenance window, are not listed; neither is anything when reminders are off. See [reminders](docs/incident-lifecycle/reminders.md#notifications-still-failing).

- **"Failing again" counts every return.** The "Nth time in 2h" of a "failing again" now counts the returns that came inside the resolve hold without a message, and its window reaches the latest of them: a return told after three silent ones says "6th time in four hours", not "3rd time in two hours".

- **TLS and slowness of your dependencies, seen from kwatch.** With `activeProbeMonitor.autoDependencies`, kwatch can also start a TLS handshake with a dependency on a TLS port (`dependencyTLS`, no application bytes) and notes a connect slower than `dependencySlowMs`. An expired certificate, a certificate for another name or a route that does not exist names the dependency as the cause; a slow connect or a certificate kwatch does not trust is blamed only when the callers' own errors say the same, worded "from kwatch". See [configuration](docs/configuration.md#-active-probes).

- **Fix confirmed, in the same conversation.** An incident that stays healthy for 30 minutes after its resolve now gets one quiet follow-up: "Fix confirmed: healthy for 30 minutes." With a change kwatch saw, it adds how it was fixed ("Rollback to revision 13 held."). Slack with a bot token edits the resolve reply, or replies once in the thread; GitHub, GitLab, Gitea, Jira, ClickUp and ServiceNow add one comment to the incident's issue and never reopen or create one; SMTP sends one more mail in the thread. It never posts at the top level of a channel, and an incident that failed again inside the 30 minutes is not confirmed. There is no setting for it. See [resolve](docs/incident-lifecycle/resolve.md#fix-confirmed).

- **Causes from a log that names the app's own setup.** When every pod of a workload fails with a log line that is plainly about its own setup, kwatch says so as a likely cause with the line quoted: an invalid setting (unknown flag, missing required variable, unreadable config), a port already in use, or a failed migration. A line that mentions a refused connection, a timeout, a certificate or a login is never read this way, and a change or rollout upstream of the workload still wins. With restricted access to Secrets or ConfigMaps, an invalid-setting line is not trusted, because the unreadable object may be the cause.

- **A dependency's load as evidence.** With `investigation` on and a metrics backend, kwatch checks the workload behind a Service that failing pods call. A 5xx share, response time, CPU throttling, memory against its limit, connections against their maximum or restarts that were high during the incident and not in the two hours before it can name that workload as saturated. It never raises a cause to high on its own, and a measured error rate or response time that stayed normal lowers a cause that blames the workload. Without such metrics nothing changes. When the metrics arrive after the first message, the cause can be revised with a "cause revised" update. See [configuration](docs/configuration.md#metrics-and-log-backends-pro).

- **A kill on an overcommitted node is blamed on the node, pressure or not.** When the kernel kills a container far below its own memory limit in a system OOM, on a node whose pods' memory limits add up to far more than it has, the node is now the cause in one incident even when the kubelet never reported MemoryPressure. Before, the killed workload got an incident of its own and the node's overcommit a separate digest line. A container killed at its own limit is still blamed on the container.

- **Node problems from node events.** Events from a node problem detector with no matching condition (a hung container runtime, a kernel oops, a read-only filesystem, an I/O error, frequent restarts) now give the node a finding of its own: "Node n2 reports DockerHung, a hung container runtime (node problem detector)." Clock events are kept as evidence only. A kernel OOM of the whole node that no container's own OOM kill explains is reported on the node, and pods that die with exit code 137 and no OOMKilled reason are blamed on it. A container that hit its own limit is still blamed on the container.

- **Secret and ConfigMap edits made while kwatch was down.** kwatch now reads the time of the last edit of a Secret or ConfigMap from the object itself and keeps that time, never a value, key name or user. After a start, a pod that failed because of an edit made before kwatch started is blamed on that edit, worded "unknown (edited before kwatch started)", when a pod that was running read the object before the edit and no rollout since the edit is the likelier cause.

- **Alerts, users and the map for Services work again.** A Service was never linked to the pods it selects in several places. Now a failing Service-backed pod lists the Services in front of it, and messages say "Users can't reach shop.example.com" where an Ingress routes to that Service; an Alertmanager alert about a Service resolves to its workload; the dashboard map draws the Service-to-pod links and the traffic table lists the Services in front of the failing pods; a pod that a Service, PodDisruptionBudget or NetworkPolicy selects is no longer treated as a rival of a cause that names it; and DNS server pods are found through the DNS Service's selector.

- **When kwatch cannot read a kind, it says so and does not guess.** A cause that rests only on a kind kwatch is not allowed to read (a Service, EndpointSlice, NetworkPolicy and so on, with limited access) is stated with a hedge that names the kind, instead of as the cause, and weaker candidates inside it are held back. The failures it would have covered stay grouped under their root in one incident. The page tier is kept: an outage that paged with full access still pages.

- **A recovery is still told after the incident was held back.** An incident people were told about that a silence, maintenance annotation or acknowledgement then held back still posts its recovery to the same thread and says what held it back, for example `(it was silenced at 14:10 UTC)`. An incident nobody was told about stays quiet. See [configuration](docs/configuration.md#-acknowledging-an-incident).

- **One StatefulSet: a leader and standbys.** kwatch now runs as one StatefulSet, and `replicas` is its only count: 1 is a leader alone, 2 adds a standby that keeps a live copy of the state on its own disk and takes over when the leader stops or its node fails. With the release manifests, `kubectl -n kwatch scale statefulset kwatch --replicas=2` adds one, and a later `kubectl apply` keeps your count. A standby is ready only once it has caught up with the leader, so a rolling update or a drain moves on only when a copy can take over. `kubectl get pods -L kwatch.dev/role` shows which pod leads. The leader replaces the disk of a standby stuck on a volume it cannot attach, and `/status` and the dashboard warn when every replica runs in one zone. `kwatch.sh` and `helm upgrade` move a v2.0 install, with or without standbys, in place: the new pods copy the state before the old Deployment goes. See [production operations](docs/production-operations.md#replicas).

- **Secure by default.** A fresh install now asks for only what kwatch needs:
  - **Least-privilege installer manifests.** `deploy/deploy.yaml` grants the chart's explicit list instead of `list` and `watch` on everything. `deploy/deploy-no-secrets.yaml` is the same install with no Secret access at all.
  - **NetworkPolicy on by default** in the chart and the manifest. Traffic inside the cluster works on any port (`networkPolicy.allowClusterEgress`); outside the cluster kwatch reaches DNS, the API server, kubelets and HTTPS (443). Add anything else with `networkPolicy.extraEgress` or `extraEgressPorts`, or opt out with `networkPolicy.enabled: false`.
  - **The digest key is in a Secret.** The key behind the hashes of Secret and ConfigMap values moves from the state file to the Secret `kwatch-digest-key`, so a copy of the state volume holds no key. An existing key is moved on first start.
  - **Less leaks into the state file.** Init container arguments and connection strings in environment variables are redacted before they are cached.
  - **Less access to ask for.** `watch.configmaps: false` removes ConfigMap access, and `upgrader.notifyProviders` sends the update notice to the providers you choose.

- **Metric history and logs from your cluster.** With `investigation` on, an incident's report can show the memory of a killed container over the hour before it, CPU throttling for a crash or failing probe, volume use for a full volume, and the logs of pods kwatch can no longer read. kwatch reads them from a Prometheus-compatible API (Prometheus, Thanos, Mimir, Cortex, VictoriaMetrics) and a Loki API, read-only and bounded. Set `observability.metrics.url` and `observability.logs.url`, or leave them empty and kwatch uses the backends it finds in the cluster when they answer without credentials; one that needs a token is listed under `coverage.tools` as `needs_config`. See [configuration](docs/configuration.md#metrics-and-log-backends-pro).

- **Control over what is kept.** `state.retention.*` sets how long resolved incidents, changes and the flight recording stay, and `state.maxSizeMiB` sets how big the state file may grow (default 512); the timeline, change and flight recording caps grow and shrink with it.

- **Optional state encryption.** `state.encryption.enabled: true` encrypts the state file at rest with AES-256-GCM. The key lives in the Secret `kwatch-state-key`, never on the volume. Turn it on or off at any time: kwatch converts the file in the background. If the key is missing or wrong, kwatch stops with a clear message instead of reading nothing or writing plaintext.

- **A protected `/metrics`.** `healthCheck.metricsToken` makes `/metrics` require a bearer token, and `/health` no longer shows which replica leads.

- **Better secret redaction.** High-entropy tokens in unusual formats are caught (`redact.entropy`), `redact.allow` keeps harmless values readable, and `redact.extraPatterns` adds your own.

- **Evidence stays after the pod is gone.** An incident whose pods were deleted (a finished Job's, a replaced or an evicted one) keeps its containers as they were at the last break (`containersAsOf` in `/api/incidents/{id}`) and still lists the Warning events those pods raised.

- **kwatch reads the tools in your cluster.** Installed tools become evidence for kwatch's own incidents, and a tool's object also alerts when it reports that it fails. `/health` lists the ones kwatch found under `coverage.tools`, and [Kubernetes coverage](docs/kubernetes-coverage.md#tools) lists what it reads from each. The chart's default role grants read-only access to these kinds; `rbac.tools=false` leaves it out.
  - **A missing Secret is blamed on what should make it.** A pod waiting for a Secret that a failing cert-manager Certificate, External Secrets `ExternalSecret`, Vault Secrets Operator secret or `SealedSecret` should create now names that object and its error.
  - **The commit behind an Argo CD rollout.** A change Argo CD made links to the revision and repository it was deploying at that moment, read from the Application's history. SSH repository addresses are now linked as `https`.
- **Blocked autoscaler drains are reported.** Karpenter and the Cluster Autoscaler drain a node by tainting it, without cordoning it. A disruption budget, or a pod with no controller, that holds up such a drain is now reported like one that blocks a cordoned node's drain.
- **API server throttling and pod-slot hogs are named as the cause.** When the API server rejects requests (HTTP 429) and pods of two or more workloads fail quoting its "too many requests" refusal, the API server is the cause instead of their shared error; one workload refused alone, which may be the client flooding it, is not blamed on the API server. When the scheduler finds every node at its pod limit ("Too many pods") and one failing workload's new pods hold more than half of the pods on those nodes, that workload (a runaway CronJob, say) is the cause of the pods left waiting; otherwise the scheduler's verdict stays the cause. "Too many pods" is then a step of that cause, not a second possible cause, and the update names the Deployments left waiting instead of the CronJob's own run pods; a run's pods are the CronJob doing its work, not the failure spreading.
- **A mutating webhook that breaks Pod Security is named.** When pods are refused for a container or volume their own template does not declare, kwatch blames the mutating webhook that added it instead of the namespace's Pod Security level.

- **More failures reported.** A Service that a workload calls but whose selector matches no pod or template, and a CronJob with a negative `startingDeadlineSeconds`, now raise an alert. A failed DaemonSet rollout, a one-node anti-affinity deadlock, an HPA that cannot read its scale target and a PersistentVolume in the Failed phase are covered by replay scenarios.

- **Alertmanager receiver.** Keep Prometheus, and kwatch tells you why. `alertmanager.enabled: true` opens a listener of its own (port 8062, bearer token, in-cluster Service `<release>-alertmanager`) that takes the standard Alertmanager webhook. An alert that names a workload kwatch watches becomes evidence on that workload's incident, or starts an on-demand check, and the cause goes to the channels you already use. An alert with no workload is shown on the dashboard Activity page and never sends a message. Repeats of the same alert send nothing. The Helm values are `alertmanager.*`; see `alertmanager.labels` for label names that differ from the kube-state-metrics defaults.

- **Single sign-on for the dashboard.** People can sign in with the account they already have: `dashboard.auth.oidc` signs them in with Google, Entra ID, Okta, Keycloak, Auth0, GitLab or Dex (Authorization Code with PKCE, state and nonce, ID token checked), and `dashboard.auth.proxy` takes the user from a signed assertion of Cloudflare Access, Google IAP or an AWS load balancer, or from a plain header of oauth2-proxy or Pomerium, believed only from `dashboard.trustedProxies`. `dashboard.auth.allow` (emails, domains, groups) says who may in, and kwatch does not start with single sign-on and no rule. The sidebar shows who is signed in, sign-in and sign-out are logged with the email and method, and the shared password stays as break-glass until `dashboard.auth.password.enabled: false`. Off by default; without it nothing changes. Plain-header mode is the strictest: every trusted proxy must be one address, a header with two values is refused (the proxy must overwrite, not append), and an optional shared secret (`proxy.secretHeader`, `proxy.secret`) proves the request came through the proxy. An address the provider calls unverified (`email_verified` false, as a boolean or as text) is refused, non-ASCII addresses never match a rule, `oidc.hostedDomain` adds Google's `hd` check, and `auth.sessionLifetime` can end single sign-on sessions sooner than the password's. See [dashboard](docs/dashboard.md#single-sign-on); the Helm values are `dashboard.auth.*`.

- **MCP for your editor.** The dashboard serves a read-only MCP endpoint at `/mcp` on its own port, with the same TLS and the same bearer token. Three tools, `list_incidents`, `get_incident` and `cluster_status`, give a coding assistant read access to incidents and their cause. Nothing can be changed through it. `/api/incidents` also takes `workload` (with `namespace`) to narrow a list.

- **Seen before, in the message.** An alert or resolve for a failure kwatch has told you about before ends with `Seen 3 times in the last 30 days.` It adds what it recovered after last time: `Last recovered after a rollback to revision 13 by alice (2d ago).` It is said only when kwatch saw the change that closed the earlier occurrence. The incident JSON carries the same facts as `recurrence`. State keeps 30 days of earlier occurrences, at most 500 across all incidents.

### Editions

### Dashboard

- **The quoted error line prefers error lines.** The log line an issue
  page quotes as the error reads log levels as the server does, and a
  line marked error or fatal (`[ERR]`, `level=error`, `E0102`,
  `CRITICAL:`) wins over one that only has an error word in it.
- **The Why line names a dependency the log names.** An issue whose title
  says the workload likely cannot connect to a dependency now says the
  same under "Why?", not that no outside cause was found.
- **A reopened issue reads in order.** "kwatch noticed" is the first
  opening, so it is never later than the first alert, and a newer failure
  is not shown as the start.

- **Issue rows keep their words.** A row of the Issues list that did
  not fit its size cut its title or cause mid-word. Fields the row does
  not show are cut first, then the longest shown fields are shortened to
  the same length, so every row keeps its title, workload and line.
- **Log proof is an error line of the failing workload.** The log line
  quoted as proof is a warning, error or fatal line (or, without a
  level, one that reads as an error), taken from the root's own
  containers first, never an info line of another pod.
- **Noisiest this week.** The Overview lists up to five failures that
  sent the most messages in the last 7 days, with plain evidence (paged at
  least twice and every page cleared on its own within 10 minutes with no
  person's change and no lost traffic, cleared on its own in under 3
  minutes, keeps coming back) and what to change: fix the workload first;
  for one workload only the narrowest silence rule (namespace, pod names and
  reason, with a warning that a silence hides it completely), and the
  cluster-wide `severityByReason` setting only when the same reason is noisy
  on two or more workloads. Pages that did not clear by themselves, and
  anything that lost traffic, get no setting. Acknowledgement is shown as
  extra evidence only. It changes nothing itself. `insights.noisyWeek` in
  `/api/overview`.

- Clicking a browser notification now always opens the issue in a new
  tab, which brings the browser to the front. Before, when a kwatch tab
  was already open, the click only focused that tab and moved it to the
  issue; on macOS the browser often stayed behind other apps (while
  reporting the tab as focused), so the click seemed to do nothing.
- **What kwatch is watching no longer makes a least-privilege install
  look broken.** Kinds kwatch's checks don't need, such as custom
  resources the default role leaves out, are counted as "optional, not
  in kwatch's role", apart from the blocked ones, and don't fail
  "Permissions complete" or the kwatch link's dot. The counts read "54
  watched, all of them read", "Permission to add" says how many of the
  kinds it can't read its rules cover, and the first read of the
  cluster says kwatch follows changes live since then.
- **The Issues page is one list you narrow with filters.** With the
  default sort the active issues sit under "Urgent", "Needs attention"
  and "Low" headings; each row is the title plus one plain line of why
  (`why` in `/api/incidents`, the issue page's Why? sentence, never
  internal cause text). Severity shows once per row (colour bar and
  word, keeping "not told yet" and settled), and Where names the object
  only when the title does not. **Ongoing** (open over a day,
  unchanged) and **Cleanup** (leftovers) are quick views; old
  `?bucket=` links open as those filters or as every active issue. A
  **Not acknowledged** quick view, an "Acknowledged" chip; titles wrap
  to two lines instead of ending in "…".
- **Saved views** keep filters, search, order and columns; "Update
  view" saves the current ones into a view. View options is a popover.
  The default view opens once per browser session.
- **Fewer view chips on the Issues page.** At most three quick views
  are suggested, those with issues first, each with its count (a quick
  view with no issues is left out), and at most three saved views
  show: the default, then the ones used most recently. The view shown
  always keeps its chip. One **Views** menu lists every saved view and
  quick view, plus "Save current view…" and "Edit views". The list API
  sends these counts as `presetCounts` when asked with
  `presetCounts=true`.
- **Screenshot review fixes.** Issue rows under a level heading no
  longer repeat the level in words (screen readers still hear it; it
  shows when the list is sorted), and a phone card reads "shop · for
  60 days". Activity's day headings sit inside the card with padding.
  The kwatch health page says "This cluster has no name" once, in the
  Setup checklist, where "!" now always means "needs your action"
  (an unset heartbeat included) and "…" only "in progress". "Where
  alerts go" says the counts are unavailable rather than zero when
  kwatch cannot read its send trail, and a quiet day reads "No alerts
  about issues in the last 24 hours."; its "couldn't say what it
  watches" line is plain muted text. The issue summary links to Proof
  once. The Overview's releases card is titled "Bad releases and
  recent changes" (the window is in its subtitle). On a phone the
  cluster name wraps instead of being cut and "No thanks" stays on one
  line. A long command in "What should I do?" scrolls inside its box
  instead of widening the page.
- **Why? reads as two plain sentences** when kwatch's own check
  decided between two causes: "Likely the external endpoint
  db.example.com:5432. Cluster DNS is fine: db.example.com resolves
  from kwatch and accepts a connection from kwatch."
- **Steps for an external endpoint.** When the cause is an endpoint
  outside the cluster (host:port), "What should I do?" adds a
  connection test from a one-off pod in the workload's namespace
  (`kubectl run … -- nc -zv -w 5 <host> <port>`; the text says the pod
  is removed when it ends), a reminder to check the endpoint's own
  status, and the
  namespace's NetworkPolicies, after the steps for the failing
  workload.
- **Browser alerts are on by default for Urgent and Needs attention**
  once the browser allows them: a browser that already allows them
  subscribes by itself; otherwise a slim bar at the top offers "Turn on
  alerts" or "No thanks", and the choice is remembered.
- On a phone the header is one row with a Menu (links, times, alerts,
  sign out). No section folds anywhere; "What does this mean?" is plain
  help.
- The dashboard's request log no longer logs each successful
  `/api/push/status` poll at the default level.
- The Overview is the banner, the issues to look at first (each with
  its why, up to eight in a list that scrolls inside the card after
  about five) and bad releases, plus one line for the week ("This
  week: 40 alerted · 0 resolved · 10 sent as urgent", with settled and
  "Based on X of 7 days" when they apply). The week's numbers, chart,
  causes and namespaces moved to Activity (`/activity#week`).
- Activity opens on the last 24 hours, adds 7 days (`since=7d`),
  remembers the last window in this browser, groups changes under day
  headings, and shows how long ago today's changes were; the title is
  no longer repeated under each row.
- An issue page says a check's fact once: What kwatch found is the
  first part of the Proof tab, the heading line no longer repeats the
  object the title names, a tab shows its count only above one, and
  the commands are set lighter than the answer.
- "Same time" issues are called "same node" only when that node was
  failing then (not ready, under pressure, or removed).
- "Yesterday" in a relative time ("yesterday at 14:02") is the calendar
  day before today, also after a night the clock changed: a time two
  days back no longer reads as yesterday.

### Evidence (Pro)

- **Every check that applies runs.** An investigation ran only the
  first ten checks that applied, so an ordinary crash looping Deployment
  behind a Service and an Ingress lost its rollout, autoscaler, probe and
  object sections, and with them what its release changed. Every check
  that applies now runs; each keeps its own time budget, and the API
  reads of all investigations stay at four at once.
- The report has a new section, "Checked and found fine", listing the
  tool objects linked to the incident that were read and say Ready, such
  as the cert-manager Certificate that makes a Secret the pods use. At
  most six are listed; objects that are not Ready or not linked are left
  out.
- The log of a container that failed and was never restarted, such as a
  failed Job's pod (restartPolicy Never), is read once when the failure
  is seen, within the crash-log round's 20 reads per round. Before, only
  containers that restarted were read, so a Job deleted soon after it
  failed (an Argo CD sync hook) left "logs: absent". The last lines of
  every failed run the round reads (up to 50 per container, redacted, at
  most 256 containers for 24 hours, in memory) are kept, and the Logs
  section shows them, marked with when they were read, when the live read
  finds nothing because the pod is gone.
- The kept crash-log lines survive a restart of kwatch. They are saved
  in the state file every 5 minutes when they changed and at shutdown,
  and lines older than 24 hours are dropped when they are loaded. An
  issue about a deleted pod (a failed Job, a replaced crashing pod)
  still shows its log, and the causes read from it, after a restart.

### Incidents and messages

- **A failing pull's registry is never called healthy.** A container
  that could not pull its image got "Cause not found yet: its registry
  is healthy and unchanged", and the dashboard listed "the image registry
  shows no errors". A failing pull now leaves its image, and the registry
  it asked, out of what was found fine, and the message no longer says
  that nothing outside points to a cause. An image the node cannot
  inspect, or a pull policy of Never, still rules the registry out.
  Messages also leave out a checked kind with a failing member of its
  own, as the dashboard already did.
- **A revision that finds no cause no longer says "Cause now known".**
  When an incident fell to the digest and was left blaming the failing
  workload alone, its update read "Cause now known: Container report …
  is failing": the failure itself, told as its cause. Such an update now
  restates what still fails, without the label.

- **The change before a failure is the one before this failure.** The
  investigation's "Change" line looked back from the start of a
  configuration risk, such as a single replica, which stands from when
  kwatch first saw the workload: incidents that opened hours later named
  a change from then. It now looks back from when this incident's
  failures began, and it never names a node joining or leaving, or an
  edit of an earlier machine that had the node's name.
- **The investigation report counts and words what it read.** Replicas
  whose logs repeat one already shown count in the spread ("Same output
  in 3 of 3 pods") instead of "Only this pod", and a signature read
  without any log says nothing about its spread. Memory and CPU limits
  and requests read "512 MiB" and "500m CPU", not "536870912" and
  "500". A host outside the cluster, such as api.example.com:443, is no
  longer matched to the local Service named after its first label, and
  a lookup the cluster DNS answered with "no such host" is not linked to
  the DNS Service.
- **A crashing container behind sidecars is read.** The report reads up
  to four containers of a pod. It took the first four by name, so an
  app container that sorted after four sidecars was never read, and a
  sidecar's exit could confirm the crash under the sidecar's name. It
  now reads the incident's own containers first, then those whose last
  run exited non-zero, then the rest by name.
- **A failure follows its evidence once the old cause stops naming
  it.** A failure that flips back to the incident of an older cause
  stays there while the evidence goes back and forth. Once every look
  for ten minutes places it elsewhere, it moves to its own incident
  instead of staying for up to two hours, also when the old root still
  fails and when the other failures of that incident still point at
  it. A failure that recovers and comes back starts that count over. A
  crash told in a workload's own incident no longer keeps a node's
  incident open. A node blamed only for the pods it cannot set up is
  never "down", and its recovery says "sets up its pods again". An
  incident that falls to the digest with nothing left on the node it
  blamed, such as an autoscaler that reads no metrics, drops that cause
  and sends no "Cause now known" for it.
- **A node that joins is not the fix.** The resolve no longer says
  "Someone changed node n3" because a node of that name was created
  while the incident was open, or because the removed node of the same
  name was cordoned or deleted. With no other change, it names no fix.
- **The line quoted from a not-ready container's log stays.** The
  kubelet reports a failing readiness probe about once every five
  minutes, so the line read from the container's log could vanish
  between two reports while the failure was still told. The line now
  lasts as long as the readiness finding, 15 minutes after the last
  failed probe.
- **Three-letter log levels are read.** kwatch reads `INF`, `WRN`, `ERR`
  and the other .NET console levels, so an info or warning line that says
  "Failed: 0" is no longer quoted as the error or counted in an error burst.

- **A stack frame is never quoted as the error.** The log line quoted and
  counted for an error burst is one that names an error, such as the
  exception itself.

- **Baseline figures that say nothing are left out.** A figure that is not
  judged unusual and is not above its usual one no longer appears in alerts.

- **An out-of-memory kill quotes only error lines.** A warning or info line
  of the killed run is no longer shown as what it failed with. Without an
  error line, no log line is quoted.

- **Out-of-memory advice fits what was seen.** When the observed memory peak
  stays below the limit, the step no longer says to raise the limit above
  that peak.

- **One memory kill is told as one.** A container killed for its memory
  limit once, after a long run, reads "ran out of memory once, after
  running for 11 hours", not "keeps running out of memory"; the
  dashboard's "What's wrong?" line says "ran out of memory once". With
  no cause found, "Fix: raise the memory limit" needs three restarts or
  a memory reading at the limit; a kill with neither names no fix. One
  restart in the last hour reads "restarted once in the last hour", not
  "restarts 1×/h".

- **Workloads that share one error stay in one incident.** When one of
  them logs another error for a while, the others still share the first
  one and stay in its incident. The incident no longer splits and comes
  back every two hours with "still failing", "healthy again" and
  "failing again" while nothing changed. A workload leaves when its own
  error changes or it recovers.

- **An incident whose failures split up is not "healthy again".** When
  its failures now have their own causes and still fail, and none of them
  recovered, it closes with "Split: the failures of this incident now have
  their own causes and are not resolved", names the incidents that hold
  them, and confirms no fix. That close replaces the recovery message, so
  no message is added. The dashboard no longer marks its objects as
  recovered, its activity, insights and trends no longer count the close
  as a resolve, and the weekly summary leaves it out. A restart during the
  hold still closes it as a split.

- **A node stall's duration ends when the stall cleared.** A stall stays
  reported until its reading stayed low for ten minutes. The resolve's
  "failing for" now counts to when the reading went low, not to the end
  of that wait. The resolve still comes at the same time.

- **After a restart, a recovered cause lets its failures go.** A restored
  incident keeps a failure it was saved with only while its root still
  fails. A Deployment root whose pods recovered no longer holds the
  failures of its callers, and no longer blames itself for them, for the
  rest of the incident.

- **A long flap says "flapping" once.** Each return of a flapping failure
  counts, so a flap that goes on for hours no longer reads "steady:
  failing without a break" and no longer sends a second "flapping"
  update every 45 minutes.

- **A restart keeps the hold on a told cause.** When the root of a told
  cause stopped failing a moment ago, a weaker cause still waits before
  it replaces it, also after a restart.

- **A restart changes no cause and sends no false update.** kwatch now
  keeps, across a restart, since when a failing Service has had no
  ready endpoint, so a crash next to that outage keeps its hedge; and a
  cause whose earlier reasons aged out during the restart is not told
  again as news.
- **A return no longer keeps an old change as its cause.** When an
  incident comes back, a cause that blamed a change too old for the new
  start (past the window the change rules use) is dropped, unless the
  new analysis still blames that change; the timeline says why. "It
  started 29 hours after a change" is no longer shown.
- **A caller follows its backend found late.** When the backend that
  explains an autoscaled caller is found after the caller's own
  incident opened, the caller joins the backend's incident, and its
  why says "Its failures are now explained by" the backend.
- A failure that comes back while an incident recovers counts as a flap
  also when kwatch restarts in between: when its start, read before the
  restart, is after the recovery began, the return is one more cycle, as
  without the restart. A failure the restart only reads again still adds
  no cycle, also to an incident that already flaps.
- The daily "keeps coming back" digest line no longer swallows news: a
  new cause, a worse stage or a higher tier that arrives on the same
  return is still told as an update.
- The "keeps coming back" line routes at info: a page's line no longer
  turns the digest into a page, jumps the urgent queue or reaches
  critical-only routes.
- A pending "keeps coming back" line leaves the digest when the incident
  resolves or has a new cause told in its thread, so a digest never says
  a resolved incident keeps coming back.
- After a restart, the pending "keeps coming back" line says the count
  it was decided with, not "1 times in one hour".
- A digest update with nothing to list no longer opens a digest window.
- A failure while collecting the digest no longer sends the "keeps
  coming back" line as an update of its own.
- A resource claim with no device allocated is now named in the first
  message ("ResourceClaim gpu-claim has no device allocated, so its pod
  cannot start.") instead of the scheduler, and no "cause revised"
  update follows.
- The metrics API is no longer offered as a second possibility next to
  the metrics-server whose Service it fronts. They are one failure.
- The line "Cause not found yet." is left out when the failing object
  itself names its reason (an expired certificate, a deleted claim, a
  missing class). The reason is the message.
- Dependency probes now word what they saw "from kwatch": a route that
  does not exist, an expired certificate or one for another host name, a
  slow connect, and (opt in) a TLS handshake that fails. A slow or
  untrusted result is blamed only when the callers' own errors say the
  same.
- A message about a Service, or the pods or workload behind one, now says
  where users reach it: "Serves shop.example.com/checkout via ingress
  web." It names up to five addresses and counts the rest, and covers
  Ingress, Gateway API HTTPRoute and Traefik IngressRoute. When an
  address has lost its endpoints the existing "Users can't reach"
  sentence is used instead. The dashboard names the Ingress or route
  next to each address.
- Review fixes before the next release candidate:
  - An alert check that timed out, panicked or read nothing is no longer
    recorded as "healthy and unchanged"; the dashboard says the check did
    not finish, and the alert is looked at again on its next resend. An
    incident an alert opened because kwatch sees a failure no longer says
    everything checked out healthy.
  - Alertmanager fingerprints, group keys and label values are clipped
    before they are stored or shown, and the webhook token is trimmed
    before it is compared.
  - A weekly summary is kept in the outbox until a provider takes it, so a
    restart before delivery no longer loses it, and a paging-only provider
    (PagerDuty, Rootly, and so on) is rejected as `weeklySummary.channel`.
  - A cause read from an error line matches whole words, and such a line
    can lift a cause but never lowers or rules one out. "Cause not found
    yet" is no longer dropped when the error line is quoted elsewhere.
  - "TLS is required" is no longer taken for a missing environment
    variable, and a workload with more than 128 variables is not reported
    as missing one.
  - The Artifact Hub changes list holds at most 20 entries.

- A scheduled scale-up now holds what it explains, like a scheduled
  scale-down. Before, only a scale-down kwatch had seen held anything,
  so a cluster that is switched off every night, kwatch included,
  still sent short-lived alerts each morning, such as a new node out of
  pod IP addresses for five minutes while every pod landed on it. Now,
  once the wake-up recurs at the same time of day (as kwatch learns it
  at its own start or sees it live), the new nodes' own failures and
  the waiting, pending or not-ready pods on them are held until 15 minutes after the wake-up is over: what clears
  meanwhile closes without a message, and what still fails then is
  told as usual. A crash, a failed image pull or a bad configuration is
  never held.
  A scale-down or scale-up is now scheduled when at least 2 of its
  previous 3 runs, each on its own day and within 30 minutes of its time
  of day, are at most 7 days old. Before, it needed 2 of the previous 3
  calendar days, so a cluster left off on some days of the week never
  had the first wake-ups after those days count. The digest line then
  counts back far enough to cover the oldest run compared ("seen at this
  time on 3 of the last 5 days"), and the history is kept nine days instead of five,
  still at most 32 operations; history already saved is read as is.
- A cause that alternates between two explanations of the same failure,
  such as a service crashing on its own and a backend another app waits
  on, notes each switch on the timeline and in the log at most once
  every six hours. Before, it noted every switch, a pair of lines every
  few minutes, and the timeline lost its history to them. A switch that
  comes back hours later is noted again, so the timeline's last cause
  line names the cause the issue has now.
- A node that ran out of pod IP addresses and is still in use resolves
  as "has free pod IP addresses again". Before, if a new node joined its
  group meanwhile, as in every scale-up, it said the node "was replaced
  and its pods were rescheduled" while it still ran them.
- One cause revision that moves several failures at once is one line on
  the timeline. Before, it wrote the same line once per failure.
- A Helm release stuck since an earlier day says that day ("since Jul 2,
  2025 14:42 UTC"). Before, it gave only the time of day, as if it
  started today.
- An incident that recovered before it was sent and fails again is
  logged as opened again. Before, the log said it resolved and then
  showed it sent, with nothing in between.
- When kwatch stops watching an incident that is still not healthy, its
  closing message starts with ⚪ instead of ✅, so it no longer looks
  fixed at a glance. The alert still closes as before.
- An app scaled to zero long ago that an Ingress still routes to stays a
  low-priority leftover. Before, a GitOps sync or an operator writing to
  it every few minutes made it look newly scaled down: it was sent as
  news, then resolved and reopened after each write.
- A new Ingress that routes to an app scaled to zero is news at once,
  however old the scale-down is.
- A page whose failure has not changed for 7 days moves to Needs
  attention, with one short update that says so, and is then reminded
  weekly. A new or worse failure pages again.
- An alert no longer swings between paging and the daily summary while
  its workload still has nothing ready and its failures only move to
  another incident for a while, as an init container that waits for a
  broken Service does. Before, each swing sent two more updates.
- One cause, one incident: a Service with no ready endpoints because
  the app behind it fails is part of that app's incident, and so are
  the apps that wait for or call it. Before, the Service and each
  waiting app opened incidents of their own, and the waiting app's
  incident kept moving between them as its init container waited, then
  failed. A member that moved to another incident, or whose pod is still
  not ready, is no longer said to have recovered.
- A problem that was moved into another incident and later leaves it
  while still failing goes back to its own thread: the old incident
  opens again and says it is still failing and no longer part of the
  other one. Before, it was announced as a new problem.
- An incident that fell to the digest after it had its own thread, and
  then got worse again, is updated in that thread. Before, it was posted
  as a new alert, as if the problem had just started.
- A namespace outage that is still going on after 10 minutes stays one
  outage: a workload that fails late joins it, and does not open a second
  page while the outage's page is open.
- "This is the Nth time in a day" counts only the day's returns, not
  every return kwatch remembers.
- The timeline's "happened again (Nth time this week)" counts the same
  times as the messages: only times people were told of. A return after
  blips nobody heard of gives no count.
- The timeline now notes when a flapping incident pages
  ("paged: keeps coming back"), when its cause is changed or dropped and
  why, when it is closed into another incident or that move is
  cancelled, and when a Low incident is acknowledged or the
  acknowledgement removed. Each is also logged.
- A zone or node pool failing as a whole counts only the nodes in the
  condition it names: "two nodes have run out of pod IP addresses", not
  three when a third node is only draining.

- **A restart is invisible to readers.** After kwatch restarts, a
  failure goes back into the incident it was saved with unless there is
  new evidence; deletions of objects that can be a cause and RBAC edits
  are saved, so "after the deletion of role binding X" keeps its cause;
  a fix being watched still gets its "still failing" follow-up (unless
  kwatch was down long after it); updates that arrive after the restart
  are told; and the restart message names only problems people were
  told about. Risk notes are never put back into a restored incident.
- **Deleted while failing is not a recovery.** An object deleted while
  it was still failing resolves as "… was deleted while failing" ("Job
  X was deleted after it failed; it never completed."), never "healthy
  again", and stays out of "Recovered at the same moment". One that is
  recreated and then works is a recovery.
- **One removed install is one incident.** Leftovers of a removed
  controller or Helm release (its webhooks, Secrets, budgets) group
  under the release or the missing object, which is said not to exist
  rather than to have "no ready pods"; a webhook is tied to the Service
  it really calls; workloads scaled to 0 but still routed group the same
  way in a namespace, also after a restart.
- **Failures join an incident only through a cause.** Workloads that
  failed while nodes started no longer merge into an unrelated
  incident of another namespace, and a release is never blamed for an
  incident rooted in another namespace.
- **A fix rollout that fails the same way is told once**: "still
  failing N minutes after rollout X", with the cause unchanged; a pod
  of the workload is never the cause of its own workload.
- **A failure that keeps coming back slowly stops churning.** A problem
  that comes back within an hour of a "healthy again" (an OOM kill every
  45 minutes, say) now must stay healthy for 30 minutes before its next
  resolve, while it keeps coming back. It stays one open incident instead
  of a "healthy again" and a "failing again" every cycle (10 messages down
  to 4 in the new `oom-every-45-minutes` scenario). A one-off failure still
  resolves after 3 minutes, and the longer wait survives a restart.
- The "failing again: Nth time" count only goes up for one incident, and
  pages and notifications count it the same way; when the returns began
  more than two hours ago it says so ("5th time in four hours").
- Every tier change of an open incident is logged as `incident tier
  changed` with `from`, `to` and `why`, including a held page that pages
  again and a reopen that lowers a page to a notification.
- **An object's own creation is never its cause.** A new Job whose pods
  exit says "Its pods exited with code 1. Cause not found yet", and the
  creation stays listed as a recent change.
- Titles follow the incident's current members: a title is rebuilt when
  a failure joins or moves to another incident, and a related incident
  is named by its title. A crash title carries the workload's own start
  error ("api is down: it stops at start with …").
- Risk notes (single replica, no readiness probe, no memory limit) are
  no longer route reasons or provider "reasons" fields.
- The first update after a restart tells what is new since the last
  delivered message, not only since the latest evaluation, and saved
  risks rejoin their incident without a new timeline line.
- Changes an open incident blames that kwatch does not keep in its
  change history (a volume claim's creation, an admission policy's
  edit) are put back after a restart, so the cause and the "after the
  HH:MM change" wording stay.
- A digest that was pending before a restart goes out when it was due,
  not a full window later.
- A recovery seen during the restore grace is counted from when it
  happened.
- A container that keeps failing its probe keeps the start of its
  failure across a restart. Before, the failure began at the restart:
  workloads failing with the same error for hours no longer counted as
  one outage, and each was announced again in a roll-up. The start is
  kept also when kwatch lists the container before its events, and a
  failing probe no longer keeps a restored incident waiting in the
  restore grace.
- A new reason of an incident's root that appears right after a restart
  is told as news.
- An issue only a roll-up told, moved into another issue after a
  restart, no longer posts "Moved:" in chat.
- An issue whose failure came back after a restart is no longer closed
  as "Moved:" when that failure later goes elsewhere: it ends as it
  would have without the restart.
- News that arrives after an update sent after a restart is told: it is
  no longer taken as already heard while the restore grace lasts.
- An issue restored after a restart that falls to the digest long after
  the restart tells its thread "Cause now known", as without the
  restart. Only the falls right after the restore grace are folded into
  the digest.
- A Pending pod's message no longer says tolerating a taint would fit
  it when its node selector or affinity fits no node anyway. It then
  names only the selector, and the fix names a node affinity too.
- Karpenter's own FailedScheduling event is quoted as the autoscaler's
  answer: "The autoscaler can't add a node for it: ...".
- Pods of one issue that give the same scheduling reason say it once.
- An update's reasons (the audit log "reason" and the reason fields of
  Opsgenie, PagerDuty, Alerta, incident.io, Splunk and New Relic) list
  only the failures that hold now. A reason an earlier message named
  still routes the update, and the audit log keeps the routed list in
  the new "routedReasons" field when it differs.
- An issue's title is written again when a failure it was written for
  now belongs to another issue, also when that failure recovered first
  and failed again later, or moved while kwatch was restarting.
- An issue's title is written again, once, when the object it leads
  with stops failing in the issue while others still fail. Before, an
  issue of two webhooks whose Service has no endpoints could keep a
  title about an expired Secret that had left it long ago. Issues saved
  by an earlier version are checked the same way after the upgrade, by
  the objects their title names. Other members recovering still keep
  the title. After a restart, a failure saved with the issue counts as
  still in it until kwatch has rebuilt its view, so a title is not
  written again only because its object came back a moment after the
  others.
- The audit log can rebuild which issues are open. An issue that has
  audit lines now gets a "resolved" line when it ends without a message
  ("settled before alerting", moved, merged, retired as an old
  problem), and an "update" line when it reopens before its next
  message. Both say "unannounced". A resolve into another issue names
  it in the new "into" field. Once a day, and at each start, one
  summary line lists the open issues in the new "open" and "openCount"
  fields.
- The first message after a start no longer goes out without the
  dashboard link while kwatch is still reading the Ingresses and
  HTTPRoutes, and "dashboard links off: no_route" is no longer logged
  for a route that is about to be found.
- A restart no longer moves an open issue somewhere else and back.
  For about five minutes after each start, leftovers of a removed Helm
  release were blamed on the gone Service their webhooks call, because
  the release was not checked again until the next informer resync.
  That Service got a new issue (or its old closed one reopened), took
  over the release issue with a "Moved" edit, and minutes later both
  steps were undone, each with a message. Now the release is checked
  again as soon as its watch has synced. And during the restore grace,
  a failure saved with a restored issue that lands somewhere else waits
  quietly: no new issue is announced for it, and no restored issue is
  moved or closed, until the grace ends. If it still belongs elsewhere
  then, it moves as usual.
- An unusual event dates its count, "5 times between 10:58 and 11:06
  UTC", instead of "in the last quarter hour", so a summary sent later
  is still true. When they fall in one minute, or the Event was first
  seen with a count, only the time of the last one is given.
- A release followed past its first 15 minutes states its real age:
  "restarted 8 times in its first 40 minutes", not "in its first 15
  minutes".
- An expired certificate in use reads "It is still in use." instead of
  "Clients are rejecting it now": kwatch sees that something uses it,
  not that clients reject it. When what uses it already fails, the
  message says that instead and drops the sentence.
- A cause found after the failures it was meant to explain recovered
  no longer says "Cause now known". An autoscaler that still reads no
  metrics after the crash it was told with recovered is told as a new
  problem: "service-a in shop cannot read the metrics it scales on."
- A crashing object that is the cause itself no longer reads "keeps
  crashing because it is failing" or "because it holds the resolver
  address". It reads "cert-manager keeps crashing, so the objects it
  reconciles are not updated" and "node-local-dns keeps crashing; it
  holds the resolver address that lookups time out on".
- The counts in a message say what was counted. "Three failing apps"
  and "the apps that use it" are said only of apps; failures that
  include nodes, webhooks or Certificates read "all three failing
  objects have it in common", the pods of a node or a network policy
  are "pods", and the nodes of a zone or node pool are "nodes".
- An update no longer says "is getting worse: api now crash-loops", or
  "now also affecting" an object, for a crash or failure the last
  message already told. A node that stops reporting leads its update,
  "Node n1 now has not reported for about two minutes", instead of
  the older heartbeat failure or crashes told before.
- A registry with an untrusted certificate reads "registry
  registry.example presents a certificate that is not trusted", not
  "registry registry.example the registry's certificate is not
  trusted".
- A pod the scheduler places nowhere for more than one reason no
  longer reads "no node has enough cpu", "the most any node has free"
  or "the scheduler rejects every node". It reads "no node it may run
  on has enough cpu", "the most any eligible node has free" and "the
  scheduler rejects nodes (had untolerated taint, among other
  reasons)". The dashboard's Why line says the same.
- A silence or a maintenance window that covers every failing reason
  of an incident keeps it quiet when a configuration risk of the
  workload (no readiness probe, no memory limit) rides along: the risk
  no longer brings the incident back into scope.
- A pending digest resolve keeps its reason across a restart: a problem
  kwatch stopped tracking while its container still crashes no longer
  reads as healthy again.
- A silence or a maintenance window that begins after people were told
  quiets the digest's daily "still failing" line, and the daily line of
  an ongoing low-priority problem.
- The weekly summary and the dashboard's counts leave out a digest
  announcement dropped before it went out, such as a blip that
  recovered before the digest: it reached nobody, so it no longer
  counts as told.
- Each weekly summary counts from the scheduled time of the previous
  one to its own. A summary sent late no longer shares hours with the
  next one, and a week across a clock change keeps all its hours.
- The weekly summary writes a time older than six days with its date
  ("since Mon 17 Nov 09:30 UTC"), and "Longest" includes a problem
  still open that started before the week.
- An open incident keeps the change it blames across a restart, even
  when the change history's size cap dropped it. The rollback that ends
  the incident is still credited as a rollback, not as a change.
- A condition finding without a reason no longer ends in empty
  parentheses, as in "Volume resize failed ()".
- An update no longer reports a workload whose own finding only repeats
  the crash the last message told of its pods. A change of its own, such
  as losing its last ready replica, is still reported.
- The node-age line says "Some of the failing pods run on node n3, which
  joined 1 minute before they began failing." when replicas on older
  nodes fail too. It said "The failing pods run on node n3".
- A repeat page held back because it came back inside its hold is
  released once it keeps failing: its recovery is over when it returns,
  not when the next recovery ends.
- A static pod that crash-loops on a node, such as kube-proxy, no
  longer keeps that node's incident open for two hours after the node
  is healthy again.
- An acknowledgement left from an earlier incident stays stale after
  a restart while the new incident still settles: the announcement
  does not say "acknowledged" with the old note.
- An acknowledgement made while an incident waited to resolve still
  counts after the incident reopens.
- A reminder counts from the last update, so "still open" is no
  longer sent seconds after an update about the same incident.
- Reminders and updates quote the restart count and the pod age of
  the moment they are sent, not those of the first minutes. The first
  message of its own of an incident a roll-up listed hours before still
  says how long it has been failing.
- A planned operation or a routine failure that runs at the same local
  time each day is still recognised after a daylight saving change.
- A digest lists each new problem in the words its incident holds when
  the digest is sent: a node stall that moved from memory to CPU after
  it was queued is listed as a CPU stall.
- A held repeat page that was recovering at a restart and came back
  during the restore grace pages once more when it stays down, as it
  does without the restart.
- An acknowledgement made before a superseded incident was reopened,
  or before a silent incident was revived, still counts after the move.
- A flapping incident counts the return that made it flap once, not
  twice, so its cycle count matches the returns.
- "Affecting N workloads" counts each workload once: the pods of one
  StatefulSet that an operator's resource owns are one workload, not
  one per pod.
- A digest line says its cause once. When the line already says why,
  the root's own cause is not added after it again, and a cause kwatch
  could not confirm is never added as a fact.
- A failure at a root that an incident only carried over from an
  earlier incident is no longer told as that incident "failing again".
  A cluster DNS outage soon after an external database incident was
  said as "Cluster DNS is failing again: 2nd time in two hours" in the
  database's thread, because an older incident had first blamed the
  database for a DNS outage. It is now an incident of its own, linked
  to the earlier one for its history.
- An update no longer says the failure is "now also affecting" an app
  its thread was already told about. It says the failure is still
  affecting that app and gives the app's new availability ("It is
  still affecting media-a: it now has 1 of 2 replicas ready"). Only
  apps never told are listed as newly affected.
- "Nth time this week" and "Seen N times in the last 30 days" count
  only earlier times at the incident's own root. An earlier incident
  that ended at another root stays linked for its history but no
  longer counts: a cluster DNS incident is not "the third time this
  week" because of an endpoint incident linked before it.
- An incident that falls to the digest no longer sends a "cause
  revised" update that only restates what its thread was told. When
  its cause, or that none is known, and every failure left were
  already said, it falls quietly and the digest carries it. A page
  still tells its thread. If it then comes back as it was told, no
  update is sent either: the thread heard nothing of the fall.
- **After a restart, a failure that recovered and fails again is
  news.** A failure a restored incident was saved with comes back
  without a note. One that recovered after the restart and then failed
  again is now noted, so the update says what fails now, as it does
  without a restart.
- **A change seen before a restart does not split an incident.** An
  edit of an incident's cause that kwatch saw before it saved its state,
  such as a config edit undone, no longer counts as news after a short
  restart, so the failures saved with the incident go back to it
  instead of opening a second alert.
- **A restored incident lets go of a failure whose cause is ruled
  out.** After a restart, a failure goes back to the incident it was
  saved with unless there is new evidence. A check that rules the
  incident's cause out, such as the edit it blamed being undone while
  the pods still crash, is new evidence: the failure moves as it would
  without a restart, and no second alert opens later.

### Detection

- **A node stall that comes and goes stays one finding.** A reported
  memory, CPU or disk stall ends only after its reading stays low for
  10 minutes, so short dips no longer show the node as recovered and
  failing again all morning. Detection starts as quickly as before.

- **A node stall caused by a throttled container is named.** When tasks
  on a node wait for CPU more than 20% of the time for five minutes on a
  node under 50% CPU, a container throttled in 20% or more of its
  periods is named as what explains the stall.
- A failure read from a Kubernetes event keeps its start across a
  restart: an event such as a volume that cannot be mounted, an unknown
  event that repeats, a node problem, a CronJob's missed runs and a pod
  that holds the name a StatefulSet needs. Before, the event listed again
  began at its last sighting, so the failure began at the restart. The
  start is kept also when kwatch lists the object before its events.
- A Deployment is judged again when its first running pod appears or
  its last one goes, not only when its own object changes. Its
  configuration risks (no readiness probe, no memory limit, a single
  replica) are read from the pods it has now, so the message about a
  failing new pod of a one-replica Deployment says "It runs a single
  replica." Before, a Deployment seen before its pods had no risks
  until its object changed, and a restart added them to an open
  incident.
- When kwatch is due to look at an object again is saved with the
  detection clocks and kept across a restart. Before, a restart looked
  again at other times, so a finding that changes with time alone (a
  liveness event older than its window, say) could change after a
  restart and not without one, and the stated cause with it.
- A claim's ProvisioningFailed warning ends when the claim binds. A
  failure to provision it after that still counts.
- A custom resource of any operator is now judged from its CRD's printer
  columns when it reports no Ready condition and has no entry of its
  own. A column named Status, State, Phase, Health or Ready that points
  under `.status` and holds a plain failure word (Failed, Error,
  Degraded, Invalid, CrashLoopBackOff, Unhealthy, red, HEALTH_ERR and a
  few more) reads as not ready, with the Message or Reason column as the
  explanation. Pending, Unknown, Warning, yellow and NotReady are never
  read as failures.
- A log error storm that goes on no longer resolves after about 12
  minutes while the errors continue: a window that was a burst is left
  out of the baseline of the windows after it. A rate that stays high
  for most of an hour becomes the workload's new normal.
- A restart of five minutes or less no longer restarts detection waits:
  Pro saves detection clocks (check onsets, tracked readings, and each
  value's start and flips) and restores a value's start when it comes
  back unchanged. Clocks are ignored after a longer gap.
- The saved clocks also cover objects still waiting out a check (a
  volume claim Pending since it was created) and the versions of a
  failing workload, so a wait due right after a restart is reported on
  time, and a release is not blamed after a restart when an earlier
  version fails too.
- The restarts of the last hour survive a restart of kwatch, so "usual
  restarts" judgements stay the same.
- Readiness flapping no longer counts Ready changes of an earlier pod
  with the same name.
- After a restart, the container of a pod created again under the same
  name while kwatch was down no longer takes the old container's clocks
  and check onsets, so a pod a minute old is not reported as failing for
  hours. The saved clock of a container records its pod's UID.
- A late reading of request durations no longer brings back a Service
  that was just deleted.
- "Usual restarts" judgements count every restart of the last hour. A
  workload that restarted 200 times in an hour read as 64 and could be
  excused as usual. The hour keeps one mark per minute, so it stays
  small.
- Probe and back-off events filed on a container count for its
  workload, not for the container, so readiness flapping is now judged
  against the workload's usual readiness failures. Readiness and
  liveness failures are learned apart, each Event adds only its own new
  occurrences, and no baseline is kept per container.
- An unusual event counts only what happened inside its window: an
  Event that counted up for hours no longer reads "200 times" for one
  new occurrence. Readiness flapping counts the probe failures of the
  last hour the same way.
- A pod created again under the same name, such as a StatefulSet's
  `web-0` after a rollout, starts with its own memory history. Before,
  it took the old pod's peaks and runs as its own, so the old pod's run
  read as its previous run.
- Log sampling keeps rotating through a workload's replicas after its
  first hour, and stays on a replica whose last window showed a burst or
  a failing call. One bad replica out of two now forms a failing-call
  run, and an error burst no longer flaps with every other read.
- A failing call is told apart from another failing call of the same
  workload: a run carries on only while the same line or address keeps
  failing. A database call that starts to be refused next to a timeout
  the workload has always logged is reported, from when it began.
- Error bursts are judged in a cluster of 1000 workloads and more: a
  workload whose turn comes round less often keeps its last 5 quiet
  windows however old, so 10 minutes of earlier windows are always
  there to judge against.
- The sampled log windows of a workload with a burst or a failing call
  survive a restart. An error storm that goes on no longer becomes the
  baseline after a restart, and a call that keeps failing no longer
  reads as failing from the start. A state file without them loads as
  before.
- A JSON log line with a "caller" field (`"caller":"cmd/main.go:41"`)
  is read as the error it reports, not as a stack frame. A crash whose
  log is written by a structured logger now quotes its error line.
- A log line longer than 512 bytes keeps what tells the error: a JSON
  line is cut down to its level, message and error fields, and any
  other line keeps its start and its end. Before, only the first 256
  bytes were kept.
- A log tail that fills the read limit is read again with half as many
  lines, up to three times, so the newest lines are the ones read. The
  limit counts from the start of the tail, and a tail of long lines
  used to return only its oldest part.
- An admission webhook's own denials are no longer failed calls. A
  policy webhook that denies a request answered it: only calls that
  failed (the API server's calling_webhook_error rejections) make a
  webhook fail closed. Before, a policy webhook that denied 40% of
  creates was reported as failing 40% of its calls.
- A webhook configuration with several webhooks names the one that
  fails, by its own share of calls. Before, the failures were summed
  over the configuration and given the slowest webhook's name, so a
  healthy webhook was named and a dead one beside a busy one stayed
  under the limit.
- A drain announced by a removal taint is dated from that taint. A
  taint added later, such as the unreachable taint once the instance is
  gone, no longer moves the start of the drain, so an autoscaler
  scale-down no longer pages as a NotReady node. A disruption budget
  that blocks such a drain is dated the same way.
- While every kubelet is silent, a pod counts as affected only when its
  containers are not ready either. The node lifecycle controller marks
  every pod not Ready at once, which used to end the hold of a silent
  pool right away.
- A DaemonSet pod on a node with a NoSchedule taint, or on a node being
  removed, is no longer reported as misscheduled. The controller keeps
  such a pod on purpose while its status still counts the node.
- A CronJob whose newest run is still going no longer reads "The last 3
  scheduled runs failed" one run early: a run that is still active is
  not counted as failed.
- A node stall that moves from one resource to another, such as from
  memory to CPU, stays one finding. Every resource is read on each
  pass, and a stall over its threshold wins over one that is clearing.
- A node stall or a throttled container stays reported while the
  kubelet cannot be read, for up to 30 minutes, as high usage already
  did. Before, it ended as soon as the kubelet stopped answering.
- High usage kept while the kubelet cannot be read ends when its
  30-minute hold ends, not at the next pass that happens to come.
- A StatefulSet rollout that waits for an old pod to finish its
  termination grace period is no longer called stuck. It is stuck only
  when the rollout still does not move for the usual time after the
  grace period ends.
- A long Deployment rollout that keeps making progress is no longer
  reported after 30 minutes. The 30 minutes count from the last time a
  pod became ready or updated, not from the start of the rollout.
- A single crash after a run of 10 minutes or more is no longer a crash
  loop, even when the pod restarted three times or more in its life.
- A CronJob without `spec.timeZone` is judged in its controller's zone,
  read from the time of its last run. A controller that runs in the
  host's zone no longer makes every daily run look late. When several
  zones fit the last run, a run is late only after the latest time it
  can be due.
- A CronJob without `spec.timeZone` whose controller's zone changes its
  clocks no longer looks late once a year. The night clocks go back, a
  daily run starts an hour later in UTC; the night they go forward, a
  run in the skipped hour starts the next night. Every zone that fits
  the last run counts, and a run that does not come is reported once
  none of them can still start it, "due at least" so long ago.
- **An unchanged node is judged again as soon as its watch is back.**
  After a watch gap, the list that ends it brings only the objects that
  changed. A node whose findings were held over the gap was judged again
  only at its next check, up to a minute later, and the pods listed
  with it were explained without it: a claim its driver calls
  inaccessible was named instead of the node whose filesystem turned
  read-only. Every object held over a stale watch is now judged the
  moment the watch gets through.
- **A failure keeps its start across a restart.** A failure read from
  its latest sign, such as the last liveness kill of a container, began
  at that sign after a restart. It now keeps the start it had, so the
  change it is blamed on is the same as without a restart.
- **A pod on a new node is judged when its grace ends.** A young pod
  on a node that joined minutes ago gets extra time before it is
  reported. kwatch now looks again when that extra time ends, so a
  workload whose pods never become ready is reported on time and not
  at the next unrelated change.

### Root cause

- **A locked table is no missing schema.** A line such as "error: report
  table is locked" or "could not obtain lock on relation" was read as
  "Likely cause: a database object the schema lacks", and "migration
  failed: could not obtain lock on table" as "its database schema does
  not match what the code expects". A line that says an object is
  locked, or that a transaction deadlocked, now names neither cause; a
  line that says a table does not exist still does.

- **One quick OOM kill after a long run is no limit too low.** A
  container that ran for hours below its memory limit, was killed, and
  was killed again soon after its restart is no longer told "its memory
  limit is too low for normal use". kwatch keeps one more run of each
  container's memory history and blames the limit for a kill soon after
  a start only when the run before was short too or sat at the limit.
  The "Raise the memory limit to 768Mi, half again above the limit"
  step follows the same evidence: it is given only when the limit is
  the cause.
- **A removed node names only the workloads it served when it went.**
  The workloads a removed node hands over across a restart are the pods
  on it and the pods that left it in the half hour before its removal.
  A pod that left days earlier and runs elsewhere is no longer among
  them.
- **A new node's warm-up is not its fault.** A node's network agent is
  not ready for its first minutes, so the pods placed there fail to set
  up their sandbox for a while. The node is blamed for those pods only
  when they are still not set up ten minutes after it joined or after
  its agent last started. A pod that started since its last sandbox
  error fails for its own reasons, and that old error no longer points
  at the node. A node made again under the name of a removed one is
  another machine: the old node's cordon or deletion is not named as
  the new node's change.
- **An image tag that is not in its registry is named.** When a pull
  fails because the registry answers "not found", the cause reads "Image
  web:1.8.2 is not in its registry, so deployment web-builder can't
  start its pods", for the workload and for the callers that wait on it.
  The pull failure is checked against the registry, the root's own pods
  are listed first, and the step to look at the pod names a real pod.
- **A tool's old failure is not blamed for a newer one.** A cause that
  began more than an hour after the failure it would explain is not
  linked to it, and a tool controller is matched to an object by its
  own name and part-of labels before a shared release label. An init
  container or sidecar is part of its pod, so it is never timed against
  it.
- **Memory limit first, log burst second.** A container killed at its
  memory limit is blamed on the limit even when an error burst in its
  log comes after; the burst is no longer the root while the pods are
  OOM-killed.
- **A helper that waits on an empty Service is not blamed without
  proof.** When an init container fails, nothing says why (its log is
  not readable, say), and a Service it calls has no ready endpoint, its
  failures stay grouped with no cause stated instead of blaming its own
  workload.
- **A registry is not blamed for pods that send no login.** When kwatch
  may not read events, a failed pull shows only its back-off, not the
  registry's answer. If every pod failing that way names no image pull
  Secret while healthy pods log in to the same registry, a missing
  login explains the failures as well as a registry fault, so no cause
  is stated. Before, the registry was blamed five minutes after the
  pulls began to fail.
- A chain of preemptions is blamed on the workload that began it: when a
  preemptor's own pods were preempted first, the incident names the
  first preemptor, and the message names each victim's own preemptor
  instead of counting them all under one. The link holds after the
  preemption finding ages out, read from the scheduler's own words on
  the preempted pod.
- Firm facts now settle two close causes: a NetworkPolicy created after
  another isolated the same pods only adds allowed traffic, so the first
  one is stated alone, and a policy created beside one that has stood
  unchanged since before kwatch's history is no longer blamed; a pod waiting after nodes were removed waits for
  the node its predecessor ran on; a candidate that began after the
  failures were under way, or that explains why the cause's own pods
  fail, is no longer offered as a second possible cause.
- A mount error that names the storage driver a node plugin registers
  now counts as evidence for that plugin.
- **A pod that got its address is not out of addresses.** A node is no
  longer told "has no free pod address left" for a pod that started
  after its last address error and then crash-loops on its own. A
  container that ran had its network, so the rule never explains its
  crash or probe.
- **A program's own "lookup" is not a DNS failure.** "session lookup
  failed: read tcp ...: i/o timeout" no longer blames the cluster DNS.
  Only a resolver's words count: "lookup db on 10.96.0.10:53: ... i/o
  timeout", "lookup db: i/o timeout", "no such host" and the like.
- "token lookup failed: i/o timeout" no longer blames the cluster DNS
  either: a resolver's "lookup NAME: i/o timeout" needs a host name
  after "lookup".
- A network policy is blamed for a call only when the log says the call
  got no answer, not when it was refused. A plain "timed out", as
  Python's socket or BusyBox wget write it, counts as no answer.
- A refused liveness probe no longer blames the probe's port when that
  port answered before: the container ran past its liveness delay
  without being killed.
- A node condition known only by name, such as KernelDeadlock, is
  blamed for pods on the node only when pods of two workloads fail
  there. One workload that crashes beside it fails on its own.
- **A pod named "...-webhook" is not refused by a webhook.** A webhook
  is named only by the API server's words ("failed calling webhook",
  "admission webhook ... denied"), never by a name that holds the
  word. A create refused for a named quota, with no webhook named, is
  the quota's.
- **A rate of node errors needs words of the node's kind.** A node with
  only network card errors explains a pod's crash, probe or
  unreadiness only when the pod reports a call that failed or timed
  out; one with only container runtime errors, only when the pod
  quotes the runtime. A crash of the pod's own, with or without
  output, is no longer the node's.
- **A failed garbage collection is not a full disk.** A node that
  reports ImageGCFailed, FreeDiskSpaceFailed or ContainerGCFailed
  explains a failed pull or create only when it says the disk has no
  space left. A pull refused with 401 or "not found" is no longer
  blamed on the node's disk. Evictions are blamed as before.

- The scorecard shows two coverage numbers: causes found upstream (93.1%
  of root cases in the current set) and failures that are rooted in the
  workload itself, with how many of them give a concrete failure. It
  also counts messages with a class-level "Likely cause:" line and
  messages that state the object's own condition, such as an expired
  certificate or a quota, without a cause sentence. A score within a
  rounding error of a confidence limit is now treated as on the limit.
- A Deployment whose progress deadline is shorter than the time its
  pods take to become ready now gets "the start budget is too short"
  as its cause once a ready pod shows how long a start takes, and
  keeps it until the rollout finishes. Before, a slow release that
  missed its deadline and then finished on its own flipped back to
  "the release" two seconds later, and the messages advised reverting
  it in Git. Now the cause stays put, points at the Deployment's
  progressDeadlineSeconds, and no revert or rollback is offered unless
  the release itself changed a probe. Until a ready pod has been seen,
  nothing changes: the release is still named. A pod that restarted is
  not used to measure a start, and a release whose new pods crash on
  their own is never called slow.
- When pods that fail at start-up share one error line, and that line
  names an external host (a database, queue or API) the pods cannot
  reach, the host is now the cause of all of them, including pods a
  liveness probe kills while they wait on it. Before, the pods killed
  by liveness could only be grouped by the shared error text, so one
  outage opened two incidents: a page that named the error line and a
  separate one for the unreachable host. Now it is one incident that
  names the host and quotes the shared error as its evidence. If
  kwatch's own check reaches the host, nothing changes.
- An init container that gives up and exits after calling a Service
  whose pods fail is blamed on the workload behind that Service, as
  its crash loop already was, when its log names the Service's
  address. Before, each exit was blamed on its own workload for a few
  seconds, which could page that workload on its own ("Cause not found
  yet") beside the backend's incident. Its "What kwatch checked" no
  longer says the Services it uses are healthy when one has no ready
  endpoints.
- A pod whose node selector or affinity no node meets is blamed on it,
  even when the scheduler names a taint first. The scheduler names one
  check per node, so tainted nodes hid the selector. Before, the
  message blamed the taint and said to add a toleration.
- A zone or node pool that starts failing no longer takes over a
  workload that was already failing more than 10 minutes before it,
  even when that workload's pods were recreated on the failing nodes.
  Before, an image pull refused for a missing Secret for days could be
  blamed on a node pool that ran out of pod addresses that evening.
- That also holds after kwatch restarts or the cluster wakes up and the
  workload's pods are recreated: a Deployment unavailable for days
  keeps its own issue. Before, the node pool took it over, its issue
  was closed as moved, and it was announced as new once the pool
  recovered.
- A node removed by a scale-down is no longer blamed for a workload
  that crashes with "exec format error" when the removed node had the
  same CPU as the node the moved pod crashes on: the image could not
  run there either. Before, a workload failing for weeks on arm64 nodes
  was blamed on the removal of one of them, and the node's quiet drain
  came back as a new page.
- An expired certificate is the cause of a failure only when the error
  says a certificate expired or is not yet valid, and the failure began
  after the certificate expired. Before, pods that ran fine past the
  date and then crashed on "certificate signed by unknown authority"
  were blamed on the expired Secret.
- A NetworkPolicy is blamed for a failure only when a call got no
  answer: a connect timeout, no route to the host, or a lookup no DNS
  server answered. A refused connection, a TLS error or a name that
  does not exist comes from a server that answered, so it no longer
  blames the policy created just before it.
- A probe on a port the container does not declare is no longer
  blamed when a pod of the same template was Ready through that probe
  before. The probe worked, so its port is not why it fails now.
- A pod with dnsPolicy None whose name servers include the cluster DNS
  Service asks the cluster DNS, and its resolver is no longer blamed.
  A client error that names nothing blames the pod's own name servers
  only when the failure began with the pod: a database link that broke
  after half an hour with the same settings is not the resolver's
  doing.
- A registry is blamed for a refused login, a rate limit or an error
  status only when it refuses at least two repositories, and not when
  a pod with the same credentials just pulled another repository from
  it. Before, two replicas of one image that a login may not read
  blamed the whole registry.
- A cause that takes over the failures of the backend it broke keeps
  its own reason. A node under disk pressure that evicts the only cache
  pod is stated as the node's disk pressure, not as the cache's failing
  backends, and a workload whose pods take over their Service's callers
  is stated for its own failure.
- A change made in the minute after the failures began, which the
  solver already counts as a possible cause for clock skew, stays on
  the record when the cause is that change: the message names the
  config edit or the node removal it blames. A scale-up, a taint or a
  deletion that followed the failure is still left out.
- A cached explanation is solved again when what it rests on moves: a
  finding reworded with fresh evidence, a new pod of the workload, a
  pod on the same node that starts or stops failing, or a replica that
  recovers. Before, 12 of the library's scenarios kept an older cause,
  level or confidence than a fresh solve, or a restart, gives.
- A request that fails validation ("invalid value for field quantity",
  "email is required") or a warning at start-up ("SENTRY_DSN not set")
  is no longer read as the workload's own invalid setting. "Invalid
  value for" and "is required" count only for a flag, a variable or a
  configuration value, and a setup line explains only a run that
  stopped within five minutes of its start: a run that served for an
  hour and then crashed is not blamed on a line its log held early on.
- A call to one pod of a headless Service by its stable name
  ("redis-1-0.redis", "redis-1-0.redis.shop") is a call to that
  Service, not to an endpoint outside the cluster: its failing backend
  is blamed.
- Two long errors that start with the same 80 characters, such as a
  Java exception class name followed by different hosts, or by a
  refused connection and a rejected password, are no longer one shared
  error that joins unrelated workloads in one incident.
- A name lookup that failed in Node's or redis-py's words ("getaddrinfo
  EAI_AGAIN redis", "Error -2 connecting to redis:6379. Name or service
  not known.") no longer blames a healthy dependency. A lookup no DNS
  server answered, or of a Service that exists, is left to the DNS.
- While kwatch cannot read Services or endpoint slices, an error that
  several workloads share is held back when it dials a ClusterIP or a
  short Service name ("dial tcp pg:5432"), as it already was for a
  ".svc" name.
- A setup error is read after a logger's timestamp ("2026-12-30T10:00:00Z
  FATAL ...") and in JSON lines, and the error field of a logfmt line
  (`msg="failed to start" error="..."`) is read with its message.
- Unrelated workloads that each run out of heap or crash natively
  ("JavaScript heap out of memory", "OutOfMemoryError: Java heap space",
  "fatal error: runtime: out of memory", "Segmentation fault") are no
  longer grouped as one shared error.
- The Service, endpoint or dependency that Python's requests and urllib3
  name apart from its port ("HTTPConnectionPool(host='redis',
  port=6379)") is read like "redis:6379".
- More setup errors are read as the workload's own: cobra's required
  flags, envconfig's required keys, Node's missing environment
  variable, Python's KeyError on an environment variable at start-up,
  Spring's unresolved placeholder and data source, .NET's empty
  connection string, the secret key Rails and Laravel need, a missing
  table or column, and migrations still pending.
- The API server's words for a failed conversion webhook ("conversion
  webhook for ... failed") or authorization webhook ("Failed to make
  webhook authorizer request") read as webhook errors again, and they
  rule out the admission webhooks they do not name.
- A tool's controller is the part of the tool that reconciles the kind:
  cert-manager's cainjector, Flux's notification controller and
  Kyverno's background controller are no longer blamed for
  Certificates, charts or policies they do not handle.
- An older Kyverno install that runs every controller in one
  Deployment, labelled for the project alone, is again the controller of
  its policies: their unobserved edits are told with its crash.
- A refused file watch ("System limit for number of file watchers
  reached", "watch ...: no space left on device") is not a full disk,
  and a full-disk error about a file outside the pod's claim mounts no
  longer blames the claim.
- A multi-attach error is traced to the claim of the volume it names,
  and pods that share a ReadWriteMany claim are no longer named as
  holding it. A node that still holds the attachment is found even
  while other pods on it run.
- A claim that is pending or being deleted no longer explains a pod
  that ran and crashed, unless the claim is full or the pod reports an
  I/O error on it.
- A StorageClass and a bound-elsewhere volume are blamed only from
  errors of a claim that still waits: a claim that is Bound, or errors
  from before its last phase change, no longer count.
- A claim of a WaitForFirstConsumer class that waits for its pod to be
  placed no longer blames a down provisioner; the provisioner is
  blamed once a node is picked or the scheduler binds the volume.
- An agent named by a pod's network error must set up the pod network:
  a storage driver's node plugin, or an agent the error's CNI plugin
  type does not name, is no longer blamed for it.
- A failed Helm revision that changed neither the workload nor what its
  pods use, and made none of its pods, no longer explains the
  workload's own crash.
- A snapshot whose deletion is stuck blames only a claim still being
  restored from it (Pending, with the source-protection finalizer), not
  one that is Bound.
- A finalizer is not blamed on a stopped controller while another
  controller that handles it runs.
- A custom resource's condition that reports its pods ("2 of 2 brokers
  are not ready"), or began after they failed, no longer becomes the
  cause of their failure.
- A custom resource's condition that waits for a workload it owns
  ("waiting for StatefulSet resource db-a to be ready") is not
  the cause of that workload's failure either. When its pods fail for
  a reason kwatch finds (a missing Secret), the resource's condition is
  told with that failure, not as a problem of its own setup.
- An unavailable StatefulSet or Deployment that a custom resource owns
  no longer names the resource as its cause when its pods crash with
  no cause found: the message says the cause is not found yet.
- A finished run whose end is in terminationTime, endTime or a Finish
  printer column keeps its final state without reading as a live
  failure.
- **A saturated dependency is still named after a restart.** After a
  start or a relist, a crash-looping container's failure dates from
  when kwatch looked. The metrics that show the workload it calls
  saturated are now read from when its pod turned unready, so the
  saturated workload stays the cause instead of the caller that names
  it in its log.
- **A silent pull blames no registry when events are unreadable.** The
  kubelet writes why a pull failed in an event. When kwatch may not
  read events, pulls that give no reason are no longer read as a
  registry that stays silent; the node's pull limit or a missing login
  Secret, when the evidence shows one, stays the cause.
- **A volume held on another node is found without its claims.** When
  kwatch may not read PersistentVolumeClaims, a claim it cannot see is
  no longer taken for a single-node volume, so a pod that shares a
  many-node claim is not named as the holder. The node is read from the
  attachments of the volume the Multi-Attach error names.
- **A missing issuer leads the message, not the Secret it should make.**
  When a pod waits for a Secret that a Certificate cannot issue because
  its issuer does not exist, and no mount event says so, the message
  reads "api is failing because clusterissuer corp-ca does not exist"
  instead of naming the Secret as the problem.
- **A wait kwatch did not see begin blames no scheduler shortage.** A
  pod that was already waiting for a node when kwatch began watching,
  after a late start or once its events expired, is no longer told
  "0/3 nodes are available: 3 Insufficient cpu" as its cause: what took
  the room, a node that left or a workload that grew, happened before
  kwatch looked. It reads "has waited one hour for a node" with the
  cause not found yet, and neither the waiting pod nor its workload is
  named instead, also for the Service the pod no longer backs. A pod
  that starts waiting while kwatch watches keeps the scheduler's
  reason, and so does the new pod of a rollout, which asks for room
  its own new template sets.
- **A node removed later is not why an earlier wait waits.** A pod that
  was waiting for a node before kwatch began watching is no longer
  blamed on a node removed after that: the removal cannot explain a wait
  that was already under way.
- **A node that ran out of memory before kwatch looked is no cause.**
  A node NotReady under memory pressure since before kwatch began
  watching, and a zone or pool of such nodes, is no longer told as the
  cause of the pods on it: what used up the memory is not known. The
  nodes are listed as low on memory and the cause is not found yet. A
  node that runs out while kwatch watches stays the cause.
- **A network agent out of pod addresses names its node.** A node's
  network agent that crashes with "failed to initialize ipamd: no IP
  addresses available" is no longer the cause of the pods beside it.
  Its words say the node has no pod address left, so the node is the
  cause of the agent and of the pods, also once the pods' own sandbox
  events have expired.
- **The creation of a pod or custom resource stays the cause after a
  restart.** kwatch does not keep these creations in its change
  history, so a short restart forgot them, and a failure blamed on a
  pod's creation, or on a chaos experiment created a minute before, lost
  its cause. The creations of the last hour are now saved with the
  detection clocks and restored after a downtime of up to five
  minutes.

### Delivery and providers

- A message too long for a provider keeps its fix command. Delivery's
  cut drops whole blocks before the fix and keeps the blocks, so the
  provider still fits the message with the fix whole; before, chat
  providers with a size limit lost the command. A message sent through
  the fallback keeps it too: the fallback notice moves before the fix.

### Security

- **An incident's own object names are not masked.** The entropy rule
  of `redact.entropy` no longer hides names of the objects in the
  incident, such as a volume named `csi-` followed by a long hex id.
- **Names of objects in the cluster are not masked.** The entropy rule
  kept only the incident's own object names: a VolumeAttachment, volume
  or node named only in an evidence line, such as `csi-` followed by a
  long hex id, still read `[redacted]`. Any name kwatch knows from the
  cluster now stays; secrets and tokens beside it are still redacted.
- Custom kinds named like credentials (tokens, passwords, OAuth codes,
  keys) are watched for metadata only, even with `rbac.mode=full`, and
  the dashboard never suggests a role rule for them. Its suggested rules
  ask for `list` and `watch` only, as the chart grants, not `get`.

- State encryption at rest is available (`state.encryption.enabled`); the key
  is in the Secret `kwatch-state-key`, read and updated by that name only.

- `/metrics` can require a bearer token (`healthCheck.metricsToken`), and
  `/health` no longer includes the leader's identity.

- Redaction catches secrets in unusual formats by entropy, with
  `redact.allow` and `redact.extraPatterns` for tuning.

- The image upgrades its Alpine packages at build time, so it ships
  Alpine's security fixes before a rebuilt base image is published. This
  fixes CVE-2026-140044 in BusyBox (`busybox` and `ssl_client` 1.37.0-r32).

### Performance and operations

- The `self-health` line's `goMemoryMiB` is replaced by `goHeldMiB` (the
  memory the Go runtime holds and has not given back) and
  `goReservedMiB` (the address space it ever reserved, Go's `Sys`, which
  is not resident and never shrinks). Alert on `goHeldMiB`.
- The alert-quality scorecard prints a stated-cause rate under the gate
  table: how often kwatch names a specific cause (495 of 855 labelled
  cases, 57.9%; 0 wrong), beside correct root, which also counts right
  fallbacks and right "no cause" answers. It is reported, not a gate.
  `accuracy.json` adds it as `statedCauseRate`.
- The scorecard's calibration levels count each case at the certainty
  its message tells. A cause that blames only the failing object itself
  never reads as "likely", so it is no longer counted at that level. The
  likely level is right 93.9% of the time (92 of 98), inside its band.
- New guide, `docs/air-gapped.md`: running kwatch without internet
  access. It lists every outbound connection and the setting that turns it
  off, shows how to install from a private registry, names the alert
  providers that can point inside your network, and says plainly that Pro
  needs the license server, by design, so one key cannot run on several
  clusters at once (up to 7 days offline, then Community).
- A cluster without internet access no longer logs an adoption telemetry
  error every hour. The first failure is logged once at info level, with
  how to turn telemetry off; repeats log at verbosity 2 and are still
  counted by `kwatch_telemetry_failures_total`.
- A least-privilege install no longer warns or reads degraded for the
  custom resources its role leaves out: kwatch logs one info line with
  their count and how to watch them (`rbac.mode=full`). A refused kind
  kwatch's checks need still warns and degrades `coverage`, named first.
  The list of refused kinds is no longer logged again at every retry.
- The refused-kinds check is no longer made once only. When RBAC
  changes while kwatch runs, a kind kwatch's checks need that becomes
  refused warns once and degrades `coverage`, and `coverage` returns to
  running when it is granted again. Optional kinds that change log at
  verbosity 2 only.
- With state encryption on, a state file reset (a schema change, a
  downgrade or an unreadable page) keeps the queued deliveries and thread
  ids it can open with the key. Before, every one of them was dropped. A
  value that does not open is still counted and dropped.
- A node whose machine was replaced under the same name is no longer
  told "kube-proxy stopped" before its new kube-proxy ever answered, and
  nodes that left the cluster are forgotten.
- Raising `state.maxSizeMiB` now keeps more history: the timeline, change
  and flight recording caps follow it in proportion, so 1024 keeps twice
  their bytes. Before, only an evidence cap that nothing used moved.
  `state.retention.evidence` is still accepted but changes nothing, and
  the docs now say so: an incident's log excerpts and termination
  messages are part of its record and stay as long as the incident.
- The memory figures in the docs match the tests: the 5,000-pod budget
  runs within the default 768Mi limit, with a live heap of about 51 MiB
  and a 190 MiB peak bound. The sizing tables say they are measured just
  after start, and that hours of churn grow the heap by about a quarter.
- A restart restores the whole last day of changes on a large cluster.
  Before, it restored only the newest 1,024 records, about 20 minutes at
  15,000 pods, and the changes cap of 8 MiB held about 8 hours there.
  The cap is now 32 MiB (about 30 hours at that scale) and a restart
  restores up to 100,000 records.
- A workload whose rollout failed keeps the revisions it served across
  a restart, so its rollback is still backed by evidence. A restart now
  restores up to 50,000 last-healthy records (2,048 before), those of
  the open incidents' workloads first, and a sighting after the restart
  adds to the stored revisions instead of replacing them.
- The memory history of up to 40,000 containers survives a restart
  (5,000 before). Past that, containers named by an open incident and
  containers that restarted are kept first. Before, the containers kept
  were the first 5,000 by name.
- The memory history is saved about 2 MiB at a time. With 20,000
  containers a save held about 120 MiB more memory; it now holds about
  10 MiB.
- A copy of a reset state file is deleted when it is larger than a
  quarter of the volume on a PersistentVolumeClaim too, using the file
  system's size. Before, only `emptyDir` volumes had this guard, so
  copies could fill a claim.
- Past 4,096 held objects, the timeline keeps the roots of open
  incidents first, oldest first, instead of the first objects by name.
  Past 4,096 detector waits, a restart keeps the oldest waits instead of
  the newest.
- Log sampling finds a pod's container through the pod, not by
  scanning every container of the cluster for each workload it reads.
- An error that lists hundreds of pods is signed in linear time: a
  40,000-character summary took six seconds, and now takes
  milliseconds.
- The Lease scan leaves the node heartbeats out of the list itself. In
  a cluster of about 10,000 nodes they used up the scan's pages, and
  the Leases of later namespaces were never read.

### Helm chart

- **More room by default.** kwatch's limits are 1 CPU (was 500m) and
  768Mi of memory (was 512Mi). The requests stay 100m and 128Mi. The
  release manifests match.
- The sizing presets fit their measured sizes. `profile: large` is 1280Mi
  with a 768Mi request (was 1Gi and 384Mi), since 20,000 pods measure
  about 477 MiB of live heap. `profile: standard` requests 512Mi (was
  128Mi). `profile: small` is documented for under 100 watched kinds and
  1,000 pods.
- The chart refuses values kwatch refuses at startup, instead of
  installing a pod that never starts: `config.state.maxSizeMiB` from 1 to
  255, `config.heartbeatMonitor.interval` from 1 to 29, and a
  `dashboard.sessionLifetime` outside 15m to 168h. The KwatchConfig CRD
  refuses `heartbeatMonitor.interval` from 1 to 29 too.
- The chart also refuses a `dashboard.auth.sessionLifetime` outside 15m
  to 168h or longer than `dashboard.sessionLifetime` (12h when empty),
  as kwatch does at startup.
- The `config.state.maxSizeMiB: 1024` example in `values.yaml` now comes
  with `persistence.size: 4Gi`. On the default 2Gi volume the file and its
  rewrite copy could need 2368 MiB.

### Upgrade notes

**Behaviour changes to check before upgrading**

- **Higher default limits.** kwatch's default limits are 1 CPU and 768Mi
  of memory. Check that a namespace LimitRange or ResourceQuota allows
  them. `helm upgrade --reuse-values` keeps the old 500m and 512Mi.

- **Larger presets.** With `profile: standard` the memory request is
  512Mi; with `profile: large` the limit is 1280Mi and the request 768Mi.
  Check that a ResourceQuota leaves room for them.

- **kwatch moves from a Deployment to a StatefulSet.** `kwatch.sh` and
  `helm upgrade` move a v2.0 install in place, with or without standbys:
  the StatefulSet's pods copy the state from the running kwatch, then the
  lead moves to them. With the release manifests and `kubectl`, follow
  [Moving from v2.0](docs/production-operations.md#moving-from-v20). The
  v2.0 Helm values `standby.*` and the variables `KWATCH_STANDBYS` and
  `KWATCH_STANDBY` still work; `standby.replicas: N` means
  `replicas: N + 1`, and the install notes say how to move the values.

- **`helm template`, Argo CD and Flux.** These cannot look the v2.0
  Deployment up. Set `migration.legacyDeployment: true` for one sync, wait
  until a StatefulSet pod is ready, then remove the value and sync again.

- **Automation that names `deployment/kwatch`** (scripts,
  `kubectl rollout restart`, `kubectl logs`, alerts on the Deployment)
  needs `statefulset/kwatch` or a pod name instead.

- **Uninstall deletes the state.** The StatefulSet's claims go with it
  (`whenDeleted: Delete`), so `helm uninstall`, or deleting the manifest's
  objects, removes incidents, history and baselines. v2.0 kept
  `kwatch-data`. Set `replica.pvcRetention: Retain` first to keep them.

- **`kwatch-data` stays as the copy to roll back to.** Nothing writes it
  after the move. A rollback to v2.0 by hand resumes from it, so whatever
  happened since is missing; `kwatch.sh` rolls back without that loss.
  Delete the claim once you no longer need it.

- **Release manifests on Kubernetes 1.23 to 1.26.** Delete
  `persistentVolumeClaimRetentionPolicy` from the StatefulSet and
  `unhealthyPodEvictionPolicy` from the PodDisruptionBudget before you
  apply them; these versions do not know the fields. `kwatch.sh` removes
  them and the chart leaves them out.

- **One replica and a lost node.** A StatefulSet never starts a second pod
  with the same name while the first one exists. When the node of a lone
  kwatch pod is lost, the next pod starts only once the old one is gone:
  the node answers again, its Node object is deleted, or the pod is
  deleted by force or by the out-of-service taint. A standby on another
  node keeps watching instead. See
  [Node failure](docs/production-operations.md#node-failure-the-real-monitoring-gap).

- **kwatch writes to its own pods.** New Roles, by name in kwatch's
  namespace: `kwatch-replicas` (`get` on its StatefulSet, `patch` on the
  pods `kwatch-0` to `kwatch-9` for the `kwatch.dev/role` label) and
  `kwatch-replica-disks` (`delete` on those pods and the claims
  `data-kwatch-0` to `data-kwatch-9`, to repair a stuck standby).
  `kwatch-replica-ca` is always shipped now. Each duty has a switch; see
  [What kwatch changes in its own namespace](docs/production-operations.md#what-kwatch-changes-in-its-own-namespace).

- **Outbound traffic outside the cluster is limited to HTTPS.** With the new
  default NetworkPolicy, kwatch reaches pods and Services inside the cluster
  on any port, plus DNS, the API server, kubelets and port 443 anywhere. An
  active probe, proxy, alert provider or heartbeat URL that is outside the
  cluster and uses a port other than 443 (SMTP, a custom webhook port) now
  needs `networkPolicy.extraEgressPorts` or `networkPolicy.extraEgress`. Set
  `networkPolicy.allowClusterEgress: false` to list in-cluster peers yourself,
  or `networkPolicy.enabled: false` to keep the old open egress.

- **Installer manifests no longer grant `*/*`.** `deploy/deploy.yaml` lists the
  resources kwatch reads. If you added your own resource kinds to the old
  ClusterRole, add them again. `deploy/deploy-no-secrets.yaml` also removes
  Secret reads.

- **The digest key moves to the Secret `kwatch-digest-key`.** It is created
  empty by the manifests and the chart (kept on `helm uninstall`) and filled on
  first start; an existing key in the state file is moved into it and removed
  from the file. The key stays in the state file only while RBAC does not let
  kwatch use the Secret. If the Secret is briefly unreadable on a later start,
  kwatch retries, then uses a per-process key without saving it, so Secret and
  ConfigMap changes made while it was down may show once.

- **Whole-line base64 log lines now show `[redacted]`.** A log line that is
  only a base64 blob is replaced in evidence and messages. Use `redact.allow`
  for a value that should stay readable.

- **A shared error longer than 80 characters gets a new name.** An open
  incident grouped by such an error was keyed by its first 80 characters
  and is now keyed by the whole error, so it may resolve and open again
  once after the upgrade.

- **`/metrics` token.** If you set `healthCheck.metricsToken`, update your
  scraper to send `Authorization: Bearer <token>`.

- **`/health` no longer names the leader.** Anything that read the leader
  identity from it should use the Lease.

- **State encryption is off by default.** Turning it on needs the Secret
  `kwatch-state-key`; the manifests and chart now ship it empty.

- **Before downgrading to v1.3.0 or earlier,** set
  `state.encryption.enabled=false` and let one compaction pass finish. The
  pass runs at start; it is done when the log shows `state file re-sealed`
  with `encrypted=false`. An older release cannot read sealed values and
  treats them as corrupt. Expect one round of Secret and ConfigMap change
  notices after a downgrade: the digest key moved to the Secret
  `kwatch-digest-key`, so the older release makes a new one.

- **Reinstalling with Helm under a new release name.** kwatch runs once per
  cluster. The key Secrets `kwatch-digest-key` and `kwatch-state-key` are kept
  on uninstall and keep their fixed names, so a reinstall under the same
  release name reuses them. Helm refuses a different release name in that
  namespace while they exist; add `--take-ownership` to adopt them.

## v1.3.0 (2026-11-29)

### Highlights

- **Quieter, more accurate alerts.** Fewer pages for problems that settle on
  their own, and clearer wording on the ones that matter.

- **A more accurate root cause.** The engine knows about 330 more failure
  scenarios, so the cause named in an alert is right more often.

- **Log error bursts count real errors.** Only error-level lines count toward
  a burst.

- **Ready-replica counts in early roll-ups.** Roll-ups say how many replicas
  are ready.

- **Accuracy scorecard.** Every stable release publishes `accuracy.json` and
  `sample-alerts.json` next to its assets.

- **Downtime is visible, and kwatch says when it is degraded.** The dashboard marks the hours kwatch was not running: hatched days with "6 h off" on the Overview's week chart (and its table), "Based on 5½ of 7 days of watching" under the week's numbers, and a "kwatch was not running from ... to ..." marker in Activity and issue timelines. `/health`, `/api/status` and the kwatch page always show the `heartbeat` component (not set up is information, not a failure). When one of its own parts stays degraded for 10 minutes (kubelet reads, refused kinds, pod logs (an optional permission you never granted stays quiet; only one lost after it worked is told), the state file, an alert channel, heartbeat pings, API throttling, decision lag, unsent alerts), kwatch sends one low-priority message, updated in place at most once per 10 minutes (the newest reason is never lost), and "back to normal" when it recovers: never paged, at most 6 a day, route reason `kwatch_degraded`, off with `app.disableSelfAlerts`.

### Dashboard

- **The Issues page splits the active list into tabs**: Needs attention
  (first), Ongoing (open over a day, unchanged), Cleanup (leftovers) and All
  active, each with its count (`/api/incidents?bucket=`).

- The Overview says what changed since your last visit, always shows every
  urgent issue (up to eight, then "+N more urgent"), and leaves out "Nodes
  with the most issues" when it shows no pattern.

- An issue page says a check's fact once (in Why?, not again under What
  kwatch found), and the "What should I do?" label no longer wraps.

- The sign-in lifetime is configurable: `dashboard.sessionLifetime`
  (chart `dashboard.sessionLifetime`, `KWATCH_DASHBOARD_SESSION_LIFETIME`)
  takes a duration between 15m and 168h (7 days); the default stays 12h.
  `dashboard.signInHelp` (chart value, `KWATCH_DASHBOARD_SIGNIN_HELP`)
  adds plain text above "How to get the password" on the sign-in page,
  such as where your team keeps it; it is escaped, never HTML, and at
  most 500 characters.

- Issue pages name the cluster above every command to copy ("Run
  against cluster prod-eu — check `kubectl config current-context`
  first"), use one `kubectl` flag order (verb, object, `-n`, flags),
  say in **Why?** what kwatch's own check between two causes decided,
  quote what Kubernetes said last when **What's wrong?** has nothing
  beyond the title (else leave it out), never repeat the title three
  times, show the acknowledge command once, say why an Urgent or Needs
  attention issue is not sent yet, and group the same timeline note
  about several objects into one row with a count.
- Settings is one item in the side bar (and the phone's top links) that
  opens its own page (`/settings`): Theme (System, Light, Dark), Text
  size, High contrast, Times (Local, UTC) and Browser alerts, which show
  "Alerts on" beside the item when active (moved from View options; the
  second rows per page control is gone). With times in UTC a short time says "UTC";
  times not from today carry their date (chain of events, releases).
- The kwatch health page has a setup checklist (cluster name,
  heartbeat, an alert channel, Secrets watched, permissions), the same
  words for what it watches (watched, read, blocked), and "Last cluster
  check" agrees with "Finished reading the cluster".
- On an iPhone, Browser alerts explains Add to Home Screen instead of
  "This browser can't show notifications". The phone's links all show
  under one name each ("kwatch health"), "Search tips" says so, and an
  unknown address says "Page not found".
- The dashboard gzips pages, scripts, styles and JSON for clients that
  accept it (`Vary: Accept-Encoding`; ETags and `304` still work); the
  live stream is never compressed.

- A release whose new revision serves every replica is no longer "failed" or "down" for an incident that already ended: a forward release that fixed an earlier break is what serves now.
- A change links to where it came from: "Source: Argo CD app shop · commit 1a2b3c4 · image api:1.5", in "What changed just before", on the release line of Why? and on a blamed change's proof. Built only from what the objects carry: the GitOps application kwatch already names (linked when the new `app.gitOpsLinks` setting gives its web address, e.g. `argocd: https://argocd.example.com/applications/{app}`), the `org.opencontainers.image.source` and `.revision` annotations on the workload or its pod template (a commit is linked on github.com, gitlab.com and bitbucket.org; elsewhere the repository is linked and the revision is text; invalid values are ignored) and the image (linked on Docker Hub and Quay only).
- Why? on an issue without a cause lists what kwatch checked for that issue and found fine ("its node is healthy", "its ConfigMaps and Secrets are there and did not change", "nothing near it was changed in the 30 minutes before it started") and what it could not check ("kwatch cannot read pod logs here."), instead of "kwatch checked 3 things and could read them all". A possible cause gets the same list as "Also ruled out: …". Nothing checked shows no list.
- "What changed just before" says under each change why it is listed, from the links kwatch already holds: "The failing pods mount this ConfigMap", "This is the workload's own template", "This Service routes to the failing pods", "This is the node the failing pods run on". A change with no known link says nothing.

### Incidents and messages

- Scheduled operations: kwatch remembers the mass scale-downs and
  scale-ups it saw (saved with its state, at most 32 over five days). One
  that comes back within 30 minutes of the same time of day on at least
  2 of the previous 3 days is scheduled: what it explains (nodes it
  switched off or removed, workloads it scaled to zero and what depends on
  them, their pods and endpoints) is held without a message until 15
  minutes after the next scale-up is over, and each operation costs one
  low-priority digest line ("Scheduled scale-down at 18:02 UTC (seen at
  this time on 3 of the last 3 days): 27 workloads, 4 nodes."), which also
  replaces the wake-up line in the morning. The first days behave as
  before; a crash with its own cause, and anything that did not come back
  after the scale-up, are told as usual. A routed workload a planned
  scale-down set to zero and the following wake-up left there is now told
  15 minutes after that wake-up was over.
  What such a hold tells hours later states its real age at that time: a
  node held overnight "has not reported for 13 hours", not the two
  minutes it had when the scale-down began.

- kwatch says "unknown" rather than guess: a cause at "possible" with a
  close rival, or with nothing corroborating it (no counterfactual check
  and no proof for it), is no longer named as the cause. The message
  states the symptom and "kwatch could not confirm a cause", what kwatch
  checked, and only its closing line names the candidate (or both
  candidates of a tie) as a possibility. "Two possible causes" leads are
  gone; Community tells no cause category for such an incident, and its
  Pro line promises no fix. The incident and the dashboard keep the
  candidate.
  The scorecard counts such a cause as no cause stated, and reports two
  lines next to its gates: "Wrong cause stated" and "No cause stated"
  over the labelled cases, so the trade-off is visible.

- A failure that returns within an hour of the resolve
  (`ReopenWindow`) still reopens the same incident ("failing again"); one
  that returns later is a new outage: a new incident linked to the old
  one as its previous, so an unrelated outage hours later is not one
  more message in an old thread. Within two hours of a page
  (`RepageWindow`) it still notifies instead of paging again. Chat
  threads are kept for the reopen for an hour after the resolve.

- A CPU-architecture pin for a workload a GitOps controller or Helm
  deploys says to set the nodeSelector in Git or the Helm values, like
  the multi-arch image step, instead of a `kubectl patch` the next sync
  would undo.

- An announcement's incident record is written before the announcement is handed to delivery (which keeps it in its outbox at once), so kwatch killed in that moment no longer restores the incident as not announced and announces it twice. Only that incident's record is written then; the others stay as last saved.
- After a restart, a failure joins its incident quietly only when the same object failed with the same reason before: an object that failed for another reason, while another member had this one, is noted as a new member. The state file gains an optional field, read as empty from older files.
- An issue only a listing announced keeps the chronic reminder back-off until a message of its own reaches chat; a lowered tier, which only the pagers hear, no longer counts as one.
- An incident that came back into scope (a maintenance window or silence ended) is announced within 30 seconds; the scope is no longer asked about every out-of-scope incident on every loop wake.
- A cause revision that merges a settling incident into another no longer leaves a node-outage group or a crash gap pointing at the merged incident.

- A title never tells a pod's health check as another object's: only a workload, its pods or containers lead with a readiness, liveness or startup check, so a node is no longer "not ready: its readiness check (/readyz on port 8081) answers HTTP 500".
- A group's title leads with what its cause reaches: an object of another namespace grouped beside it (an expired TLS Secret of another app) no longer heads a group of webhooks whose Service has no endpoints.
- The recovery of a group of workloads failing with one shared error speaks of its workloads ("cart in shop and five other workloads are healthy again"), never of an object a listing named earlier, and never names the error by kwatch's internal key ("Last affected: failure-signature …").
- A recovery says "rolled back" by what the fix did, not by its revision number: `kubectl rollout undo` and a GitOps revert give the template they bring back the next revision number, so a fix that sets the blamed fields back to their old values, or that the history calls a rollback, is "rolled back to the earlier version (now revision 4)". The numbers decide only when the content cannot tell (a lower revision is a rollback, a higher one "rolled out revision N"); "a new revision fixed it" is said only when the fix set the blamed fields to new values after a revert.
- A workload blamed on its rollout that now only says it is scaled to zero (or paused with an edit) gets no "Revert the change in Git" or rollback step.
- The replica count no longer borrows one pod's wait: "has no ready replicas (0 of 2)" instead of "... for three hours".
- Fix steps: a multi-CPU rebuild is pushed under a new tag (`<tag>-multiarch`) and the workload is pointed at it; the existing tag is never overwritten, and no build step is offered without the image. The grep of a controller's pods keeps only the header of the listing it reads (`NAME` or `POD`), with no word to replace. No step reads a Secret: the pods' specs are searched for where they use it and which keys they expect. A finalizer that no controller in the cluster handles gets a patch that drops only that finalizer from each held object, and a webhook configuration whose Service is gone (or that serves nothing and matches no object) gets a delete step; both only for a cause at least likely, and both labelled as changes. The finalizer patch is a JSON patch that first tests the finalizer is still where kwatch saw it, so a list another controller changed since is refused, not rewritten from kwatch's copy (the step says to read the list again then). The webhook delete needs proof that nothing needs the configuration (its rules match no object that exists now, or it is a leftover of its controller's absent backend), not only a missing Service, and says that its checks or changes stop applying and to reinstall the controller instead if it is still wanted. A workload a GitOps controller or Helm deploys is pointed at the rebuilt `-multiarch` tag in Git or its Helm values, not with `kubectl set image`, which the next sync would undo.
- The check for an expired certificate no pod or Ingress uses says so, and that an app reading it through the API is not counted, instead of "0 means nothing does".
- An issue a roll-up or startup summary named is introduced at most once in its whole life, also across restarts and after it resolves and reopens, and never with the content its last own message already told. A restart that only counts an issue as unchanged no longer owes it an introduction. The state file gains optional fields, read as empty from older files.
- Reminders: an issue backs off (a day, 3 days, a week) only while it has no message of its own; after that it is reminded weekly. An introduction or a lowered page tier no longer restarts the back-off. A problem unchanged for 30 days is reminded at most every 30 days, counted from its latest news or, without any, from when it began. Nothing is reminded inside the restore grace after kwatch starts.
- A restart no longer writes "joined" notes on an issue's timeline for the members it had before the restart.
- The digest lists a problem that began more than 7 days ago and did not change in full once a week; the other digests only count it.
- The first messages after a start wait up to 10 seconds for the Ingresses and HTTPRoutes to be listed, so they carry the dashboard link, and "dashboard links off" is no longer logged before those routes are listed. HTTPRoutes are discovered, so the wait also lasts until the first discovery has run (unless HTTPRoutes are turned off): before it, an HTTPRoute counted as listed at once.

- A message that blames or lists a change adds one line linking it to its source when an address is known: "Source: Argo CD app shop · commit 1a2b3c4" (the GitOps app only with `app.gitOpsLinks`; the commit from the `org.opencontainers.image.source` and `.revision` annotations). Providers without links write "label: address"; the short note never carries a link, and Community messages none.
- The evidence of a Pro message about an issue without a sure cause (Teams, email, the generic webhook's `evidence.checked`) says what kwatch checked for it, at most five items ("kwatch checked: its node is healthy; its image shows no pull errors and did not change; nothing in shop was changed in the last 30 minutes.", or "Also ruled out: its node and its image." under a possible cause), and what it could not check ("kwatch cannot read pod logs here.").
- Changes now record the repository and commit a CI or GitOps tool set on the object; the state file gains two optional fields, read as empty from older files.

- Leftovers of one removed controller found by different detectors are one Low issue too: a disruption budget that selects nothing by the gone workload's labels, an autoscaler whose target Deployment is gone, a Helm release stuck uninstalling (Low after a day with none of its workloads left), an expired certificate named after it and objects stuck on finalizers of the API domain its webhooks serve join its webhooks' issue, rooted at the gone workload, else its Service, else its release ("Leftovers of removed controller …: N objects"). Two groups named after one operator are one. Workloads of one namespace scaled to 0 for over a day while routes still reach them are one Low issue for the namespace that lists them. A live failure never joins.
- An old Low group of leftovers stays Low when a younger object stuck on the same controller joins it, after a restart too: no "material change" is sent. A leftover that flips between Info and Warning is not a rise; a live failure joining the group still raises it.
- Early roll-up and summary lines say how many replicas are ready when that
  is known: "api in billing has had no ready replicas (0 of 2) for three
  minutes" or "has had only 1 of 3 replicas ready for three minutes".

### Detection

- New detection reasons start on trial. A reason new in this release
  waits for the digest, whatever its severity, until a release on real
  clusters shows it is worth an interruption; another finding of the
  same incident still raises the tier as usual. On trial now:
  `NodePodNetworkConflict` (it notified before; now a digest line unless
  something else fails with it), and the digest-only `DeploymentPausedEdit`,
  `PodNameTaken`, `ReplicasFlapping`, `LogServiceMissing` and
  `PodBlocksDrain` (no change). `HelmReleaseFailed`, `HelmReleaseStuck`,
  `SnapshotCreationFailed` and `SnapshotContentMissing` keep notifying.
  A test fails on a reason that declares neither a trial nor a promotion
  (docs/contributing-detector.md).

- Two inventory ordering races are closed: a prober's withdrawal applied
  after a watch removed the object no longer brings back an empty entity
  (a Lease, for example), and the ConfigMap join decides again on its
  next pass whether another source still describes an endpoint it let
  go, so an endpoint nobody describes any more is removed.

- Fixed: a kind kwatch cannot read no longer holds back unrelated
  findings. A detector names the findings that depend on a kind that is
  not synced, and only those are kept as unknown; it asks only when a
  referenced object is actually missing. Before, a PriorityClass or
  RuntimeClass that never synced kept every Deployment, Job and CronJob
  finding open after recovery, and with `watch.secrets: false` an
  Ingress or pod finding never resolved. A new outage of the same object
  waits out its own grace instead of reusing the old episode's start.

- Fixed: a kind whose access was revoked after it synced counts as not
  synced for "does not exist" findings until a relist succeeds: an
  object created meanwhile is no longer reported missing from the frozen
  cache.

- Fixed: a Lease both the metadata watch and the Lease scan report keeps
  its entity, relations and history when the scan stops reporting it
  (released, no longer renewed); the scan withdraws only its own data and
  removes a Lease only when no watch lists Leases or it is deleted. A
  Lease handed to a holder whose pod is unknown drops the edge to the
  former holder.

- Fixed: an external endpoint named only through a ConfigMap leaves the
  model once no pod reads it; one the dependency prober still probes is
  left to the prober.

- Pods that keep failing to get a network on one node after its start-up window are one incident for that node, not one per workload: the node's network-plugin finding begins at its pods' first failure, not their latest retry, so the pods are no longer read as failing before the node. A pod network setup failure on a node younger than `kube.YoungNodeWindow` never pages (level `young-node-network`).

- Fixed: a disruption budget that selects no pods is a digest line again,
  never a message of its own, and is dated by the cluster: from when its
  `DisruptionAllowed` condition turned False, not from kwatch's first
  sight of it, so a budget empty for years is not sent as new after
  every restart. A budget whose selector matches the template of a
  workload scaled to zero is not reported. That condition is also False
  for a budget that had pods and never allowed a disruption
  (minAvailable 1 on one replica), so when kwatch saw the last pod go,
  the budget is dated from then, not from the older condition.

- Fixed: a CRD conversion webhook whose backend Service is gone or has
  no ready pods is informational (a digest line, grouped with what the
  same backend left behind) and dated from the Service's deletion or
  the backend's scale-down; a client that fails on a conversion is still
  explained by it. Admission webhook backends are dated the same way.

- Fixed: three control-plane probe failures within minutes page as a
  restart loop only when each outage lasted longer than a lost probe
  (45 seconds); shorter ones are a warning.

- Fixed: completed Job and CronJob pods and evicted pods (phase Succeeded
  or Failed) no longer count as failing pods on a node, nor end the
  hold of a whole pool gone silent.

- Fixed: a pod whose hostPort is taken on its node is no longer a node
  pod-network conflict, and "address already in use" makes one only
  when two pods report it.

- Fixed: `Accepted=Unknown` and `Programmed=Unknown`, and the short wait
  for an unclaimed object, apply only to Gateway API objects.

- A Workflow or other run that ended in a failed phase is dated by its
  own finish time and quotes the `status.message` it ended with ("Reports
  phase Error: child 'x' failed").

- An autoscaler whose `scaleTargetRef` names an API version the cluster
  does not serve (such as `apps/v2`) says so.

- **Newer restart semantics are not read as crashes.** A container
  restarted by its own restart rule (`restartPolicyRules`, operator `In`)
  on the exit code it exited with is not a crash loop, unless it keeps
  ending that way within seconds of each start; a memory kill is always
  reported. Containers stopped while a `RestartAllContainers` rule
  restarts the pod (condition `AllContainersRestarting`) are not
  reported. A native sidecar that runs but has not passed its startup
  probe yet keeps its pod from counting as stuck Pending within that
  probe's budget. A crash loop is held through the runs between crashes
  for twice the last run (up to 5 minutes), so on a kubelet with a short
  `crashLoopBackOff.maxContainerRestartPeriod` a container that crashes
  every minute stays one crash loop instead of clearing on every run.
  Messages name a failing sidecar or init container ("has a sidecar
  container proxy that keeps crashing") and say to look at it, not at
  the app.

- **Failed or stuck Helm releases (Pro, `core.workloads.rollouts`).** A
  Helm release whose latest revision is `failed`, or has stayed
  `pending-install`, `pending-upgrade`, `pending-rollback` or
  `uninstalling` for 15 minutes, is reported ("Helm release service-b in
  shop has failed to upgrade or roll back at revision 12"), at notify
  level, never paged. kwatch reads only the labels Helm writes on its
  release Secrets, through a metadata-only watch (the release payload is
  never fetched; no new permission). Steps: `helm history`, `helm status`
  and `helm rollback <release> <last deployed revision>`, marked as a
  change, with the note to change it in Git when a GitOps controller
  manages the release. With `watch.secrets: false` releases are not
  watched. A `deployed` or `superseded` release, or a pending one younger
  than 15 minutes, raises nothing.

- **Memory context on OOM kills and memory evictions.** From the usage
  history kwatch already keeps (hourly peaks for 24 hours and the last
  runs): which limit was reached (the container's own or the node's),
  how much history there is ("in the last 5h, all the history kwatch
  has"), a run that stayed near one level, how many hours came near the
  limit, where the last runs ended, the request beside the limit, and for
  a node kill or a memory eviction the node's requested and used memory,
  its biggest users with their requests, and the victim's use against its
  request. A container killed before its first reading says so in the
  Proof tab and nothing is invented.

- **Observed sizing at failure time.** On a kill by the container's own
  limit the message states the peak against limit and request over the
  history kwatch really has, and when the peak is at the limit that the
  real need is not known. The Pro memory fix is checked first against the
  namespace's LimitRange maximum, ResourceQuota `limits.memory` room for
  every replica and the largest node; a value the cluster refuses is not
  offered and the step says what blocks it; kinds kwatch cannot read are
  named. The fix line names a LimitRange that already caps the limit.

- **CPU at its limit as probe evidence.** A probe that fails while its
  container runs at its CPU limit (90% of it, even when lightly
  throttled) says so: "Liveness timed out while the container used 198m
  of its 200m CPU limit". No line when the container is under its limit;
  the throttling finding itself stays silent.

- A log error burst counts only error-level lines. A line with a level
  (logfmt `level=`, JSON `level` or `severity`, a klog prefix, an `ERROR`
  token) counts only at error, fatal, panic, critical, alert or emerg; a
  line without one still counts words such as error or failed, but not
  empty fields such as `error=null`. A quiet workload needs at least 40
  lines in a window to count as a burst.

### Root cause

- An incident still open across a restart keeps the change it blamed, however old: besides the last day, a restart restores up to seven days of changes for the entities of open incidents and their namespaces (at most 64 per entity and 4,096 in all), and drops them when the incident resolves. A rollback of a rollout older than a day is credited as a rollback again, not as a new change.
- One incident when a shared dependency is removed: when at least three workloads (`RemovedDependencyMinWorkloads`) begin to fail within five minutes (`RemovedDependencyWindow`) of the deletion of a Service that their own errors name, in any client's words ("UnableToConnect on cache.data:6379", "getaddrinfo ENOTFOUND cache.data", "lookup cache.data.svc.cluster.local: no such host"), the removed Service is their one cause (new `dependency-removed` row). The message leads with it ("Service cache in data was removed at 10:15 UTC; 27 workloads that use it are not ready"), it pages at most once and recovers once; a workload that fails for its own reason keeps its own incident. Previously each caller could open its own incident, or blame an unrelated Service that only its configuration names.
- A connection error that names a cluster Service by its `name.namespace` host is about that Service, deleted or not, never an external endpoint; a deleted Service a failing pod's own log names (the probe log line, which outlives the readiness events that quoted it) explains it like one its events name; and a Service that only the configuration names, already missing while the pod ran ready for five minutes or more, no longer explains the pod turning unready later.
- A workload change is blamed for its pods only when it rolled out what they run: an edit of only the replica count or the pause starts no revision, and pods whose ReplicaSet neither was created nor became the current revision since the change (pods restarted or rescheduled onto new nodes at a cold start) are not the change's doing.
- A cordoned node is named for an unschedulable pod only when the pod would fit it with the cordon lifted: the node's allocatable CPU and memory minus what its running pods request cover the pod's requests, and its taints, node selector and required node affinity allow it.
- A Service that only the pods' configuration names and that does not exist is no longer blamed when their own errors name another Service they call and not that one: the failure points at that dependency.
- A node removed just before a workload's replacement pods began crashing on nodes of another CPU, when the workload's pods ran on it, is the cause (new `node-removed-arch` row), above the image's own CPU fault.
- A node removed before a restart stays a cause after it: its saved deletion now names the owners of the pods that ran on it, so a workload whose replacement pods fail after the restart is still tied to the removal.
- Every rule name constant lives in `rule_names.go`, and a test keeps it so.
- A link that ends is a change kwatch can blame. When a Service stops routing to a workload, a NetworkPolicy stops covering one, a workload stops mounting or naming a ConfigMap, Secret or volume claim, or an Ingress, route or webhook stops pointing at a Service, and the link stays gone for a minute, the object that held it records the change ("network policy orders-egress stopped covering orders"). It counts against the change history caps, is listed among the changes next to a failure and on the issue page with why it is shown, and a policy that stopped covering a workload is blamed for its connection failures. Links of pods, containers and node assignment, and those of a deleted object, are never recorded.

- StatefulSets and DaemonSets get the same rollback suggestion as Deployments: `kubectl rollout undo statefulset/<name> --to-revision=N` to the ControllerRevision before the newest, only for a cause stated at least likely and only when a ready pod of that revision shows it served; GitOps and Helm-managed ones are changed in Git or rolled back with Helm. ControllerRevisions are now watched with their revision number (status mode, the saved template dropped from the cache); the RBAC rules are unchanged.

- The engine knows about 330 more failure scenarios, each a labelled case in
  the scenario harness, so the cause named in an alert is right more
  often.

### Delivery and providers

- New provider: ServiceNow (`alert.servicenow`). One incident per kwatch incident through the Table API: kwatch finds it again by `correlation_id` before it files one, so a retry, a restart or a reset never files a duplicate; updates are work notes; a resolve sets the resolve state, resolution code and notes, and a failure within the reopen window reopens it. Basic or OAuth client-credentials authentication, urgency and impact per tier, assignment group, caller, category and extra columns. See docs/providers.md.

### Security

- The incident timeline and the audit root cause now redact credentials
  and e-mail addresses in the text they keep, such as Kubernetes event
  messages an application wrote.

### Performance and operations

- The scorecard's staging day places each scenario by a hash of its own
  name in a fixed day of 1,024 slots of 9 minutes, so adding a scenario
  no longer moves the others; scenarios that fail the same shared part
  of the cluster (DNS, scheduler, API server) are at least three hours
  apart, and a scenario that loads the API server is fixed with the
  rest of its probes.

- Replica-count-only edits (an autoscaler's) are kept apart in the
  change history, cluster-wide and per object, so they no longer push a
  rollout or config edit out; scale-to-zero, wake-up and flapping
  checks still read them.
- The scheduling-fit check no longer lists every pod of the cluster for
  each unschedulable pod; it counts them.

- The state file is given back while running when it is half empty. A
  rewrite was blocked for ever once an earlier one had left a large file,
  even after the data shrank (a 182 MB file holding 82 MB of data was never
  rewritten). The guard now follows the data, and a file from before it was
  kept allows one rewrite that records it. At log level 2 each pass says why
  a rewrite is "not due". The state is unchanged on disk apart from one new
  key in the file's meta bucket.
- The `state compaction pass` line has the bytes of every bucket
  (`incidentsBytes`, `baselinesBytes`, `timelineBytes` and so on) and
  `oldestTimelineAge`, how far back the timeline reaches: the 32 MiB cap, not
  the 7 days, sets it under churn. Baselines and fingerprints are already
  pruned by their writers (a workload gone for 7 days; a complete snapshot
  every 5 minutes); the bucket comments now say so.
- The start-up edition peek no longer walks every page of the state file (3
  seconds cold on 180 MB); the real open still checks the file, and an
  unreadable file reads as not Pro.
- The chart's and `deploy/deploy.yaml`'s memory request stays 128Mi (limit
  512Mi) so upgrades with an older 128Mi limit keep working; raise it to
  256Mi or more with the limit on bigger clusters. docs/production-operations.md sizes memory by watched kinds, says
  to use 768Mi above 200 kinds, and explains that page cache counts in the
  working set but can be reclaimed, so alert on Go memory.
- The alert-quality scorecard has a noise budget: "Messages per day
  (scheduled-operations replay)" replays a week of a cluster scaled down
  every evening and up every morning, with one real crash, and fails when
  its busiest day sends more than 4 chat messages (measured 3;
  docs/production-goals.md says how the target was chosen). The report
  also shows the headroom left on "Messages per incident (most)", now at
  its limit of 5.

- Every stable release publishes the root-cause accuracy scorecard
  (`accuracy.json`) and sample alerts as Community and as Pro
  (`sample-alerts.json`) next to its assets.

### Helm chart

- Optional `priorityClass`: with `priorityClass.create: true` (off by
  default) the chart creates a PriorityClass (`priorityClass.name`, value
  1000000, `PreemptLowerPriority`, never the global default) and the pod
  uses it, so the pod that reports failures is not the first one evicted
  under node pressure. An explicit `priorityClassName` still wins.
  The created class is named `<fullname>-<namespace>` by default, because a
  PriorityClass is cluster-wide; `priorityClass.name` overrides it. The
  control-plane Lease Role and RoleBinding in `kube-system` carry the
  namespace in their names too, so one release name can be installed in two
  namespaces.

### Upgrade notes

- **Control-plane Lease Role renamed.** The Helm chart and `deploy/deploy.yaml`
  now name the kube-system Lease Role and RoleBinding
  `<fullname>-<namespace>-control-plane-leases` (it was
  `<release>-control-plane-leases`). Helm removes the old pair on upgrade. If
  you apply the plain `deploy/deploy.yaml`, the old Role and RoleBinding stay in
  kube-system; delete them:
  `kubectl delete role kwatch-control-plane-leases -n kube-system` and
  `kubectl delete rolebinding kwatch-control-plane-leases -n kube-system`.

## v1.2.0 (2026-11-12)

### Highlights

- **Evidence (Pro).** kwatch runs the read-only look a message used to suggest and shows the result: pod state, logs, events, memory, node, Services, rollouts and more.

- **The dashboard is rebuilt as an incident view** with four pages: Overview, Issues, Activity and kwatch.

- **Community and Pro are split more clearly.** `/metrics`, readiness probe failures, shared-factor causes, some pod reasons, fix commands, recurrence lines and the text `/status` page are Pro; a Community message names the category of a cause, never its object. Pro is free during early access.

- **Stable problem titles, and settled before alerting.** Every incident has a title written when it opens, and an incident that recovered or moved before anyone was told counts as no page.

- **Real links in messages.** `Open in dashboard` and the other dashboard labels are clickable links in every provider with link markup.

- **Browser notifications with the dashboard closed.** Turning notifications on in the dashboard subscribes the browser to Web Push: kwatch sends each change itself, encrypted for that browser, and every notification stays on screen until closed, so macOS shows it.

### Editions

- Community Pro line: it says "how to fix it" only when Pro has a fix, otherwise "how to check it", and it promises a change only when one is known.

- Community: fix commands, recurrence lines and the text /status page are
  Pro; the Pro-checks notes no longer count problems already alerted. A
  Community alert drops the "what to do" steps, the "To check ..., run
  kubectl ..." line, the "Fix: ..." line and the "This is the Nth time
  this week" / "It fails every ..." lines; where Pro would say how to fix
  it (or how to check it, when Pro has no fix), the one Pro line adds
  "Pro shows how to fix it, free during early
  access: kwatch.dev/pro" (app.hideProHints removes it). /status answers 402 with "The /status page is part of
  kwatch Pro. /health stays available."; healthCheck.statusEndpoint on
  Community is reported as an ignored Pro setting (`ui.status`). A
  readiness finding is counted once per pod, and not when the pod already
  crashes, never starts or runs on a node that is not ready.

- Community: the root cause is told by its type only. A Community message
  says what is failing and the category of its cause, never the cause's
  object, change, image, version or wording: "service-b in shop keeps
  crashing because config map checkout-flags changed shortly before"
  becomes "service-b in shop keeps crashing. Most likely cause: a config
  change." with the Pro line "Pro shows which one and how to fix it (or how to check it), free
  during early access: kwatch.dev/pro" (or "... and the proof." when Pro
  has no fix to show). A cause below the high level says "Possible
  cause: ...". Digests, roll-ups and grouped recoveries list Community
  incidents by the same cause-free lead. app.hideProHints removes the Pro
  line; "Most likely cause:" stays.

- Community: "Caused by" lines are Pro. A Community message no longer
  names the open incident that caused it ("Caused by" or "Likely caused
  by"), and says that the cause is not clear where it did before.

- Fixed: a Community resolve at the still-broken cap now says "kwatch
  stopped watching this after 2h; it is still not healthy, so check it
  yourself." as Pro does, instead of reading as a fix.

- Community: a namespace outage message no longer names the change its
  workloads share ("Shortly before, ..."); the shared node stays.

- Community no longer restores baselines and change history after a
  restart (as documented): it starts from a fresh baseline and writes no
  history for a later restart.

- dashboard.enabled on Community is reported as an ignored Pro setting
  (`ui.dashboard`, in the startup warning and /status), whether it is set
  in the file or with KWATCH_DASHBOARD_ENABLED.

- Community counts, in memory and only in the cluster, the Pro findings it
  does not show, and reports them in a startup notice and in at most one
  "Pro checks found N issues today: ..." notice a day, sent when Pro
  findings it does not show were found today and some are new since the
  last notice, so findings that appear after the startup notice are
  mentioned too. The notices are low tier and never page. The last notice
  is kept in memory: a restart may send one more the same day. Alerts
  carry one Pro line chosen by alert type, or a teaser when Pro found a
  likely cause. app.hideProHints hides the alert line, the teaser and the
  Pro checks notices.

- Community names one cause: where Pro says "two possible causes: X or
  Y", a Community message keeps the single headline.

- Community no longer names who made a change: a fix-attempt update says
  "Rollout 15 of service-b started at 10:06 UTC; watching." without the
  tool or person in brackets, and a resolve credits the change without a
  name. Pro still shows the tool or GitOps app that made it.

- Community now announces failures that already exist when it starts:
  each one still failing when the two-minute startup window ends is
  announced on its own, as a new failure would be (same tiers, grouping
  and roll-ups); one that recovers inside the window is never mentioned.
  Pro keeps its single startup summary.

- kwatch runs one replica in every edition; scaling it up adds no
  failover. The unused replica and retention limits were removed from
  the edition entitlements.

- A Pro installation builds its components once at start: kwatch starts with
  the edition its last session ran when the state file says Pro and the cached
  lease is still in its grace, instead of starting as Community, opening the
  state file and taking the lock, then rebuilding as Pro.

### Dashboard

- The issue page and the drawer head with a short title; the whole one is under "Full title" (and in the tooltip). At most three lines on a phone.

- A row that settled on its own shows a muted "Was Urgent" (no red chip) on Issues and Activity.

- Copy summary adds the proof line, who was alerted and when, and the cluster name (when the page knows it).

- On a phone the proof line and log lines wrap at first ("Wrap lines" still switches it off), and the tab strip shows an arrow and a fade when tabs wait off the edge.

- "Not acknowledged yet" in the top card comes with the acknowledge command to copy; the Alerts tab says "Why this level" when no alert was sent.

- kwatch health says "N issues are waiting: kwatch hasn't read their namespace's labels yet" (counted in the side bar's dot) when announcements wait only for a namespace's labels, so they are not taken for issues out of scope; `/api/status` `kwatch.scopeWaiting` counts them.

- An issue whose findings kwatch has held for 10 minutes because it can no longer read their kind (access lost, or reading it keeps failing) says "kwatch can't verify this right now: …" beside its level (`why.unverifiedReason`). No alert is sent for it.

- kwatch health shows kwatch's own blind spots as notices (kubelet stats, permissions, license expired, invalid, pending or in use elsewhere, and the other optional parts `/health` reports as not working), counts them in the side bar's dot, and no longer says "working normally" while one is set.

- The week's numbers on the Overview count the issues someone was alerted about ("Alerted", "Resolved", "Median time to resolve an alerted issue"); the issues that settled on their own are the line under them.

- The side bar and the browser tab name the cluster (`app.clusterName`, or "unnamed cluster") with a "Non-production" badge when set; the sign-in page names no cluster.

- The Impact tab no longer labels the issue's own object "Likely cause" when no cause was found.

- A held issue says until when ("Paging held: cluster is scaling · until ~14:20"), and "Who was alerted?" says the page is held.

- kwatch health: "Watching: every namespace" says "Watching" once, and a kwatch still starting says so once, in the verdict with its progress (the Overview too).

- Issues between 900 and 1100 px keep the namespace as a second line under the title; titles no longer break inside words; Activity times stay on one line; "Show every time" drops today's date; the help text uses the page's words.

- Dashboard sign-in limits are per client behind proxies that add a port. The dashboard listener and its credentials are retried if they fail at start, and the state is shown on health.

- **The dashboard is rebuilt as an incident view with four pages**: Overview, Issues, Activity and kwatch health. Every page is as wide as the Issues table, and every form field has a name, so browsers no longer flag them. Each page, in turn:
  - **Overview** (`/`) shows what is wrong now, then the week. It is four blocks: one status line ("1 urgent · 10 need attention · 29 low", red only while something is urgent), "Look at these first" (the top five issues, ranked by level and then longest running, each with a short cause and "started 6 h ago"), "Bad releases and changes that caused issues" (the bad releases and the "started right after a change" issues in one block, only when there is one) and "This week" (plain labels such as "Alerted the on-call person" and "Median time to resolve", a visible "513 of 632 issues settled on their own before anyone was alerted", counts that say what they count, a day-by-day chart that spreads over its card, top causes and where the trouble is, the rest folded under "More"). The "This week" cards fill their row (a lone "Where the trouble is" is full width). The old `/insights` redirects here, and `/api/overview` carries the top of the page in one read.
  - **Issues** lists them all in one table. It has one compact toolbar (one row of status tabs, filters, search and namespace, one of quick views and table tools), so a 1440×900 screen shows the table from about 175 px down, and the toolbar stays put while the table scrolls; on a wide screen the filters stay on screen and only the table scrolls. Table and Overview rows lead with a short title (the full one in the tooltip and while searching); a status pill shows only where it differs from the list (every Active issue is happening now), the empty Status column is gone from Active, "× 3" reads "failed again 2 times", and legends and the week chart drop zero labels. The drawer says "12 of 40" as the issue page does and links to Evidence; the issue page puts "← Issues" first. On a phone each issue is a two-line card, the links are one row that scrolls, Live is its dot with a refresh icon, "Where" wraps, the drawer bar is icons, the stage strip runs down the page, and the page no longer scrolls sideways.
  - **The issue page reads as plain questions.** The full title (no longer cut; `GET /api/incidents/<id>` has `fullTitle` beside the bounded `title` that lists use, and the quoted log line in it still stops at a word) and a status line, then What's wrong?, Why?, What should I do? and Who was alerted?, each fact once. "What's wrong?" is a plain sentence that agrees with the title ("The new version of tracking crashes every time it starts. The previous version is still serving users."), built from the same facts as the title (failure family, whether the previous version still serves, the workload), with a plain sentence for crash loops, image pulls, out-of-memory, pending pods, probes, nodes, missing Secrets and ConfigMaps, jobs, certificates, autoscalers and ingress backends; it never says "stuck rollout". "Why?" gives the cause in a sentence ("It started 1 minute after the release (image a → b)", never "deployment x explains 4 failures"), the release on one line without its registry, the decisive log line (a stack trace's marker lines are skipped; the innermost cause wins for .NET, Java, Python, Go and Node) with Copy and "It has restarted 95 times", the release's undo first and one Copy per command, and the first alert with how long after the start. "Why is it at this level?" uses the dashboard's words (Urgent, Needs attention and Low, "alerts" and "the daily summary", not "notification" or "digest": `alertLevelReason`). The Evidence tab is now Proof (healthy containers folded), Timeline puts "What changed just before" first and groups repeated failures ("Readiness probe failing: 28 times between 10:35 and 11:20"), Alerts folds repeated updates, and Details answers "Has this happened before?" (count, usual length, "Fixed by a change once", a 30-day strip, the last five; "Show all 16" for 16 times, with times in the same minute as one line marked "×4"), "Is it happening anywhere else?" (three named issues, `similarIssues` in the API) and "Reference". On a phone the tabs are one scrolling row under the summary.
  - **Activity** is the feed. Its summary counts the whole window (`kinds` in `/api/activity`), "Show more" reads up to 200 changes (`limit`, 1 to 200, default 20), and rows are sentences ("api in shop: resolved after 12 min", "settled on its own") with the totals in words; a burst in one minute folds ("8 more resolved at 14:55"), and `/api/activity` resolves carry `lasted` in seconds. It leaves out changes nobody was told about (an issue that settled before alerting, its resolve, an earlier occurrence no message reached), so a rollout settling or kwatch restarting no longer fills the feed with blips; "Show N changes nobody was told about" adds them back, marked "Settled before alerting" (`?untold=1`; the API's `untold` parameter and count).
  - **kwatch health** (`/kwatch`, from `/api/status`, whose `kwatch` part holds what `/api/kwatch` used to) shows whether kwatch itself is working: restarts, coverage, where alerts go and its resources. It opens with "kwatch is working normally" (or what is wrong, in amber or red, with the reasons), says "kwatch is starting" while it loads instead of "working", says when it cannot tell what it watches, "Last heard from the Kubernetes API", "Alerts waiting to be sent" (only when some wait) and "Watching 233 of 233 resource types", says "counts are unavailable" when a channel has no counts, hides zero counters, turns memory, CPU and disk amber from 70% and red from 90% of their limit, and lays its cards out in equal-height pairs (Resources beside Where alerts go). It no longer shows "Likely wrong causes" (still in `/status`). A failing channel's banner says "Fix: update X in the installer" only when the channel refused the message (`perChannelHealth[].reason` is `provider_rejected`); otherwise "kwatch keeps trying", as kwatch's own notice does.
  - **Sign-in, install and the not-found page.** Sign-in is a short message and a password field, with "How to get the password" linking to the dashboard docs of the running version (its release tag; `main` for a dev or untagged build) instead of a `curl | bash` block. The not-found page links to the Overview and Issues. The dashboard can be installed as an app (Chrome or Edge: "Install kwatch"): its own window and icon, the number of urgent issues on that icon, a title bar in the page's colors, notifications with the kwatch logo, and a "Can't reach kwatch" page that retries when kwatch is restarting. Each browser notification sent is now logged. On a phone the nav reads "Health" for "kwatch health", so all four links fit at 390 px.

- **The dashboard says what is behind an issue's level.** One plain line under the level chip says when kwatch lowered or capped it, or holds its page ("Lowered to Low: ...", "Not paged: non-production cluster", "Paging held: cluster is scaling"; the whole reason in the tooltip and the Alerts tab). The Overview says "Paging held while the cluster scales" and folds a quiet "N old problems not shown" line (the old problems kwatch opened no issue for, with the object, what is wrong and how many days ago; `oldProblems` in the API); the kwatch health page says "Non-production cluster: nothing pages".

- **An issue that groups the leftovers of a removed or stopped controller lists them.** The Impact tab lists the objects (kind, namespace and name, and what is wrong with each; the first ten, then "Show all N"), a line in "What's wrong?" opens the list, and the Issues list carries the count (`leftoverObjects`).

- The same words on every page: Urgent, Needs attention, Low, Quiet; "Alerted" for Slack or a pager; "Settled on its own"; "Browser alerts" (was "Notifications") in the side bar; "kwatch health" for the kwatch page link. Labels are stronger in both themes and dark command blocks have a visible edge.

- Fixed: an issue's "last seen" stayed at its first alert while it went on (it is now the newest timeline entry); a release's restarts after it read 0 for a crash-looping pod seen just before the release was stamped; the "Why" of a release problem said "explains N failures".

- A failed or timed-out request no longer freezes live refresh (the page kept its old data until reloaded), "Sign out" always ends on the sign-in page, and sign-in and push work behind a trusted proxy that rewrites `Host` (the proxy's `X-Forwarded-Host` is accepted). Each repeatable filter (`namespace`, `kind`, `node`, `mode`) takes at most 50 values, and `/status?format=json` answers 500 instead of 200 when the report is too large.

- **Releases that went wrong** are shown with what they caused, not on a page of their own: an issue a release caused says so in its "Why", the Issues filters offer "Caused by a release that went wrong", and the Overview shows a "Recent bad releases" card, only when a release of the last 24 hours failed, went down or regressed.

- **How it connects**: an issue's Impact tab draws the objects it touches and those one connection away (Ingress or route to Service, Service to workload, and the Services a workload calls where kwatch knows them), colored by the worst open issue, with the issue's own object outlined and a plain list below. A box with another issue opens it. The `/map` page, its `g m` key and `/api/map` are gone; the issue detail carries a `map` part (at most 24 objects, within the dashboard's scope).

- The docs say plainly what kwatch cannot see: an app that hangs at start with no readiness probe is Ready to Kubernetes, so it is found only through its callers' errors or active probes (docs/architecture.md).

- The kwatch page (`/kwatch`) and `/api/overview`, which carries the top of the Overview in one read. The kwatch page reads `/api/status`, whose `kwatch` part holds what `/api/kwatch` used to; the week's insights and trends are in `/api/overview`.

- The issue summary agrees with the alert about liveness: exit 137/143 and
  OOMKilled are not "crashed on its own", and only the failing probe's own
  container, crashing around the failure, turns a liveness failure into a
  crash symptom.

- A flapping issue's title keeps the alert's wording ("is not serving: its
  readiness check fails …").

- "Last time N days ago" in the timeline counts in UTC, so it shows the
  right day in every time zone.

- `GET /api/session` answers `200` with `{"signedIn":false}` when nobody is signed in, so the sign-in page logs no console error and the request is not counted by the failure limiter. Every other `/api/*` route still answers `401`.

- The severity facets of the Issues list add up to its total: an active
  quiet issue the list hides without a severity filter is not counted.

- The issue summary ranks a container's own crash (its error exit and log
  line) above a liveness probe that fails while it restarts, and "what"
  leads with the crash; when the kubelet killed the container for the
  probe, the probe leads and the exit reads "restarted by kubelet after
  failing its liveness check".

- One Issues table at `/issues` shows Active, Resolved or All, and the server
  filters, sorts and pages it, so thousands of issues stay fast. It has
  multi-select filters with chips, saved views, columns you choose, density,
  page size, Local or UTC times, a "N new or changed" bar, a preview drawer,
  similar issues, search highlight and a return to the place you left.

- The issue page shows why the issue is open, a journal and timeline, a state
  strip, evidence, containers with their usage history, caused-by and causing
  issues, the blast radius, the delivery trail with reasons, the pager status,
  what kwatch sent, moved links and the changes made before it recovered.

- New: an Activity feed, live push (`/api/events`), an offline and stale banner, text size and high contrast, and keyboard shortcuts. The pages are listed in `docs/dashboard.md`.

- New: browser notifications arrive with every dashboard tab closed (Web
  Push). The browser subscribes through `/api/push`. kwatch compares the
  issues every 10 s and sends each subscribed browser what changed at its
  level, encrypted for it alone (RFC 8291) and signed with a VAPID key
  (RFC 8292) kept in the state file. It sends only to the major browsers'
  push services, through the providers' guarded client. A service worker
  (`/sw.js`; the CSP gains `worker-src 'self'`) shows each one until it is
  closed and opens the issue on a click. Signing out, turning them off, an
  ended subscription, 30 days unseen or a new password stops them. A
  **Send a test notification** button and a line saying how they arrive
  are in the sidebar. Without a push service, an open tab shows them as
  before, now also kept on screen until closed.
  Notifications are for confirmed issues only: an issue still settling is
  not news, it is new once it is confirmed, and one that settles before
  alerting sends nothing, neither new nor resolved. The urgent count on the
  installed app's icon leaves settling issues out too.

- Every `400` from the dashboard API has the same body (`error`, `param`,
  `term`), and the Issues page shows the sentence with the bad word marked.
  `/api/incidents` adds `modeLabels`, the `stopped` filter and facet, and
  `/api/trends` and `/api/insights` take `tzName`. `/api/status` adds `self`
  and `failedLastHour`, and `/api/coverage` adds `kindTotals`, `rule` and
  `missingRules`.

- Resolved issues kwatch stopped watching have a Stopped watching filter,
  quick view and `is:stopped`, and a banner on the issue page.

- The live stream sends `signedout` when the sign-in stops being valid
  (checked every 2 seconds), and the page shows the sign-in at once.

- An address that cannot be parsed gets the not-found page instead of a bare
  `400`, also when kwatch serves TLS itself (HTTP/2 still works there).
  A `401` or `404` is logged at verbosity 1.

- `failedLastHour` is now exact: it counts every failed or retried provider
  send of the last hour, summaries, roll-ups and digests included, however
  many one incident had, instead of what the send trail still held.

- The Insights API's `days` carry `untold` (openings no message
  reached, as `/api/trends` counts them), so the page needs no second
  request.

- The not-found page (and the 400 page for an unparsable address) has
  the dashboard's look and the title "Not found · kwatch".

- The container usage history is kept in the state file (new bucket
  `usage`), so it survives a restart. The delivery trail (new bucket
  `trails`) is kept there only while the dashboard runs (Pro with
  `dashboard.enabled`), its only reader.

- New `/api/coverage` answers what kwatch watches and what it cannot read.

### Evidence (Pro)

- A running container whose readiness, liveness or startup probe keeps
  getting an HTTP error status has its current log read (the last 50
  lines, redacted, within the crash-log round's 20 reads per round and its
  backoff after a refused `pods/log`, at most once every 5 minutes), and
  the last line naming a failure is quoted next to the probe result: "Its
  readiness check answers HTTP 503 (from its log: "...")". The dashboard
  shows it in the captured log lines and as `log` proof (new `probe-log`
  investigation check). A probe that got no answer ("connection refused")
  and a healthy container are never read. Community messages do not quote
  it.

- kwatch now runs the read-only look a message used to suggest and shows
  the result: pod state, logs (previous and current run, per container),
  events, memory use, node and the pods on it, volume claims, Secrets and
  ConfigMaps (key names only), Service and Ingress chains, webhooks,
  rollouts, control plane readiness, finalizers, images and pull secrets,
  certificates, quotas, autoscalers, Jobs and probes. Every applicable
  check runs in parallel when an incident opens and on re-investigation,
  under a 10-second budget with at most four API reads at once.

- A Pro message keeps only the steps that change the cluster; a read-only
  step stays when its read was not allowed or timed out. When the gathered
  evidence proves the cause, the message says so and the confidence is
  "confirmed". When a provider's length limit cuts a message, it cuts the
  proof and keeps the fix whole.

- The dashboard's issue page has an Evidence tab with one section per
  check, a log viewer, the related objects and the correlation (the
  failure signature and what it points to, the nearest change, the spread
  and what a rollout changed). `GET /api/incidents/{id}` adds `evidence`
  and `correlation`. The report is kept in memory only, not in the state
  file.

- New setting: `investigation.logs` (default true; false reads no log)
  Memory and CPU use come
  from the kubelet stats kwatch already reads (nodes/stats), so no add-on
  such as metrics-server is needed. A read that is not allowed shows as
  such and never fails the investigation. Audit entries add `evidence`
  and `readSteps`.

- A Pro message for a workload whose container was killed at its memory
  limit suggests a new limit: half again above the observed peak (or the
  limit, when higher), rounded up to 64Mi, as a step that changes the
  cluster.

- Teams cards and email lay a Pro message out as cause, what kwatch found,
  the log quote and the fix; email adds an HTML part next to the plain
  text. The webhook, n8n and Zapier payloads add an `evidence` object
  (confirmed, checks, facts, quote, fix); every other field is unchanged.

- When a provider's limit cuts a Pro message, the log quote loses lines
  first, then the proof, then the quote; the cause and the fix stay.

- The dashboard shows when each check read its section.

- `GET /api/incidents/{id}` no longer fails with 500 for a very large
  incident: past the 64 KiB response limit it drops the oldest timeline
  events, log lines and evidence lines first, then shortens long text,
  and says what it left out in a new `truncated` object (`timeline`,
  `logLines`, `evidenceLines`, `evidenceFacts`, `evidenceSections`,
  `texts`; absent when nothing was cut). The issue page says how many
  entries are not shown. A refused response now logs its path and size.

- The evidence is Pro only: Community messages carry none of it.

### Incidents and messages

- **Liveness and readiness failures are worded apart.** A liveness kill says the kubelet keeps restarting the container; a failing readiness check says so while the container runs.

- Recovered CronJobs close. Finished helper containers in Job pods, a Job's brief create refusal, progressing ordered StatefulSet scale-ups and suspended CronJobs and Jobs do not alert.

- A failure that outlives its maintenance window is announced when the window ends.

- An ack annotation that was already on the object before the issue opened is ignored. To acknowledge, change the note or remove and re-add it.

- New `app.environment` setting: `non-production` caps every incident of the cluster at Needs attention, so a staging or development cluster never pages; the alert level says "Not paged: non-production cluster". The default, `production`, changes nothing.
- While the cluster visibly scales (at least 3 nodes, or a fifth of them, added or removed within 10 minutes, such as a nightly shutdown or a morning wake), an incident made only of what scaling causes by itself (pods waiting for a node or starting on a new one, evicted or lost with a removed node, a node being removed, a node just added for its first 5 minutes, workloads and Services short of ready pods meanwhile) waits until the nodes have settled for 5 minutes plus 5 more, at most 30 minutes from when the failure began and at most 15 when users lose traffic or nothing serves. If it still fails it is told and pages as usual; if it cleared nobody hears of it. Only failures tied to the scaling wait (a pod without a node, on a node that left or joined, or created since the scaling began). Crash loops, OOM kills, failed image pulls, failures that began more than 10 minutes earlier and failures a change caused are never held. The wait survives a restart of kwatch. The dashboard shows "Paging held: cluster is scaling".
- **New message wording.** A fix reads "Fix: change the image of container app in deployment/checkout (now registry.example.com/checkout:5.2)" (it was "Fix in: deployment/checkout → container app → image (…)"); the closing "Checked:" line is "Proof:"; "Also grouped:" is "Related alerts:"; "X is affected as well" is "Affected: X". Community says "Most likely cause: a config change." when the cause is certain and "Possible cause: …" when it is not (it was "Cause found: …" and "Cause found: likely …"). The Pro line is one sentence, "Pro shows which one and how to fix it, free during early access: kwatch.dev/pro", and only on an issue's first alert. Digests read "kwatch summary (prod-eu-1): one problem resolved. …". A resolve says how it ended ("It was failing for 13 minutes and recovered on its own", "a rollback fixed it"), and "NotReady for 2m" reads "has not been ready for two minutes".
- Objects a removed or stopped controller left behind (webhooks that call its gone Service, its expired certificates, objects stuck on its finalizers) are one Low issue, "Leftovers of a removed or stopped controller (N objects)", not one issue per object; a leftover that blocks requests keeps its own issue and level.
- New `oldProblemDays` setting (default 30): a problem that was already old when kwatch first saw it opens no issue when it is Low (a Job that failed long ago, an expired certificate nothing uses), and is lowered to Low, with the reason on its issue ("Lowered to Low: already failing for …"), when it needs attention (an issuer failing for months). A new failure, a new onset or a finding that gets worse opens or raises the issue as usual; a critical problem, or one that loses users traffic, is never lowered. `0` turns it off.
- A fallback provider that is rate-limited or backed off no longer holds the other alerts: the primary's worker no longer waits out the fallback's block; it retries the primary on its own schedule and uses the fallback once it is free. A fallback that is only busy with its own alerts is not taken for blocked: the failed alert takes its next free slot (at most five pacing intervals away).
- Alert keys without `app.clusterName`: two clusters with no name that page the same account could merge or resolve each other's alerts. kwatch now warns at every start when a paging or issue provider is configured without a cluster name, and builds the key of every new incident from the cluster's own identity (the `kube-system` namespace UID, hashed, never sent anywhere). Alerts that are already open keep their key, so an upgrade or restart still updates and resolves them. Keys of named clusters do not change. Setting `app.clusterName` later changes the key of alerts that are open at that moment: close those by hand.
- Issue trackers (Jira, GitHub, GitLab, Gitea, ClickUp): a resolve or update for an incident whose issue kwatch no longer has on record now searches the tracker for it and closes or comments on it, instead of leaving it open. New issues carry a reference built from the alert key and the cluster name, which survives a reset of kwatch's state; issues with the older reference are still found. The false "has no issue mapped" warning on every resolve is gone.
- Opsgenie: a close retried in the background (the alert was still being created) is no longer dropped the moment the resolve is handed over.
- Slack and Discord: a webhook URL that redirects is reported as a wrong URL and not retried for a day. Discord: a long rate limit no longer stalls the next send, and a 429 answered by a proxy keeps its `Retry-After`.
- Email: servers that offer only `AUTH LOGIN` (Exchange and some relays) are supported. Incident mails carry a `Message-ID`, and updates and resolves reference the opening mail, so mail clients thread them.
- Teams: a legacy connector that answers 200 with an error inside is treated as a failure (a 429 inside as a rate limit), not as delivered.
- SNS: a FIFO topic (`.fifo`) is refused at startup with a clear message instead of rejecting every alert later.
- Redaction no longer removes the text next to a secret: the closing quote of a quoted header, the parameters after a secret in a query string, and a counter such as `pass=3/5` stay readable.
- An autoscaler that cannot read metrics because its workload has no ready pod joins the workload's incident instead of opening a second one. When the workload has had ready pods again for 5 minutes and the metrics still fail, the autoscaler gets an incident of its own.
- A node incident is titled by the failure its cause names (no pod IPs left, not the older CPU pressure beside it), and a node incident resolves once the Node is deleted, whatever finding was left about it.
- Redaction now also covers Slack app-level, legacy and rotating tokens, bare Telegram bot tokens, Microsoft Teams and Zapier webhook URLs, Stripe `whsec_` secrets, Twilio API keys, PyPI tokens and `routing_key` values.
- Email accepts `Name <address>` in `from` and `to` (the envelope uses the bare address, the headers keep the name) and rejects an unparsable address when the config loads.
- One refused email recipient no longer drops the mail for the others; it fails only when every recipient is refused.
- An email session is limited per step (10 s) and overall (2 min), so a slow server is no longer cut off in the middle of the message, which could send it twice.
- The undo a message and an issue's steps offer for a bad release follows what deploys the workload: "revert the change in Git" for Argo CD and Flux, whose next sync would overwrite a rollback in the cluster; `helm rollback <release>` in the release's namespace for a Helm release (a `helm.sh/chart` label alone is not a release); a rollout undo to the previous revision otherwise, offered as a command only on the workload's newest release.
- A workload already reported as not ready no longer gets a second "now has pods that run without restarting but are not ready" update ten minutes later; a first rollout that never became healthy still says so.
- A flapping incident that then stays down without a break goes back to open, so a revised cause or a crash loop is told instead of nothing until it resolves; a held page is released for it too.
- A failure at the same time several days running counts as routine only on days it went away on its own: an outage someone rolled back each time keeps paging, and a routine a page rule names (a lost node) still notifies.
- A fatal line at start in any container of a pod rules out probe-timing causes for the whole pod: a sidecar's probe settings no longer take the blame for the app container's crash.
- A Warning event that keeps repeating on an object already reported as failing (a custom resource not ready, say) no longer sends "is now failing: Kubernetes reported UpdateFailed 3 times": it only confirms what the message already says.
- An incident that a roll-up or a namespace outage only named now gets one message of its own, threaded under the listing, once its investigation is in: the cause and what the checks read were otherwise never told, since a failure that just goes on (a crash loop) sends no update. It goes to chat only, once. A cause found after the investigation ran is now confirmed by what it read (an OOM-killed run, say) instead of staying at "high".
- A root cause that flips back and forth for the same failures (a release, then a startup setting, then no rule) no longer posts an update every 10 minutes: a cause new to the incident is news once it holds for 30 s, and a cause already told is never news again by itself. The first cause found is still news at once, and a cause that changes together with other news goes out once, with that news. The causes told are saved with the incident.
- A release whose new pods cannot start while the previous version still serves is no longer called "down" or paged: it notifies, and its title reads "api in shop: the new version (api:2.3) can't start; the previous version is still serving: it stops at start with "…"" (or "keeps failing" without such a line). A page for a real outage falls back to a notification once the previous version serves again, and the paging providers get one update that says so (chat is not told): Opsgenie lowers the open alert to P3; PagerDuty updates the alert's severity to warning but keeps the urgency of the incident it opened.
- A crash loop whose container looks ready between crashes (no readiness probe) is no longer "flapping" or "keeps failing and recovering": the quiet between two crashes is no recovery, so the incident stays open and reads "keeps crashing". A failure back within 10 minutes while the workload's containers crash (the kubelet's back-off reset) counts no flap cycle whether it reopens, recurs or revives, and a crash loop whose runs outlast the settle is still told on time.
- kwatch's own pod waiting for its volume during the first 10 minutes after kwatch starts (a single replica with a ReadWriteOnce volume moving nodes) no longer opens a notification, with the pod not ready and the Deployment unavailable that come with it; a longer wait still does.
- A container that cannot run on its node's CPU ("exec format error") is named outright, with or without a release behind it: "reports in shop can't run: its image reports:3.2 is not built for this node's CPU (arm64)", or, while replicas on nodes of another CPU run fine, "api in shop can't run on arm64 node n1: its image api:1.4 is not built for that CPU".
- A health check that answers but says no is told with its answer: "cert-agent in infra is not ready: its readiness check (/readyz on port 8081) answers HTTP 500", followed in Pro by the application's own words when its log has them ("From its log: "…""), and "… does not answer within 1s" for a check that times out. A liveness check reads "is restarted: …", a startup check "can't finish starting: …".
- A workload scaled to 0 that an Ingress still routes to is no longer "failing after the release of …": the title says it is scaled to 0, as for any other.
- A custom resource with a failing condition says why in its title, the condition message's innermost clause or, when that only says something failed, its newest Warning event: "ClusterIssuer ca is not ready: "contact email has forbidden domain …"" instead of "is not ready (err register ACME account)".
- **Every incident has a stable problem title.** It is written when the
  incident opens, before any message, from the lead of its announcement,
  and again when the problem changes; at most 140 characters, clipped on a
  word. The dashboard names incidents by it instead of the last message's
  wording ("is healthy again.", "Moved: …", "Cause now known: …") or the
  root's raw key. A Community title says what fails, never the cause. A
  move into a shared-error incident says "part of the incident of
  workloads failing with the same error".

- **Settled before alerting.** An incident that recovered or moved before
  anyone was told is marked untold (`untold` in the API) and counts as no
  page and no notification in the trends, the day chart and the urgent
  count. One whose failures all moved to another incident before alerting
  (a pod listed before its owner at startup) is dropped instead of kept as
  a duplicate, and every such close is logged.

- **A root deleted while kwatch was down resolves as removed**, not as
  "healthy for 3m", once the sources are listed and it is gone.

- **A page left with only digest findings falls to the digest** (a
  pressure stall that outlived the crash loop that paged): it is not paged
  again, and its thread hears the change once.

- **Restarts are quieter and truer.** A restored incident's tier no longer
  logs and journals flips while its findings come back inside the restore
  grace; a detector rewording the same failure is not noted as a
  recovery; an idle fail-closed webhook (or any incident left with digest
  findings) is listed with the lower-priority incidents instead of being
  announced at notify again; the restored summary's audit entry counts the
  incidents as ongoing, names the lower-priority ones and carries the
  loudest listed tier.

- **A restart lists only what changed.** A restored incident a listing
  named is listed again only when its tier, cause, reasons or impact
  changed, or when it was last named more than 12 hours ago; the rest are
  counted in the short restart note. A restored incident that was only
  ever named in a listing gets one message of its own once its findings
  are back, once across restarts, and never a page by itself.

- **Recurrence notes no longer dangle.** "happened again (Nth time this
  week, last time Mon 14:02 UTC)" names when, not the ID of the forgotten
  predecessor, and counts the occurrences History keeps, the count the
  dashboard shows. A resolved incident keeps why it was at its level.

- **Cause swings are damped.** A failure whose cause returns to the root
  it left less than two minutes ago stays where it is, and a finding that
  becomes its own root writes no "X is now explained by X" note.

- **A tie with a rolled-up cause is not a revision message.** An
  incident that only a roll-up (or the startup summary) announced no
  longer breaks out with its own "Cause changed" message when the new
  cause only ties with the cause the roll-up stated ("two possible
  causes: X or <told cause>"); it moves to the new root silently, and
  its resolve joins the roll-up's grouped recovery. An incident with its
  own thread still hears the tie, and a page still speaks.

- **The restart summary does not wait ten minutes for loud problems.**
  Restored incidents at notify or page whose findings are back are named one
  settle after the sources synced; the rest, and the quiet ones, are named
  when the restore grace ends. An incident a listing named within the last
  hour is not listed again; when nothing else is, the short restart note
  says how many are still open.

- After a restart, a problem that was announced before and whose findings
  only come back after the restore grace (for example a Deployment whose new
  pod is created minutes after kwatch starts and is held while the cluster
  wakes up) is now named in a restored-problems message when it is back,
  instead of staying silent for days. As with every restored listing, a
  problem a listing already named within the last hour is not listed again.

- Fixed: an incident only a roll-up announced, whose new cause tied with
  the cause the roll-up stated (no update sent), now tells the new cause
  once the tie ends; the tie is part of the cause's identity.

- Fixed: an incident that never alerted, one of whose failures moved to
  another incident while another recovered in place, is kept as
  "settled before alerting" instead of being dropped as a duplicate.

- Dashboard links are real links. `Open in dashboard`, `Open dashboard`,
  `Cause in dashboard` and `Earlier times` are now the clickable label of a
  link in every provider with link markup: `<address|label>` in Slack and
  Google Chat, `[label](address)` in the Markdown chats, trackers and the
  structured `markdown` field, `<a href>` in Telegram and Matrix HTML and
  `[label|address]` in Jira. Plain-text providers, mail and paging
  details still read `label: address`; SMS, push and the structured Note
  are unchanged. Only http and https addresses become links, and a size
  cut drops a link line whole.

- A flapping workload that is out of service says so first: "api in service-a
  is not serving: its readiness check fails (connection refused) and it
  keeps restarting", or "... its Service has no ready endpoint", instead of
  only "keeps failing and recovering". The incident stays flapping.

- Fixed: a deleted object is no longer listed under "Recovered at the same
  moment", and a resolve that stopped watching an incident that is still
  failing is never listed there either. Deleted objects that only a roll-up
  named and that end in the same tick now share one message under "Deleted
  at the same moment", so cleaning up a namespace is one message, not one per
  workload.

- The dashboard address in "Open in dashboard" links is found by kwatch itself.
  When there is none, the Overview shows an "Alert links are off" notice and
  the log says why.

- Crash logs are captured more carefully: kwatch backs off for a while when the
  API refuses pod logs, and the dashboard says crash output is not shown.

- Each incident keeps a journal: snapshots of the failing containers, the
  changes linked to it and its state transitions.

- A resolve message says how many pods were affected, a repeat offender gets a
  note, and an acknowledgement names who made it.

- After a restart kwatch sends one short message that says why it stopped,
  instead of listing the open incidents again, when every restored incident
  still failing was already listed within the last hour; otherwise the
  restored problems are listed as before. The same note is not sent twice
  within that hour.

- When the cause is not known yet, a Pro message says "Likely caused by: X;
  kwatch is still checking." A resolve may add "Changed just before it
  recovered", which never says the change was the fix. A resolve of an issue
  kwatch stopped watching says it is not fixed.

- Fixed: a new page could be closed by an older queued resolve.

- Fixed: "Moved" could point to an incident that was never announced, after a
  restart handover or a split node outage.

- Fixed: false `LeaseStale` and `CronJobNotScheduled` incidents when the
  Lease or CronJob data was stale.

- Fixed: two lines of one message that gave contradicting causes.

- Fixed: a tier rise after a restart was not called out.

- Fixed: flapping incidents were dropped on a restart caused by a license
  lapse.

- Fixed: a lost page was not detected when the pager and its fallback both
  failed.

- Fixed: the outbox retry count was inflated.

- Fixed: a grouped recovery could list problems that had not recovered.

- A held announcement whose delivery panics now loses only that message; an incident that already paged is no longer paged a second time when an outage hold or the startup summary takes its announcement; a resolve whose tick panicked is retried on the next tick instead of being lost; and a flapping incident that starts paging keeps a route that matches critical-only pagers, so they hear the resolve.
- A failure that kwatch finds already there when it starts, with an onset older than kwatch, waits the full settle (75 s) instead of the page settle (15 s) before it pages: one that is already clearing no longer pages 15 s after the start, while a real outage still pages once the settle has passed.
- Reminders for low problems that nothing else tells (digest tier, or only named in a roll-up) back off: the first "still open" comes after a day, then 3 days later, then a week later and weekly from then on, instead of daily for as long as the problem exists. A rise, a new cause, new objects or a reopening starts them over; the count is saved with the incident. Notify and page reminders are unchanged.

### Detection

- A custom resource kind whose watch is stale or whose access was lost no longer raises its kind checks from the frozen cache (an approved CSR without a certificate, an unallocated ResourceClaim, a CRD not established, a missing route backend): they hold, like its conditions, until kwatch can read the kind again.

- Namespace label scope waits (up to 30 s) for a namespace it has not seen yet.

- A pod the kubelet rejected at admission ages like an evicted pod, from
  its cluster start or creation time: after a kwatch restart old rejected
  pods are no longer raised as new Critical alerts.

- A Job pod's failure that was advisory while retries remained becomes a
  real failure when the Job gives up; a changed symptom mark or blamed
  setting updates the incident's copy without a message.

- An unready pod that was already serving is judged by the NotReady
  threshold, not by its startup probe budget.

- A missing Ingress or route backend gets its grace (now 90 seconds) from
  when the Service went missing, so a Service recreated under an old
  Ingress no longer alerts at once.

- Fixed a crash on a Preempted event that names no pod; the unschedulable
  node check samples nodes evenly across large clusters and reads them once
  per pass; a custom resource's failing time ignores conditions without a
  time.

- A crash loop stays one finding through the seconds its container runs
  between two back-offs, instead of clearing and coming back each time.

- A pod waits quietly while an init container runs; a WaitForFirstConsumer
  claim waits while its pod is not yet scheduled; a node condition's wait
  starts when it turns true; a detach error must last 5 minutes.

- Volume usage, unused claims and unused Services are advice unless writes
  fail (no space left, quota exceeded); a claim of a workload scaled to 0
  is not unused.

- Maintenance annotated on a workload holds the pods it runs.

- Indexed Jobs with a retry limit per index are judged per index.

- Disruption taints of other autoscalers and of a shut-down node read as a
  drain; any controller's warning about an unaddressed LoadBalancer
  Service is quoted by its waiting finding.

- Inventory: debug (ephemeral) containers are modelled on their own and
  never judged with the workload; unset status times are not recorded;
  a pod's grace is its deletion's while it is deleted; kubelets are reached
  by ExternalIP or hostname when a node has no InternalIP; a CRD version
  change hands its watch over instead of reporting objects gone; a failed
  discovery keeps the kinds the budget left out. The chart grants `get`
  on `/version` for version skew.

- A fail-closed admission webhook whose backend Service is gone or has no
  ready pods is judged by its rules (operations, resources, scope,
  namespace and object selectors): when they cover create or update of a
  resource with objects that exist now, the finding says "rejects creates
  and updates of pods right now: it fails closed and its backend Service
  ... is gone"; when they cover only resources with no object, such as
  custom resources whose definition was removed, it is a digest line and
  sends no notification; when kwatch cannot tell, the finding says so. A
  webhook that ignores failure is unchanged (digest only).

- A pod's single sandbox failure (`FailedCreatePodSandBox`,
  `NetworkNotReady`) waits a minute for the kubelet's retry before it is a
  finding; a second failure counts at once. A node's sandbox finding needs
  a pod that has still not started, and a node in its boot window makes
  none: its network plugin is warming up. Address-assignment failures on
  a node younger than the boot window ("failed to assign an IP address")
  are held like any other sandbox failure and are reported once the node
  is old if the pod still has not started.

- A Service's "N of M backends ready" waits from the last change of its
  endpoint count, not only of its ready count, so a backend added by a
  scale-up or a replacement has its time to start.

- A release is dated by its ReplicaSet's creation (or the revision change
  kwatch saw, for a rollback), not by its oldest pod: pods of an old
  revision recreated by a node rotation or an eviction are no new
  rollout. A release is followed past its 15-minute window only when it
  was reported inside it.

- A missing IngressClass, PriorityClass or RuntimeClass is reported only
  after it has been absent for two minutes from kwatch's first sighting,
  so an object that is briefly missing from the model at start-up is not
  reported.

- A Warning event whose message reports a failed delete of an external
  resource that is still in use ("DeleteLoadBalancer ... ResourceInUse",
  "is in use", "DependencyViolation", "still attached") is a warning
  finding at its first occurrence, with the count the Event object keeps
  across restarts; it waits for the digest like other unknown events. An
  object that is itself being deleted keeps its stuck-deletion finding,
  which quotes the event.

- Probe findings carry a "probe result" evidence ("HTTP 500", "timed
  out", "connection refused"). A readiness check the running application
  answers with an error status says so: "keeps failing its own readiness
  check (HTTP 500) while it runs". A liveness kill says the check failed
  and the kubelet restarts it ("keeps failing its liveness check (HTTP
  500), so the kubelet keeps restarting it") and is recognized when the
  kill ends in SIGKILL (exit 137) after the grace period, not only in
  SIGTERM; a memory kill stays a memory kill. A liveness failure of a
  container that exited on its own with an error is worded as that
  exit ("keeps exiting on its own with an error (exit code 1)"): the
  probe only fails while it is down. Without a readiness probe, a kill at
  the end of what liveness allows with the probe refused counts as a kill
  before the start finished.

- A CronJob's repeated-failure finding is dated from the start of its
  failure streak (the first failed run kept, or the last success when the
  earlier Jobs are gone), not from the latest failed run.

- VolumeAttachments record the finalizers that hold their deletion.

- A container whose last run ended with a non-zero exit now has its
  previous log read by the Pro crash investigation whatever the exit
  family (a segfault, an abort, a plain exit 1) and whatever the
  incident's state, flapping included; before, only crash-loop, error and
  failed modes led the read, so a container that exited 139 and was then
  killed by liveness had no captured log lines.

- A container's readiness and liveness probe failures are now kept apart:
  the kubelet reports both as `Unhealthy` events, and a liveness event used
  to replace the readiness note's message and count. Notes now carry a
  topic (recorded logs gain an optional `topic` field), each probe kind is
  judged on its own newest event, and a readiness failure between crashes
  is reported next to the liveness one. A probe finding notes the
  container's restart count, and the incident's timeline records the
  failure count and the kubelet's last message ("Container keeps failing
  its readiness probe: 23 failures, last: Readiness probe failed: ...").

- Exit codes 139 and 134 are worded after the program's last words: with
  an unhandled-exception line in the termination message or previous log
  (.NET, Java, Node and the like) the summary says "crashed with an
  unhandled exception (exit code 139)"; otherwise 139 says "crashed (exit
  code 139, signal SIGSEGV)" instead of "a segmentation fault". Reasons
  and modes (`ContainerExitSegfault`, `Exit.Segfault`) are unchanged.

- Fixed: a liveness kill whose program exits 1 (or any code) on SIGTERM
  is a liveness kill, not "keeps exiting on its own": the kubelet's
  "failed liveness probe, will be restarted" note within 2 minutes of the
  end of the run decides, as on the dashboard (one shared test).

- The cluster DNS servers are found through the DNS Service
  (`kube-system/kube-dns`, `openshift-dns/dns-default`, or a kube-system
  Service named for CoreDNS or selecting `k8s-app=kube-dns`), then its
  pods and their owners of any kind. OpenShift's DaemonSet, RKE2's
  `rke2-coredns-rke2-coredns` and Helm installs with a release prefix are
  now recognized for DNS metrics and DNS outages; the coredns and kube-dns
  names remain the fallback.

### Root cause

- **A cause from a dependency named in the log.** A workload whose own last words say it could not connect to a dependency is explained by that dependency (new `log-names-dependency` row).

- Causes are looked for back to the start of the failure, up to 7 days (`MaxChangeAge`). An unrelated older failure of the same workload does not widen that.

- A missing image pull secret is blamed only when a pull fails for it, including Docker Hub's "may require authorization" answer.

- Pod replacement, node taints set by Kubernetes, scales and a controller's own child objects are not credited as the fix.

- A container that stopped with a fatal error at start (an unhandled exception, a panic, an invalid or missing setting, "exec format error", a cloud API refusing its identity or finding no credentials such as AWS `AccessDenied`, Google Cloud `PERMISSION_DENIED` or Azure `AuthorizationFailed`, or "read-only file system") before a probe killed it (exit 137 or 143) is no longer blamed on a probe budget ("its containers get too little time to start"): the release that shipped it stays the cause on every evaluation, and the line is quoted. On the dashboard the log line leads the proof, before the liveness probe.

- A probe aimed at a port the container does not declare is blamed only when it could not connect; a probe that got an HTTP status (such as 500) reached something listening.

- When a log line names several clients, the dependency is read from the
  one nearest the failure, in the same clause or on the port the call used;
  a URL path segment such as `/users/redis` is not taken for a client.

- Dependency detection also recognizes Kafka's "Connection to node … could
  not be established", libpq/psycopg2's "could not connect to server … host
  "X" … port N" and "connection to server at "X" (…), port N failed", and
  .NET SqlClient's "error occurred while establishing a connection to SQL
  Server".

- A Service whose backends are pods of a workload that run but are not
  ready, before anything about those pods has a finding, no longer
  explains its callers or itself: rows `called-service-backends-not-ready`
  and `backends-not-ready` root the cause on the workload at a prior that
  keeps it below high confidence. Pods that themselves call a Service
  with no ready endpoint are not counted: their readiness may be the
  symptom of what they call. An init container that waits for the
  Service keeps the Service as its cause.

- A Service that only a pod's configuration names, and that does not
  exist, explains a crash only when the crash's own error line names it;
  a crash whose log is not read yet is no longer blamed on the name.

- A volume attachment whose detach failed, or whose volume or node is
  gone, is its own root: its storage driver's attacher finalizer is
  handled and cannot finish, so the finalizer is not blamed as
  unhandled (for any driver).

- New row `log-names-dependency`: a workload that crashes or exits and
  whose own last words say it could not connect to a dependency is
  explained by that dependency, at likely confidence at most (text is
  never proof): "api in service-a keeps crashing, likely because it cannot
  connect to Redis (from its log: "...")". A small table of
  connection-failure words and client names (Redis, PostgreSQL, MySQL,
  MongoDB, Kafka, RabbitMQ, Elasticsearch, Memcached, Cassandra, SQL
  Server, and well-known ports) reads the dependency; the row needs a
  crash or error exit and ignores the kubelet's probe messages. A host
  that is an in-cluster Service with no ready endpoint, or failing
  backends, stays with the called-service rows; a host outside the
  cluster that one workload alone fails on stays that workload's own
  problem, as before; several workloads naming one dependency stay with
  the shared rows. The fix step checks the Service and its endpoints when
  the host is one, else the address in the workload's configuration.
  Community says "Cause found: likely a dependency." "Could not connect",
  "unable to connect" and "Connection to host:port refused" now count as
  failed calls for the called-service rows too.

- Fixed: the log-names-dependency rule reads timestamped lines. A time
  ("2026/11/03 12:30:45", klog "E1103 12:30:45.123", ISO
  "2026-11-03T12:30:45Z") is never a host, so such lines are explained
  and two workloads no longer share a dependency called "12". A host is
  an IP address or a name that starts with a letter.

- Fixed: a URL's user and password are not its host and port.
  "postgres://admin:12345@db:5432/app" names PostgreSQL at db:5432, and
  every dependency host and quoted log line in a message is redacted.

- Fixed: a client named in another clause of the line ("request timed
  out after 30s; kafka consumer started") no longer names the
  dependency. The client or host must be within six words of the failure,
  in its clause, or in the exception or client class name.

- Fixed: a new Deployment, StatefulSet or DaemonSet that crashes with a
  connection error is no longer blamed on its own first rollout. Creation
  alone (also a delete followed by an immediate recreate) is not a change
  for that error; a real template change is still blamed.

### Delivery and providers

- **Discord incidents are an embed again**, in both editions.

- AWS SES and SNS also take the JSON APIs' `ExpiredTokenException` and `UnrecognizedClientException` refusals as an expired or invalid token, and fetch new role credentials for them as for `ExpiredToken` and `InvalidClientTokenId`.

- An SES provider with a China region (`cn-…`) and no `endpoint` does not start and the log says why: SES is not offered there. SNS in China regions is unchanged.

- AWS SES and SNS can use the pod's IAM role: IAM roles for service
  accounts (web identity) or EKS Pod Identity, refreshed before they
  expire and fetched again once when AWS refuses them; the keys become
  optional. China regions use `amazonaws.com.cn`, a new `endpoint`
  setting overrides the URL, a static `sessionToken` logs a warning, and
  its expiry reads "AWS session token expired". The EC2 instance role
  is not used.

- Fixed: an incident PagerDuty or ilert heard below Urgent that rises to
  Urgent now pages. Both keep the urgency an alert was opened with, so
  kwatch opens a second alert under a `-page` key and closes the first;
  later updates and the resolve go to the `-page` alert.

- Fixed: a page announcement that finds its provider queue full takes the
  place of a routine job (or waits in the backlog), instead of landing in
  the overflow summary that pagers skip, so the alert still opens.

- Fixed: when a fallback takes an opening after the primary failed, the
  primary's later resolve is sent as "opened and resolved", not as a bare
  resolve of an alert it never heard of.

- Fixed: an overflow summary that a failed send restored is retried while
  the worker is idle, and a shutdown sends the pending summary of every
  provider.

- Fixed: a provider request has a 2 minute deadline, and one that outlives it
  stops counting as progress, so a hung send is seen by the stall watchdog.

- Fixed: one rejected message (a single 400) no longer marks a provider as
  refusing; only 401, 403, 404 and 410, a refused credential, or three
  rejections in a row do.

- Fixed: a fallback waits for its own send slot and block, and its failures
  back it off like any provider.

- Fixed: jobs created before Start that do not fit a provider queue wait in
  the backlog instead of being dropped.

- Fixed: delivery counters no longer count a shutdown cancel as a failed send
  or a summarized job as a dead letter, and count a job dropped at shutdown;
  a 5xx that mentions a quota is no longer shown as "message too long".

- Discord incidents are an embed again: the headline as the title, the
  cause, proof, log quote and fix in the description, color by status,
  and kwatch, the cluster and the time in the footer. The embed stays
  within Discord's limits (description 4096, embed 6000) by cutting the
  proof, never the fix, and without one field per section, which broke
  long messages before (#194, #416). Mentions are neutralized, thread_id
  still works, and plain notices stay message content of at most 2000
  characters. This changes Discord output in both editions.

- Messages now stay within the length limit of Alerta, Flock, Google Chat,
  IFTTT, Mattermost, Rocket.Chat, Signal, SNS, Splunk, Teams, Teams Workflow,
  WeCom and Zulip.

- Pushover keeps cancelling the newest alarms beyond 1000: past that it
  forgets the oldest receipt, not the new one.

- SNS receives the paging-only messages.

- SES, SendGrid, Mailgun and Resend send the HTML layout beside the text.

- Fixed: an IFTTT webhook that answers 2xx with plain text counts as sent,
  not failed.

- Fixed: the SNS subject of a plain message is ASCII and within 100
  characters, like an incident's, so SNS no longer rejects it.

- Fixed: a GitHub Enterprise server URL with a trailing slash works.

- Fixed: Slack webhooks and Discord do not follow redirects and read capped
  answers, like the other providers, and Discord sends to the host of the
  configured webhook URL.

- Jira finds an incident's issue through the newer `/search/jql` endpoint
  when the server has retired `/search`.

- Sensu Go events carry `entity_class: proxy`, the namespace in both
  metadata blocks and a check interval, which the events API expects.

- Fixed: a provider panic during the shutdown drain or the overflow summary
  flush keeps the message for a retry instead of stopping kwatch, and the
  drain skips superseded or expired messages like the worker does.

- Fixed: messages folded into the overflow or hourly summary keep their
  outbox record until the summary is sent, so a restart before then still
  sends them.

- Fixed: when a queued message that opens an incident is replaced by one
  that does not, the next message announces the incident at that provider,
  as it does after a failed opening send.

- Fixed: the provider failure notice suggests updating the settings only
  when the provider rejected them, and the recovery notice no longer claims
  a count of sent alerts.

- Fixed: the roll-up page holds one page per cluster-scoped root (such as
  each node), not one for all of them.

- Fixed: a restored incident that resolves at the end of the warm-up is not
  listed in the restored summary.

- Fixed: an incident that falls back from page to notify while held by an
  outage or the startup or warm-up summary still sends the paging providers
  their "no longer urgent" update.

- Fixed: a joint recovery releases the held announcements of every incident
  it closes, not only the leader's.

- Alert keys sent to PagerDuty (255 bytes) and Datadog (100 bytes) are capped with a readable prefix and a short hash when too long; shorter keys are unchanged. A message cut for length no longer loses everything after a lone `<` in its text.

- ClickUp now searches the list for the incident's marker before creating a task, so a create that timed out no longer leaves a duplicate; Gitea lists the newest open issues instead of using its asynchronously indexed text search.

- A resolve whose state change failed and was retried no longer posts the resolve comment twice (GitHub, GitLab, Gitea, Jira, ClickUp).

- Vonage sends `type=unicode` when the text has characters outside GSM-7 (the status emoji), so the SMS no longer arrives garbled.

- Feishu keeps the whole request body under its 20 KB limit; Teams, Telegram and Mattermost plain messages, Matrix events and PagerDuty details and output are cut to their providers' size limits instead of being refused.

- Startup config checks: GoAlert no longer requires the unused `serviceId`, Splunk adds `/services/collector/event` to a URL without a path, Webex rejects both `roomId` and `toPersonEmail`, and Gitea and Home Assistant escape path segments.

- ilert now posts to the documented Events API (`https://api.ilert.com/api/events`) with the integration key in the JSON body instead of the `/api/v1/events/push/<key>` URL, so the key no longer appears in the request path, and the undocumented `message` field is dropped (the same text is in `details`).

- ilert sends `priority` as `HIGH` or `LOW`, the only values its Events API documents: a configured `CRITICAL` (or any letter case) is still accepted and sent as `HIGH`, and an unknown value is logged and replaced by `HIGH`.

- ClickUp creates a task with the documented `markdown_content` field (the previous `markdown_description` appears only in ClickUp's response examples), so the Markdown description is not dropped.

- The Webex setup descriptions now say to set exactly one of `roomId` or `toPersonEmail`.

- Email waits up to two minutes for the server's answer to the end of the message (spam checks can be slow). If that answer never comes, the mail is not sent again, since it may already have been delivered; the log says so.

- Email recipients may be separated by semicolons as well as commas.

- A zero or negative size limit when cutting a message now sends no text instead of the full text, and plain text that merely contains `<a b="` is no longer cut short like an HTML tag.

- Issue trackers post the resolve comment again after an incident recurs, even if an earlier resolve never finished closing the issue.

- A resolve is never louder than its alert on ntfy, Gotify and Pushover: the
  configured priority is capped at the provider's normal level (ntfy 3,
  Gotify 5, Pushover 0), and the new optional `resolvedPriority` sets it
  (ntfy 1-5, Gotify 0-10, Pushover -2 to 1). Gotify resolves used the
  server default and are now capped at 5.

### Security

- Built with Go 1.27.4 (GO-2026-6859).

- A URL such as `http://registry:4873/@scope%2fpkg` or `https://api:8443/v1/users/@me` is no longer mangled by credential redaction; real `user:password@host` is still redacted.

- Secrets hidden behind terminal color or control codes in logs are now
  redacted.

- Redaction also removes a bare `user:password@host` (for example
  `admin:s3cret@db:5432`), not only the one inside a URL.
  It also catches passwords with `# / ? ; ^ { } :` or after a backtick,
  brace or key colon (`dsn:admin:pw@db`), and leaves package versions such
  as `npm:lodash@4.17.21` and `cluster_name:rabbit@host` values alone.

- Root-cause text no longer takes the tail of a password that contains "@"
  (for example `postgres://app:Pa@55word@db.prod:5432`) for the host.

- Email (SMTP) alerts refuse cloud-metadata destinations, by host name or
  resolved address, like the HTTP providers.

- The dashboard's 400 page for an unparsable request sends the same
  security headers as every other page, plus HSTS in shared mode over
  kwatch's own TLS.

- Mattermost and Rocket.Chat no longer ping users named in workload text, and
  emails and URLs in it are no longer mangled.

- WeCom and Teams Workflow escape Markdown in workload text.

- The Slack SDK client no longer follows redirects and reads a bounded
  response.

- Provider sends to a cloud metadata address are refused for good, checked
  on the URL and again on every resolved address: 169.254.169.254 and all
  of 169.254.0.0/16 and fe80::/10, fd00:ec2::254, 100.100.100.200,
  metadata.google.internal and metadata.goog. The send trail says "blocked:
  cloud metadata address". Private and in-cluster addresses still work.

- The image build context leaves out key and credential files (`*.pem`,
  `*.key`, `*.crt`, `*.p12`, `*.pfx`, `*.jks`, `.env*`, kubeconfigs,
  `id_rsa*`) at any depth.

- Dashboard sign-in is hardened: `X-Forwarded-For` counts only when it is a
  valid IP address, the failure limiter tracks at most 10,000 clients, only an
  `Authorization: Bearer` header is a token (the scheme in any case) and tokens
  are compared in constant time.

- License renew and deactivate requests carry a signed random nonce, as
  activation already did.

### Performance and operations

- An API server outage no longer restarts the pod. A process that loses the
  state lock Lease stops sending and writing as before, then rejoins the
  election in the same process: a new election, the Lease-holder check and a
  new state file claim, exactly as at a start. `/healthz` keeps answering
  meanwhile, `/health` shows `leader-election` degraded with
  `leadership_lost`, and `kwatch_leadership_rejoins_total` counts the
  rejoins. kwatch still exits when it cannot prove the old session stopped:
  the session did not end in time, the state file stayed held, or delivery
  did not stop. The startup `KwatchConfig` list is retried while the API
  server is unreachable (5xx, 429, timeouts, refused or reset connections),
  with a 15-second limit per attempt and waits from 1 to 30 seconds: for
  about 4 minutes on a first start, then exit 1 as before, and until a stop
  during a rejoin, with `leader-election` showing `api_unreachable`.
  Forbidden still fails at once and NotFound still means no CRD.
- Optional components (telemetry, upgrader, rbac, alive, threads,
  state-compactor, heartbeat, crd-watcher) no longer pretend to report
  progress to the supervisor. Stall detection was never possible for them,
  since a timer touched their progress; they are still restarted after a
  crash or an unexpected return. Stall detection stays on the required
  components.
- Custom resource watches that keep failing with server errors or timeouts
  are no longer trusted silently. After 2 minutes without a list or watch
  getting through, a watch that never synced shows `cache_sync_failed`
  instead of `cache_sync_pending`, a synced one is marked stale, and both
  are named in `/health` coverage and the dashboard. Custom resource and
  generic condition checks hold over a stale kind: they neither raise nor
  clear until the watch gets through again, as CronJob schedules already did.
- Kubernetes 1.23 or newer is documented as the minimum; on older clusters
  HPA, PodDisruptionBudget, CronJob and EndpointSlice checks may be
  unavailable. kwatch logs one warning at start on an older server; the chart
  does not block the install.
- The send trail is saved in the state file only while the dashboard runs,
  its only reader; the delivery outbox is kept as before.
- An older state file is migrated in place instead of reset, once a release
  ships a migration step for its version: one transaction with the version
  bump, after a `state.db.pre-migration-v<N>` backup copy when the volume has
  room. A failed migration resets as before (`kwatch_storage_resets_total`
  `reason="migration_failed"`), keeping the file as it was before the attempt.
- The operations guide explains the restart gap on another node (the
  `ReadWriteOnce` volume's detach and attach) and that a zonal disk keeps kwatch
  `Pending` while no node in its zone can take it.
- Ordinary log lines are no longer marked as errors by log collectors. kwatch used to write every line to stderr, which Datadog, Fluent Bit and Cloud Logging read as an error. INFO and WARNING lines now go to stdout and ERROR and FATAL to stderr, with the line format unchanged. `KWATCH_LOG_FORMAT=json` (or `app.logFormatter: json`, which the variable overrides) writes one JSON object per line with `ts`, `level` (`info`, `warning`, `error`), `msg`, `caller` and the key/value pairs as fields, errors on stderr and the rest on stdout.
- Audit lines (Pro) carry a `message`, one short sentence such as `deployment/service-a in prod: alert updated (still open)`, and a `level` (`info` for the digest and silent tiers, `warning` for notify, `error` for page), so log tools no longer show blank rows. Every existing field is unchanged.
- The state file is rewritten while running when it is at least twice the data it holds, not only when most of it is free pages. Keys written in no particular order leave bbolt's pages about half full, and the file is mapped into memory, so a file of 178 MiB holding 75 MiB of data cost about 150 MiB of the container's working set; a rewrite halves it. A copy that would not make the file smaller is dropped and logged once, and the next rewrite waits until the file is twice the size that copy had (that size is kept in the state file, so a restart does not copy it again); a copy a crash left behind is deleted when the file is claimed, so it no longer counts against `KWATCH_VOLUME_LIMIT`. The `self-health` line adds `goHeldMiB` (the memory the Go runtime holds) and `goReservedMiB`, and the Resources card says the memory figure includes the mapped state file.

- Reading which dependency a failed connection names is near linear: a long retry loop repeating a failure and a client name no longer costs seconds per line (a 12 KB line took 40 s, now about 1.5 ms; the text read is also capped at 1 KiB).
- A clock stepped back (an NTP correction, or a restart after one) no longer delays an incident's first message by the size of the step; its hold counts from the corrected time, and no duration is ever printed as negative.
- A config file with many unknown keys is checked in one pass and reports at most 50 of them, the rest counted in one warning ("1450 more config keys are not recognized and are ignored").
- The flight recording keeps the text most causes are read from, scrubbed instead of dropped: a crashed container's first error line, Warning event and condition messages, probe and volume errors and change causes. Credentials go; object and namespace names inside the text get the same pseudonyms as everywhere else in the recording, so a message still names its object; images, email addresses and outside host names get pseudonyms; each text is cut to 512 bytes; changed field values are never kept. A `kwatch replay-export` of a real incident now replays with its evidence. `persistence.flightRecorderText: false` (`KWATCH_FLIGHT_TEXT=false`) drops all free text as before. Read an export before sharing it: scrubbing is a pattern match.
- The cause self-check also keeps its likely misses by name (Pro): incidents whose recovery followed a change to something other than the cause they named, at most 50 over 7 days. `/status` lists each with what changed instead and the `kwatch replay-export` window to export it. Display only, like the counts.
- Cold start on large clusters is about four times faster.

- The state file is written less often for usage history: unchanged records
  are not written again.

- `/health` and `/api/coverage` use one set of coverage reason codes. The
  names `/health` used before are still accepted on input.

- New health components `pod-logs` and `usage-history`, and a new reason
  `trail_restore_failed` for the delivery outbox.

- `kwatch lint` warns when a rule names an alert reason that was removed
  (`ContainerCannotRun`, `Killed`, `DeploymentProgressingFalse`,
  `DeploymentAvailableFalse`, `StatefulSetConditionFailure`,
  `DaemonSetConditionFailure`, `ResourceHigh`, `ResourceCritical`); with
  `--strict` it fails.

- A cold start that restarts again inside the two-minute startup window keeps the roll-ups, digest and listing of the earlier run, and a deposed leader whose store was claimed by a newer one now stops running instead of sending on.

- A large cluster no longer restarts in a loop at startup: the pipeline may take as long as liveness allows (5 minutes) to build, restore and finish its first pass before a stall is declared.
- A panic in a source, the dynamic watch or its retirement is logged and counted instead of crashing the process.
- A watch that had synced now retries through a short refusal (a CRD being recreated, an API restart) for about 90 seconds before the type is refused or its entities are retired, and any CRD or APIService change retries refused types.
- A failed heartbeat ping is retried after 10 seconds, doubling up to a minute, instead of after a whole interval; `heartbeatMonitor.interval` must now be 0 or at least 30.
- `dashboard.port` may equal `healthCheck.port` when the health check is disabled.
- A failed state file rewrite no longer delays the next attempt.
- A failed state file rewrite is retried after 10 minutes, doubling up to 6 hours, instead of copying the whole file on every compactor pass.
- A source that panics now fails the pipeline, so it is restarted with its inputs, instead of leaving one input dead while kwatch looks healthy.
- A fenced state store while this replica still holds the leader lease now ends the leader session (the replica stops being ready) instead of leaving it ready with no pipeline.
- A tick that panics after it decided an announcement or an update no longer leaves the incident believing it was sent; the next tick decides it again.
- The pod placement check no longer reuses a node sample built for another model or before nodes or pods were added at the same instant.

- The install one-liner is now
  `bash <(curl -fsSL https://kwatch.dev/kwatch.sh)`. The old
  `bash -c "$(curl ...)"` form failed on Linux with "Argument list too
  long".

### Helm chart

- `scripts/check-manifest-parity.sh` now renders the chart (`rbac.mode=full`) and fails with a diff when the Deployment (image repository, env names, probes, security context, resources, strategy, volumes) or the RBAC rules of `deploy/deploy.yaml` drift from it, and its probe-timeout check no longer matches 30 or 300.

- `kwatch-scorecard` exits 2 with a message when the input holds no audit entries (`-allow-empty` accepts it), reports how many lines were skipped as not audit entries, and `-h` exits 0.

- Documented: in an offline render (`helm template`, Argo CD) a change to the config Secret does not roll the pod; restart the Deployment, set a checksum in `podAnnotations`, or use a reloader. A rollback to a build with an older state schema loses open incidents and baselines.

- The pod has a `startupProbe`. The memory request stays 128Mi (limit
  512Mi), so upgrades with an older 128Mi limit keep working; set it to
  256Mi or more on large clusters.

- Changing the dashboard password restarts the pod.

- `KWATCH_DASHBOARD_ENABLED` and `KWATCH_DASHBOARD_TRUSTED_PROXIES` are always set,
  on or off and with the list of trusted proxies (empty when off).

- A trusted-proxy range wider than /16 (IPv4) or /48 (IPv6) logs a warning at
  start: any peer inside it can name any client and claim https. Sign-in
  failures through one proxy are capped at 1,000 a minute, IPv6 clients count
  under their /64, and a full failure table forgets its oldest client instead
  of locking out new ones.

- A password chosen in `existingSecret` must be typed exactly; only the
  generated `XXXX-XXXX-XXXX-XXXX` password is accepted in any case and without
  dashes.

- An edition change stops the dashboard of the old edition before the new one
  starts, so it never keeps serving after a downgrade.

- A state file's cached lease counts only with a valid signature, so an
  edited state file cannot start kwatch as Pro or unlock `replay-export`.

- Rendering fails when `dashboard.port` equals the health port, or when the
  NetworkPolicy would deny everything.

- The dashboard NetworkPolicy rules no longer depend on
  `networkPolicy.allowDefaults`.

- `config.investigation` is accepted.

- The least-privilege RBAC covers the Gateway API `udproutes`,
  `backendtlspolicies` and `listenersets`.

- The install notes say how to open the dashboard and recommend the Pro
  heartbeat (`config.heartbeatMonitor`).

### Upgrade notes

- **New state buckets.** `trails` and `usage` are added to an existing state
  file when kwatch opens it; there is nothing to migrate.

- **Removed alert reasons.** A rule that names one of the removed reasons still
  loads and matches nothing; `kwatch lint` now warns, and `--strict` fails.

- **Coverage reason names.** `/health` shows the shared reason codes; the old
  names are still read.

## v1.1.0 (2026-10-22)

### Highlights

- **Annotation and label keys use the `kwatch.dev/` prefix:** `kwatch.dev/ack`,
  `kwatch.dev/owner`, `kwatch.dev/maintenance`, `kwatch.dev/maintenance-until`
  and `kwatch.dev/skip-probe`.

- **A slimmer Community edition.** `/metrics`, readiness probe failures,
  shared-factor causes and a few pod reasons are Pro, which is free during
  early access. Liveness and startup probe failures stay in Community.

- **A report after downtime (Pro).** When kwatch was down for 5 minutes or
  more, its startup message also says what changed and which containers
  stopped while it was away.

- **Liveness follows real work.** `/healthz` fails when the pipeline makes no
  progress for 5 minutes, so a stuck kwatch is restarted.

- Fixes for detection, root cause, paging, messages and runtime.

### Editions

- These leave Community and are now Pro: the `/metrics` endpoint (Community
  answers 404 and logs one line at start), readiness probe failures,
  shared-factor causes ("node X explains N failures"), and the pod reasons
  PodPreempted, PodPreemptedRepeatedly, PodAdmissionRejected,
  PodKilledAtGrace and SchedulingGated (new capability core.pods.advanced).
  Pro is free during early access. Liveness and startup probe failures stay
  in Community.

- A Community install whose configuration sets Pro features is now told once,
  at its first start, which settings are ignored, and the start logs a real
  warning.

- A license key with a space or newline no longer stops kwatch from starting:
  whitespace is stripped and a key that is still unusable is reported as an
  invalid license.

- A mistyped, expired, revoked or conflicting license key now logs one warning
  per reason, shows a `license` component on /health and sends a "Pro is
  disabled: reason" notice, even when Pro never ran.

- Community now keeps the incidents it announced across a restart, so their
  resolves are still sent and a pager alert is not left open; when the
  provider cap leaves a paging service inactive kwatch warns, and the provider
  Community keeps is chosen pager first, then chat, then email.

- Adoption telemetry uses its own ID, separate from the license cluster ID
  (installs get a new telemetry ID once).

- Pro cluster check-ins (the 30-minute ping) are removed. `clusterCheckins`
  and `KWATCH_CLUSTER_CHECKINS` are accepted, ignored and logged once as
  deprecated. Pro only renews its license daily; a revocation applies at
  the next renewal. Use `heartbeatMonitor.url` to learn when kwatch stops.

- The Pro lease and clock guard are mirrored to the
  `kwatch-license-instance` Secret, so offline grace survives `emptyDir`.

- The license clock guard recovers when a wrong clock step is corrected and
  the server signs a newer lease.

- A Pro start no longer logs the Community warnings for a second while the
  license is settling.

- The license renews at once when the kwatch version changes, so the new
  version shows right after an upgrade instead of up to a day later. A crash
  loop at one version makes no extra calls.

### Incidents and messages

- **A namespace outage is one message even when the workloads have a
  Service.** Eight crash-looping Deployments that each sit behind a Service
  were announced and paged one by one, because a Service made each blame
  itself. They are now held and named in one namespace message.

- **A page of another team is never held.** Two unrelated user-facing outages
  that began in the same moment were paged once, because the second looked
  like part of the first. A roll-up pages the first page-tier incident of each
  namespace and holds only the others of that namespace.

- **A restart no longer swallows a rise to page.** An incident held by the
  restored-incidents summary, or one whose fingerprint was adopted during the
  restore grace, that rose to the page tier was never paged. The rise is paged
  at once and told.

- **A roll-up no longer says "all N problems resolved" while a problem lives
  on.** An incident that was closed as moved, or whose recurrence was still
  failing, counted as resolved for the roll-up that named it. The roll-up now
  closes only when the incident that took over, or the recurrence of a
  forgotten one, is over too.

- **A node outage names every node it merged.** A merged node outage reached
  the owners and namespaces of one node only. It now reaches the pods on every
  merged node.

- **A zone that fails minutes after its first node is one outage, one page.**
  When the zone or pool fails as a whole, the incident that paged for the
  first node takes the zone as its root and says its cause was revised.
  Before, a second incident was announced and paged, and the first alert was
  closed as moved while the outage went on.

- **An outage message holds the pages it did not send.** The other page-tier
  incidents of a namespace outage kept the page tier, so their reminders paged
  the pagers for an alert nobody opened. They are held at notify, and a held
  page no longer repeats itself as a "material change" a few seconds later.

- **Held updates widen the route of the resolve.** An update that was held
  (startup summary, outage hold) and rose to a page did not record its
  severity and reasons, so the resolve could miss the pager route. It now
  does.

- **A page is not delayed by digest incidents.** Digest-tier incidents
  settling beside a page counted toward a burst, so the page waited 75 seconds
  instead of 15.

- **A flapping page keeps an open alert.** A page that resolved and failed
  again left the pagers with no open alert after the first resolve. When it
  becomes a flapper, or comes back for the third time inside two hours, one
  update goes to the pagers at the page tier and reopens the alert; the
  resolve of a stable recovery closes it. The held page is not released into a
  second page while the alert is open. A flapper that someone acknowledged
  does not page.

- **One incident panicking costs one incident.** A panic while advancing one
  incident, or in one collecting step of the announcer (digest, listings,
  roll-up), dropped every decision of the tick. Each incident and each step is
  contained on its own, counted and logged, and the others still speak.

- **"Failing again" survives a restart.** A reopened flapping incident that
  restarted before its "failing again" update went out never sent it. It is
  sent, and an owed one is not repeated after a flapping update that already
  said it.

- **A forgotten outage leaves no group memory.** The roots a grouped node
  outage merged stayed in memory after the incident was forgotten.

- **A moved roll-up member closes its chat thread.** A roll-up member that
  spoke on its own and was then closed as moved closed for the pagers only,
  leaving its chat thread open. It is closed in chat too; a member that never
  spoke still closes for the pagers alone.

- **A node that recovered while kwatch was down resolves at once.** After a
  restart its incident waited for the restore grace and the hold (13 minutes)
  to resolve, and said it was down for that long. It resolves as soon as the
  sources synced, and its downtime ends when the node became ready.

- **Late failures of an outage join it.** The sixth and seventh workload of a
  namespace outage, failing a minute or two after its message, were announced
  alone. They are held and sent as one more outage message naming the whole
  outage, and are held at notify when the outage paged.

- **A page that moves to a workload says the node recovered.** When a node
  page was re-rooted to a workload because the node came back, the update gave
  no word about the node. It now says "Node n1 has recovered; the workload
  still has open failures". The incident keeps its page tier.

- **A severity override cannot undo a held repeat page.** An override that
  made a failure critical paged again on a repeat of a page that had just
  resolved. The hold stands.

- **"Moved" waits for the message it points to.** The incidents closed as
  moved said so half a minute before the incident that took over sent its
  "cause revised" update. They close together, the update first.

- **The digest audit entry names every incident.** The audit entry of a digest
  worded 20 incidents and hid the rest. It words 100 and ends with "and N
  more: id, id, ..." naming the others.

- **A flickering failure keeps one incident ID.** A probe that failed for a
  few seconds, over and over, opened a new incident every time. The silent
  incident of the same root is revived under its own ID. The docs now say the
  timeline keeps 7 days or 32 MiB, whichever is reached first.

- **A re-ranked cause does not move an old incident.** An incident announced
  more than ten minutes ago stays rooted where it is when the engine finds a
  new cause that only ties with its root, or one that an alternative of the
  same kind explains as well. Before, a peer that edged ahead every few hours
  moved the incident and told it again each time.

- Fixed a restart that told a rise to the page tier twice: the second,
  identical "material change" update ten minutes later is gone.

- A page that keeps coming back no longer opens a second alert beside the one
  already open for the same outage, and it honors an acknowledgement
  annotation; the once-per-incident rule now survives a restart.

- A node under disk, memory or other pressure that is Ready again after a
  restart no longer resolves early and reopens; only a node that was just not
  ready or had a stale heartbeat resolves at once.

- A late page-tier failure of a namespace outage that already paged is held at
  notify from the first one, so the outage has one alert.

- A quota used up with nothing refused, and CPU throttling while nothing is
  affected, no longer produce a digest line.

- Fixed: text a pod or an event wrote is now quoted byte for byte in every
  message. A double quote, a backtick, a run of spaces or a final full stop
  inside a quoted error no longer cuts it short or changes it in Slack,
  Discord, Mattermost, Teams, Telegram, Matrix, Jira and the other rich chats;
  text that a code span cannot hold exactly goes in a code block.

- Fixed: a change to a Deployment, StatefulSet or other pod template no longer
  shows secret values. An environment variable shows its old and new value
  only when its name is on a short list (host, port, url, level, env, region,
  enabled, timeout, replicas, mode, addr) and the value is a plain word; every
  other literal, and every command or argument that follows a flag, says
  "changed". Query strings of probe paths are hidden too.

- Fixed: a Secret or ConfigMap that was edited shortly before the failure is
  no longer said to "not exist"; the message says it "changed shortly before".
  A missing or deleted one still says it does not exist.

- Fixed: durations and semicolons inside quoted text are left exactly as the
  pod or the event wrote them; kwatch only rewrites its own words.

- Fixed: "Fixed by rollout 15 after N minutes" now measures to the moment the
  failures cleared, not to the end of the resolve hold, and every time in a
  message names its zone ("10:03 UTC"), including the change window, the
  serving certificate expiry and "same as Tue 14:02 UTC".

- Fixed: the update that says someone changed the workload, or its config,
  names the workload in its short text, so a provider that shows only the
  short text (an Opsgenie alert title, an SMS) still says what it is about.

- Fixed: a failure signature is no longer printed between quotes as lower-case
  normalized words that no pod wrote; the cause now keeps the error one of the
  failing pods wrote (`SharedError`) and the message quotes it as written,
  without credentials.

- Fixed: an external endpoint whose probe error says "no such host" is no
  longer described as not accepting connections; it is worded as a name that
  does not resolve, with the error quoted as written.

- Fixed: a fact about a container (memory used against its limit, "its last
  run lasted ...") is no longer said as "It" under a node or Secret lead; the
  message names the container. A fact about a claim no longer drifts onto a
  workload whose quoted crash comes before it ("It is used by ..." now ends
  the usage sentence).

- Fixed: "no memory limit" is only said for memory evictions, a node that was
  only under memory or disk pressure now resolves as "no longer low on
  memory/disk space" instead of "is ready again", and a cause that is the
  workload's own pod ("keeps crashing because its own pod is not ready") is
  dropped.

- Fixed: kubectl `--previous` is only suggested for a container that
  restarted; readiness-only and never-restarted containers get describe pod
  plus current logs. Pages about the cluster DNS, scheduler, controller
  manager, API server and etcd now start with a first step.

- Fixed: affected lists name every namespace when there are several ("a in
  service-c; b and c in media"), a network-policy lead names the caller without
  a capital and no longer lists it as affected, the same quoted error is shown
  once, baseline sentences use each figure's own verdict once, and a container
  recovering with its pod is told once.

- Fixed: an outage of several nodes says "They report ..." and "the nodes may
  be down"; its updates say "Nodes n1-n5 are spreading to ..."; a zone's
  updates speak for the zone and never say "Node a1 is spreading to node a1".

- Fixed: a reminder for a condition that fails nothing (quota used up,
  throttled but ready) says "still the case, for one day now" instead of
  "still failing".

- Fixed: the digest closes with "It is not urgent ..." for one problem, says
  nothing when only resolved ones are listed, and says "one more still
  failing"; "kwatch" stays lowercase at the start of a sentence.

- Fixed: "The error mentions it" is only said next to the quoted error;
  otherwise it is left out.

- Fixed: the "Quoted:" and "Quoted readiness failure:" labels are gone.

- Fixed: the rollback hint says what the command does ("Rolling back to
  revision N, the one before this release, undoes it") instead of promising it
  fixes the failure.

- Fixed: a LimitRange change shows only the bounds that changed.

- Fixed: the namespace outage message ends with a full stop.

- Fixed: removed repeated or empty-information sentences: the rival that
  restated the lead, a service listed again after its Service, the last chain
  hop repeated, "The pod-security changed.", a workload named "storage"
  capitalized, one workload named twice in an update.

- Fixed: an update that only raised the tier says "This is now critical."

- Fixed: messages speak of kwatch in the third person ("kwatch can't see ...",
  "kwatch will write again ...").

- Fixed: removed "work in flight was cut off", "so the restarts are a
  symptom", and the load balancer event label now says "failed to deploy"
  (what happened), not "can't deploy" (a claim about the state).

- Fixed: a release whose image cannot be pulled starts with `kubectl describe
  pod` (the events) instead of `rollout status`.

- Fixed: durations the message writes are in words ("ten seconds", "created
  two hours ago", "three minutes after the release", "30-second grace
  period"); a whole rate reads "12 requests a second".

- Fixed: the node controller's own taints are no longer listed as something
  that "changed before it broke".

- Fixed: a resolve no longer counts the time a node's Warning event stayed in
  its window as time the node was failing.

- Fixed: a Service that selects a typo keeps the clause that says
  no pod has those labels ("selects app=apii, but no pod or workload template
  in shop has those labels").

- Fixed: the webhook consequence states what was seen ("It fails
  closed (failurePolicy Fail); no request has been rejected so far.") instead
  of forecasting that any create is rejected.

- A config map or Secret key change reads "Key app.yaml changed." instead of
  "changed to changed".

- Fixed: the configuration risks quoted beside a failure now state facts only
  ("It runs a single replica.", "Its image has no fixed tag.", "Its containers
  have no memory limit, so nothing caps their memory use.", "It has no
  readiness probe, so Kubernetes sends it traffic while the container runs.")
  instead of "so this is downtime" or "what runs may have changed". A test
  scans every sentence the message writers can say for forecasting words, like
  the one the detectors have.

- Fixed: a quotation shown in its own code block no longer leaves a stray line
  that starts with ". Every error mentions it." or "; its recent events
  include ..."; the words after the block start a sentence of their own.

- Fixed: when a cause revision moves an incident from a node to a workload,
  its resolve now describes the workload ("cart in shop is healthy again. It
  was failing for ten minutes.") and counts that workload's own failing time,
  instead of saying the node is ready again after the whole incident's twelve
  minutes. A page for a node no longer makes the workload it moved to "down".

- Fixed: a digest says "still open", not "still failing" ("one more still
  open, unchanged (...)", "+2 more still open", "... — still open since
  17:14"), for ongoing problems that are standing conditions or configuration
  advice; a reminder of an advice-only incident no longer says "still
  failing".

- **Gap report (Pro).** After kwatch was down for at least 5 minutes, the
  startup message waits until the sources have synced and goes out together
  with a report of the gap: what changed (a net before and after, so 3 to 0
  to 3 replicas is no change) and which containers stopped during it, with
  OOMKilled or the exit code and the restart count. Pods on nodes that went
  not ready during the gap are left out and counted. Community gets one Pro
  line instead (`app.hideProHints` removes it). Baseline learning pauses
  after a gap until the restore grace ends, so a restart storm is not
  learned as normal.

### Detection

- A node that has not been Ready since it joined is now given the ten-minute
  boot window before it is reported as lost, and the report says "has not been
  Ready since it joined N minutes ago". A node that was Ready and then lost
  keeps the 90-second rule. A stale kubelet heartbeat on a new node waits the
  same way.

- A Service that sits behind an Ingress, route, LoadBalancer or NodePort and
  selects labels that no pod or workload template in its namespace carries is
  now reported as soon as it is two minutes old, quoting its selector. A
  workload scaled to zero still counts as a match and stays quiet.

- A Service whose selected pods are all Pending now gets its own "no ready
  backends" finding instead of staying silent.

- A pod that is shutting down on purpose no longer counts as an unready
  Service backend, so a long graceful shutdown no longer reports degraded
  backends.

- The kubelet notices InvalidDiskCapacity, Rebooted, DNSConfigForming and
  CheckLimitsForResolvConf are now informational (digest only), and a kubelet
  note older than the moment its node turned Ready is ignored.

- A Job pod that fails while the Job still has retries left (less than half of
  its backoff limit spent) is no longer announced; it is reported once half
  the retries are gone or the Job fails.

- A container killed for memory is now reported from its third restart instead
  of its fifth.

- Scaled-to-zero, Service backend, webhook backend and init-wait findings now
  wait until EndpointSlices are watched, instead of reading a missing source
  as "no backends".

- Pods the kubelet rejected for AppArmor, an unsupported pod feature,
  pod-level resources or a volume attachment limit are now named as admission
  rejections; pods ended by a node shutdown are no longer reported as
  admission failures.

- A pending kubelet-serving certificate request and an unallocated device
  claim now count their wait from the object's creation time, so a restart of
  kwatch no longer restarts the wait or resolves and reopens the finding.

- Failed pods and terminated containers now date themselves from when the
  container ended and drop to the digest after fifteen minutes; any failed
  Job, not only a CronJob run, drops to the digest after a day.

- Removed reasons and modes that nothing raised (ContainerCannotRun, Killed,
  DeploymentProgressingFalse, DeploymentAvailableFalse,
  StatefulSetConditionFailure, DaemonSetConditionFailure, ResourceHigh,
  ResourceCritical) and the rollout condition checks registered for
  StatefulSets and DaemonSets, which have no such conditions.

- A scaled-to-zero workload that is routed to turns informational exactly one
  day after the scale-down, without waiting for another change.

- NetworkUnavailable on a node younger than the boot window is held back until
  the node is ten minutes old.

- A controller's "cannot create pods" event now stays current for one more
  window while the controller is still short of pods, so the finding no longer
  clears between its backoff retries.

- A routed scale-to-zero finding now dates itself from the cluster's own
  record of the scale-down, and says "since before kwatch started" when it
  cannot be dated.

- A failed pod of a DaemonSet on a node that is leaving (deleting, cordoned,
  tainted for removal, not ready, gone or just joined) is no longer reported.

- A detector panic no longer clears the findings of the entity it was working
  on: that detector's earlier findings are kept while the other detectors'
  fresh results still apply, and the entity is checked again within a minute.

- A custom resource's failing condition now quotes the controller's message.
  Failing=True and Succeeded=False are reported once they last two minutes;
  generic, custom and route/listener condition ranking share one table.

- Node conditions that a node problem reporter sets (such as
  ReadonlyFilesystem or KernelDeadlock) now reach the digest after they have
  held for the node-condition grace.

- A DaemonSet that keeps reporting misscheduled nodes now appears in the
  digest.

- Warning events whose reason is shown by a pod's or node's own state
  (BackOff, Failed, Unhealthy and others) are no longer hidden when a custom
  resource's controller reports the same reason; the endpoint controller's
  failures are no longer hidden either.

- An expired TLS Secret is called unused only when Ingresses and pods are both
  watched, and the wording says "no pod or Ingress mounts or references it".

- Findings that hold only inside a time window (a pod preemption, a
  PodDisruptionBudget overlap flag) are checked again when the window ends
  instead of lingering.

- Finding summaries no longer predict ("pods may be evicted", "will fail on
  its next restart", "a finalizer is likely blocking it"); they state what is
  true now, and configuration risks state the configuration only.

- The "exec format error" finding states the node's architecture and quotes
  the error instead of claiming the image has no build for it.

- A webhook configuration that calls two Services with two failure policies is
  now judged per Service: a missing backend behind an Ignore webhook is a
  digest line even when another webhook of the same configuration fails
  closed, and a dead backend behind a fail-closed webhook is no longer hidden
  by an earlier dead one behind an Ignore webhook.

- Events the kubelet records against a container (back-off, probe failures,
  kills, image pull failures) are no longer reported as unusual events on top
  of the failure the container's own state already shows, so a failing pod's
  incident closes when the pod recovers instead of staying open with a "cause
  now known" message about an event kwatch already reads.

- Removed two failure modes that nothing raised (CannotRun, ConditionFailure).

- A DaemonSet with exactly one misscheduled node now says "1 node runs its
  pod" instead of "1 nodes run its pod".

- An expired TLS Secret whose users cannot be told yet (Ingresses or pods not
  yet watched) is now a warning that only says it expired, not a critical
  outage; it is critical only when a pod or Ingress is known to use it.

- A custom resource or other object reporting Ready=Unknown is now reported
  after five minutes (the time a controller gets to observe a change) instead
  of two, unless another failing condition is reported with it.

- A node condition that is True but has no message and is not a type a node
  problem reporter is known to set no longer adds a digest line on its own; it
  stays as evidence inside the incident of a real failure of the node.

### Root cause

- A stuck-deleting finalizer is no longer blamed on a controller that only has
  a similar name. A workload is named as the handler only when the owner of
  the finalizer entry, a label or annotation key, container arguments, a
  ServiceAccount role that writes the API group, or a webhook of the group
  ties it to it. A workload named like the controller is mentioned as
  unconfirmed.

- Messages for a finalizer nothing handles now say "no controller in the
  cluster is known to handle it (API group ...)" instead of "no running
  controller found".

- Stuck-deleting messages quote the held object's own detach error, or the
  latest Warning event on the object, when a controller outside kwatch's view
  says why it cannot finish.

- The controller of a finalizer is searched cluster-wide, including for
  cluster-scoped objects.

- A finalizer handler that appears or changes after the objects were first
  explained now updates the explanation.

- Causes that are not objects kwatch watches, such as a finalizer, now carry
  the time their first failure began, so a late takeover of an older incident
  is refused.

- A rival cause that scores higher than the stated one is now always told as a
  rival.

- Roles and bindings are now read in a compact form (API groups they may
  write, bound ServiceAccounts) instead of metadata only.

- When several workloads in one message have all their replicas failing, each
  "Checked:" comparison now names its workload ("all 6 replicas fail, on 3
  nodes (api)") instead of repeating the same words.

- Fixed: a Secret, ConfigMap or other object that was changed after the pods
  began to fail (a fix attempt) is no longer blamed for the failure. Each
  failure is dated by its own start, a node's own conditions are still exempt,
  and an object edited after the failure is no longer listed as "healthy and
  unchanged".

- Fixed: a RoleBinding or ClusterRoleBinding that was changed
  or deleted is blamed for a "forbidden" error only when it binds the
  ServiceAccount the error names (or the pod's own account); a binding of
  another account is no longer blamed. A deleted binding keeps the accounts it
  bound on its tombstone for this. A binding whose subjects are unknown stays
  a suspect.

- Fixed: a recent change is no longer proof on its own. A Role or RoleBinding
  that was only created is never blamed for a "forbidden" error, and an RBAC
  change is not blamed when the error names a different ServiceAccount than
  the pod's own; a NetworkPolicy is blamed only when the failure is a
  connection error; an edit of a Secret or ConfigMap is capped below "likely"
  when the failures quote a defect of the program's own code (a nil
  dereference, an index out of range) and nothing names the edit; and a defect
  in the program's own code now counts against a config, policy, permission or
  node cause.

- Fixed: a probe that checks a port the container does not declare is blamed
  only when the probe cannot connect (a readiness failure, or a liveness kill
  with a refused connection). An app that crashes for its own reasons is no
  longer told to change a probe port that works.

- Fixed: a workload blamed for its own setting (a probe port, a memory limit,
  a startup budget) no longer gains confidence from its own pods failing, and
  its own name in its own log lines no longer counts as an error that
  "mentions it". Such a cause now reaches "likely" or "high" on its own
  evidence.

- Fixed: a Secret is blamed for a failed image pull only when the pod pulls
  with it (imagePullSecrets) and the registry refused the login. An
  environment Secret edited before a wrong image tag is no longer blamed for
  "manifest unknown".

- Fixed: a Service of type ExternalName named in a connection error is no
  longer called a Service "with no ready endpoints"; it has none by design.

- Fixed: a caller whose own error is a defect of its code (a nil dereference,
  an index out of range) is no longer chained to a failing database or Service
  just because its configuration names it.

- Fixed: a node shared by three failing workloads is no longer suspected when
  their errors are defects of their own code.

- Fixed: an object named like a common word (a ConfigMap called config,
  default or data) is no longer matched by prose that holds the word, and when
  a refusal names one LimitRange of a namespace the other LimitRanges are not
  blamed.

- A failing node agent (a log shipper, a proxy, a network plugin) is no longer
  blamed for unrelated crashes beside it. It is blamed only when most workload
  pods on its node fail together and each failing workload runs a healthy
  replica elsewhere. A storage-driver error ("driver name X not found in the
  list of registered CSI drivers") blames only an agent that is given that
  driver's name, and a DaemonSet that registers the driver but has no pod on
  the node is named as the cause.

- A crash-looping node agent is now blamed from its first crash, without
  waiting three minutes for its pod to turn unready, and the node it runs on
  is no longer a second root for the same fault.

- An external endpoint is no longer called unreachable when kwatch's own probe
  connects to it, or when only the pods on one node fail while the same
  workload calls it fine from other nodes (the node is then the suspect).

- Pods that name no image pull Secret, beside healthy workloads that pull from
  the same registry with one, are now blamed for their own configuration
  instead of the registry.

- A crashing controller is now found as the root of its custom resources
  whatever its field manager is: the workload whose ServiceAccount may update
  the resource's API group (read from Roles and bindings) is the controller,
  and it is recognized as down as soon as its pods crash, not minutes later.
  Gateway API routes are linked to their gateway controller the same way.

- A refused create that says its ServiceAccount was not found now names the
  missing ServiceAccount as the cause, in one incident with the ReplicaSet and
  the Deployment.

- A pull Secret that changed up to a day before a new pod's pull was refused
  (401, 403) is now named as the cause, and the registry's own answer is
  quoted.

- One workload that fills the disk of one node, is evicted, and fills the next
  node is now one incident rooted at the workload, not one incident per node.

- "N of M dependents fail" now counts every dependent of the cause, not a
  sample of 32.

- A pod that is refused with its own ServiceAccount named as the user, where
  no role binding names that account (directly or through a group of
  accounts), is now explained by that: the account is bound to nothing. With
  the bindings not watched, or one changed in the window, the cause stays
  unknown.

- The first error line of a crashed container's previous log now reaches the
  root-cause engine even when the container left a termination message that
  says nothing, so a crash whose log names the Service or endpoint it could
  not reach is explained by it.

- Connection URLs in a workload's arguments or environment no longer leak
  password or user-name fragments into the model or replay fixtures; only the
  host is read.

- An RBAC binding that names every account (or a whole namespace's accounts)
  is now treated as binding the refused account, and a binding whose subject
  list was cut at 32 entries is treated as unknown instead of as binding
  nobody, so the right RBAC change is no longer dropped or falsely cleared.

- A failing node agent is now recognized as the CSI driver's plugin when the
  driver name only appears in the kubelet socket path (registration path,
  socket variable, plugin directory) or in the DaemonSet's arguments.

- A workload that fills the disks of several nodes is no longer described as
  having "failing workloads that all depend on it" or as having "crossed its
  eviction threshold"; the message now says it fills the nodes' disks and pods
  on them are evicted.

- Long Warning event messages keep their end when shortened, so a stuck
  deletion still shows the reason the controller gave.

- A Service named in the configuration is no longer blamed as "missing" when
  the lookup got no answer (EAI_AGAIN, server misbehaving) or cluster DNS is
  failing, so cluster DNS is named instead of a two-cause hedge.

- A workload failing on its own is no longer shown as the rival of a
  shared-node or chain cause, and an unprocessed edit is no longer blamed for
  the controller not reconciling it (apiserver throttling), so those incidents
  blame the right entity.

### Delivery and providers

- Fixed: chat messages no longer delete underscores or stars from names in
  italic or bold text (Slack and Google Chat write such text plain), keep runs
  of spaces in code spans, and carry backticks in code blocks instead of
  replacing them with a look-alike character.

- Fixed: the Microsoft Teams card shows the incident title as escaped text, so
  a title taken from the cluster cannot become a link or a mention.

- Fixed: ilert sends notify and low tier incidents at priority LOW; only a
  page-tier incident gets the configured priority, so a warning no longer
  pages.

- Fixed: Telegram messages neutralize @username in text a pod wrote, so a log
  line cannot notify a person or a channel.

- Jira shows a quote that contains braces in a {noformat} block, byte for
  byte, instead of dropping the braces.

- An Opsgenie alert whose close is answered 404 is retried in the background
  for up to 5 minutes without holding the provider queue, then given up with
  an info log and kwatch_delivery_resolves_lost_total.

### Security

- Fixed: redaction now also removes PGPASSWORD-style names, pass= and PASS:,
  curl -u user:password, redis-cli -a, sshpass -p, docker login -p, Azure
  AccountKey and shared access signatures, X-Amz-Signature, X-Goog-Signature,
  session ids, docker config auth values, PGP private key blocks, Stripe
  restricted keys, Grafana, Vault, DigitalOcean and age tokens, a bare token
  before the @ of a web address, passwords that contain commas or semicolons,
  Digest response values and "the password is X" prose.

- Changed: private addresses (10.x, 172.16-31.x, 192.168.x, 100.64.0.0/10,
  169.254.0.0/16, fc00::/7, fe80::) now stay visible in log lines as they
  already did in events and termination messages, which is what the evidence
  policy in the docs says and what the owner annotation after an address
  needs.

- Fixed: redaction treats 100.64.0.0/10 and 169.254.0.0/16 as private
  addresses and redacts "the password is X" prose.

- An edit of a hidden environment variable or command-line value is no longer
  dropped from "Only change in revision N", so a release whose only edit was
  FOO=1 to FOO=2 still says "env FOO changed".

- An environment value that merely starts with "from " is hidden like any
  other literal; references to Secrets and ConfigMaps are told apart by
  origin.

- Command words after "password", "token", "secret", "key" or "auth", long
  random words, and probe path segments that look like tokens are hidden in
  change descriptions.

- A quote mark hidden inside a word can no longer slip a password past the
  redactor, and no message field can carry a stray quote marker.

- "PASS: TestName" Go test output, pass_through=true and proxy_pass=... are no
  longer redacted; a quoted curl -u 'user:pw' / --user "user:pw" and a quoted
  password cut off before its closing quote are now redacted to the end of the
  line.

- The license, the adoption telemetry and the update check always verify TLS;
  `app.insecureSkipTLSVerify` applies to alert providers only.

- The permission audit checks the license instance Secret when a license key
  is set.

- A KwatchConfig may now set only the fields of the CRD schema; license,
  status endpoint, Secret watching and other settings are refused. It can turn
  telemetry, check-ins and the update check off but never back on, and cannot
  add probe targets that name loopback, link-local or metadata addresses.

- The kubelet client no longer follows redirects; the update notice accepts
  only a strict version tag and compares pre-releases correctly.

- Probe targets added by a KwatchConfig are refused at connect time when their
  name resolves to a loopback, link-local (cloud metadata), unspecified or
  multicast address; in-cluster private addresses such as Service ClusterIPs
  are allowed, and anything else can be listed in the mounted configuration.

### Performance and operations

- Fixed a startup slowdown on large clusters: with the flight recorder on, the
  initial sync of a 20,000-pod cluster no longer copies the whole recording
  queue on every event, and the change history no longer copies its ring on
  every change once full.

- Fixed incident acknowledgement lookups, the downtime fingerprint snapshot,
  two boot-grace checks and the namespace-label scope check copying every
  attribute of an object to read one; error-line signatures are now remembered
  (bounded), so the decision loop allocates less per tick.

- Fixed a wall-clock step (NTP correction, resumed VM) being able to fake or
  hide a stalled component: stall detection now uses elapsed monotonic time.

- A panic while trimming an informer object, or in a crash-log, control-plane
  probe, model pruning, flight recorder, storage, history or audit worker, is
  now contained: it is counted (`kwatch_panics_recovered_total`, new
  `background` stage) and logged, and the process keeps running instead of
  restarting. The object that failed to trim is cached as an identity-only
  stub that never holds Secret data, and the resource shows `handler_panics`
  on `/health`.

- Fixed a KwatchConfig deleted while its informer was down staying applied
  until the next restart: kwatch now notices the missing object after the
  informer is rebuilt.

- Fixed `/health` showing `handler_panics` as the generic `component_failed`.

- A required kind that is forbidden or not served now shows on `/health` with
  its reason while kwatch waits to start, instead of staying silent until the
  first sync; readiness is unchanged.

- `/health` now degrades a synced kind whose watch has kept failing for two
  minutes (`cache_sync_failed`) until it recovers; readiness is unchanged.

- Fixed the translator describing the previous object twice on every update.

- Active probes now run at most 32 at a time per round.

- Announcements whose investigation found no free slot are now held up to the
  output wait and retried as slots free, and a storm of new incidents gives
  the investigation slots to the loudest tier first.

- The order in which entities waiting for a synced kind are re-evaluated is
  now deterministic.

- In least-privilege installs, kinds the API refuses for permission are
  retried less and less often (at most every four hours), and the log has one
  line per discovery pass listing them instead of one line per kind every 30
  minutes.

- Storage write failures are now logged for the first failing batch and then
  every 30th, with a line when writes recover, instead of every second; the
  history writer stops for good when the state file is claimed by a newer
  leader, like the incident writer.

- Documented how long readiness waits for optional kinds (two minutes, not
  configurable).

- Fixed the `kubelet-stats` health component degrading on node churn: a node's
  kubelet now counts as unreachable only after two failed polls in a row, and
  never while the node is under ten minutes old or cordoned.

- The README Helm quick-start installs no provider; kwatch now warns at start
  when no provider is active and the chart notes say so.

- An invalid KwatchConfig at startup now falls back to the last one that
  applied cleanly (kept in the state file), and a notice is sent once per
  refused spec.

- `kwatch replay-export` and `kwatch version --json` read the effective
  edition from the running installation's state file, so they work on Pro.

- `kwatch lint` and `kwatch test-alert` use the providers the edition actually
  runs.

- A wrong boolean in KWATCH_TELEMETRY, KWATCH_WATCH_SECRETS,
  KWATCH_CRD_ENABLED or KWATCH_CLUSTER_CHECKINS no longer stops kwatch: it
  logs a warning and uses the safe side. A license key written as text in the
  configuration file is warned about.

- During an edition rebuild the health port keeps answering liveness until the
  new generation takes it over, so a slow rebuild no longer risks a liveness
  restart.

- The KwatchConfig API types encode an explicit `enabled: false`.

- The feature catalog says Community detects nodes that are not ready, and Pro
  adds pressure and draining.

- The startup log says why the Community edition keeps the Secret watch.

- `kwatch lint` and `kwatch test-alert` now have tests proving they apply the
  Community provider cap.

- `kwatch lint` and `kwatch test-alert` read the state file once per run
  instead of copying it several times, and `version --json` and
  `replay-export` use an injected clock.

- The error-line normalizer memo is no longer a process-wide global; each
  detection tracker owns its own.

- `make alert-quality-gate` now also runs the check that the scorecard gates
  see root-cause regressions.

- When the last good KwatchConfig cannot be read at startup (lock timeout,
  unreadable file, invalid kept spec), kwatch logs the reason once at Info
  level.

- The alert-quality scorecard can now see root-cause regressions: it fails on
  any labeled scenario that states a wrong root at likely confidence (0.50)
  or higher, and on any scenario whose first message names a wrong root even
  if a later message corrects it.

- The scorecard judges every message of a scenario, reports the time to the
  first message that states the right root, and counts a right root found with
  a stated cause apart from one reached by falling back to the failing entity
  with no cause.

- A scenario's must-not-blame list now also covers the rival of a hedged cause
  and any message sentence that names an entity as the cause.

- A per-scenario ratchet (`internal/scenarios/testdata/ratchet.txt`) fails
  when a labeled scenario that passed stops passing, or states its cause at a
  lower confidence level.

- A mutation check switches the specificity scorer, every veto and the
  counterfactual checks off and fails unless a scorecard gate notices.

- Advisory states (a quota used exactly, pods throttled but ready, a budget
  that allows no disruption) are part of the staging day's non-events, so
  "advisory findings never produce a message of their own" is measured.

- The scenario harness models a kind kwatch cannot list as never synced,
  judges independent roots in any order, dates incidents listed in a roll-up
  by the roll-up, and the advisory documentation now says one thing
  everywhere.

- 38 adversarial scenarios (look-alike names, unrelated recent changes,
  independent faults sharing a node, states that must stay quiet) joined the
  labeled library as permanent regression tests.

- `/healthz` no longer always answers 200: it fails when kwatch leads and its
  pipeline loop has made no progress for 5 minutes, so the liveness probe
  restarts a stuck pod. A standby wait or a slow start does not count.

### Helm chart

- The least-privilege chart rules now include PriorityClasses, RuntimeClasses,
  IngressClasses and ReplicationControllers, so a missing PriorityClass,
  RuntimeClass or IngressClass is detected again; after the first discovery
  kwatch logs one warning naming the kinds it cannot watch and shows a
  degraded `coverage` note on /health.

- The chart gains `priorityClassName`, `imagePullSecrets`, `extraVolumes` and
  `extraVolumeMounts`, rolls the pod when an existing license Secret changes
  (where Helm can read it), and renders the license instance Secret and its
  Role only when a license key is configured (`license.instanceSecret` forces
  them).

- The sizing table now says what the non-pod objects add.

- The chart and manifest no longer set `karpenter.sh/do-not-disrupt` by
  default, so Karpenter can consolidate kwatch's node; opt in with
  `podAnnotations`, and see the docs for PodDisruptionBudget guidance.

### Upgrade notes

- **`/metrics` is Pro.** On Community it answers 404 and logs one line at
  start. Remove the Prometheus scrape of a Community install, or add a
  license key (Pro is free during early access).

## v1.0.0 (2026-10-19)

### Highlights

- **The `KwatchConfig` API is now `kwatch.abahmed.dev/v1beta1`.** The CRD
  serves both `v1beta1` (stored) and `v1alpha1` (deprecated) with the same
  schema, so existing `v1alpha1` objects keep working without any change and
  are read as `v1beta1`. Update the `apiVersion` in your manifests when
  convenient; `kubectl` prints a deprecation warning for `v1alpha1`.

- **Messages quote the latest evidence.** When a finding's summary or
  evidence changed after its incident had formed (a restart count, the
  last run), the incident kept the first copy and a later update showed
  stale lines. The incident now replaces its copy in place. Counts, times
  and ids alone do not count as new, and a refresh never sends a message
  on its own.

- **The cluster model uses half the memory per pod.** Attributes,
  relations and graph edges are stored in compact slices instead of nested
  maps, so 20,000 realistic pods take about 520 MiB in total (was about
  880 MiB). The Memory section of the operations guide and the chart now
  carry a pods-to-memory sizing table; the default 512Mi suits about 8,000
  pods.

- **A restart no longer reads the nodes already cordoned as a fresh
  drain.** Nodes that are leaving when kwatch starts are the starting
  state, not a displacement, so they no longer hold re-failures for up to
  15 minutes. A node a restored node incident stood on, gone by the first
  look, counts as removed then. The node check also reads three
  attributes in bulk instead of copying every node.
- **A provider that panics no longer takes kwatch down.** A panicking
  send counts as a failed attempt, and a job that fails three sends in a
  row is given up, also across restarts. A panic in any optional
  component restarts that component with a backoff.
- **The delivery outbox writer, dynamic watches and the CRD watcher come
  back after a panic.** Each is restarted with the same one second to one
  minute backoff; an outbox batch is never lost to a panic. After three
  failures in a row /health shows `delivery-outbox` as degraded
  (`persistence_write_failed`) or the CRD watcher as failing, and a dead
  dynamic watch reports its kind as not synced until it is rebuilt.
- **A node that returns and stays down pages again.** A repeated page is
  still held for a flap, but one that keeps failing for the page settle
  plus the base hold pages once more.
- **Nodes lost together are one incident and one page.** Nodes, zones and
  pools failing in one settle window share an incident that says how many
  nodes are down; a roll-up of pages pages once.
- **Evicted pods left over after node pressure clears are history.** An
  evicted pod no cause explains, whose workload runs all its replicas,
  opens no incident.
- **A node suspected of being the shared cause takes its workloads back
  when it fails.** They rejoin its incident instead of being announced
  again beside it, and its recovery says the node is ready again.
- **The scorecard gates pages per outage, incidents left open after a
  fold, and recoveries said while members still fail.**
- **A joint recovery message that fails to compose no longer loses
  resolves.** When the one message for several recoveries cannot be
  written, the lead goes alone and each other resolve is sent on its own.
- **A pod that cannot mount a volume because the CSI driver is not
  registered on its node now points at the node plugin.** The mount or
  attach failure quoting "not found in the list of registered CSI
  drivers" joins the failing node-agent pod on that node, so one
  incident names the plugin instead of two unrelated problems.
- **A node whose kubelet reports an x509 certificate error says so.** The
  node message now quotes the certificate error itself ("Its kubelet
  reports \"x509: certificate has expired...\"") instead of cutting it
  off behind a long prefix.
- **A lost node reaches the teams whose pods run on it, from the first
  message.** A node has no owner and no namespace, so owner- and
  namespace-routed providers heard about it only on a later update, or
  never. An incident rooted at a cluster-scoped object (node, zone) now
  routes by the owners and namespaces of its members and of the pods on
  its nodes, from the first announcement; the resolve uses the same route.
- **A zone failure counts its nodes, not their findings.** "Four nodes have
  not reported" for two lost nodes counted a node's heartbeat and
  not-ready findings separately; the lead now counts distinct nodes.
- **A broken node agent is quoted in the node message.** When the node-level
  incident's members include a crash-looping kube-system container, its own
  last error is quoted ("Pod aws-node-x in kube-system fails with ...").
- **CoreDNS down without kwatch's DNS probe is one incident.** The
  coredns/kube-dns Deployment that runs but never gets ready now folds under
  the cluster DNS outage the clients' name-resolution errors show, instead of
  announcing ten minutes later as a separate incident.
- **A dial to a Service's ClusterIP is not an "external endpoint".** Addresses
  that are a Service's ClusterIP or a pod IP in the model are in the cluster;
  the message names the Service that has no endpoints.
- **Spread and worsening updates name workloads, not pods.** "spreading to
  service-c-app0 and service-c-app1 in service-c and five others" replaces lists of
  pod and container names, with replicas of one workload counted once.

- **A rollout stuck on a ReadWriteOnce volume names what holds it.** A
  "Multi-Attach error" is now its own failure, held for two minutes so a
  normal rolling update that detaches in time stays quiet. A persistent
  one reads "api can't start: its volume pvc-data is still attached to
  node n1 (used by pod api-6d, terminating)" and blames that pod, or the
  node when only the attachment is left. Pods that finished or are
  themselves still waiting for the volume are not named as holders.
- **A claim Pending because its provisioner is down names the provisioner.**
  The claim's StorageClass provisioner is matched to the Deployment or
  StatefulSet that serves it: by the full provisioner name in its
  arguments, name or image, else by whole words of its name and images
  (no vendor names built in; generic words such as "csi" or "driver" do
  not count, and built-in provisioners match nothing). A controller
  scaled to zero counts as having no ready pods. It is the cause only
  when one workload matches, or all that match are down; when none is
  found the note says kwatch sees no workload in the cluster serving it
  and quotes the provisioning failure.
- **A claim with no storage class and no default class says so.** "Claim
  data-0 sets no storage class and the cluster has no default one" is
  raised only when no StorageClass is the default and no free static
  volume fits, and never for a claim that selects its volume by labels.
- **A restart no longer makes the cause look late.** Right after kwatch
  starts, some findings are stamped with the time kwatch first saw them
  while pods keep their cluster times. Mixing the two used to read as "it
  began after the failures" and could name the restart as when the cause
  began. That comparison is now skipped, and a start that is only the
  time kwatch noticed is not shown as when the problem began.
- **A container the kubelet refuses to configure is no longer called
  "missing something".** "Its configuration references something
  missing" is said only when the pod really references an object that
  does not exist. A rejected `runAsNonRoot`, a bad `subPath` or an invalid
  environment variable name reads "cannot start: the kubelet rejected its
  configuration", with the kubelet's own message quoted.
- **A host port taken on every node is explained.** A pod Pending with
  "didn't have free ports for the requested pod ports" now names, for the
  closest node of each pool, the pod that already holds the same host
  port.
- **One workload names a failing node agent only by its own error.** A
  single victim is blamed on the agent when its error names the agent's
  job (the network plugin, a CSI driver). A lone application pod beside
  a failing agent is not blamed on it without such words.
- **A registry that is rate limiting pulls is named as such.** The note
  says "is rate limiting pulls" (and "cannot be reached" for an
  unreachable registry) instead of the generic "refuses the image pulls".
- **A node that stays cordoned no longer hides repeat failures.** Only
  a node that starts leaving (or is removed) counts as a displacement, so
  a failure that comes back on a node cordoned for days is "failing
  again" instead of being held and opened as a new incident.
- **The liveness advice is kept when the why-now sentence says the
  numbers.** The startupProbe or longer-delay remedy was lost whenever the
  joined sentence carried the liveness numbers.
- **Restored health marks live their 24 hours.** The first inventory prune
  no longer drops marks of an entity that was not observed yet.
- **"Who scaled it" looks back as far as the model keeps changes (24
  hours),** not 7 days it never held.
- **A digest problem that comes back is listed again after its notes age
  out,** and the per-incident digest bookkeeping of resolved incidents is
  released.
- **The flight recorder no longer skips an observation after a failed
  write.**
- **Jira code spans escape wiki markup.** `*`, `_`, `[~user]` and the
  rest of the wiki markup inside `{{...}}` are escaped, so a quoted log
  line is no longer formatted or turned into a mention. The unused
  `escapeWiki` helper is removed; the Jira dialect does the escaping.
- **SNS subjects keep their words.** Accented Latin letters and
  typographic punctuation are transliterated to ASCII, other characters
  are dropped, and the gaps collapse, instead of "shop    and.". A
  configured subject is cleaned the same way.
- **Feishu and DingTalk render the note in their own markup.** The note
  was sent as raw Markdown, so code spans arrived as literal `*x*` and
  backticks. Feishu cards get inline code and code blocks; DingTalk, whose
  markdown has no code, gets escaped text and block quotes. Feishu `<at>`
  tags and DingTalk `@phone`/`@all` text are broken so kwatch text can
  never mention anyone.
- **Webex and DingTalk cut messages to their size limit.** Webex markdown
  is held to 7439 bytes and the DingTalk request body to 20000 bytes
  (assumed from the platform documentation), cut by whole blocks so no
  code fence is left open.
- **Quoted cluster text cannot mass-mention on any chat provider.** The
  shared neutralizer now also breaks Slack's `<!here>`, `<!channel>` and
  `<!subteam^...>` (which Mattermost and Rocket.Chat webhooks expand too),
  and Flock sends neutralized text. Every chat provider's contract test
  has a `mentions` case with `@channel @everyone <!here> @all` and fails
  on any live mention in the request.
- **Every alert provider has a contract test against a golden request.**
  Seven canonical messages (page open, notify update, resolve, digest,
  markdown with code, unicode, near the size limit) are sent through each
  provider to a recording server and the exact method, path, query, pinned
  headers (secrets redacted) and normalized body are compared with a
  committed golden under testdata/contract, with API-shape checks for keys,
  severity, resolve and size limits. Goldens change only with a scoped
  -update. `make provider-smoke` is an opt-in smoke test of Slack,
  PagerDuty, Opsgenie, Teams and webhook against real accounts, skipped
  without its KWATCH_SMOKE_* variables.
- **Short application output is no longer dropped from size-limited
  messages.** Discord (and any provider using the shared rich renderer with
  a limit) omitted the output block when the output was under 40 bytes.
- **Splunk On-Call alerts post to the right URL.** The REST path was built
  as routing key then API key; it is now API key then routing key.
- **The Secret access that comes by default is now stated.** With
  `watch.secrets` on (the default) kwatch's ServiceAccount can read every
  Secret in the cluster; kwatch keeps only hashes. Helm prints a warning
  after install, kwatch logs one INFO line at startup while Secrets are
  watched, and the README and docs say it plainly. Behaviour is unchanged:
  `watch.secrets=false` removes all Secret access (`rbac.mode=least-privilege`
  alone does not).
- **Every reason Kubernetes emits is classified, and the rest is counted.**
  A checked-in snapshot of the container waiting and terminated reasons,
  pod reasons, kubelet, scheduler and controller Warning events and built-in
  condition types of Kubernetes 1.37 (internal/detection/upstream) is held
  against the reason registry by a test, so a reason kwatch ignores fails CI.
  The gaps it found are closed: about 60 Warning event reasons (kubelet
  start and node events, controller, storage and load balancer failures), the
  RegistryUnavailable and PreCreateHookError waiting reasons, and the
  ModifyVolumeError claim condition. Warning events that were only digest
  material after three repeats are now findings of their own severity.
- **The Kubernetes reason corpus is generated from the source, not typed.**
  `cmd/upstreamreasons` reads the kubernetes/kubernetes tag that matches
  k8s.io/api (v1.37.1) with go/ast and writes the event, waiting, pod and HPA
  condition reasons; `make upstream-check` fails when the committed files
  drift from the tag and `make upstream-reasons` regenerates them (both need
  network; `make verify` stays offline). Against the old hand-written list it
  dropped reasons Kubernetes never emits (FailedGetMetrics, FailedConvertHPA,
  HostPortConflict, FailedCallingWebhook and others), renamed
  WarnAlreadyMountedVolume to the real AlreadyMountedVolume, and added the
  admission, certificate, resize, Job, CronJob and CRI image reasons it had
  missed. FailedUpdateScale stays as an HPA condition reason; its event is
  FailedRescale.
- **A container waiting in an unknown state is never assumed healthy.** A
  waiting reason that is neither a known failure nor known progress
  (ContainerCreating, PodInitializing) is reported after two minutes as a
  warning that quotes the reason and message. An unknown terminated reason
  with a non-zero exit was already an Error finding.
- **`/status` shows what kwatch could not explain.** "Unexplained (last 7
  days)" counts every occurrence of a Warning event reason without a
  registry entry, and incidents that stayed "cause not clear", with the top
  reasons, failure modes and a redacted sample. Counts are bounded, kept in
  the state file, and exported as
  `kwatch_unexplained_total{kind=event|incident}`. Display only; the
  alerting for events without a registry entry (three repeats, digest) is
  unchanged.
- **Fewer notifications at the busiest hour.** A "cause revised" update that
  only takes a known cause back (its evidence aged out, nothing new was
  found) is no longer sent for notify and lower incidents, and incidents that
  only a roll-up named and that resolve in the same moment get one message
  listing them all. The staging-day peak falls from 29 to 25 notifications an
  hour; every other gate is unchanged.
- **More exit codes are named.** A container that ends with 132, 134, 135
  or 136 is now reported as an illegal instruction, SIGABRT, a bus error or
  an arithmetic error (like 139 already was), and a crash loop with one of
  them is named after it. Exit code 255 is explained as a status of -1 or out
  of range. No change for the codes named before.
- **Probe changes show real timings.** A probe that leaves its period,
  timeout or failure threshold unset is now shown with the Kubernetes
  defaults (every 10s, timeout 1s, 3 failures) instead of "every 0s, timeout
  0s, 0 failures" in "changed the readinessProbe from ... to ...".
- **Real incidents become regression tests.** Kwatch now keeps a bounded,
  sanitized flight recording of what its sources observed (48 hours, 64 MiB
  at most, names hashed, no messages or log text, no Secret detail).
  `kwatch replay-export --since 2h --out incident.jsonl` writes a window of
  it in the format the scenario library loads, and the scorecard reports a
  separate "recorded" category that is scored but never tuned against.
  See "Capturing an incident" in docs/production-operations.md.
- **`/status` shows whether the named cause was the fix.** Per rule, "cause
  confirmed by the fix in N of M resolved incidents (last 7 days)": did
  recovery follow a change to the cause, to something else, or to nothing.
  Display only; it never changes a confidence.
- **A node replacement no longer says "failing again".** When a node is
  drained, terminated or lost and its pods start again elsewhere, a workload
  with a recently resolved incident is held for the normal start time and
  does not reopen it. If it still fails after that, it is reported as a new
  incident; a failure on settled infrastructure still reopens the old one.
- **Failures name the exact place to fix.** When the cause is a setting, the
  message adds one line from the object's own fields: "Fix in:
  deployment/api → container app → resources.limits.memory (256Mi)". It
  covers memory and CPU limits, probe timing and ports, the image, the
  environment variable or Secret reference that is missing, replica and
  autoscaler limits, a disruption budget, a route's backend, a claim's size
  and class, and the tolerations or node selector a pod lacks. A Secret is
  named, never its value; a cause that is not a setting (a node down) adds
  nothing.
- **A failure reads as one joined fact.** When a container is killed at its
  limit, or by a liveness probe, right after a release, one sentence gives
  the numbers and the time: "it was killed at its 256Mi memory limit; it
  used 255Mi at peak in the last 24 hours; it has failed since 10:05, 3m
  after the 10:02 release (revision 14)". It states only what happened.
- **Failures say how they happened, in numbers kwatch saw.** A crash loop or
  restart storm adds how long the last run lasted and how many restarts came
  in how long since the pod was created; an OOM kill says when memory jumped
  between its last two readings before the kill (for example "180Mi to 512Mi
  within 40s"). Pods that wait to start and Jobs that run long are quoted
  beside the workload's usual wait or run time.
- **Refusals quote the refusing object.** When a quota or a LimitRange
  refuses pods, the message gives its exact line from the API server's own
  text: "ResourceQuota team-a: requests.memory 31.5Gi of 32Gi used; this pod
  asks 1Gi" or "LimitRange limits: max memory 1Gi per container; a container
  asks 2Gi (limit)".
- **Changes survive restarts.** Edits to workloads, config, services,
  policy and nodes are saved with their actor, fields and time, and the last
  day is reloaded at start, so a change made at 18:00 is still named when a
  workload fails the next morning, not reported as "changed while kwatch was
  down". A message also says "Between 10:01:40 (last healthy) and 10:02:10
  (first failure): ..." when both times are known and something changed in
  between. The last healthy time of each workload is saved too.
- **Findings and notes state facts, never predictions.** Memory, ephemeral
  storage and etcd size read "uses 92% of its memory limit (470Mi of 512Mi)"
  and "etcd database is 1.9 GiB of its 2 GiB quota" instead of saying what
  might be killed or refused; a fail-closed webhook says "any create it
  matches is rejected" and a still-present acknowledgement says "reminders
  are held". Two near-limit alerts are gone: a quota close to its limit
  opens nothing (only a refused create does), and an expiring certificate is
  reported once it has expired. A guard test fails on predictive wording in
  any message.
- **Restarts do not repeat old problems.** The restart summary names the
  notify and page problems that still fail and only counts the
  lower-priority ones ("and 19 lower-priority problems, in the next
  digest"). The record of what a digest listed in full today is kept in the
  state file, so a nightly restart does not make every ongoing problem new
  again.
- **One stuck deletion is one incident.** Objects held by the same finalizer
  share one root: a workload that wrote only some of them is no longer
  blamed for those, and a restored incident rooted at such a workload is
  handed over to the finalizer's incident instead of resolving as healthy.
- **A pod moved by a lost node is not a failure.** Probe failures of a young
  pod that has not restarted, on a node that just joined, are the node's
  lifecycle and open nothing.
- **The digest audit entry shows what was rendered.** It carries the line
  count and the grouped, unchanged and wake-up lines.
- **`/status` is opt-in.** The read-only `/status` view (open incidents with
  object names, no authentication) is served only with
  `healthCheck.statusEndpoint: true`; by default it answers 404. Read it with
  `kubectl port-forward`. `KwatchConfig` cannot set it.
- **Findings that predict are context, not alerts.** Version skew, a large
  etcd database and deprecated API use appear only as evidence inside a real
  incident (certificates close to expiry and quotas near their limit are not
  reported at all, see Upgrade notes); kwatch reports failures that
  happened. The same holds for container memory, CPU
  or ephemeral storage close to a limit, node filesystems or inodes filling
  up, many objects in etcd, a budget that selects nothing or overlaps
  without a refused eviction, a Job running long, and a missing reference
  of a pod that still runs. An Ingress without an address is reported only
  with evidence: a controller warning, a lost address, or peers of its class
  that have one.
- **Messages are more exact.** The resolve duration counts until the failure
  cleared, not the resolve hold. Deleted subjects say "was deleted" or "was
  deleted with its namespace". A resolve names the subject that was
  announced. A first deploy that never worked reads "has never worked since
  it was created". A workload no longer "spreads" to its own pods and
  containers. Containers that never started or were evicted get next steps.
  Builds that are not releases no longer announce an upgrade.
- **Delivery and providers.** Email uses the application CA bundle and
  `insecureSkipTLSVerify`; the HTTP proxy does not apply to SMTP. An Opsgenie
  close that gets 404 early is retried for up to five minutes. GitHub, Gitea,
  GitLab and Jira search for their key marker before creating an issue
  (ClickUp does not). Every provider has an explicit payload limit (Rocket.Chat
  is now 4000, Teams workflow 28000). Matrix `M_LIMIT_EXCEEDED` is retried.
  Failed outbox writes back off. A proxy URL that cannot be parsed disables
  the proxy. Heartbeat and telemetry requests do not follow redirects.
- **Permissions and RBAC.** The permission audit has a per-check timeout and
  reports checks it could not run as unchecked. The kube-system Lease Role is
  limited to `kube-scheduler` and `kube-controller-manager`.
- **Detection and engine.** An informer handler panic degrades health as
  `handler_panics`, and panics in detection and the pipeline are contained. Node
  pressure must be sustained before it is a finding. The cold-start summary
  waits for required sources. An OOM kill is told apart as by the node or by
  the container's own limit. Missing references are ignored while a namespace
  terminates. Name matching is word-bounded. New causes: missing
  StorageClass, APIService without a Service, ephemeral-storage limit. A call
  error naming an IP is resolved to its Service.
- **Fewer confident wrong causes.** The error has to fit the cause: a
  connection timeout points at a policy, Service or node, not at a
  ConfigMap edit unless the edited key names an address, and a parse error
  points at the configuration. A rollout and a configuration change that
  split the same pods no longer both claim that split. A failing Job or
  CronJob run can blame a ConfigMap or Secret changed up to a day before
  it, but not before its last success. Two causes that stay close are both
  named at "likely" instead of one at "high". A liveness probe that kills
  a slow-starting app is stated as the cause.

- **Node churn no longer flaps the digest.** A node-level DaemonSet pod
  (aws-node, kube-proxy, the CSI node agent) that fails on a node that is
  leaving, not ready, gone or younger than the boot window is that node's
  lifecycle: no `FailedDaemonPod` or unavailable finding is raised for it,
  and it is raised after all if the pod still fails once the node has
  settled. A pressure stall now has to last five minutes before it is a
  finding, so a short spike while a node starts its pods stays quiet. A
  digest-tier problem that opened twice in six hours waits the full
  stability hold before it resolves, so recoveries that do not last are no
  longer announced as resolved and "failing again". The node scan
  behind this now runs only when a node changed, not on every update and
  tick, which saves about 1.8 ms each at 2000 nodes.
- **Expired, unused TLS Secrets are one digest line, not an outage.** Ten
  leftover Secrets no longer read as ten lines: the digest says "9 expired
  TLS Secrets that nothing references: a/x, b/y, c/z +6", in the new and the
  ongoing sections and again, as "unchanged", on the days they did not
  change. "Clients are rejecting it now" is said only when a pod, an Ingress
  or an account references the Secret; one referenced by nothing says so
  ("expired on <date> and nothing in the cluster references it") and waits
  for the digest, and restored chat incidents for such Secrets fall to the
  digest. The audit log still names each one.
- **The next step names who uses an expired Secret.** For an Ingress it is
  `kubectl get ingress <name>` to see the hosts; for a Secret nothing
  references it is a read-only check that nothing names it. Pods keep the
  "list the keys" step.
- **A fail-closed webhook with no backend pages only when a request is
  refused.** A webhook with failurePolicy Fail whose
  Service is missing or has no ready pods, such as one an uninstalled
  operator left behind, now sends one notification ("Validating webhook x is
  failing because service y does not exist. No request has been rejected
  yet; any create it matches is rejected."), then waits for the digest as an
  ongoing item, with no page and no "still open" reminders. It pages as
  before once kwatch sees a request refused because of it: a `failed calling
  webhook "<name>"` event on a controller, or the API server's metrics
  counting its calls that failed closed. A restored page that has no such
  evidence drops to a notification, but one that saw a refusal before the
  restart keeps its page (the sighting is saved with the incident).
  failurePolicy Ignore is unchanged.
- **Ongoing problems are listed in full once a day.** A digest lists each
  ongoing problem in full in the first digest of the day that names it, or
  when it changed (flapping, its reason, how many things fail, its cause).
  Other digests show only the changed ones plus one line: "3 more still
  failing, unchanged (service-a, db, cache +1)". The audit log still lists them all.
- **Objects stuck deleting for good are one digest line that names the
  cause.** Objects held by the same finalizer are one incident. When the
  controller that handles the finalizer (same namespace, and its pods carry
  the finalizer's API group, or it is the field manager of the object) is
  scaled to zero or has no ready replica, the message says so: "Six objects
  in shop have been stuck deleting since Dec 4: their finalizer
  example.com/cleanup is never removed; the controller that handles it,
  deployment shop/widget-ctl, is scaled to 0." With no such controller it
  says "no running controller found for it". A deletion stuck for more than
  a day that nothing live depends on waits for the digest; one that blocks a
  claim a pod uses, or a child that is not being deleted, still notifies.
  A stuck VolumeAttachment is named by its volume, node and driver, not its
  hash, and one whose volume no longer exists is a digest line; restored
  chat incidents for such leftovers fall to the digest.
- **Memory is easier to read, and the last slow growers are capped.** The
  self-health log line now shows `heapLiveMiB` (what the last collection
  kept, the number that tells a leak from garbage) and `heapGoalMiB`, and a
  new `self-health-model` line shows the model's sizes. A simulated day
  (`TestSoakHeapPlateaus`) shows the heap flat. The small growers found
  were capped: overflow-summary reasons, an incident's remembered cause
  findings, and the baseline sampler's warning counters.
- **A new core.** kwatch now builds an understanding of the whole cluster
  (workloads, nodes, volumes, networking, configuration) and keeps it current.
  A root-cause engine ranks the likely cause of each incident, and symptoms of
  the same cause are folded into one incident.
- **Narrative messages.** Every notification is one readable message: what is
  wrong, where, the likely cause, the impact and what to try next. The cluster
  name is included in every message.
- **Formatted messages.** Messages are short lines with the resource
  names in bold, pod text in code and the command in a code block, written
  in each provider's own markup (Slack mrkdwn, Markdown, Telegram HTML,
  Jira wiki); digests and roll-ups are scannable lists. SMS, push and pager
  providers get the same lines as plain text, and webhook payloads keep
  the plain `note` and add `markdown`.
- **Wording follows confidence.** A high-confidence cause is stated ("X is
  down because Y"), a likely one says "likely because", a possible one says
  it might be related, and two causes that score almost alike are told as
  "two possible causes". A closing "Checked:" line lists up to three
  comparisons that ruled causes in or out.
- **Smaller operational surface.** One state file, a short list of endpoints
  and a smaller metric set.
- **Lease terminology.** Logs and docs call the Lease a state lock, not leader
  election: kwatch runs one replica and the Lease only guards its state volume.
- **Unschedulable pods, quantified.** When the scheduler reports
  "Insufficient cpu" or "Insufficient memory", the finding carries what the pod
  needs and the most any schedulable node has free.
- **Unschedulable pods, node by node.** For a pod no node takes, kwatch checks
  each node against the pod's CPU, memory, ephemeral storage, pod count and
  extended resources, taints and tolerations, node selector and required node
  affinity, volume topology, and (best effort) pod affinity, anti-affinity and
  topology spread. The message names the best node of each node pool and what
  stops it, and states a change that would fit, for example "tolerating
  gpu=true:NoSchedule would fit it on gpu-1". It reads the cluster
  autoscaler's and Karpenter's events (`TriggeredScaleUp`, `NotTriggerScaleUp`,
  `Nominated`) and quotes them: a pod the autoscaler is adding a node for is
  held for up to 15 minutes, one it says it cannot help is reported with its
  words. kwatch now also watches those three Normal events.
- **A crash that names a Service is linked to it.** When a crashing pod's
  error quotes a Service of the cluster ("dial tcp redis:6379: connection
  refused"), kwatch links the pod to that Service. If the Service has no ready
  endpoints, or its workload is failing or was just changed (scaled to zero),
  the incident is rooted there, and the message quotes the caller's line and
  says since when the Service has had none. Pods also record the Services their
  environment names, so the dependency graph reaches from Ingress and routes to
  Service, EndpointSlice, pod and the Services it calls.
- **A NetworkPolicy that blocks a dependency is named.** kwatch checks the
  policies against the calls a failing pod makes to a Service (selectors,
  namespaces, ports, address ranges and default-deny). A policy created or
  edited just before that blocks such a call is the root: "orders in shop
  can't reach postgres:5432: network policy deny-all (created 10:05 by bob)
  blocks the call". Anything kwatch cannot read, such as a named port, counts
  as allowed, so only a denial that can be shown is reported.
- **A cascade is one incident.** A failure that travels, such as postgres
  OOM-killed, then the API that calls it not ready, then the Service in front
  of the API with no endpoints, is one incident rooted at the first failure.
  Each step needs evidence (an error naming the Service, a Service with no
  ready endpoint, pods that are not ready and call it) and must begin after
  the one before it, and a step that is healthy ends the chain. A chain
  follows at most three steps from the cause, trusting each a tenth less; the
  message ends with "Chain: postgres (10:00) → api (10:01) → service api
  (10:01)." and names any failure past the limit, which is reported on its
  own.
- **A zero quota that refuses pods is named.** A ResourceQuota that allows
  none of a resource stays quiet until a controller is refused by that very
  quota; then it is reported and is the root of the missing pods.
- **Metrics API failures grouped.** Autoscalers in two or more workloads that
  cannot read resource metrics are one incident rooted at the metrics API, or
  at the failing metrics-server Deployment behind it; one autoscaler with a bad
  target stays its own incident.
- **Deprecated API calls are reported.** When the API server has seen a request
  for an API version a Kubernetes release will remove (for example
  `policy/v1beta1` poddisruptionbudgets), the digest lists it with the release
  that removes it, the next upgrade when it is close, and "calls fail" when
  the cluster is already past it. The metric is per API, not per caller, so
  the message says where to look; it clears when the API server restarts.
- **Control-plane health from the API server's own metrics.** kwatch reads
  how long the API server's writes and reads took since its last round (99th
  percentile, from the histogram) and reports writes slower than one second
  for five minutes as a digest line naming the slowest verb and resource, and
  the admission webhook that is slow, if one is. A webhook that takes seconds
  per call is reported on its own configuration and is the root of the slow
  API; one that fails over a fifth of its calls while failing closed is a
  warning. Requests refused by priority and fairness, an etcd database near
  its default 2 GiB limit and one resource with over 100,000 stored objects
  are reported too. Rounds that reach another API server process, or one that
  restarted, give no number.
- **Node flaps stay quiet.** A node that goes NotReady and Ready again within
  two minutes keeps its reported episode instead of starting a new one, and
  NotReady blips shorter than the threshold never add up to a finding.
- **Smarter messages.** An incident with no cause now lists the latest
  changes in its namespace ("In the last 30 minutes in shop: bob changed
  config map app-config at 21:10"); a fix attempt while an incident is open
  is one thread update ("Rollout 15 of api started at 21:30 (alice);
  watching."), with one "Still failing 10 minutes after rollout 15." and a
  resolve that reads "Fixed by rollout 15 (alice) after 18 minutes."; a
  recurrence says how it ended last time; roll-ups and digests list
  traffic-losing and larger incidents first.
- **Fewer repeated stories.** Re-blaming the same failures on another object
  of one workload (pod, Service, Deployment) is not a "cause revised"
  update, and chronic flappers hold their resolve longer.
- **Resolves reach only providers that heard the announcement.** An incident
  that only a digest, roll-up or startup summary carried (for example one
  "superseded by revised cause") no longer sends a resolve to paging and
  issue-tracker providers that never opened an alert for it; chat still gets
  ordinary resolves.
- **Pages once per outage, reminds at 6 hours.** An open page-tier incident is
  said again once after 6 hours as a thread update (then weekly). A page that
  returns within 2 hours of resolving does not page again (see "A returning
  page is the same incident").
- **Chronic incidents are not forgotten.** An incident named in a roll-up or
  the startup summary gets its own update when the failing pods triple, and
  open incidents that wait for the digest or a roll-up are counted daily
  (listed in full once a day, then as an "unchanged" line; see "Ongoing
  problems are listed in full once a day").
- **Recurring noise after a resolve is reported.** A digest-tier incident that
  recurs and resolves before its digest goes out is listed as resolved; periodic
  noise is listed at least once a day.
- **Digest audit entries carry content.** The digest's audit entry holds the
  opened, resolved and not-ready counts and the first 20 incidents as "id: title".
- **A returning page is the same incident.** A page-tier failure that comes
  back within 2 hours of resolving re-opens its own incident instead of
  starting a new one: same Slack thread, same paging alert key, one update
  ("api is failing again: 4th time in two hours."), no new page, and the
  update goes to chat only; the first page stays the one page of that outage.
  After 2 hours it is a fresh incident again.
- **Recurring unusual events are reported again.** A Warning event kwatch has
  no detector for that comes back after its finding cleared is reported again,
  also when each sighting is a new Event with a count of one, and its finding
  clears when the last event ages out of the 15-minute window.
- **Node-replaced fixes are stricter.** A node incident counts as "node
  replaced" only when the node had a real failure (not just a drain) and the
  node that joined shares its node pool or zone.
- **Custom kinds named as declared.** Custom resources keep the spelling
  their CRD declares ("DatadogAgent datadog") without a global registry; the
  spelling is an entity attribute.
- **Roll-up members reply under the roll-up.** With a Slack bot token, an
  incident announced inside a roll-up message posts its updates and resolve in
  that message's thread, and the roll-up is edited to resolved (✅) once every
  member has resolved. The mapping is saved with the other thread state.
- **Shared crash errors group.** Three or more workloads whose last
  termination message is the same error, once addresses, ports, IDs, numbers
  and timestamps are normalised, and whose failures began within 30 minutes of
  each other, are one incident. The message quotes one line verbatim and says
  how many workloads share it. Bare lines such as "Error", "exit status 1" or
  "Killed" never group.
- **Workloads that run but never become ready.** A Deployment or StatefulSet
  whose pods run without restarting and stay unready for over ten minutes is
  reported with its ready count, how long, and the kubelet's readiness probe
  failure quoted. It notifies when no replica is ready and goes to the digest
  when some are.
- **Autoscalers pointing at nothing.** An HPA whose target Deployment,
  StatefulSet or ReplicaSet does not exist is a digest finding ("HPA
  istio-system/istiod targets Deployment istiod, which does not exist.").
- **Kubelets kwatch cannot reach.** A Ready node whose kubelet stats read
  failed three or more times in six hours is a digest finding saying its node
  metrics are missing.
- **OOM kills say what the container used.** kwatch keeps each container's
  memory peak of the last 24 hours and the run before its last restart, and
  an OOM message says "It was killed at its 512Mi memory limit; it used 610Mi
  at peak in the last 24 hours", "Its memory rose steadily from 200Mi to
  512Mi over three hours before the kill" or "It hit its 256Mi memory limit
  within 30 seconds of starting", with the step "Raise the memory limit above
  the observed peak, or find what uses the memory". Without usage history
  nothing is added.
- **Jobs that run far longer than usual.** A CronJob's Job that has run more
  than 30 minutes and over three times the longest of its last three or more
  successful runs notifies ("It has run 2h10m; recent runs took 8-12m"),
  unless its activeDeadlineSeconds ends it first.
- **Scaled to zero while still routed.** A Deployment or StatefulSet at zero
  replicas that a Service behind an Ingress, an HTTPRoute, a LoadBalancer or
  a NodePort still serves notifies, naming who scaled it (the field manager,
  as recorded) and when. A workload an autoscaler may scale to zero
  (minReplicas 0) is left alone.
- **First rollouts say they never worked.** A Deployment with one ReplicaSet,
  never available since it was created, leads with "api in shop has never
  become healthy since it was created 12 minutes ago."
- **Dependency probes say how they failed.** A failed dependency probe now
  says "did not answer within 3 seconds", "refused the connection" or "name
  does not resolve". When every one of three or more probed dependencies
  fails in the same round, kwatch reports one digest finding ("kwatch could
  not reach any of its 5 probed dependencies; its own network may be
  restricted") instead of blaming each of them.
- **Workloads are judged against their own normal.** kwatch learns, per
  workload, how often it restarts, how long its pods take to become ready,
  how much memory it peaks at and which Warning events it gets, over the
  last seven days. Restarts from a workload that never restarts say so
  ("restarts 12×/h vs a usual 0.1×/h"), and a worker that always restarts
  twice an hour goes to the digest with that shown. Crash loops and
  not-ready workloads are never excused by history.
- **Pages need user impact.** An incident pages only when a Service users
  reach has no ready backend, the last replica of a user-facing workload is
  down, or a cluster-critical component is down; a failing internal-only
  workload notifies.
- **Healthy rollouts stay quiet.** While a Deployment or StatefulSet
  rollout is progressing inside its deadline, the transient "replicas not
  ready" finding is held; a rollout that stalls or crashes is reported at
  once.
- **Readable digest lines.** Autoscalers with a missing target, kubelets kwatch
  cannot reach and workloads whose pods run but never become ready read as
  plain clauses in the digest, and never-ready system workloads are listed.
- **Quieter watch budget.** The skipped resource types are logged once and
  again only when the list changes, and the default type budget is 300 (was
  200) so common CRDs fit on a mid-size cluster.
- **Namespace outages in one message.** When five or more workloads of one
  namespace (or at least half of it, three minimum) fail within ten minutes
  with no shared cause, kwatch sends one message ("shop: 12 of 15 workloads
  failing since 10:02") with the worst first and what they share, such as a
  node or a recent change. Each workload's updates and its resolve thread
  under it, and it is paged once at most.
- **Crash causes from the previous log.** A container killed by its liveness
  probe leaves an empty termination message, so its pods could not be grouped
  by cause. kwatch now reads the first error line of the previous run's log
  (about 50 lines, once per restart, at most 20 reads per round, credentials
  redacted) and quotes it, so pods that crash on the same line become one
  incident. It needs the `pods/log` permission kwatch already uses.
- **A CronJob's failed last run.** A CronJob whose latest run failed and has
  not succeeded since is reported in the digest ("Last run failed 3 days ago
  (BackoffLimitExceeded); the next run is at ..."), and clears when a later
  run succeeds or the failed Job is deleted. A failed run stays a warning for
  its first day and turns informational after that. Suspended CronJobs are
  skipped.
- **Quiet node scale-ups.** Node memory overcommit and pressure-stall
  advisories wait until a node is 10 minutes old, and a Service or admission
  webhook without ready endpoints waits while every not-ready pod behind it is
  still starting (on a booting pool, or younger than 10 minutes, with no
  restarts). Anything still wrong after that is reported at once; crash-looping
  pods get no grace.
- **Webhooks that cannot block go to the digest.** An admission webhook whose
  backend is missing or has no ready pods is an informational digest item when
  every webhook in its configuration has failurePolicy Ignore (requests skip
  it); with Fail, it notifies once, and pages only after a request was
  refused (see the leftover-webhook item above).
- **Roomier default CPU limit and probe timeouts.** The default CPU limit is
  500m (request stays 100m) and the liveness and readiness probes wait 3
  seconds, so an event storm no longer fails kwatch's own readiness check.
- **One log line per delivery.** Every provider send logs `provider send` with
  the provider, incident key, kind, placement (root, thread or edit), ok or
  error, and the retry count; never the message body or a URL.
- **Persistent crash loops are not routine.** A crash loop on a workload that
  also fails at the same time every day is no longer kept in the digest once it
  outlasts the boot window; it is announced like any other. An incident that
  reaches only the digest no longer counts as covering a workload that is down.
- **Pinned autoscalers are not maxed out.** An autoscaler whose minimum equals
  its maximum is no longer reported as wanting more replicas.
- **Metrics blips stay quiet.** An autoscaler must fail to read metrics for ten
  minutes before it is reported, so a metrics-server restart opens nothing.
- **Fix attempts are not lost.** A rollout or config edit seen while a held
  material change, a pending revision or a reopen update ended the tick was
  never reported; it is now recorded when seen and sent on the first later
  tick that has nothing earlier to say.
- **Reopens stay in the Slack thread.** A resolve that may reopen keeps its
  thread for 2 hours; a "failing again" update replies in it and the root goes
  back to the failing status, instead of posting a new top-level message. The
  kept thread is saved with the other thread state.
- **Quiet incidents are not "lost".** A digest or silent incident now covers
  its workload, so the coverage backstop no longer hands it back every 30
  minutes; only a digest incident that is crash-looping or has nothing ready
  past the boot window, and should already have been raised, is handed back.
- **Fewer false "scaled to 0" alerts.** A Deployment at zero replicas is
  reported only while its Service has no ready endpoints at all, so a
  blue/green twin behind the same selector stays quiet; an autoscaler that
  reports `ScalingActive=False` with reason `ScalingDisabled` also counts as a
  deliberate zero.
- **Crash logs reach every container.** A container whose previous log is
  gone is marked as read; other read errors back off for a few rounds, and
  each round starts where the last one stopped, so a few failing containers
  cannot use up the read budget.
- **Fix: error signatures.** Error signatures treat numbered names as one
  error across replicas (worker7 and worker3 both read worker#) but keep the
  name, and named hosts keep their service port, so a Postgres refusal on
  db.example.com:5432 stays apart from Redis on another host. HTTP status
  codes, IPv6 addresses and pod-name hashes are normalised more precisely.
- **Kubelet reachability.** "Cannot reach the kubelet" needs failures spread
  over at least 30 minutes and clears as soon as the kubelet answers again.
- **Network advisory no longer hides outages.** "Kwatch's own network may be
  restricted" is shown only when no pod using the probed dependencies is
  failing; otherwise each dependency is reported.
- **Smaller fixes.** DNS failures other than "no such host" read "DNS lookup
  failed"; a liveness-kill loop needs a probe event near the last kill; a full
  Slack thread map evicts threads kept for a reopen before open ones.
- **Autoscaler-safe pod.** The manifest and the chart's default
  `podAnnotations` carry `karpenter.sh/do-not-disrupt` and
  `cluster-autoscaler.kubernetes.io/safe-to-evict: "false"` (plain
  annotations, inert without such an autoscaler).
- **Self-health log.** Every 30 minutes kwatch logs its Go heap, goroutines
  and the sizes of its bounded in-memory maps.
- **Holds close their paging alerts.** A page that the startup summary held
  and that resolved inside the window now closes its paging alert, and an
  outage-hold announcement released as "not an outage" is no longer held (a
  restart does not announce it again) nor sent to the pagers a second time.
- **Bounded "still broken" hold.** A recovered incident whose workload stays
  short of replicas with a failing pod resolves after 2 hours at most.
- **Only what was heard can reopen.** An announcement that was held and
  dropped, or out of scope, no longer reads "failing again"; a digest-listed
  incident that returns within 2 hours is the same incident, listed as
  recurring in the next digest.
- **Fewer stray updates.** A resolve (also a quiet supersede) drops an owed
  "cause revised", a quiet supersede closes the listings it was in, a restart
  no longer adds a flap cycle, and the restored-incident listing skips
  incidents that already spoke for themselves.
- **A restored incident never ends as healthy while it still fails.** When
  its failures are now explained by another incident (a Service with no
  endpoints, now blamed on its crashing Deployment), it closes as "moved to
  the incident for deployment X" in its old thread, and its alert closes with
  it. A Service whose workload is still short and crashing is held like one.
- **Dropped digest decisions say why.** The audit entry of a decision the
  digest leaves out carries `deliveryNote` ("digest-only: ...").
- **Fallbacks follow paging rules.** A fallback provider no longer takes a
  paging-only message or a resolve that skips paging.
- **CronJob time zones work.** The binary embeds the IANA zone database, so a
  CronJob with `spec.timeZone` is no longer reported as "UnknownTimeZone".
- **Credential redaction covers more shapes.** Authorization headers of any
  scheme, escaped JSON keys, Kubernetes env name/value pairs, Slack and
  Discord webhook paths, Telegram bot tokens, `user:pass@tcp(host)` DSNs,
  `apikey <value>`, and Google OAuth, npm, SendGrid and AWS secret keys.
- **The state file is never deleted silently.** A schema mismatch or a
  structurally corrupt file is renamed to `state.db.corrupt` (one copy) before
  a fresh store starts; a locked or unknown error fails startup instead.
- **Paging providers skip informational messages.** Splunk On-Call, Alerta,
  Sensu Go, New Relic and Datadog no longer send the startup summary or plain
  notices, and Splunk On-Call no longer logs its routing key.
- **Discord rate limits reach delivery.** The Discord client no longer sleeps
  through a 429 on its own, so delivery's rate limiting handles it.
- **Opsgenie and issue trackers are sturdier.** An Opsgenie update right after
  the create retries a brief 404; closing an issue that was deleted forgets it;
  log output can no longer break out of an issue's code fence.
- **Kubelet verification warning.** With `kubelet.insecureSkipVerify: true`,
  kwatch logs a startup warning that a compromised node could capture its
  ServiceAccount token.
- **Audit log and election hardening.** A failed audit-file reopen after
  rotation is bounded and retried; a late leader-election event can no longer
  overwrite the leader status.
- **Stale usage readings age out.** Volume, filesystem, pressure and memory
  readings from a kubelet are cleared when a pod or volume leaves the node's
  summary, and a node's readings are cleared after three failed polls in a
  row, so a deleted pod's volume no longer stays "nearly full".
- **Warning events belong to one object.** Events carry the UID of the object
  they are about. A re-created StatefulSet pod no longer inherits the old
  pod's FailedMount, and a pod re-created under the same name during a watch
  gap is treated as deleted and created again. Events of one reason from
  separate Event objects add their counts.
- **Resyncs are skipped.** A periodic informer resync of an unchanged object
  produces no observations; the kube informers' memory also drops the
  kubectl last-applied copy.
- **Opt-in dependency probes are safer.** Probed external dependencies are
  not dialed when their name resolves to a loopback, link-local, private or
  carrier-grade address ("blocked: private address", not a failure), and an
  endpoint no pod calls any more is retired after three rounds so its
  incident resolves.
- **Lease scan is complete.** Leases are read in pages instead of the first
  500, and a deleted Lease is removed after a complete scan.
- **Bounded condition names.** Custom resource condition types and reasons are
  redacted and cut to 64 and 128 bytes. The Secret informer skips Helm
  release Secrets (type `helm.sh/release.v1`).
- **Fewer false findings from normal change.** Image drift waits out a
  rolling update and five minutes after the newest build started; a missing
  Secret or ConfigMap is ignored for finished and deleting pods and is only a
  warning ("will fail on its next restart") for a pod that runs and is ready;
  a new Ingress gets 10 minutes for its TLS Secret and 2 minutes for its
  backend Service; a VolumeAttachment error must last 2 minutes; memory near
  its limit and node error rates must last a few minutes; an expired
  certificate is critical only when something references it; a full
  ResourceQuota is informational until a create is refused for exceeding it;
  a Lease is stale only after 5 minutes; a not-ready container's readiness
  finding no longer flaps when the kubelet slows its events.
- **Better counts.** CronJob repeated failure no longer counts skipped
  schedule slots (Forbid, missed runs); node memory overcommit leaves out init
  containers and is reported once, not twice; "no memory limit" counts
  containers per template, not per replica; a pinned autoscaler without
  minReplicas is not "maxed out".
- **Removed the port-mismatch check.** EndpointSlices copy a numeric
  targetPort verbatim, so the check could only fire during propagation lag.
- **Findings survive a blind kubelet.** Disk, inode and volume usage findings
  are held while the node's kubelet cannot be read, so an incident does not
  resolve as healthy while the disk may still be full.
- **A late crash-log line regroups the incident.** A new error line on a
  finding is a change, so incidents are grouped again by what the log says.
- **Plain cordon wording.** A cordon (and its automatic unschedulable taint)
  is "cordoned", not "being removed"; a failed scale-target read is a target
  problem, not a metrics one.
- **Shared-cause grouping and wording.** A shared error is found by counting
  workloads, not pods; webhook refusals and "no endpoints" are no longer
  called timeouts; rollback hints use the Deployment's own revision history;
  plain-word notes say "ingresses", not "ingresss".

- **No cause from a shared factor alone.** A candidate cause that only
  shares a factor with the failures (and is neither unhealthy nor changed)
  no longer explains them.
- **Kubelet Node events count again.** Warning events the kubelet posts about
  a Node (SystemOOM, EvictionThresholdMet, ImageGCFailed) and about static
  pods were dropped as "about another object"; they now reach the node and pod
  rules. A Warning event without a count counts as one.
- **Node readings survive one failed poll.** A failed kubelet read no longer
  wipes the node's disk, inode, pressure and network readings at once, nor
  right after the kubelet answers again; optional metrics endpoints get the
  same three-poll grace.
- **OOM evidence kept while a container crash-loops.** The 24 hour memory peak
  and previous-run figures stay on a container that has left the kubelet
  summary, so the "used 610Mi at peak" advice survives the back-off.
- **Stale crash-log line cleared.** The "last error line" of an earlier run is
  removed when the next run has no previous log, or the container last exited
  cleanly.
- **Fewer wrong readings and probes.** Moved pods and volumes keep their
  reading when the old node polls; readings of nodes that left the cluster are
  removed; API server and DNS rates are only computed between samples of the
  same process or pod; automatic Service probing dials the first TCP port,
  skips ExternalName Services and honours `kwatch.dev/skip-probe: "true"`;
  scheduler reasons keep dots ("Insufficient nvidia.com/gpu"); a deleting pod
  is no longer described as a config edit; change sets stop growing at 15
  minutes.
- **Config and chart schema match the binary.** `resyncSeconds` must be 0 or at
  least 30, `app.logFormatter` text or json, and the heartbeat and active-probe
  numbers cannot be negative, in the chart's `values.schema.json` and in the
  `KwatchConfig` CRD, so a bad value fails `helm install` or the `kubectl
  apply` instead of crash-looping the Pod. A `KwatchConfig` can no longer
  carry `healthCheck`, which could disable or move the health server the
  probes depend on.
- **Safer chart defaults.** The NetworkPolicy opens the cluster DNS metrics
  port, refuses an empty `apiServerPorts` (which would open all egress) and has
  `allowProbeEgressAll` for active probes; `helm install` warns when probes or a
  proxy need egress the policy blocks. The `kwatchconfigs` list/watch grant is a
  namespaced Role. A second release no longer fails on the shared CRD.
- **Safer scripts and workflows.** The Kind scripts refuse to run unless the
  kubectl context is a `kind-*` cluster and use their own kubeconfig for
  diagnostics; artifact redaction replaces unsafe lines instead of deleting
  files; the release workflow bumps `main` only after the contents verify and
  the tag exists.
- **Configuration checks.** `kwatch lint` and startup validate message
  templates, runbook URLs and `fallback` names. `$${NAME}` keeps a literal
  `${NAME}` in config values. `SKIP_UPGRADE_CHECK` is parsed like the other
  boolean variables, `CI=false` no longer counts as CI, and an unreadable
  `KWATCH_MEMORY_LIMIT` fails startup.
- **Delivery follows the conversation.** A resolve and every later message
  of an incident go to the providers that received its announcement, even for
  providers routed by reason or namespace. Startup summaries, roll-ups,
  outage messages and digests reach a routed provider when one of the
  problems they name matches. Route reasons compare ignoring case, and
  paging-only or skip-paging jobs held before start or during a
  reconfiguration are now filtered like live ones.
- **Pages are not folded.** Page-tier messages and the resolves of paged
  incidents are exempt from the hourly budget. A chat fallback no longer
  swallows a pager's resolve, and a pager is no fallback for notices or
  summaries. Resolves and pages go ahead of routine jobs in a provider queue.
- **Backoff.** A 429 without `Retry-After` backs off exponentially with
  jitter, and `Retry-After` on a 503 is honoured. Provider HTTP failures are
  a typed `transport.StatusError`; Opsgenie and the issue trackers detect a
  404 by status instead of by message text.
- **Redaction gaps closed.** camelCase keys (`authToken`, `refreshToken`,
  `apiSecret`, `signingKey` and the like), npm `_authToken=`, URL passwords
  with an empty user (`redis://:pass@host`) or containing `?` or `#` are
  redacted. Quoted pod text in messages loses credentials only; private
  addresses stay.
- **Message wording and limits.** Quoted pod text is no longer rewritten
  (kind spelling, tense, plurals); an incident that ended at the
  still-broken cap no longer claims health; a few empty-phrase and
  "1 workloads" slips are fixed. ntfy, Webex, Zulip, Google Chat, Matrix
  and others get a message size cap that never leaves a code fence open.
- **Delivery housekeeping.** Delivery logs scrub URLs everywhere, the
  outbox writer keeps writing removals while delivery drains, and an overflow
  summary a provider rejects for good is dropped once instead of re-queued.
- **Pages survive restarts and holds.** A page held in the startup summary
  or an outage hold that is restored after a restart and recovers before
  it settles again now closes its pager alert (a paging-only resolve). A
  held incident that rises to the page tier is paged then, and a roll-up
  no longer pages an incident an outage hold already paged.
- **Quiet supersedes leave nothing behind.** An incident resolved without
  a message no longer leaves held announcements in the startup summary,
  digest, outage hold or investigation hold, so no thread opens for it
  later.
- **Restart accuracy.** Boot noise after a long gap (a nightly scale-down)
  no longer escalates a restored digest incident: the boot window runs
  from the restart. The worst stage reached, the first announcement's route
  (`AnnouncedRoute`), the pending digest lines and the roll-ups of an
  unfinished cold start are kept across restarts. A digest-listed incident
  that later escalates is introduced in full, and a roll-up closes even when
  a member's resolve reached nobody.
- **Engine hardening.** Held announcements that are released are saved at
  once, the cold-start window end wakes the loop, an investigator that
  panics or ignores its budget no longer takes down or pins the pool, model
  fingerprints are built only when the store writes them, and an open
  incident keeps its investigation evidence.
- **Scorecard and replay.** The scorecard counts the messages people
  received, not the member lines a digest or roll-up carries. The high
  calibration level promises 80%, as the method demands. Replay logs hide
  the change cause and the UID and origin of notes. The audit log no longer
  repeats a failing rotation on every entry.

- **Review fixes.** Smaller corrections and tuning found in review:
  - Fix: early kubelet events for static pods are kept when the pod first
    appears; notes tied to an old object are dropped when its UID changes.
  - Fix: PIN, pincode and passcode values, and a bare `key=` with a
    credential-looking value, are redacted.
  - Fix: a Datadog site with stray spaces is trimmed, and one containing
    `@` is rejected by lint and by the provider.
  - Fix: a recurring incident whose opening page is lost is no longer
    counted as paged because of the previous run's alert.
  - Fix: an error line that differs only by addresses, ids or counts on
    each restart no longer re-announces the finding as changed.
  - Fix: the own-network check counts only recent restarts or not-ready
    pods as failing callers, not lifetime restarts.
  - Fix: kubelet memory history is no longer republished for containers
    that have left the cluster.
  - Fix: image drift is hidden only during an unfinished rollout, not by
    unavailable replicas.
  - Change: a disk or inode finding held while the kubelet is unreachable
    ends after 30 minutes and says when its reading went stale.
  - Change: the Lease staleness limit follows the Lease scan period.
  - Fix: headless Services are no longer probed by automatic Service
    probing.
  - Fix: a change linking two change sets no longer merges them past the
    15-minute span cap.
  - Change: a StatefulSet rollout held at a partition is reported only when
    its pods are failing.
  - Change: node memory overcommit needs 5 minutes at 150% to be raised and
    holds until the share falls below 140%.
  - Change: container memory-high uses the kubelet's RSS when available and
    says whether it measured RSS or working set.
  - Fix: docs/kubernetes-coverage.md lists only the detectors that raise
    each failure mode.
  - Fix: the route recorded for an incident widens with every update that
    is sent, so a resolve after a restart still reaches a pager route
    matched only by a later update.
  - Fix: a restored held page whose pager alert is open is re-announced to
    chat only; it no longer pages again.
  - Fix: config keys that count tokens (`maxTokens=4096`, `numTokens`,
    `max_tokens`) with a number of up to seven digits are no longer redacted;
    password, secret, key and credential keys, and `authToken`-style keys
    with a longer number, still are.
  - Fix: a stuck investigator can leak at most four goroutines per kind;
    further jobs for that kind are skipped until one returns.
  - Fix: an incident is no longer treated as paged when every pager
    permanently rejects its messages.
  - Fix: in a full delivery queue a resolve never displaces a page
    announcement; lost resolves are logged at error and counted in
    `kwatch_delivery_resolves_lost_total`.
  - Fix: a resolve for a tracker issue with no mapping logs a warning.
  - Fix: a new incident no longer shares the alert key of a live, revised
    incident on the same root and mode.
  - Fix: a pre-upgrade held incident record restores as not yet told, and a
    material-change update held for its investigation survives a restart.
  - Fix: the noise scorecard counts a decision once when it reached both
    pagers and chat.
  - Docs: a page to a down pager is deliberately not redirected to chat.
  - Fix: a lost update to a pager clears the paged flag no more; only a lost
    opening message does, so a restart cannot leave an open alert unclosed.
  - Fix: a Jira or ClickUp issue whose resolve only commented (no close
    setting) stays mapped, so a recurrence comments on it, not a duplicate.
  - Fix: an Ingress is judged again when its IngressClass appears or goes
    away, so a class listed after the Ingress no longer leaves a false
    `IngressClassMissing` open.
  - Logs: opening the state file reports its size, schema version and how
    long it took; any startup step slower than five seconds (page check,
    rewrite, lease check, claim) is logged by name, and so is the number of
    incidents restored.
  - Fix: a workload that has been at zero replicas for a day or more (by the
    API server's record of its latest spec write, or the scale-down kwatch
    saw) and is still routed to goes to the digest, not as a notification.
  - Fix: an event about a Deployment, StatefulSet, DaemonSet or Pod that is
    fully ready now, and was ready before the event was written or before
    kwatch first saw it ready, no longer opens an incident, so replayed
    events from before a restart do not announce a recovered failure.
  - Fix: a known workload whose pods have not been ready since before this
    run started escalates at once instead of waiting a boot window after
    every restart of kwatch.
  - Fix: the audit entry of a roll-up, startup summary or digest has the
    action `summary`, no root, and lists the incidents it carries.
  - Fix: an object judged while a kind it needs is not synced yet (a webhook
    whose Service list had not arrived, a PodDisruptionBudget before the
    pods) is judged again when the kind syncs. A webhook calling a Service
    that does not exist was left unreported after a start, so restored
    incidents about it resolved as healthy while the problem remained.
  - Fix: a VolumeAttachment that is being deleted now says so, so a detach
    that never finishes is found; one whose node and PV are gone reads
    "is stuck deleting; its node and PV no longer exist" and goes to the
    digest, with only the node gone it stays a warning.
  - A CronJob with three or more scheduled runs since its last success (or
    since it was created) is listed in the digest as `CronJobNoRecentSuccess`:
    "Has not succeeded since 2024-05-20 (29 scheduled runs)". Suspended and
    repeatedly failing CronJobs keep their own findings.
  - Root cause now compares a failure with healthy twins elsewhere, and
    keeps what it compared as "what was checked": the same image running
    fine in another workload, a ConfigMap or Secret that healthy workloads
    use too, the other replicas of the workload (failing on one node while
    the rest run elsewhere, or failing on every node), the healthy pods of
    other workloads on the node, and a previous revision that ran healthy
    before the change. Each is a small bounded weight; none decides alone.
- **What a change touched, and what the new revision changed.** Every
  recorded change now carries a field-level summary for workloads (image, env
  values, command, probes, resources, volumes), config keys (names only for
  Secrets), Services, Ingresses and routes, autoscalers, budgets, network
  policies and node labels, with the actor and time; values are redacted and
  bounded. When only a new revision fails, the message names what it changed
  from the healthy one, likeliest culprit first ("Only change in revision 14:
  memory limit 512Mi → 256Mi (by alice); pods OOMKilled since."), and every
  message lists the other nearby changes made before the failure, ranked by
  closeness to the failing object (itself, the config it uses, its Service or
  Ingress, its node, then its namespace).

- **No second "resolved" for an outage the thread never heard was back.** An
  incident that reopened and recovered before its "failing again" update went
  out used to edit the resolve message a second time. It now closes quietly
  and can still reopen.

- **Private addresses in crash logs, with their owner.** Quoted crash-log
  and error lines no longer hide private IPs as `[private-address]`. When
  kwatch knows the address, it adds the Service, Pod or Node that owns it
  (`dial tcp 10.0.3.4:5432 (db/postgres): connection refused`).
  Credentials are still redacted.

- **OOM kills by the node, and CPU throttling behind failing probes.** A
  container killed far below its own memory limit while the node reports a
  system OOM or memory pressure is now said to be killed by the node: the
  message names the node and its biggest memory users instead of advising a
  higher limit. A failing liveness, readiness or startup probe on a container
  that is CPU-throttled at least half the time says so (`Liveness timed out
  while the container was CPU-throttled 72% of the time (limit 200m)`). Both
  use readings kwatch already collects; no new permissions.

- **Why only some replicas fail.** When some replicas of one workload fail and
  others are healthy, kwatch compares them and says what cleanly separates the
  two groups: the zone they run in, an injected container only the failing pods
  carry, or the image digest a mutable tag resolved to (`Same tag
  registry/api:latest, but the failing pods run sha256:9f1c0a2b44d1, the
  healthy ones sha256:aaaa1111bbbb`). It only speaks when two or more pods fail
  and at least one is healthy, and it adjusts the confidence of the cause
  accordingly. Uses pod and node data kwatch already reads.

- **A "what is wrong right now" page.** `GET /status` on the health port lists
  the open incidents (tier, root, age, one-line cause), control plane state, upgrade readiness, zone health and what kwatch cannot
  see (kinds it is forbidden to read, unreachable kubelets). Text by default,
  JSON with `?format=json`. It is read-only, needs no new permissions and
  shows object names to anyone who can reach the health port.
- **Upgrade readiness.** `/status` and, at most once a day and only when it
  changed, the digest list what is true now that matters for an upgrade:
  deprecated APIs in use with the release that removes them, kubelets outside
  the supported skew, PodDisruptionBudgets that currently allow 0
  disruptions, and `Fail` admission webhooks whose backend is unhealthy.
- **Zone health.** `/status` shows, per availability zone, the nodes not ready
  and the failing pods on them. It says failures are all in one zone only
  when the cluster has two or more zones and every other zone is clean.
- **Pods on different config versions.** When a ConfigMap or Secret changes,
  pods that read it through environment variables or a `subPath` mount keep
  the old content until their containers restart. A failure now says when the
  object changed, which keys (names only, never values) and who changed it,
  and whether the pods started since fail while the older ones are healthy, or
  the reverse. Plain volume mounts, which update in place, are never called
  stale.
- **Acknowledge an incident with an annotation.** `kubectl annotate
  deploy/api kwatch.dev/ack="looking into it"` posts one update in the
  incident's thread and stops its reminders, including the page reminder,
  until the annotation is removed (which is told once too). Resolves and real
  news still go out. A reopen inside the repage window stays acknowledged; a
  new incident is not pre-acknowledged but says when the annotation is still
  on the object. The note is quoted, bounded and stripped of credentials.
- **Route incidents by owner.** A provider route can list `owners`. An
  incident's owner is the `kwatch.dev/owner` label or annotation of its root,
  else of what owns the root, else of its namespace; with none it goes to the
  routes that ask for no owner. Provider routes did not look at labels before.
- **A cluster waking up is not a storm.** When five or more workloads start
  from zero replicas, or three or more nodes join, within minutes of each
  other, the pods they create are not reported for startup noise (probe
  failures, pending, empty Services) until the wake-up is over, and a
  crash loop, an OOM or anything still failing then is announced as before,
  with "the cluster was waking up" as context. The next digest carries one
  line: "Cluster waking up: 42 workloads started between 06:51 and 07:03;
  5 had brief startup failures, all recovered." Workloads set to zero
  together in a planned scale-down no longer raise "scaled to 0 but still
  routed".
- **Digests keep naming problems that stay open.** A digest-tier problem an
  earlier digest listed (an event that returns every quarter hour, say) is
  listed again in each following digest as `Service service-a (shop) — still
  failing: FailedDeployModel ×14 since 17:14`, and opens a digest of its
  own if it returns and none was sent for six hours.
- **The state file stays small and starts fast.** The write-only timeline
  is kept 7 days and at most 32 MiB (it was 30 days, up to the whole 512 MiB
  cap, which left a 650 MB file and a five minute page check on every
  restart). The compactor now gives free pages back by rewriting the file
  while running, reads the file front to back before checking it, and logs
  `state compaction pass` with the file size, free bytes and bucket sizes
  (also `kwatch_storage_file_bytes`). A file from an earlier release is
  trimmed and shrunk by the first pass after the upgrade.
- **Stuck deletions name what holds them.** A terminating Namespace now
  quotes the messages of its own deletion conditions
  (`NamespaceContentRemaining`, `NamespaceFinalizersRemaining`,
  `NamespaceDeletionContentFailure`, `NamespaceDeletionDiscoveryFailure`)
  and counts the time from the deletion request, not from when kwatch first
  saw it. Claims, volumes and workloads held by a finalizer are reported
  with the finalizer names (a claim also names the pods still using it),
  and a pod stuck terminating lists its finalizers. A pod stuck on an
  unreachable node is still explained by the node's incident.
- **A controller that stopped renewing its Lease is reported even when its
  pod is failing.** The finding names the holder pod and its state
  (`CrashLoopBackOff`, `Pending`, not ready) and joins that pod's incident,
  so the Lease is no longer silent while the holder crash-loops. kwatch's
  own leader Lease is left out of the scan.
- **A CronJob that skips runs says how many and why.** With
  `concurrencyPolicy: Forbid`, the finding now counts the runs skipped
  since the last one started, names the Job that is still running and the
  state of its pod ("skipped 5 scheduled runs: job nightly-report-28812340
  from 02:00 is still running (pod stuck in ImagePullBackOff)").
- **A call to a Service that does not exist is named as the cause.** A
  failing workload that calls such a Service gets it named, quoting the
  failed lookup: "api
  calls servce-b:8080, but there is no Service servce-b in shop. Quoted:
  "dial tcp: lookup servce-b.shop.svc.cluster.local: no such host". A
  Service named service-b exists." It applies only to a workload that is
  failing (crashing, not ready, or quoting the failed lookup), never to a
  healthy workload whose configuration names the Service, and it waits
  until Services are listed. The Service it suggests is only one a couple
  of edits away.
- **Readiness flapping is reported.** Pods of a workload that switch
  between ready and not ready at least six times in ten minutes without
  restarting are one finding ("has pods that went ready to unready 9 times in the last 10
  min. Service api's endpoints keep changing. Quoted readiness failure:
  ..."). A pod's first Ready, restarting pods, booting node pools and the
  young pods of a rollout are not counted, and a workload that never
  flaps is called unusual.
- **Full volumes say who they hurt, and inodes count.** A claim over
  85% used (95% critical) now names its size and the workloads that
  mount it ("It is at 98% of 20 GiB. It is used by postgres and
  reporter."), and a claim whose inodes are nearly gone is a finding of
  its own (`VolumeInodesHigh`, mode `VolumeFull.Inodes`) even with bytes
  free. When a container on a nearly full claim crashes with "No space
  left on device", the claim is the cause and the application's own line
  is quoted. Current state only: no prediction, no new settings.
- **Rejected registry logins name the Secret.** When pulls from one
  registry fail with an authentication error, the one incident now says
  which image pull Secret the failing pods use, its type and when it
  last changed ("It pulls with Secret regcred in ci
  (kubernetes.io/dockerconfigjson, last changed 92 days ago), and the
  registry answers "unauthorized: authentication required"."), or that
  the pods name none. Pods whose pull Secret does not exist blame that
  Secret instead of the registry. Only the Secret's name, type and
  change time are read, never its content; rate limits stay separate.
- **A clearer cause no longer stays silent.** When every finding an
  announced notify incident stood on is replaced by digest findings (a
  restart turns an old `FailedGetScale` into the clearer
  `HPATargetMissing`), the incident falls to the digest tier and its thread
  hears the new cause once; a page is never lowered. The thread still gets
  its resolve, the digest lists the open incident as ongoing, and the
  restart summary now also names restored digest-tier incidents.
- **A port that matches nothing is reported as a fact.** A Service whose
  `targetPort` names a port none of its pods declare (it gets no endpoints),
  or sends traffic to a number its pods do not declare while connections
  to it are refused right now, says what it sends to and what the pods
  listen on. An Ingress rule whose backend port, a number or a name, the
  Service does not have names the rule and the ports the Service has. A
  declared port is only information: a number with nothing failing stays
  quiet.
- **A pod held in Init says what it waits for.** An init container that runs
  far longer than this workload's own earlier init runs (three minutes when
  there is no history) is reported as stuck, with the Service its command,
  arguments or environment name, whether that Service has no ready
  endpoints, and a link to that Service's own incident. The last lines the
  container wrote are quoted as written, with credentials redacted; a
  Service the output names is stated too. A healthy dependency is not
  blamed.
- **No configuration advice in the digest or `/status`.** kwatch reports
  what is happening, not what could happen. The digest no longer has a
  "Configuration risks" section or "risks on N workloads" in its header, and
  `/status` no longer has a configuration risks section (the
  `configurationRisks` key is gone from its JSON). A single replica, a missing
  probe or memory limit and a mutable image tag are still quoted in a failure
  of that workload when they show what it cost. Workloads whose pods run but
  never become ready are still named in the digest. The advisory detectors
  for "every replica on one node", "privileged container" and "pods on mixed
  config versions" are removed; the root-cause check for config versions
  stays.
- **A liveness probe that kills a slow start is named.** When a container is
  restarted by "Liveness probe failed" and never became ready before each
  kill, the message says what liveness allows and what the workload's own
  starts took: "Liveness gives api 40s (10s delay + 3 × 10s) but api normally
  needs about 75s to become ready (last 5 starts), so it is killed before it
  finishes starting. A startupProbe or a longer delay would let it start."
  The starts come from the workload's learned baseline (a new `start_seconds`
  metric: container start to ready, bounded like the others), else from its
  ready pods. Without any history kwatch says only that the container was not
  ready when each kill came. A kill of a container that had time to start
  (it ran longer than a usual start) never gets this explanation, and a
  liveness kill is no longer blamed on a startup or readiness probe budget.
- **Restarts that a failing dependency causes through liveness join its
  incident.** When pods are killed by a liveness probe that runs the same
  check as their readiness probe, and a Service they are configured to call
  has no ready endpoints or failing pods behind it, the restarts become
  members of the dependency's incident: "db went down at 10:02; 12 pods of
  api and worker were then restarted by their liveness probe (same check as
  readiness), so the restarts are a symptom." Both only explain restarts that
  are happening; a probe that checks something else, or a healthy dependency,
  leaves each workload its own incident.
- **A LoadBalancer Service that never gets an address says why.** A
  Service of type LoadBalancer with no address after its type was set now
  quotes the newest event about it ("has been waiting 40 min for a load
  balancer: "Failed to build model: ... subnets not found""), or says no
  controller has acted on it (naming its load balancer class when it has
  one). One that an Ingress routes to, or that had an address and lost it,
  notifies; a brand-new one waits for the digest. Its FailedDeployModel and
  FailedBuildModel events are quoted there instead of becoming a second
  finding.
- **A webhook whose TLS handshake fails is blamed with the API server's own
  words.** When creates fail with `failed calling webhook ...: x509: ...`,
  the webhook configuration is the cause and the x509 error is quoted:
  "validating webhook image-policy rejects calls: "x509: certificate signed
  by unknown authority"". When the Secret its pods mount holds a
  certificate that has already expired, the message adds when. A
  fail-closed webhook pages as before; kwatch reads only the public
  expiry it already recorded, never the certificates' contents.
- A NotReady node now says why in its own words. The note quotes the
  Ready condition's message, picking the nested fault out of a long
  runtime network message ("container runtime network not ready: ...
  cni plugin not initialized"), and adds the other node conditions that
  are True and the node's recent Warning events (ImageGCFailed,
  Rebooted, SystemOOM), each quoted. When the kubelet stopped reporting
  the note says kwatch cannot see why from inside the cluster and the
  node may be down or unreachable. The incident's root does not change.
- A pod held by where its volume lives now names the volume. The
  scheduling explanation reads: claim data-0 (volume pv-1) can only
  attach where topology.kubernetes.io/zone=eu-west-1b; the only node
  there, n2, has only 100m CPU free of the 1 CPU it needs. A local
  volume tied to a node says it lives on that node, which is gone or
  NotReady.
- **Wrong CPU architecture is named.** A container that crashes with
  "exec format error" on a node of a known `kubernetes.io/arch` is reported
  as an image that does not run there ("crashes on arm64 node n1 ..."), with
  the quoted error line and, when replicas of the same workload run fine on
  nodes of another architecture, how many.
- **Out of pod IPs is one incident with the numbers.** Pods stuck in
  ContainerCreating on nodes that ran out of addresses read "14 pods can't
  start on 3 nodes: no free pod IPs", with the kubelet's own sandbox error
  quoted; nodes of one zone are one incident.
- **Preemption names the preemptor.** A pod the scheduler preempted, while
  its workload is still short of replicas, says who preempted it, both
  priorities and when. Many victims of one preemptor, and the replacements
  that cannot be scheduled, are one incident rooted at the preemptor's
  workload.
- **Hard kills at the end of the grace period.** A pod terminated by a
  rollout, scale-down or drain whose container did not stop within its
  grace period and was killed (exit 137) is reported, with the failed
  preStop hook quoted when there is one. It waits for the digest unless the
  workload also fails; pods on a lost node are never reported.
- **Limits above a node's capacity are no longer a finding.** Pod limits
  adding up to more than the node has are normal for burstable pods, so the
  "Pod limits exceed node capacity" finding (`NodeResourceHigh` and
  `NodeResourceCritical`) is gone. The memory commitment is reported only
  while the node is short of memory (pressure, evictions or a kernel OOM),
  as the reason pods inside their own limit were killed.
- **Restored incidents are auditable.** The audit entry of the "restored
  incidents" summary lists the incidents it covers as "id: root tier=T
  reasons=A,B" (the first 50, with the full count in `opened`), and each
  restore logs one INFO line with the totals by tier.
- **A known problem no longer hides a workload with nothing ready.** A
  failure explained by another root, such as a node pool, joins that
  root's incident. When the pool's problem was already known the incident
  went to the digest, and it spoke up past the boot window only if the
  root itself was the workload with nothing ready. It now speaks when any
  workload it holds has no ready replica after the boot window, as it
  already did for one rooted at the workload.
- **A replaced node's first sandbox failures no longer page.** When a
  node is terminated and a new one joins, the replacement pods can fail
  to set up their network sandbox for a minute or two while the new
  node's network plugin starts. A sandbox or network-not-ready event on a
  pod whose node joined less than the boot window ago is now held, as it
  already was while a whole pool boots, and is quoted again if the pod
  still cannot start once the node is old. An exhausted address pool is
  never held.
- **A crash loop that swings between two causes stays one incident.** A
  pod that runs, ends with Error, then waits in CrashLoopBackOff can be
  blamed on the workload, then on something it depends on, then on the
  workload again. Each swing closed one incident as superseded or moved
  its root, and the next one opened a fresh incident with a new first
  message and, for a page, a new page, every few minutes for as long as
  the loop lasted. A failure that goes back to the root it just left now
  stays with the incident that took over, for as long as that incident
  is open and for up to the repage window (2h) after the swing. A
  simulated two-hour crash loop (`crash-loop-for-hours`) that produced 21
  messages now produces 2. An incident is also no longer closed as
  superseded by one that has already resolved. A Service that only the
  configuration names no longer outranks the error the crashing container
  quotes, unless that error names the Service. The memory of where an
  incident moved survives a restart. A container waiting in back-off, or
  that crashed within the hold, no longer counts as healthy, so a loop
  with long back-offs does not resolve between crashes. An outage split
  over two incidents pages once. An incident closed as superseded edits
  its thread: "Moved: this is now part of the service-a crash in staging."
- **Ongoing digest lines read like the incident.** A problem an earlier
  digest listed and that is still open said "still failing: HPATargetMissing
  since Oct 3 22:20 (ongoing)" in later digests, after "is still failing,
  for four days now" in the first. It now always uses the incident's own
  words, never a reason code.
- **"Since" is when the problem began.** A Service stuck deleting since April
  said "since Oct 6", the day kwatch first saw it, and a reopened incident
  said the day it reopened. The start is now the earlier of the incident's
  opening and its first finding's own time, in the ongoing lines and in
  reminders ("for two days now").
- **A node resolve says what ended.** A node that was under CPU or memory
  pressure said "is ready again", though it was never NotReady. It now says
  "is no longer under CPU pressure"; "ready again" is kept for a node that
  was down.
- **A restart posts no burst.** The first time a restored incident falls to
  the digest tier after a restart, its thread gets no post: the restored
  summary and the next digest list it as still failing. A problem found
  after the restart that began long before it (a Secret stuck deleting for
  months) joins the restored summary instead of opening a chat thread.
- **A digest counts only what opened in it.** "opened" in the audit entry of
  a digest counted old problems it listed again; those are now `ongoing`.
- **Every decision has a delivery line.** A decision carried by a digest or
  the restored summary, or sent to no provider (a paging-only message with
  no pager), now logs a `provider send` line with `provider="none"`,
  `result="carried"` or `"not routed"` and its placement, so the audit log
  and the delivery log can be matched. Startup-summary and roll-up carriers
  are not logged one by one.

- **kwatch reports what has failed, not what might.** A Job that runs long, a
  deprecated API still in use, a disruption budget shared by pods that no one
  tried to evict, a ConfigMap or Secret edited under pods that only read it at
  start, a node whose disk or inodes are filling and a container near its
  limits are advisory findings: no message of their own, evidence inside a real
  incident, and a line in `/status` (deprecated APIs and version skew are
  still listed there as upgrade blockers). An Ingress with no address is a
  finding only when its controller warned, it lost an address it had, or its
  peers of the same class are addressed and it is not.
- **A cause that has not failed anything is silent.** A volume nearly full
  (`VolumeUsageHigh`, `VolumeInodesHigh`), an autoscaler at its maximum
  (`HPAMaxedOut`) and any other node condition that is True are still named
  as the cause when pods fail, but an incident made only of them sends no
  message, not even a digest line. It is announced, with the finding as the
  cause, the moment a real failure joins it. The "autoscaler at its maximum
  for 30 minutes" notification (`HPAStuckAfter`) is removed. An expiring
  certificate is no longer a digest line; the expired one is still reported.
- **Changes made to cluster-wide settings are found, and blamed.** A Pod
  Security label on a namespace, a LimitRange, a webhook configuration, a
  ServiceAccount's image pull Secrets and a StorageClass are recorded as
  changes, and also when they were edited while kwatch was down. The creation
  of a ConfigMap, Secret or ServiceAccount is never named as the change that
  broke a pod.
- **More built-in causes.** A pod refused by Pod Security Admission names the
  namespace whose enforce label did it; one refused by a LimitRange names the
  LimitRange; one denied by a ValidatingAdmissionPolicy names the policy. A
  node that is struggling (slow kubelet pod relist, container runtime errors,
  tasks stalled on CPU, memory or disk, evictions, or an extra node condition
  that is True) is blamed for the pods that go unready, fail to start or
  crash on it. A failing DaemonSet that runs on every node is a node agent
  outside kube-system too. A throttling API server or slow reads explain
  controllers that stopped reconciling and autoscalers that cannot scale. A
  ResourceClaim no device could be allocated for is the cause of the pod that
  waits for it.
- **A scale is not a release.** A change of only the replica count reads "the
  replicas were scaled from 2 to 5 at 10:04" or "the 10:04 scale-up", not
  "the 10:04 release changed the replicas".
- **Upgrade note.** The persisted downtime fingerprints now include the new
  kinds above; the first start after the upgrade reports no change for them.
  No state schema change and no reset.
- **Ongoing and reminder lines say what fails.** A digest line or reminder
  uses the incident's own wording and cause ("is stuck deleting: finalizers
  ... hold it", "targets Deployment x, which does not exist"), then "still
  failing, for ... now", counted from when the problem started. A stuck
  VolumeAttachment is named by its volume and node everywhere, never by its
  hash. Ages over eight weeks read in months and years; dates before this
  year carry the year; a few stuck objects are named in the lead. A
  flapping update followed at once by an identical "failing again" is
  recorded once. A component degradation is logged with its name and reason.
- **An upgrade or rollback no longer drops queued pages and thread ids.**
  When the state file has another schema version, the delivery outbox and
  the provider thread ids are copied into the fresh file, so queued pages
  and resolves are still sent and Slack and Jira threads continue. The old
  file is kept as `state.db.corrupt.<time>`, and the newest two copies stay
  instead of one being overwritten. An undecodable outbox record is deleted
  with a log line instead of lingering.
- **The health port is no longer open to every pod.** With the chart
  NetworkPolicy on, `/health`, `/metrics` and `/status` accept only the
  release namespace, `networkPolicy.kubeletCIDRs` and the peers listed in
  the new `networkPolicy.healthIngressFrom` (for example a Prometheus
  namespace). `/status` stays off unless `healthCheck.statusEndpoint` is
  true.
- **A webhook with broken credentials fails startup.** A malformed
  `headers` entry, a header HTTP cannot carry, or a `basicAuth` with only a
  username or only a password is now an error instead of being ignored. An
  `http://` webhook with credentials logs a warning.
- **Bad outbound proxy or CA bundle settings fail startup.** An invalid
  `app.proxyURL` or an unreadable `app.caBundlePath` used to be logged and
  skipped. A proxy URL with credentials must now be a `${file:/path}`
  reference.
- **Delivery edge cases.** A 2xx answer whose body drain fails counts as
  sent (no duplicate page). A header value with a newline is dead-lettered at
  once instead of retried for 24 hours. A job stops retrying inline after two
  minutes of waiting and is requeued, so a long backoff cannot hold a queued
  resolve. A config type error no longer prints the first characters of a
  secret read from a file.

### Editions: Community and Pro

kwatch now ships in two editions from the same image. The first release
after `v1.0.0-rc.10` is source available under ELv2 (see
[`docs/licensing.md`](docs/licensing.md)). Without a license key kwatch runs
the **Community** edition; a valid key (`license.key` or
`license.existingSecret` in the chart, `KWATCH_LICENSE_KEY` otherwise)
enables **Pro**, free during early access at
https://kwatch.dev/signup?src=upgrade. A license that lapses or cannot be
renewed falls back to Community in place, without restarting the pod.

- **Community keeps pod and node alerts.** Pod failures, scheduling
  problems, OOM kills, crash loops and restarts, node readiness and
  pressure, root-cause analysis, noise control, namespace scope and the
  RBAC audit run in both editions.
- **What moved to Pro (detectors).** Workload rollouts, Jobs and CronJobs,
  PodDisruptionBudgets and HorizontalPodAutoscalers; storage and volume
  usage; Services, Ingresses and NetworkPolicies; admission webhooks and
  policies; TLS certificates; ResourceQuotas and LimitRanges; custom
  resource conditions; control plane checks; pod readiness; node usage from
  kubelet stats; configuration risks; unusual Warning events; and active
  probes. After an upgrade these stop reporting in Community.
- **What moved to Pro (everything else).** Shared-factor, change and impact
  analysis and log investigation; flapping detection; the startup summary,
  the on-disk incident state and the report of changes made while kwatch
  was down; severity overrides, maintenance windows, runbooks, the reason
  filter and namespace selector; routing, native threads and custom
  templates; the audit log file output; the heartbeat monitor; the JSON
  `/status` format; and more than one replica.
- **Community sends to one provider.** When several are configured,
  `app.communityProvider` names the one to keep (a name that is not
  configured is warned about); without it the first by name is kept.
  `/status`, the startup log and `kwatch lint` show it, for example
  `Community sends to: slack (inactive: pagerduty)`.
- **Community starts from a baseline.** The failures that exist when kwatch
  syncs are not announced and nothing is restored from disk. A baseline
  incident that gets worse (a higher severity, or more failing members than
  at start) is announced once and behaves like any other incident after.
- **You are told what stopped running.** The startup log, `/status`
  ("Pro detectors not running: N (workloads, storage, certificates, ...)")
  and `kwatch lint` list the Pro detector families Community does not run.
  The first time a cluster runs Community after an earlier version or Pro,
  kwatch also sends one notification to the active provider that explains
  this and links to free Pro. A fresh install gets none, and it is not
  repeated across restarts (the state key is `edition.last`).
- **Chart.** The `kwatch-license-instance` Secret is always rendered empty
  and kept on uninstall; kwatch writes the instance key into it and `helm
  upgrade` leaves that data alone. The NetworkPolicy opens TCP 443 for the
  license server only when `license.key` or `license.existingSecret` is
  set.

### Breaking changes

- **Endpoints.** kwatch serves only `/healthz`, `/readyz`, `/availabilityz`,
  `/health`, `/status` and `/metrics`. The diagnostics endpoints are gone. The
  incident list was first renamed from `/problems` to `/incidents` and then
  removed with the rest.
- **Metrics.** Removed: `kwatch_apiserver_latency_milliseconds`,
  `kwatch_apiserver_probe_errors_total`, `kwatch_baseline_size`,
  `kwatch_controlplane_probe_errors_total`, `kwatch_graph_edges`,
  `kwatch_graph_nodes`, `kwatch_graph_rebuild_latency_milliseconds`,
  `kwatch_graph_rebuilds_total`, `kwatch_group_size`,
  `kwatch_grouped_children_total`, `kwatch_informer_events_total`,
  `kwatch_informer_watch_errors_total`, `kwatch_insight_analyses_total`,
  `kwatch_insight_causes_total`, `kwatch_insight_reevaluations_total`,
  `kwatch_insight_rollout_suppressions_total`,
  `kwatch_lifecycle_duplicate_transitions_total`,
  `kwatch_notifications_dropped_total`, `kwatch_persistence_compactions_total`,
  `kwatch_persistence_last_success_timestamp_seconds`,
  `kwatch_persistence_migration_errors_total`,
  `kwatch_persistence_migrations_total`, `kwatch_persistence_omitted_total`,
  `kwatch_persistence_payload_bytes`, `kwatch_persistence_retries_total`,
  `kwatch_processing_latency_milliseconds`, `kwatch_queue_depth`,
  `kwatch_root_cause_suppressions_total` and
  `kwatch_startup_summaries_suppressed_total`.
  Renamed: `kwatch_incidents_active` is now `kwatch_incidents_open`, and
  `kwatch_notifications_total` is now `kwatch_delivery_notifications_total`.
  New: `kwatch_delivery_dropped_total` (notifications no provider accepted),
  `kwatch_delivery_pending_dropped_total`,
  `kwatch_delivery_budget_folded_total` (notifications folded into the
  overflow digest),
  `kwatch_delivery_digest_skipped_total`,
  `kwatch_delivery_outbox_dropped_total`,
  `kwatch_delivery_outbox_write_failures_total`,
  `kwatch_heartbeat_failures_total`,
  `kwatch_investigations_total{result}`, `kwatch_audit_dropped_total` and
  `kwatch_storage_corrupt_records_total`, `_evicted_total`, `_expired_total`,
  `_resets_total{reason}` and `_write_failures_total`. Update dashboards and
  alert rules.
- **Feature IDs.** The `problems.*` capability IDs are now `incidents.*`
  (`incidents.noise-control`, `incidents.flapping`,
  `incidents.startup-summary`, `incidents.state`,
  `incidents.downtime-changes`). Update anything that reads the feature
  catalog.
- **Provider options.** These options no longer change anything, because
  incident messages are written by kwatch: `title` and `text` for Slack,
  Discord, Mattermost, Opsgenie and Matrix; `text` for Teams, Rocket.Chat and
  Google Chat. They are ignored, and kwatch logs a deprecation warning at
  startup if one is still set. Remove them from your configuration. Teams
  `title` still overrides the card title. These options now apply to plain
  operator messages only: the `subject` of SES, SendGrid, Mailgun and Resend
  (incident emails use the message's short summary as the subject), and the
  `title` of n8n and Zapier.
- **Alert keys include the cluster.** Provider deduplication keys and aliases
  are now `kwatch-<cluster>-<incident key>`, so two clusters that report the
  same incident no longer share one alert. Opsgenie alert aliases use this
  form.
- **Splunk On-Call.** Severity now follows the incident: info and plain notices
  send INFO, warning sends WARNING, critical sends CRITICAL, and resolution
  sends RECOVERY.
- **Datadog.** `alertType` is no longer defaulted. Unset, each event carries
  the incident's own severity. Set it to force one type.
- **Issue trackers.** Issue titles are the incident's short summary, and the
  body includes the cluster name.
- **Configurations that used to start and now fail.** `kwatch lint` and
  startup report these as errors:
  - a Go template in `templates` or `alert.<provider>.templates` that does not
    parse (it used to be skipped and logged);
  - a `runbooks` value that is not an absolute `http` or `https` URL;
  - `alert.<provider>.fallback` naming a provider that is not configured;
  - `alert.datadog.site` that is not a bare host name (`datadoghq.com`,
    `us3.datadoghq.com`; no scheme, path or port), where the provider used to
    fail to start without a clear error;
  - a `KWATCH_MEMORY_LIMIT` that is not a positive size;
  - `KWATCH_WATCH_SECRETS`, `KWATCH_CRD_ENABLED` and `KWATCH_TELEMETRY` with a
    value other than a boolean (`true`/`false`, `1`/`0`, `on`/`off`,
    `yes`/`no`). `SKIP_UPGRADE_CHECK` is parsed the same way, but an invalid
    value is logged and ignored.
- **`$${NAME}` is a literal.** In configuration values `$${NAME}` now yields
  the text `${NAME}`. Before, it produced `$` followed by the value of
  `NAME`. A password that holds a `$` right before a `${NAME}` reference must
  be rewritten.
- **`KwatchConfig` cannot carry `healthCheck`.** An overlay with
  `healthCheck.enabled` or `healthCheck.port` is rejected and logged as
  `config_overlay_invalid`; the mounted configuration keeps running.
- **Chart and CRD schema are stricter.** `helm install` and `kubectl apply`
  reject `resyncSeconds` from 1 to 29, an `app.logFormatter` other than `text`
  or `json`, negative heartbeat or active-probe numbers, and an empty
  `networkPolicy.apiServerPorts`.

### Upgrade notes

- **The unused audit bucket is gone from the state file.** The bbolt
  `audit` bucket held nothing kwatch read and the documented 30-day audit
  retention never applied to the decision log. An older state file that still
  has the bucket opens normally and the bucket is dropped at start. The
  decision log is unchanged: `auditLog.output` stdout or a file, rotated at
  10 MiB to one `<path>.1` backup.

- **Expiring TLS certificates are no longer reported.** kwatch used to
  raise `TLSCertExpiringSoon` (mode `Cert.Expiring`) for a certificate close
  to its end date. That was a prediction, so it is gone; a certificate is
  reported once it has expired (`TLSCertExpired`), as before. The same goes
  for `ResourceQuotaNearLimit`: only a refused create opens an incident.
  Incidents saved by an older version with either old reason still restore
  and resolve.

- **RBAC mode.** The chart value `rbac.mode` is `full` by default. `full`
  grants read-only `list` and `watch` on every resource in every API group so
  any built-in or custom kind can be understood, including CRDs installed
  later, and `get` only on namespaces, nodes, `nodes/stats`, `nodes/metrics`
  and `pods/log`.
  Both modes add a Role with `get` on pods in kwatch's own namespace, used to
  explain why the previous kwatch Pod restarted. Secret values are hashed and
  never stored. Choose `least-privilege` for an explicit `list`/`watch` set;
  kinds outside it are reported as permission denied in `/health` and custom
  resources are not covered.
- **Kubelet stats.** Node stats and metrics are read directly from each
  kubelet (node `InternalIP`, kubelet port, default 10250) instead of
  through the API server proxy. RBAC now grants `get` on `nodes/stats` and
  `nodes/metrics`, and `nodes/proxy` is no longer granted. The kwatch Pod
  must reach every node on the kubelet port. Kubelet serving certificates
  are verified with the cluster CA; set `kubelet.insecureSkipVerify: true`
  only for self-signed kubelet certificates.
- **Secrets switch.** The chart value and configuration field
  `watch.secrets` (default `true`) can turn Secret watching off; the chart
  then grants no Secret permission in either RBAC mode.
- **Lease RBAC.** `get` and `update` are limited to kwatch's own Lease by
  name.
- **Memory.** The default memory limit is 512Mi and `GOMEMLIMIT` is set to
  90% of it (`KWATCH_MEMORY_LIMIT` replaces the `GOMEMLIMIT` downward-API
  variable).
- **CLI.** The `replay` subcommand is removed; `kwatch lint` remains.
- **Configuration.** `activeProbeMonitor.recoveryThreshold` is removed (it
  was never applied: a probe resolves on its first success) and is now
  reported as an unknown key. `app.logFormatter: json` now switches logs to
  JSON lines. Unknown keys are reported with their full path and line.
- **State store reset.** There is no migration. At the first start the old
  `state.db` is renamed to `state.db.corrupt` (one copy; a later reset
  replaces it) and a fresh store is created (reported as `storage_reset` on
  `/health`). Open incidents are announced once again as new, and a startup
  summary is sent. Delete `state.db.corrupt` when you no longer need it; kwatch
  removes it at once when it is larger than a quarter of the volume limit.
- **Opsgenie and other keyed providers.** Because the alert key format
  changed (it now includes the cluster), alerts opened by the old version
  will not be closed automatically when their incidents resolve. Close them
  by hand during the upgrade.
- **Storage.** The state store is capped at 512 MiB of logical data
  (evidence 128 MiB), on the default 2Gi volume. Past the cap the oldest
  history is dropped first; open incidents, baselines, fingerprints, state,
  threads and the outbox are never evicted. The cap also covers the file
  size: a file more than a quarter past it is rewritten at the next start when
  the volume has room. Baselines are dropped 7 days after their workload is
  gone. No backups are written. With `persistence.emptyDir`, the chart passes
  the `sizeLimit` as `KWATCH_VOLUME_LIMIT` so the rewrite checks the real
  limit.
- **NetworkPolicy.** If you run your own NetworkPolicy, allow egress from
  kwatch to TCP 10250 on every node. The chart's opt-in policy now does this
  (`networkPolicy.kubeletPort`, `networkPolicy.kubeletCIDRs`).
- **Delivery.** Delivery is at least once. Queued notifications are written
  to a persisted outbox (at most 2048 jobs, none older than 24 hours) and
  re-sent after a restart, so a restart no longer loses them. A send that was
  interrupted mid-request may repeat. Outbox problems show as
  `persistence_restore_failed` on `/health` and in the new outbox metrics.
- **Incident IDs.** IDs now look like `inc-20261001-7f3a-0007`: the UTC day,
  a 4-character random nonce kept with the store, and a sequence number. The
  nonce keeps IDs unique after a state reset or on a new empty volume, where
  the sequence starts over.
- **Telemetry.** Adoption telemetry is on by default in official builds. It
  sends exactly an anonymous installation ID (a salted hash of the
  `kube-system` namespace UID, formatted as a UUID) and the kwatch version to
  `https://api.kwatch.dev/telemetry/heartbeat`, shortly after startup and
  then at most once every 7 days. Disable it with `telemetry.enabled: false`
  or `KWATCH_TELEMETRY=false`. See the configuration reference for the full
  description.
- **Health reasons.** `/health` reasons come from a fixed vocabulary that now
  includes `component_stalled`, `heartbeat_failed`, `storage_reset`,
  `storage_over_cap`, `permission_denied`, `optional_permission_denied`,
  `api_unavailable`, `cache_sync_pending` and `persistence_restore_failed`;
  the `coverage` object adds `disabled_by_config`.
- **Alert-quality gates.** The scorecard now has a calibration gate: stated
  high confidence must be right 80% to 100% of the time and likely
  confidence 50% to 90%, once a level has at least 10 labelled cases.
- **Alert-quality targets.** The scorecard gates realistic production
  targets: correct root at least 90% on labelled and 80% on a new held-out
  set that is never used for tuning, wrong high-confidence root at most 5%
  (gated at 20 or more cases), messages per incident p95 at most 3 and most
  at most 5 (was most at most 3), time to first message at most 60 seconds
  for page and 180 seconds for notify, no notification from healthy
  rollouts, scaling, drains, Jobs or CronJobs, and a busiest-hour ceiling of
  30 (was 20). `kwatch-scorecard` gains `-max-messages-per-incident-p95`
  (default 3); `-max-messages-per-incident` now defaults to 5 and
  `-max-peak-per-hour` to 30. The new histogram
  `kwatch_pipeline_decision_lag_seconds` measures the time from an
  observation being submitted to its decisions being applied.
- **Chart: state volume placement.** When the StorageClass's CSI driver is
  registered on only some nodes, `helm install` and `helm upgrade` now add a
  node affinity on the driver's topology label so the state claim can bind
  where the Pod lands (`persistence.pinToStorageDriverNodes`, default
  `true`; `persistence.storageDriverTopologyKey` sets the label for offline
  renders). Before, the Pod could stay `Pending` with the claim reporting
  `no topology key found for node`.
- **Chart.** `tolerations` are now merged with `defaultTolerations`; an entry
  with the same key and effect wins (an entry without an effect covers every
  effect of its key), so a `not-ready` `NoSchedule` toleration keeps the
  default 30-second `NoExecute` one. The container and probe port now come
  from `config.healthCheck.port`; the `service.port` value is removed, and
  rendering fails if `config.healthCheck.enabled` is false. The opt-in
  NetworkPolicy now admits the health port and allows DNS and API server
  egress by default (`networkPolicy.allowDefaults`,
  `networkPolicy.apiServerPorts`). The `emptyDir` volume gets a `sizeLimit`
  (`persistence.emptyDirSizeLimit`, default 2Gi), and installing with
  `persistence.emptyDir=true` prints a warning, because state is lost when the
  Pod is rescheduled.
- **Hourly budget.** `alert.<provider>.hourlyBudget` (integer >= 0, default
  60, `0` unlimited) sets how many new conversations a provider announces per
  hour; the rest are folded into one overflow digest. A negative or
  non-integer value fails startup.
- **Delivery retries.** Transient failures are retried with the provider's
  backoff for up to 24 hours through the outbox. `/health` reports
  `provider-<name>` components with `provider_unavailable`,
  `provider_rejected` or `provider_rate_limited`. A provider that is
  configured but cannot be constructed now fails startup. An incident that
  opens and resolves before announcement is sent as one "opened and
  resolved" message.
- **Roots and paging keys.** External endpoints and shared errors can be
  reported as roots. Paging dedup keys are built from root and mode, so they
  survive a state store reset.
- **New metrics.** `kwatch_delivery_queue_depth{provider}`,
  `kwatch_delivery_outbox_depth`, `kwatch_delivery_deferred_total`,
  `kwatch_tracker_untracked_total` and `kwatch_kubelet_stats_failures_total`;
  `/health` adds the `kubelet-stats` and `config-overlay` components.
- **Heartbeat.** The heartbeat monitor pings only while monitoring is ready.
  A leader that is still starting or is shutting down after a failure no
  longer keeps the external dead man's switch quiet.
- **Shutdown.** The leader drains queued alerts before saving provider thread
  IDs, so threads created by the last alerts survive a restart. After a lost
  Lease nothing more is sent. The drain also stops early, a few seconds
  before the Lease could expire, and the alerts still queued are
  dead-lettered rather than sent; their outbox records stay for the next
  session.

#### Alert keys and providers

- **Open alerts are not resolved after the upgrade.** Keys are now
  `kwatch-<cluster>-<key>`. An alert opened under an old key is not found
  when its incident resolves, so close it by hand. The `alertKey` sent by
  webhook, Zapier and n8n and the `X-Kwatch-Alert-Key` email header change
  value too; update any automation that matches on them.
- **Startup and plain notices.** PagerDuty, Opsgenie, Squadcast, GoAlert,
  Zenduty, incident.io, iLert and SIGNL4 (paging), and GitHub, GitLab, Gitea,
  Jira and ClickUp (issue trackers) no longer receive the startup summary or
  plain notices. They only receive incidents, so nothing is opened that cannot
  be resolved.

- **Zulip needs a `url`.** `alert.zulip.url` is now required. The old
  default sent the bot email and API key to `api.zulip.com`, which is not a
  shared Zulip host. Example hosts (`example.com`, `example.org`,
  `example.net`) are rejected.
- **Unused reasons removed.** These reason names were defined but nothing
  raised them, so no routing or silence rule could ever have matched an
  incident: `BackOff`, `ControlPlaneComponentFailure`,
  `CrashLoopHighFrequency`, `DaemonSetConditionFailure`,
  `StatefulSetConditionFailure`, `HPAScalingLimited`, `InformerLag`,
  `InformerWatchInterrupted`, `Killed`, `Killing`, `KubeletNotReady`,
  `KubeletReady`, `NodeAffinity`, `OOMRepeating`, `Preempting`,
  `PreExistingAtStartup`, `PreStopHookError`, `ProbeError`, `Pulled`,
  `ReplicaSetUpdated`, `Scheduled`, `SharedDependencyFailure`, `Started`,
  `TestAlert` and `TooManyReplicas`.

- **Pushover receipts and priority.** Only the announcement of a page-tier
  incident can use `priority: 2` (emergency); a lower tier is sent at 1.
  Updates, summaries, digests, startup and plain operator messages are normal
  priority (before, an operator message could be an emergency). The receipt
  of an emergency is saved with the thread state. A resolve cancels that
  receipt first and only then sends the normal-priority "resolved" push, so a
  failed cancel is retried without a second "resolved".
- **ntfy publishes to the server root.** kwatch posts JSON to the server URL
  with the topic in the body, as ntfy documents. `alert.ntfy.url` must be the
  server address and the topic goes in `alert.ntfy.topic`.
- **LINE Notify is removed.** LINE shut the service down on 31 March 2025,
  so the provider could never deliver. An `alert.line` section no longer
  fails startup: kwatch ignores it and logs a warning. Remove it and use
  another provider.
- **ClickUp `closeStatus`.** New and optional. Set it to a status of the list
  (for example `complete`) and a resolve moves the task there after its
  comment. Task descriptions are sent as Markdown. `reopenStatus` moves a
  closed task back when the incident fails again.
- **Jira `closeTransition` is opt-in.** Unset (the default), a resolve only
  comments, as before. Set it (for example `Done`) to also move the issue
  through that workflow transition; a project without it is logged and left
  as it is. `reopenTransition` reopens the issue when the incident fails
  again. Jira and ClickUp reopen only when both the close and the reopen name
  are set; otherwise the mapping is forgotten at resolve and a recurrence
  opens a new issue, as before. Jira wiki markup in the Note is escaped
  without touching JSON-like braces and brackets.
- **Datadog cluster tag and `site`.** Every event now carries
  `cluster:<clusterName>` unless `tags` already has a `cluster:` tag. `site`
  must be a bare host name (`datadoghq.com`, `datadoghq.eu`,
  `us3.datadoghq.com`); anything else fails validation.
- **GitHub rate limits are retried.** A 403 whose message says the primary or
  secondary rate limit was hit is retried with backoff (a wait named in the
  message is honoured, up to 15 minutes) instead of being dropped.
- **Structured receivers see more.** The custom webhook, n8n, Zapier and
  Splunk providers now also receive the closes of paging-only incidents
  (`resolved: true` for a key they may never have seen) and the JSON gains
  optional fields (`opens`, `pagingOnly`, `skipPaging`, `carrier`,
  `reopenWithinSeconds`). Existing keys are unchanged, so tolerant parsers
  keep working; a receiver with a strict schema or one that deduplicates on
  keys must accept them.
- **Issue mapping format.** Issue trackers save a resolved issue as its id, a
  separator and the end of its reopen window. After a rollback to an older
  version the old code reads that as an issue id, gets a 404 from the tracker
  and forgets it, so it heals itself with at most one failed call per issue.
- **Slack threads through the reopen window.** A resolved incident keeps its
  Slack thread for 2 hours, so a recurrence replies in it. Roots saved by
  older versions have no recorded root marker; kwatch never edits those, and
  only new roots are edited to show the status.
- **Other provider fixes.** SMTP 552 (mailbox full) is retried like a 4xx
  reply; Alerta escapes the cluster name in its resource; Matrix breaks
  `@user:server` mentions as well as `@room`.

#### Configuration

- **Invalid environment booleans fail startup.** `KWATCH_WATCH_SECRETS`,
  `KWATCH_CRD_ENABLED` and `KWATCH_TELEMETRY` accept `true`/`false`, `1`/`0`,
  `on`/`off` and `yes`/`no`; any other value (for example `flase`) is an error.
- **`resyncSeconds` and `app.logFormatter` are validated.** `resyncSeconds`
  must be `0` or at least 30, and `app.logFormatter` must be `text` or `json`.
- **Route severities are validated.** An unknown value such as `high` now
  fails startup. Use `critical`, `warning` or `info`.
- **Unknown or removed keys.** A key kwatch does not know, including options
  removed in this release, logs a warning instead of being ignored silently.
- **An invalid KwatchConfig no longer crash-loops kwatch.** An invalid edit
  is rejected without a restart and logged with `config_overlay_invalid`. An
  overlay that is invalid at startup is ignored: kwatch runs on the mounted
  configuration and `/health` shows `config-overlay` degraded.
- **Secret watching stays off.** A KwatchConfig can no longer turn Secret
  watching back on when `KWATCH_WATCH_SECRETS=false`.
- **Missing config file fails startup.** When `CONFIG_FILE` is set but the
  file does not exist, kwatch now refuses to start instead of running with
  defaults and no providers.
- **Blank matchers are rejected.** An empty string in a silence field or an
  `ignore*` list, such as `podNamePatterns: [""]`, is a validation error.
- **Provider option typos.** An unknown `alert.<provider>` key logs a warning
  with its path and a suggestion for an obvious typo
  (`alert.slack.webhok`). `kwatch lint` reports "no alert providers
  configured" as a warning, not an error.
- **KwatchConfig schema.** The CRD no longer offers `app.proxyURL`,
  `app.insecureSkipTLSVerify`, `app.caBundlePath` and `auditLog.output`,
  which an overlay was never allowed to set.

#### Messages

- **One status emoji.** Every message, including the startup message and the
  upgrade notice, starts with exactly one status emoji: 🔴 page, 🟠 notify,
  🟡 low, ✅ resolved. The startup and upgrade notices are single sentences
  without links.
- **Updates after a restart.** Open incidents restored from the state file may
  send one update after the upgrade.
- **Spreading updates.** An "It's spreading" update names every object that
  became affected since the last delivered message, not only the latest
  batch.

#### Chart and operations

- **Stricter values.** The chart rejects unknown keys at the root and in
  `rbac`, `watch`, `persistence`, `networkPolicy`, `config.kubelet` and
  `config.watch`, a health port outside 1-65535, and setting both
  `persistence.emptyDir` and `persistence.existingClaim`. Check your values
  file before upgrading.
- **`kwatchconfigs` RBAC is a namespaced Role.** The list/watch grant on
  `kwatchconfigs` moved from the ClusterRole to a Role in kwatch's own
  namespace, because the overlay is read from there only. Custom RBAC that
  relied on the cluster-wide grant needs the same change.
- **`crd.install`.** New chart value (default `true`). The `KwatchConfig` CRD
  is shared and Helm keeps it on uninstall, so a second release no longer
  fails on it: it leaves a CRD owned by another release alone. Set
  `crd.install=false` on all releases but one, or when you apply
  `deploy/crd.yaml` yourself. `config.crd.enabled` still turns the live
  overlay on or off.
- **Pod defaults.** The default `podAnnotations` carry
  `karpenter.sh/do-not-disrupt: "true"` and
  `cluster-autoscaler.kubernetes.io/safe-to-evict: "false"`; setting
  `podAnnotations` replaces them, so repeat them if you want to keep them.
  The default CPU limit is 500m (request 100m) and the liveness and readiness
  probes wait 3 seconds before timing out.
- **NetworkPolicy additions.** The opt-in policy opens the cluster DNS metrics
  port (`networkPolicy.dnsMetricsPort`, default 9153), and
  `networkPolicy.allowProbeEgressAll` (default `false`) admits all egress for
  active probes. `helm install` warns when probes or a proxy need egress the
  policy blocks.
- **ClusterRole names.** The ClusterRole and ClusterRoleBinding are now named
  `<fullname>-<namespace>` and carry chart labels, so releases with the same
  name in different namespaces no longer collide. Helm replaces the old
  objects on upgrade.
- **CRD overlay with `configSecretName`.** The chart passes
  `config.crd.enabled` as `KWATCH_CRD_ENABLED`, so installs that bring their
  own Secret keep the KwatchConfig overlay.
- **NetworkPolicy ports.** New `networkPolicy.extraEgressPorts` opens
  provider ports other than 443, such as SMTP 587 for email.
- **ServiceAccount.** It no longer carries a config checksum annotation.
- **Kubelet stats health.** Reachability is reported as the optional
  `/health` component `kubelet-stats` (`kubelet_unreachable`,
  `kubelet_partially_unreachable`) and counted by the new
  `kwatch_kubelet_stats_failures_total`. Each round starts where the last
  one stopped, so the same nodes are not skipped every time.
- **Bounded informer memory.** The Event informer lists only Warning events.
  A dynamic kind over its object cap caches the extra objects only as small
  stubs, and `/health` coverage counts kinds by reason, including the new
  `object_cap_reached`.
- **Node failure guidance.** The production guide documents the real
  failover gap after a node crash (about 7 to 8 minutes), the
  `ReadWriteOnce` block storage requirement, and the
  `node.kubernetes.io/out-of-service` taint.
- **CI and release gates (contributors).** `make ci` is the one required
  CI gate and `make verify` its local form; both run the tests once with
  `-race`. `make scorecard` and `make scorecard-gate` are now
  `make alert-quality` and `make alert-quality-gate`. The `CI`, `E2E` and
  `Security` workflows replace `Check`, `Alert quality`, `Real-cluster
  scenarios` and `Operational validation`; required status checks are now
  `Verify`, `Image`, `Chart lifecycle`, `Go dependency scan` and
  `Analyze (actions)` (import `.github/rulesets/main-branch.json`). A
  release now requires green CI and security runs on the tagged commit,
  plus a full E2E run for stable and patch releases (an rc skips E2E),
  and the image is scanned before it is pushed.
- **Readiness follows required sources.** `/readyz` now fails while a
  required source (Pods, Nodes) is unavailable, such as after its RBAC
  permission is revoked, and recovers with it. A source counts as synced
  only after kwatch processed its whole initial list.
- **Downtime changes of slow kinds.** A kind that has not finished its first
  list when downtime changes are reconstructed keeps its stored baseline and
  is compared once it syncs, instead of losing its baseline.
- **Provider errors.** DingTalk, Feishu, WeCom and IFTTT errors reported in
  a successful HTTP response are now permanent (not retried for a day),
  except the providers' rate-limit codes. Alerta alerts use the stable
  deduplication key as their resource. Matrix no longer drops a plain
  message whose text repeats an earlier one.
- **Delivery reconfiguration.** A configuration reload keeps each provider's
  hourly budget, outage backoff and pending overflow digest instead of
  resetting them. A fallback leading into a cycle is no longer disabled;
  only the provider that closes the cycle loses its fallback.
- **Detection fixes.** A slowly filling volume is no longer reported as
  full within hours; a lost PVC with a resize error stays Critical; a
  restored recovering incident no longer sends an empty update; crash log
  excerpts keep the end of the log, where the crash message is.
- **Webhooks share their backend as root.** Several admission webhooks
  that call one Service with no ready endpoints, or one Service that does
  not exist, are now one incident rooted at that Service instead of one
  incident per webhook configuration. A single webhook keeps its own root.
- **Tier never drops while open.** An announced incident keeps the loudest
  tier it reached; a crash loop whose critical member clears for a moment
  no longer flips between page and notify with a message per flip.
- **Zones and node pools lead their incidents.** An incident caused by a
  zone or node pool failing as a whole now opens with the place and its
  nodes ("Node pool dev-arm-np is failing as a whole: two nodes have not
  reported for about two minutes") instead of whichever pod was worst.
- **Skipped resource types are named.** The startup log line about kinds
  left out by the watch budget now lists them.
- **Problems found together are one message.** Two or more announcements
  made in the same pass go as one roll-up that names them, like the startup
  summary; each problem gets its own message when it changes or resolves,
  page-tier ones still reach the paging tools on their own, and the roll-up
  closes once all it listed have resolved.
- **A strained node pool is not a failing one.** A zone or node pool fails as
  a whole only when two or more of its nodes have a failing finding (not
  ready, under pressure, network unavailable). Nodes with a CPU stall or high
  usage no longer make the pool take over the workload incidents on them and
  hand them back minutes later.
- **A late cause does not take over an announced incident.** A cause that
  began more than ten minutes after an incident was opened did not cause
  what people were already told about: the incident keeps its root and the
  new cause explains only the new failures. A zone or pool counts as having
  begun when its first node broke. A node pool that fails this morning no
  longer takes over a deployment that has been unavailable for a week.
- **Every crash loop gets a reason or the facts.** "I couldn't find an
  outside cause" is gone. The engine records which objects upstream of a
  failure it checked and found healthy and unchanged, and the message says
  so: "Its node, image and configuration are healthy and unchanged, so
  nothing outside it explains this." The quoted crash output follows.
- **A node that failing workloads share is suspected.** When three or more
  workloads on one node start failing within ten minutes, most pods on that
  node fail, and nothing upstream shows a fault, the node is named as a
  possible cause, never above "possibly", and any cause with evidence of its
  own outranks it. An unchanged shared image, ConfigMap, Secret or
  ServiceAccount is no longer suspected: that is weak evidence, and bad
  builds are covered by rollout, image digest drift and the shared failure
  signature.
- **Dependencies outside the cluster are modelled and probed.** Environment
  values that name a URL or a `host:port` (only host and port are kept; user
  names, passwords and paths never leave the value) become
  `external-endpoint` entities the pods call. With
  `activeProbeMonitor.autoDependencies: true` kwatch dials them from its own
  Pod, and a dependency that refuses connections is named as the cause of
  the pods that call it, even for a single workload.
- **Configuration risks, as the cost of a failure.** A new detector notes a
  workload with no readiness probe, no memory limit, an image tag that can
  change (`latest` or none) or a single replica. These are advisory: they
  never open an incident or appear in the digest, and when a failure of that
  workload shows what the risk cost, the message says so ("It runs a single
  replica, so this is downtime, not degradation.").
- **An overcommitted node explains kills on it.** A node that is short of
  memory and whose pods' memory limits add up to more than 150% of its
  memory becomes a cause for OOM kills and evictions of pods that stayed
  within their own limit. Limits above capacity alone are never reported.
- **Unknown Warning events are not silent.** A Warning event kwatch has no
  detector for, repeated three times in a quarter hour on one object, becomes
  an informational finding that quotes the event text, so a new failure
  type is seen before a detector exists for it.
- **Changes say why they were made.** The `kubernetes.io/change-cause`
  annotation of a blamed change is quoted: `recorded as "bump api to
  2.3 for the refund fix"`.
- **A failing node agent explains the pods beside it.** A kube-system
  DaemonSet pod (the CNI, kube-proxy, a CSI node plugin) that fails on a
  node is named as the cause when two or more workloads on that node lose
  their readiness or network at the same time.
- **The same tag, different builds.** A workload whose running pods report
  different image IDs for the same image reference is reported
  (`ImageDigestDrift`), and the drift explains why some replicas fail and
  others do not.
- **DaemonSet gaps name their nodes.** A DaemonSet below its desired count
  lists the nodes whose pod is not ready and the taints on them.
- **Controllers that run but do not work.** kwatch reads every leader Lease
  outside node heartbeats every two minutes; a Lease its running holder has
  not renewed for three durations is reported (`LeaseStale`). A Lease whose
  holder is gone is left alone, since an uninstalled controller leaves one.
- **Updates carry current evidence.** A material change whose evidence is
  older than two minutes is investigated again before the update is sent,
  so the quoted output is what the application says now.
- **HTTPS probes watch the certificate.** A probed HTTPS target records the
  expiry of the certificate it served, and the certificate check covers it.
- **Recurrences name their shape.** When every time people heard about
  followed the same kind of cause, the message says so: "This is the third
  time this week, each time after a rollout."
- **A claim can pin a pod.** When the scheduler rejects a pod for a volume
  node affinity conflict, the claim bound to a volume in a zone with no
  node for the pod is the cause (`claim-pins-pod`), not the scheduler.
- **Removal taints are drains.** A node tainted for scale-down or marked
  out of service is treated like a cordoned node: its disruption is the
  maintenance itself, and only what fails because of it is reported.
- **The audit log says what was ruled out.** Each entry carries
  `considered`: the other causes the solver weighed, best first, as
  `root (row, confidence)`.
- **API server and cluster DNS metrics.** The prober reads the API server's
  own `/metrics` and the cluster DNS pods' metrics port, both part of
  Kubernetes itself, and reports an API server answering 5% or more of
  requests with server errors (`APIServerErrors`) or a cluster DNS failing
  10% or more of lookups with SERVFAIL (`CoreDNSServfail`). A cluster
  without those endpoints loses only these findings.
- **Kubelet evidence.** The kubelet's pod lifecycle relist time and its
  evictions are read from its own metrics: a kubelet that takes over a
  second to list its pods is reported (`NodePLEGSlow`), and evictions in
  progress go to the digest (`NodeEvicting`).
- **Idle objects in the digest.** A Service that has selected no pod for a
  day (`ServiceUnused`) and a bound claim no pod has mounted for a day
  (`ClaimUnused`) wait for the digest.
- **The watch budget favours noisy kinds.** Over the resource-type budget,
  kinds whose objects had Warning events in the last hour are watched
  before kinds nothing has complained about, instead of alphabetical order.
- **Known problems go to the digest after a day.** A problem people have
  heard about twice, the first time a day ago or more, no longer interrupts
  on its next recurrence; the digest keeps counting it. A page stays a page.
- **Regular rhythms are recognised and stated.** An incident that recurs at
  even intervals within a day is treated as known, and says so: "It fails
  every 40 minutes or so; this is the third time in a day."
- **A weekly "still open" reminder.** An announced incident that stays open
  gets one update a week: "api in shop is still down, for two weeks now."
- **The resolve message names the cause.** "... it was failing for 42 minutes
  because node n3 was low on memory." A workload blamed on itself names none.
- **Replacement grace for pods on fresh nodes.** A pod younger than ten
  minutes on a node younger than ten minutes gets five extra minutes before
  `ContainersNotReady` or workload unavailability is reported, so a scale-up
  or consolidation is not announced as an outage.
- **A dissolved group ends instead of changing subject.** When the members of
  an announced incident disperse to several roots, the incident recovers and
  resolves on its own and the workloads are announced anew (as one roll-up).
  Its conversation no longer continues under whichever member left last.
  Members that all leave for one root still move the conversation there.
- **Audit log records every decision.** Decisions the digest, a roll-up or
  the startup summary carry are written to the audit log when they are made,
  with `delivery: digest`, `roll-up` or `startup summary`; announcements that
  go only to paging tools carry `delivery: paging`.
- **Low-priority digest.** Digest-tier incidents (an autoscaler at its
  maximum, a budget that selects nothing, a throttled container, learned
  routines) are no longer announced one by one. One 🟡 digest every 30
  minutes lists what opened and what resolved; an incident that gets worse
  is announced at once. Paging tools and issue trackers never receive it.
- **"The second time this week" counts heard times.** A blip that recovered
  before it was announced still counts for flapping and routines, but is
  no longer called an earlier time in the next message.
- **One message when incidents merge.** When another incident takes over
  an incident's failures (a node pool explaining a dozen crashing
  Deployments), the absorbed incident's close now goes only to paging tools
  and issue trackers, which hold an alert under its key; chat channels read
  about those failures in the merged incident's update instead of one
  "cause revised" message per workload.
- **Bursts settle longer.** Three or more incidents settling at the same
  time take the 75-second settle even at page tier, so a shared cause can
  surface and be announced once instead of each incident paging and then
  being revised seconds later.
- **Startup summary holds pages too.** At a cold start, pre-existing
  page-tier problems are listed in the startup summary instead of being
  announced one by one to chat channels; paging tools and issue trackers,
  which never receive summaries, still get each of those announcements on
  its own.
- **Fewer wrong roots.** A zone or node pool is no longer blamed for a
  crash on a healthy node; stack-trace locations such as `Pool.java:512`
  are no longer read as external endpoints; one pod's lookup of a
  mistyped external host no longer blames cluster DNS; only the webhook
  named in an admission error can be blamed for it, and an `Ignore`
  webhook whose call failed cannot; "no space left on device" blames a
  claim only with evidence for that claim; image tags are no longer read
  as HTTP status codes; a named quota must match; generic errors such as
  "connection reset by peer" alone no longer form a shared-error root.
  A cause that starts failing after its effect is now found as well.
- **Fewer false findings.** Gateway routes to non-Service backends and
  AWS ALB `use-annotation` actions are not reported as missing Services;
  completed pods and init containers no longer count toward node
  overcommit; pod ephemeral storage is compared only when every container
  has a limit; HPA metric failures wait the two-minute condition grace;
  a recovered load balancer clears its sync-failure warning; finished or
  terminating pods no longer block a drain; and one reason raises one
  finding per object.
- **Changes made while kwatch was down.** Objects deleted or created while
  kwatch was not running are now recorded as changes, dated at the last
  snapshot, like edits already were. A deleted ConfigMap or Secret can
  therefore be named as the cause of a failure found after a restart.
  Creations are reported only once a snapshot has covered that kind, so an
  upgrade does not announce every existing object as new.
- **"The cause is not clear yet."** When kwatch considered an outside
  cause and rejected it, and the failing object has no accepted cause, the
  message says so instead of staying silent about the cause.
- **Message text.** Quantities such as `500m` or `12h` in names, versions
  and resource limits are no longer rewritten as durations.
- **`kwatch lint` is stricter.** It now rejects a provider whose required
  options are empty after expansion, an out-of-range `healthCheck.port`,
  an invalid probe URL or TCP address, severity override keys that differ
  only in case, and unknown arguments (`lint --stirct` used to pass). It
  constructs providers as startup does, so a config that startup refuses
  fails lint; `--check` still contacts providers.
- **Maintenance annotations.** Only `true`, `1`, `yes` or `on` hold an
  object; a valid `kwatch.dev/maintenance-until` in the past ends the hold
  even when the annotation is still set.
- **Redaction.** Credentials in URLs are redacted up to the last `@` of the
  user info; camelCase keys (`secretAccessKey`, `privateKey`),
  `passphrase`, `pwd`, `credentials`, cookies, `--password X` and `-pX`
  are covered; plain words after `secret:` or `token:` such as "not found"
  or "expired" are no longer removed.
- **KwatchConfig.** A deletion delivered after a watch gap is now seen, and
  a watcher that fails to start after a late CRD install retries with
  backoff instead of staying dead.
- **Matrix.** `@room` is neutralized like other broadcast mentions, and
  repeated plain notices are no longer deduplicated by the homeserver.
- **Audit log.** A failed rotation (for example a full volume) no longer
  stops the audit log; entries keep going to the current file and the
  error is logged.
- **Rate limits in response bodies.** DingTalk, Feishu and WeCom frequency
  limits reported in a 2xx body are classified as rate limits, so the
  provider is paced rather than marked unavailable.
- **Contributors.** `make verify` now runs the decision-latency and memory
  budget tests without the race detector (`make verify-latency`), so the
  2-second p99 target is enforced. The e2e issue sanitizer uses an
  allowlist of namespaced workload kinds and removes `command` and `args`.
- **Message wording and noise.** A configuration risk never leads a
  message, changes its tier or counts as a new failure, and CPU throttling
  is always low priority ("api in shop is throttled on CPU 75% of the time").
  A failure that only blames itself no longer says "because it is failing on
  its own". A stale Lease is reported
  only while its holder pod is Running and Ready, so it no longer repeats a
  crash loop. Custom resources keep their declared kind spelling
  ("DatadogAgent datadog").
- **Liveness kills read as crash loops.** A container whose last exit is
  SIGTERM (143), with a recent liveness `Unhealthy` event and at least three
  restarts, is reported as `LivenessKilled` (mode `CrashLoop.Liveness`): "keeps
  being killed by its liveness probe". Every crash-loop row matches it,
  including the probe port mismatch cause. One kill followed by a healthy
  container stays quiet.
- **Webhook denial versus outage.** An admission webhook that answers and
  denies a request is a policy rejection (`Webhook.Denied`): it blames the
  webhook configuration only for the workload it denied and notifies, even
  when the webhook fails closed. A webhook that times out or cannot be called
  pages once a request was refused because of it. A denial reason that
  mentions a timeout is no longer read as a failed call.
- **Quiet scale-up.** A node pool is booting while at least half of its
  nodes are under ten minutes old. Pods on it that are pending, creating or
  not ready, workload unavailability caused only by such pods, readiness and
  startup probe failures, and sandbox or network-not-ready events are held
  back until the boot is over, then reported normally if still failing. Crash
  loops, OOM kills, image pull errors and configuration errors are never held
  back. A booting pool or zone is not blamed for its young nodes failing.
- **Release watch.** For 15 minutes after a Deployment rollout, kwatch compares
  the new revision's container restarts per pod-hour with the workload's
  rate before the rollout. A new revision that restarts at least three times
  as often, with at least three restarts, is reported as a release regression
  on the Deployment. A first deploy, a rollout past the window and a revision
  already crash-looping are not reported. There is nothing to configure.
- **No more volume fill forecasts.** kwatch no longer predicts that a volume
  will fill ("full in about 3 hours"), and the `VolumeFillingUp` finding and
  mode are gone. A claim over 85% used (95% critical) is still reported, as
  are claims out of inodes. Rules that match `VolumeFillingUp` should use
  `VolumeFull`.
- **Cause updates say what changed.** An update that follows a revised cause
  now leads with "Cause now known:" (or "Cause changed:" when it replaces a
  cause already told) instead of "is the revised cause".

This document describes how kwatch is branched and released. Releases are cut with the
`.github/workflows/release.yml` workflow using `workflow_dispatch`. It creates the version
tag and a GitHub Release; `.github/workflows/publish.yml` then builds and pushes the
multi-arch container image to `ghcr.io/abahmed/kwatch`, publishes the stable Helm
chart, and syncs release metadata to `kwatch.dev`.

## Branch model

**One branch: `main`.** All changes land here via short-lived PR branches
(`feat/*`, `fix/*`, `refactor/*`). `main` is protected (review + green `check` required).

There are no release or develop branches. Every release — RC, stable, or patch — is a
**tag** on `main` history plus a GitHub Release.

## Versioning

Semantic versioning, `v`-prefixed:

| Stage | Example | How it is produced |
|---|---|---|
| RC (pre-release) | `v0.11.0-rc.1` | `rc` command. Takes the next number while a series is open; otherwise opens a new series using `bump` |
| Stable | `v0.11.0` | `stable` command, promotes the newest RC |
| Patch | `v0.11.1` | `patch` command, increments the highest stable tag |

Versions are always computed from existing tags — maintainers never type a version, they
only choose which part moves.

> **Tag hygiene:** only `-rc.<N>` pre-releases are recognised. The workflow matches
> `vX.Y.Z` for stable tags and `vX.Y.Z-rc.<N>` for RCs, exactly. A tag like `v1.0.0-beta.1` or `v1.0.0-rc1`
> is ignored by both, so do not create other pre-release forms — the version computation
> will behave as if it does not exist.

> **Going to v2:** Go requires the module path to carry a `/v2` suffix from major 2 on. The
> workflow warns when it computes a major ≥ 2 while `go.mod` still lacks the suffix, but it
> does not block. Update `go.mod` and every internal import before shipping a v2, or
> `go install ...@v2.0.0` will fail.

## Cutting a release

Run the **Release** workflow (Actions → Release → Run workflow) and set:

| Input | Required | Meaning |
|---|---|---|
| `command` | yes | `rc`, `stable`, or `patch` |
| `bump` | no | `minor` (default), `major`, or `patch`. Only used by `rc` when it opens a new series |
| `new_series` | no | For `rc` only. Abandon an open RC series and start a new one from the latest stable |
| `target` | no | A commit sha/ref to tag. Defaults to `main` HEAD |
| `dry_run` | no | Compute the version and notes, then stop. Nothing is tagged or built |

Every run writes a **summary on the run page**: the version, whether it is a pre-release,
the tagged commit, the image tags Publish will push, the release URL, and the full notes.
You never need to read the logs to find out what was cut.

### `rc` — pre-release

1. **While a series is open** — an RC whose base version is not yet a stable tag — `rc`
   simply takes the next number: `v0.11.0-rc.4` → `v0.11.0-rc.5`. The `bump` input is
   ignored here, and the run logs a notice saying so.
2. **When no series is open** — the newest RC was already promoted (it counts as
   **consumed**), or there are no RC tags at all — `rc` opens a new series from the newest
   stable, and `bump` decides which part moves:

   | `bump` | From `v0.11.0` | Use for |
   |---|---|---|
   | `minor` (default) | `v0.12.0-rc.1` | new features |
   | `patch` | `v0.11.1-rc.1` | a fix you want to soak before shipping |
   | `major` | `v1.0.0-rc.1` | breaking changes |

If an old RC series should be abandoned before promotion, set `new_series: true`.
Then choose the desired `bump`; `bump: major` starts `v1.0.0-rc.1` from the latest
stable even when an older `v0.11.0-rc.*` series is still open. Use this only when
the older series is intentionally no longer the release target.

3. Creates the tag and opens a GitHub Release marked **pre-release**.
4. Release notes compare against the **previous RC** while a series is open, so each RC
   lists only what is new since the last one. The first RC of a series compares against the
   newest stable.
5. `publish.yml` pushes `ghcr.io/abahmed/kwatch:v<X>.<Y>.<Z>-rc.<N>` only — **no `latest`**,
   and the in-app upgrader does not nag RC users.
6. Regenerates the configuration, feature, and provider catalogs and pushes any
   resulting release metadata commit to `main`. The README install instructions
   are version-free. After publishing, `publish.yml` updates the preview version
   shown on `kwatch.dev` and deploys the site automatically.
7. Adds a second commit — **not pushed to `main`** — that pins `deploy/deploy.yaml` to the RC
   image, and puts the tag on it. So `kubectl apply` against the RC tag installs the
   candidate, while `deploy/deploy.yaml` on `main` still points at the latest stable. See the
   note below.

Run `rc` as often as needed until the candidate stabilizes.

> **Why an rc makes two commits.** `deploy/deploy.yaml` has to say two different things at
> once: on `main` it must pin the latest **stable** image, so that copying it out of the repo
> browser can never install a preview build; at the RC tag it must pin the **RC** image, so
> that `kubectl apply` against the tag actually installs the candidate. One commit cannot do
> both, so `rc` makes two:
>
> | Commit | Contains | Pushed to `main` | Tagged |
> |---|---|---|---|
> | 1 | Release catalogs and metadata, when changed | ✅ | — |
> | 2 | `deploy/deploy.yaml` image → the new RC | ❌ never | ✅ |
>
> The second commit exists only on the tag. That is why an RC tag sits exactly one commit
> ahead of `main`, and why the `stable` guard compares by reachability instead of by sha.
>
> `stable` and `patch` make a single commit — pushed and tagged — because they have no such
> conflict: the released manifest and `main`'s manifest are the same thing.

### `stable` — promote the latest RC

1. Verifies `main` carries **nothing the newest RC does not already have**
   (`git rev-list --count <rc>..origin/main` must be 0); otherwise it fails and you must cut
   a fresh RC first. This is a reachability check, not sha equality — an RC tag is one commit
   ahead of `main` on purpose (see the note under `rc`), so comparing shas would always fail.
2. Bumps the stable manifest and chart versions, strips `🚧 Unreleased` banners
   from `README.md` and every `docs/*.md`, commits them to `main`, and pushes
   (`RELEASE_TOKEN` required; see below):
   `deploy/chart/Chart.yaml` (`version`, `appVersion`), `deploy/chart/README.md`,
   and `deploy/deploy.yaml` (image tag).
3. Creates the `v<X>.<Y>.<Z>` tag **on that bump commit** and opens a normal GitHub Release
   (gets `latest`). Because the tag commit carries the bumped files, the raw
   `/kwatch/vX.Y.Z/deploy/...` refs and the chart at the tag match the released version.
4. `publish.yml` updates the stable version shown on `kwatch.dev`, clears the preview
   version, builds the site, and triggers one Render deployment.

> **Pinned-version invariant:** on `main`, the chart version, `deploy.yaml` image tag,
> and chart README always point at the latest stable release. The README install
> command deliberately resolves the current stable release through `kwatch.sh`, while
> the interactive manager offers a published RC. Every manifest pin is bumped by the
> release workflow and never by feature PRs. The `docs/` reference pages carry no
> version pins; a reference page that needs an install command links to the manager.

### `patch` — hotfix tagged on `main`

1. Merge the fix to `main`.
2. Run the workflow with `command: patch`. It computes `v<X>.<Y>.<Z+1>` from the highest
   stable tag. The `bump` input does not apply — `patch` always moves the patch number.
3. Bumps the pinned references to the patch version and pushes to `main` (same commit/step
   as `stable`, banners are **not** stripped — the next minor's features are still pending).
4. Creates the tag on that bump commit and opens a normal release.

> **A patch blocks a pending promotion.** If an RC is still waiting to be promoted, `patch`
> prints a warning: its bump commit moves `main` past the RC tag, so `stable` will refuse
> until you cut a fresh RC. Cut the RC again after the patch, then promote.

> **Hotfix isolation:** tagging `main` HEAD also bundles any unreleased minor work already
> merged. If the hotfix must ship exactly on top of the previous stable, set `target` to the
> hotfix commit sha (a detached one-off tag). For a strictly isolated hotfix line you can
> also create a throwaway branch locally, cherry-pick, and pass its sha as `target` — no
> persistent release branches are ever kept. When `target` is set, the version bump is made
> on that commit and carried by the tag, but it is **not** pushed to `main` — pushing it
> would rewrite `main`'s pinned versions backwards. Update `main` by hand if it should
> carry the new version.

> The version-bump commit is pushed to the protected `main` branch, so **all three commands**
> require a **`RELEASE_TOKEN`** secret (a maintainer classic PAT with `repo` scope, allowed
> to bypass branch protection). `rc` needs it too, since it may push regenerated catalogs.
> If the secret is missing or the push fails, the workflow stops **before** tagging and
> prints the manual `git push` command to run.
>
> `RELEASE_TOKEN` is also what makes the image get built. A GitHub Release created with the
> default `GITHUB_TOKEN` does **not** trigger other workflows, so `publish.yml` would never
> run and the release would ship with no container image.

### Previewing a release

Set `dry_run: true` to work out the version and the release notes and then stop. Nothing is
tagged, no release is opened, no image is built. The job is titled **Preview** and the run
summary shows the version it would cut, the image tags it would push, and the full notes.

Use it whenever you are unsure which version a command will produce — for example before a
`rc` that opens a new series, where the answer depends on `bump`.

## RC → stable gates

An RC should not be promoted until all of these hold:

- [ ] RC has soaked on a running cluster for at least **24 hours** with no new issues (unless a critical fix is blocking).
- [ ] No open **critical** issues / known regressions against the RC.
- [ ] `CI`, `Security and supply chain` and a full `E2E` run are green on the RC commit (the release workflow enforces E2E when promoting to stable; an rc itself needs only CI and security).
- [ ] `helm lint` + `test_helm.sh` pass for the released chart.
- [ ] Release notes reviewed (`docs/release-notes/<version>.md` plus the merged commit titles, both added automatically).
- [ ] README and `docs/` contain no `🚧 Unreleased` banners (stripped automatically on stable).

## README, docs, and unreleased features

Feature **code** merges to `main` immediately. A feature's **README section** also merges
immediately, but under a banner while unreleased:

```
> **🚧 Unreleased** — ships in `v0.12.0`. Not available in stable installs yet.
```

- Unreleased sections stay visible on `main` with the banner, so docs don't drift.
- When a whole milestone rewrite is unreleased (e.g. the current `v0.11.0-rc` build), one
  top-of-file banner marks the entire README as documenting the dev build. Same `🚧 Unreleased`
  marker, stripped the same way.
- The `stable` command strips every banner line from `README.md` and `docs/*.md` and bumps
  the pinned manifest and chart references in the same commit.
- Maintainers never touch version numbers by hand; the pinned-version invariant and the
  banner convention are enforced by `CONTRIBUTING.md` and the gate checklist above.

### Version-free install instructions

The repository README intentionally does not pin a stable or preview version. The
interactive `kwatch.sh` manager resolves the latest stable release by default and
offers a published RC during installation or upgrade. Release-specific image and
chart pins remain in the manifests and chart metadata maintained by the workflow.

## Releasing the Helm chart

Publishing is automatic. The `publish_helm_chart` job in
`.github/workflows/publish.yml` runs from the stable GitHub Release tag, verifies that
`deploy/chart/Chart.yaml` has the same version, runs `helm lint`, packages the chart, and
updates `static/charts/index.yaml` in the `abahmed/kwatch.dev` repository.

The following `update_website` job updates `src/data/releases.json`, builds the Docusaurus
site, pushes the metadata commit, and sends one Render deploy hook. RC releases skip the
Helm chart job but still update the preview version on the site. Docusaurus serves the
generated files under `static/charts` at `https://kwatch.dev/charts`.

Two repository secrets are required in `abahmed/kwatch`:

- `RELEASE_TOKEN`: a token with permission to push the protected `main` branch, create
  tags/releases, trigger `publish.yml`, and **Contents: Read and write** access to
  `abahmed/kwatch.dev`. It must not be replaced by the default `GITHUB_TOKEN`.
- `RENDER_DEPLOY_HOOK_URL`: the secret Deploy Hook URL copied from the `kwatch.dev` Render
  service settings. The workflow sends one `POST` after pushing the website metadata.

Disable Render's normal **Auto-Deploy** for the `kwatch.dev` service when using this hook;
otherwise the same website push can start two deploys.

If the token is missing or cannot push to `kwatch.dev`, the chart job fails without changing
the website repository. The container image job and GitHub Release are separate jobs, so the
release remains inspectable and the publish workflow can be safely re-run after fixing the
token. The final verification job fails the release workflow if the image, website sync, or
public chart (for stable releases) is not successful.

## Upgrader notes

The container image bakes the full version string (the release tag name, `v`-prefixed). The
in-app upgrader only runs on **stable and patch** images: it compares the baked version
against the latest **non-pre-release** GitHub Release and notifies on a newer one, recording
the notified version in the on-disk state store so users are nudged once. **RC builds skip the check
entirely** (`CheckUpdates` returns early when the baked version contains `-rc`) — RC users
opted into the dev channel and are never nagged toward stable. Keep this in mind: the baked
version must equal the release tag name (`v`-prefixed), or the equality comparison in the
upgrader never matches.
