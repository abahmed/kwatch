<p align="center">
  <a href="https://kwatch.dev">
    <picture>
      <source media="(prefers-color-scheme: dark)" srcset="./assets/logo-dark.svg">
      <img src="./assets/logo-light.svg" width="260" alt="kwatch">
    </picture>
  </a>
</p>

<h1 align="center">Fifty alerts. One cause.</h1>

<p align="center">
  kwatch runs inside your Kubernetes cluster, traces every failure back to
  what started it, and sends one message: what broke, why, what changed it,
  and what to do next.
</p>

<p align="center">
  <b>When something breaks in your Kubernetes cluster, kwatch tells you what
  broke, why, and what to do, in Slack, Discord, email and 50+ other
  channels.</b>
</p>

<p align="center">
  <a href="https://github.com/abahmed/kwatch/releases"><img alt="Release" src="https://img.shields.io/github/v/release/abahmed/kwatch?sort=semver"></a>
  <a href="https://github.com/abahmed/kwatch/actions/workflows/ci.yml"><img alt="CI" src="https://github.com/abahmed/kwatch/actions/workflows/ci.yml/badge.svg"></a>
  <a href="./LICENSE"><img alt="License: ELv2, source available" src="https://img.shields.io/badge/license-ELv2%20(source%20available)-blue"></a>
  <a href="https://artifacthub.io/packages/helm/kwatch/kwatch"><img alt="Artifact Hub" src="https://img.shields.io/endpoint?url=https://artifacthub.io/badge/repository/kwatch"></a>
  <a href="https://scorecard.dev/viewer/?uri=github.com/abahmed/kwatch"><img alt="OpenSSF Scorecard" src="https://api.scorecard.dev/projects/github.com/abahmed/kwatch/badge"></a>
</p>

<p align="center">
  <b>Website:</b> <a href="https://kwatch.dev">kwatch.dev</a> ·
  <b>Docs:</b> <a href="https://docs.kwatch.dev">docs.kwatch.dev</a> ·
  <a href="https://app.kwatch.dev">Free during early access</a> ·
  <a href="https://discord.gg/kzJszdKmJ7">Discord</a>
</p>

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="./assets/screenshots/dashboard-overview-dark.png">
    <img src="./assets/screenshots/dashboard-overview-light.png" alt="The kwatch Overview for the prod-eu-1 cluster: one urgent issue, checkout-api crashing after a release, and two that need attention, with the week's resolved issues below">
  </picture>
</p>

```bash
bash <(curl -fsSL https://kwatch.dev/kwatch.sh)
```

One command, and it walks you through the rest: which cluster, your email,
where alerts should go. Free during early access. No credit card required.

<p align="center">
  <a href="https://kwatch.dev"><img src="./assets/kwatch-demo.gif" width="900" alt="kwatch demo: one-command install, Discord alerts set up, then a crashing app triggers a kwatch alert in Discord with its root cause"></a>
</p>

---

<table>
<tr>
<td width="33%" valign="top"><b>🔍 Root cause first</b><br>kwatch follows a failure upstream and names the one cause.</td>
<td width="33%" valign="top"><b>🔒 Your data stays in your cluster</b><br>kwatch analyzes events and logs where they live.</td>
<td width="33%" valign="top"><b>🔕 Quiet by default</b><br>One message, then silence until something new is true.</td>
</tr>
<tr>
<td valign="top"><b>🕵️ What changed</b><br>See what changed, when, and which tool did it.</td>
<td valign="top"><b>👉 The next step</b><br>Every alert says what to do next, with the command when there is one.</td>
<td valign="top"><b>📣 50+ channels</b><br>Slack, Teams, PagerDuty, email, webhooks and more.</td>
</tr>
</table>

## 🎯 One incident instead of fifty alerts

A release brings back a failure that was fixed yesterday. This is what kwatch
sends, copied from
[its test output](./internal/scenarios/testdata/messages/fix-undone-next-day.golden):

> 🟠 **service-b** is failing in **shop** (**prod-eu-1**) after the 10:15 UTC release of registry.example.com/service-b:2.3.<br>
> bob released it; the previous image was registry.example.com/service-b:2.4.<br>
> It fails with `panic: missing key DB_PASSWORD_V2`.<br>
> Seen once in the last 30 days, on 29 Sep, with the same error. Last recovered after a change by alice (1d ago); bob undid it at 10:15 UTC.<br>
> Fix: change the image of container app in deployment/service-b.<br>
> Rolling back to revision 3, the one before this release, undoes it (changes the cluster):
> ```
> kubectl rollout undo deployment/service-b -n shop --to-revision=3
> ```
> *Proof: both replicas fail, on 2 nodes.*

<details>
<summary><b>📨 Another one: six apps, one database down</b></summary>

> 🟠 **api** in **orders** (**prod-eu-1**) keeps crashing because external endpoint **db.example.com:5432** refuses connections.<br>
> It fails with `dial tcp db.example.com:5432: connect: connection refused`. Every error mentions it.<br>
> All six failing apps use it.<br>
> Affected: **notifier** and **worker** in **orders**; **exporter** in **service-c**; and two others.<br>
> To read the output of the last crash, run
> ```
> kubectl logs deploy/api -c app -n orders --previous
> ```
> *Proof: both replicas fail, on 2 nodes (api); both replicas fail, on 2 nodes (notifier); both replicas fail, on 2 nodes (worker).*

The emoji is the urgency: 🔴 page · 🟠 notify · 🟡 low · ✅ resolved.
</details>

## ✨ Why kwatch

- **Remembers the last fix.** When a failure comes back within 30 days, the
  alert says if it's the same error, what it recovered after last time and
  who undid that.
- **Confirms the fix.** After 30 healthy minutes, the same thread gets
  "✅ Fix confirmed: healthy for 30 minutes." Works in Slack (with a bot
  token), email, Jira, GitHub and other ticket tools.
- **Uses your metrics and logs as evidence.** Memory before an OOM kill, CPU
  throttling, logs of pods that are already gone, from
  [Prometheus-compatible backends and Loki](./docs/configuration.md#metrics-and-log-backends).
- **Leaves normal work alone.** Healthy rollouts, scaling and node drains
  don't wake anyone. Paging tools update one page and close it when the
  problem is fixed. [All channels](./docs/providers.md).
- **Dashboard with your own sign-in.** OpenID Connect (Google, Entra ID, Okta,
  Keycloak), GitHub, or [the proxy you already run](./docs/dashboard.md#single-sign-on).
- **Read-only MCP endpoint.** Ask Cursor or another MCP client about an incident and
  its evidence. [Connect a client](https://docs.kwatch.dev/mcp).

## ⚙️ How it works

1. **Watch.** kwatch runs as one small pod and keeps a live map of your
   cluster: what depends on what, and every change, with the person, tool or
   GitOps app that made it.
2. **Trace.** When something fails, it follows the links upstream and keeps
   only suspects that are broken or changed just before. If the evidence
   doesn't settle it, the message says so.
3. **Tell.** You get one message per cause, an update only when something new
   is true, and one more when it's resolved.

New to Kubernetes? Start with the [glossary](https://docs.kwatch.dev/glossary).

## 🔎 What it catches

| | |
| --- | --- |
| **Pods** | Crash loops, OOM kills, image pulls, Pending |
| **Nodes** | NotReady, pressure, draining |
| **Workloads** | Stuck rollouts, failed Jobs, missed CronJobs |
| **Storage** | Pending claims, attach failures, full volumes |
| **Network** | Services with no endpoints, Ingress, policies |
| **Certificates** | Expired, expiring and invalid TLS |
| **Control plane** | API server, etcd, DNS, webhooks |
| **Tools** | Argo CD, Flux, cert-manager, External Secrets, KEDA, Karpenter and more |

Built in, no rules to write. The [coverage guide](./docs/kubernetes-coverage.md)
has the full list.

<sub>The default role reads the custom resources of
[these tools](./docs/kubernetes-coverage.md#tools), read-only. To watch every
custom resource, set `rbac.mode: full`.</sub>

## 🚀 Install

**Installer (recommended).** It checks your cluster before it changes
anything, stores credentials in a Kubernetes Secret, installs kwatch and
checks that it is running. Run it again to upgrade, change settings or manage
your license.

```bash
bash <(curl -fsSL https://kwatch.dev/kwatch.sh)
```

**Helm.** Get a key at [app.kwatch.dev](https://app.kwatch.dev), then follow
the [chart guide](./deploy/chart/README.md). It also covers network policy,
state encryption and permissions.

**Requirements:** Kubernetes 1.23 or newer, on x86 or ARM (Raspberry Pi too).
On older clusters HPA, PodDisruptionBudget, CronJob and EndpointSlice checks
may be unavailable.

## 🔑 Your license

kwatch is one product with everything in it, and it needs a license to watch a
cluster. The installer sends a code to your email, you type it, and the
cluster is registered. One license runs one cluster.

It's [free during early access](https://kwatch.dev/pricing). We tell you in
your channel and by email before a cluster's free period ends, and you are
never charged unless you say yes.

Move or release clusters at [app.kwatch.dev](https://app.kwatch.dev) or in the
installer's **License** menu. For an install without questions, set
`KWATCH_LICENSE_KEY`. More in
[license settings](./docs/configuration.md#-license), or
[get help](https://app.kwatch.dev/help).

## 🔒 What leaves my cluster

**Root cause, without your data leaving the cluster.**
kwatch analyzes events and logs where they live.

| Goes to | When | Contains |
| --- | --- | --- |
| kwatch.dev | Once, to register | Your email and a hashed cluster ID |
| kwatch.dev | Once a day, to renew the license | License ID, hashed cluster ID, kwatch version, node count |
| Your channels | When there is news | The alert, with secrets and tokens redacted |
| The GitHub API | At startup, then daily | A check for a newer release (`upgrader.disableUpdateCheck: true` turns it off) |

kwatch.dev never gets cluster names, namespaces, pod names, logs or events.

kwatch needs `api.kwatch.dev` on port 443, directly or through a proxy. If it
can't reach it, it keeps watching for about 60 to 90 days while kwatch is
free, and warns your channel before it stops. Every connection is listed in
[restricted networks](./docs/air-gapped.md).

## ❓ FAQ

<details>
<summary><b>Does it replace Prometheus or Grafana?</b></summary>

No. Keep your metrics. When something breaks, kwatch says what caused it and
what to do, and it can use those metrics as evidence.
</details>

<details>
<summary><b>What access does it need?</b></summary>

Read access to what it watches, never `pods/exec` or `nodes/proxy`. It writes
only its own Lease, its state file and its own named Secrets, plus permission
self-checks that are not persisted.

By default kwatch can read Secrets, to catch missing references and expiring
certificates. It keeps only hashes, never values. Set `watch.secrets: false`,
or say no when the installer asks, and it keeps access only to its own. Every
permission is in the [permission matrix](./docs/feature-permissions.md).
</details>

<details>
<summary><b>What happens when kwatch restarts?</b></summary>

It picks up where it left off. Open incidents aren't announced again, and
after a gap of 5 minutes or more it reports what changed and what crashed
meanwhile. See [production operations](./docs/production-operations.md). To
know when kwatch itself stops, let it ping your own monitoring
([`heartbeatMonitor.url`](./docs/configuration.md#-heartbeat-monitor-dead-mans-switch)).
</details>

<details>
<summary><b>Can I tune what it sends?</b></summary>

Yes: namespace filters, silences, maintenance annotations, severity
overrides, runbook links and a message budget per channel. See the
[configuration guide](./docs/configuration.md).
</details>

## 📏 Tested like a product

Every change is replayed against a library of real failure scenarios, plus a
hidden set nobody tunes for, and the build fails if the results get worse. See
the [latest scorecard](./internal/scenarios/SCORECARD.md).

## 🤝 Contributing

Report a bug, suggest an idea or send a pull request. Start with
[CONTRIBUTING.md](./CONTRIBUTING.md) and the
[plain-English architecture guide](./docs/contributor-architecture.md), then
add a [detector](./docs/contributing-detector.md), a
[propagation rule](./docs/contributing-propagation-rule.md) or a
[scenario](./docs/contributing-scenario.md).

## 🛡️ Security

Report vulnerabilities privately, as described in
[SECURITY.md](./SECURITY.md).

## 💬 Community

[Open an issue](https://github.com/abahmed/kwatch/issues) ·
[Join Discord](https://discord.gg/kzJszdKmJ7) ·
[Code of conduct](./CODE_OF_CONDUCT.md)

## ⭐ Star us

If kwatch saves you a night, star the repo so others can find it.

## 📄 License

kwatch is source available under the [Elastic License 2.0](./LICENSE)
(ELv2) since the release after `v1.0.0-rc.10`. You may use it for free in
your own clusters, read and change the code, and share it. You may not offer
kwatch as a hosted service or remove its license-key checks. Releases up to
and including `v1.0.0-rc.10` stay under the MIT License. See
[licensing](./docs/licensing.md).
