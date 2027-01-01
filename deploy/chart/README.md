# 📦 kwatch Helm chart

The Helm chart installs kwatch and its Kubernetes resources in one release.
Use it when you manage cluster configuration with Helm or GitOps.

If you want the fewest decisions, use the [interactive manager](https://kwatch.dev/docs/kwatch-manager).

## ✅ Requirements

- Helm 3 or newer
- Kubernetes 1.23 or newer; on older clusters HPA, PodDisruptionBudget, CronJob and EndpointSlice checks may be unavailable (kwatch logs one
  warning at start on an older server)
- Permission to create resources in the target namespace

## 🚀 Install

Add the kwatch chart repository:

```bash
helm repo add kwatch https://kwatch.dev/charts
helm repo update
```

Create a local `config.yaml`. Credentials must be file references:

```yaml
crd:
  enabled: true
alert:
  slack:
    webhook: "${file:/config/slack-webhook}"
app:
  clusterName: "production"
```

`app.clusterName` names the cluster in alerts and the dashboard. Set it on
every cluster: without it kwatch only looks for a name its nodes carry
(see `app.clusterName` in docs/configuration.md) and says on its health
page when it has none.

Create an existing Secret from that file and a local credential file:

```bash
kubectl create namespace kwatch --dry-run=client -o yaml | kubectl apply -f -
kubectl label namespace kwatch \
  pod-security.kubernetes.io/enforce=restricted \
  pod-security.kubernetes.io/audit=restricted \
  pod-security.kubernetes.io/warn=restricted --overwrite
kubectl -n kwatch create secret generic kwatch-config \
  --from-file=config.yaml \
  --from-file=slack-webhook
```

Then set the Secret name in `values.yaml`:

```yaml
configSecretName: kwatch-config
```

When `configSecretName` is set, the Secret's `config.yaml` is the complete base
configuration; `.Values.config` is not merged into it. The chart cannot read
that file, so keep `config.healthCheck.port` in your values equal to the
Secret's port. The Pod restarts on a Secret change only when Helm can `lookup`
the Secret on a live cluster; offline renders (`helm template`, Argo CD) hash
the Secret name instead, so run `kubectl rollout restart` after editing it.

Install it:

```bash
helm install kwatch kwatch/kwatch \
  --namespace kwatch \
  --values values.yaml
```

The public chart repository contains stable releases. To test a release
candidate, use its tagged Kubernetes manifests instead.

> kwatch runs once per cluster. Its key Secrets `kwatch-digest-key` and
> `kwatch-state-key` have fixed names and are kept on uninstall, so a reinstall
> under the same release name picks up the same keys. The replica CA Secret
> `kwatch-replica-ca` has a fixed name too but goes with the release; kwatch
> makes a new CA when it is empty. Helm refuses a different
> release name in that namespace while the old Secrets exist; add
> `--take-ownership` to adopt them and keep the encrypted state readable.

## 🔎 Verify the install

```bash
kubectl get pods -n kwatch -L kwatch.dev/role
kubectl logs -n kwatch statefulset/kwatch
```

Each pod should show `READY 1/1` and `STATUS Running`; the `ROLE` column
names the leader and the standbys. A Pod that stays
`Pending` while `kubectl get pvc -n kwatch` shows its claim `Pending` is
waiting for storage: `kubectl describe pvc -n kwatch data-kwatch-0` names the
cause. `no topology key found for node` means the StorageClass's CSI driver
runs on only some nodes. `helm install` and `helm upgrade` detect this and
pin the Pod to those nodes (`persistence.pinToStorageDriverNodes`); an offline
render needs `persistence.storageDriverTopologyKey`, or use
`persistence.emptyDir` (see the production guide, "Volume requirements").

## ⬆️ Upgrade

```bash
helm repo update
helm upgrade kwatch kwatch/kwatch \
  --namespace kwatch \
  --values values.yaml
```

The chart ships the empty Secret `kwatch-license-instance` and a Role that
gives kwatch get and update on that one name (no `create` on Secrets). The
Secret name is fixed, not derived from the release name: a second release (or
a reinstall under another release name) in the same namespace finds a Secret
owned by the first release and the install fails. Delete the Secret, or use a
new namespace. Set `license.instanceSecret: true` when the key reaches kwatch
another way, for example inside the `configSecretName` Secret.
When the key lives in
`license.existingSecret`, the chart rolls the pod when that Secret's content
changes, but only where Helm `lookup` can read it (a live `helm install` or
`upgrade`); an offline render (`helm template`, Argo CD) hashes the Secret's
name, so restart the StatefulSet yourself after changing the key. The chart never
renders `data` for it and keeps it on uninstall (`helm.sh/resource-policy:
keep`). Because neither the previous nor the new manifest has `data`, Helm's
three-way merge leaves the instance key kwatch wrote alone on upgrade. If you
install without this chart's
templates, create that Secret empty (type Opaque) yourself, or the license
stays pending and kwatch does not watch the cluster. Besides the instance key, kwatch writes a
`deactivated-at` field to the same Secret when the license is deactivated
from the installer's License menu, so the running leader drops its lease
and stops watching. A cluster that cannot reach the
license server keeps watching until its signed lease ends (about 60 to 90 days
after the last contact while kwatch is free), plus 4 days of grace.

Helm upgrades the `KwatchConfig` CRD automatically. The chart keeps the CRD
when the release is removed so configuration resources are not deleted by
surprise.

The CRD is cluster-wide, so only one release can own it. Helm stamps it with
the first release that created it, and that release keeps managing it. When
you install a second release (another name or namespace), the chart looks the
CRD up and, if another release owns it, leaves it alone, so the install does
not fail with "exists and cannot be imported". Offline renders (`helm
template`, Argo CD) cannot look it up and always include it; set
`crd.install: false` on every release but one there, or when you apply
[`deploy/crd.yaml`](../crd.yaml) yourself. The CRD lives in `templates/`, not
in `crds/`, because Helm never upgrades `crds/`, and this CRD's schema changes
with kwatch. Upgrade notes: the schema now rejects a `resyncSeconds` that is
not 0 or at least 30, an `app.logFormatter` other than `text` or `json`, and
any `healthCheck` field, matching what kwatch itself accepts; an existing
`KwatchConfig` that breaks these rules is rejected on its next edit and, if
already stored with a `healthCheck` section, has it pruned.

The chart uses `/availabilityz` for the readiness probe: the leader is ready
once it holds the state lock, and a standby once it has caught up with the
leader's state, so a rollout or a drain moves on only when a copy is
current. Use `/readyz` when checking whether the state lock holder can
monitor the cluster.

## 🔁 Replicas

kwatch runs as one StatefulSet. The pod that holds the Lease leads: it
watches the cluster and writes the state on its own claim (`data-<fullname>-0`,
`data-<fullname>-1`, ...). Every other pod is a standby that copies that state
over the replica port (mutual TLS, CA in the Secret `kwatch-replica-ca`) and
takes over when the leader stops or its node fails. `replicas: 1` (the
default) is a leader alone; `replicas: 2` adds one standby:

```bash
helm upgrade kwatch kwatch/kwatch --namespace kwatch --reuse-values \
  --set replicas=2
kubectl get pods -n kwatch -L kwatch.dev/role
```

The chart ships a PodDisruptionBudget (`maxUnavailable: 1`; a pod that is
not ready never blocks a drain) and spreads the pods over zones and nodes
where it can. A leader that is stopped waits up to `replica.handoverSeconds`
for a standby to have its state, which is why the grace period is
`terminationGracePeriodSeconds` plus that time. kwatch labels its pods
`kwatch.dev/role=leader` or `standby` (`replica.roleLabel`), and while it
leads it replaces the claim of a standby stuck on a lost volume
(`replica.replaceStuckDisks`) and, if you turn it on, force-deletes a
standby stuck on a failed node (`replica.forceDeleteStuck`). The Roles name
ordinals 0 to 9, so at most 10 replicas.

The claim templates cannot change once the StatefulSet exists. An upgrade
that changes `persistence.size`, `persistence.storageClass`,
`persistence.emptyDir` or `persistence.existingClaim` fails with the steps to
follow instead (expand the claims, delete the StatefulSet with
`--cascade=orphan`, upgrade again). `persistence.existingClaim` is one volume
and works with `replicas: 1` only. On Kubernetes 1.23 to 1.26 the chart leaves
out the claim retention policy and the PodDisruptionBudget's
`unhealthyPodEvictionPolicy`, which those versions do not know.

### From 2.0

`helm upgrade` from 2.0 moves the install in place. The v2.0 values keep
working: `standby.replicas: N` means `N + 1` pods and `standby.port` and
`standby.handoverSeconds` stand in for `replica.port` and
`replica.handoverSeconds`; the install notes print a deprecation line. While
the chart finds the v2.0 Deployment on its claim `<fullname>-data` and no
ready StatefulSet pod (`migration.legacyDeployment: auto`), it keeps that
Deployment, on the new image and in replica mode, so the StatefulSet's pods
copy its state first. Run `helm upgrade` again once a StatefulSet pod is
ready: the Deployment goes and the lead moves to the StatefulSet. The claim
`<fullname>-data` stays (`helm.sh/resource-policy: keep`); delete it once you
no longer need it. `helm template`, Argo CD and Flux cannot look the
Deployment up: set `migration.legacyDeployment: true` for one sync, then
`false`. Automation that targets `deployment/kwatch` needs to target
`statefulset/kwatch` instead.

## 🧹 Uninstall

```bash
helm uninstall kwatch --namespace kwatch
```

The StatefulSet's claims go with it (`replica.pvcRetention: Delete`), and with
them the state: incidents, changes and baselines. Set `replica.pvcRetention:
Retain` first to keep them. A claim `<fullname>-data` left from a 2.0 install
stays until you delete it.

The Secret `kwatch-license-instance` (the license instance identity) is
annotated `helm.sh/resource-policy: keep`, so uninstall leaves it in place and
a reinstall keeps the same identity. kwatch also keeps a copy of its signed
lease and clock guard there (field `lease-cache`), so the offline grace
survives a lost data volume, including `persistence.emptyDir`. Delete the
Secret yourself to start fresh:

```bash
kubectl delete secret kwatch-license-instance --namespace kwatch
```

Delete the namespace only if it contains no other resources you want to keep:

```bash
kubectl delete namespace kwatch
```

## ⚙️ Values

Object names: the ServiceAccount, ConfigMap and Roles use the release name,
while the StatefulSet, its claims (`data-<fullname>-N`), the
PodDisruptionBudget, the Services (the headless `<fullname>-replicas` among
them) and the NetworkPolicy use the chart's full name (release name plus
`kwatch`, or `fullnameOverride`). They differ unless the release is named
`kwatch`. This is kept as is so `helm upgrade` of existing releases does not
recreate them.

The pod rolls when the config, license or dashboard Secret changes
(`checksum/dashboard-secret`), where Helm `lookup` can read the Secret.
`lookup` returns nothing in an offline render (`helm template`, Argo CD), so
there the chart hashes only the Secret's name and a change to the config or
license Secret does not roll the pod. After changing such a Secret, restart
the StatefulSet (`kubectl rollout restart`), put a value of your own in a
`podAnnotations` checksum key that you change with the Secret, or run a
reloader that watches the Secret. The
container has a `startupProbe` on `/healthz` (30 tries, 10 s apart) so a slow
cold start is not killed by the liveness probe. Pass numbers as given:
`--set image.tag=123` and `--set persistence.size=5` are accepted. Pass the
Karpenter annotation with `--set-string`.

| Value | Purpose | Default |
| --- | --- | --- |
| `config` | Non-sensitive kwatch configuration | `{crd: {enabled: true}}` |
| `configSecretName` | Existing Secret containing `config.yaml` | `""` |
| `config.resyncSeconds` | Informer resync, a safety net for lost watch events: `0` (off) or at least `30`; the schema rejects other values | `300` |
| `config.rootcause.logLines` | Name a likely cause from the last error line when no other signal names one. `false` turns it off | `true` |
| `config.certExpiryDays` | Days before expiry at which a TLS Secret certificate that nothing renews is reported as a low finding; zero turns it off. | `14` |
| `config.oldProblemDays` | Days after which a problem that was already there when kwatch first saw it is old: a low one opens no issue and is only counted, one that needs attention is lowered to Low. `0` turns it off; the schema rejects a negative value | `30` |
| `config.app.logFormatter` | `text` or `json`: `json` writes one JSON object per line (`ts`, `level`, `msg`, `caller`, fields); INFO and WARNING go to stdout and ERROR to stderr in both formats. `KWATCH_LOG_FORMAT` overrides it | `text` |
| `config.app.environment` | `production` or `non-production`: `non-production` caps every incident at Needs attention, so nothing in the cluster pages (a staging or development cluster). The schema rejects other values | `production` |
| `config.app.caBundlePath` / `config.app.insecureSkipTLSVerify` | Extra PEM CA bundle for outbound HTTP (added to the system roots) and a switch that skips TLS verification (testing only). Not settable from a `KwatchConfig` | `""` / `false` |
| `license.existingSecret` | Existing Secret with the key `license-key`, read as `KWATCH_LICENSE_KEY` (without it the pod runs but is not ready and watches nothing) | `""` |
| `license.key` | The license key itself (discouraged: it lands in release history). When set and `existingSecret` is empty, the chart creates the Secret `<release>-license` | `""` |
| `license.instanceSecret` | Render the license instance Secret and its Role even though no key is set through the chart (the key reaches kwatch another way). Otherwise they are rendered only with `license.key` or `license.existingSecret` | `false` |
| `config.healthCheck.statusEndpoint` | Serve the read-only `/status` view (open incident object names, no authentication) on the health port. Off by default; with the NetworkPolicy on it is limited like the rest of the port. Reach it with `kubectl port-forward` | `false` |
| `metrics.tokenSecret.name`, `.key` | Secret holding a bearer token. When set, `/metrics` needs `Authorization: Bearer <token>`; `/healthz` and `/readyz` stay open. Unset leaves `/metrics` open | `{}` |
| `config.state.retention.incidents` / `.changes` / `.recording` | How long resolved incidents, changes and the flight recording are kept (durations such as `168h`; ranges in the config reference). An incident's log excerpts and termination messages are part of its record and follow `.incidents`; `.evidence` is still accepted but changes nothing. Restart to change | `168h` / `168h` / `48h` |
| `config.state.encryption.enabled` | Encrypt the state file at rest with AES-256-GCM. The key is stored in the Secret `kwatch-state-key` in the release namespace. Enabling encrypts the existing file during the next compaction pass; disabling writes it back plain (the key must still be in the Secret). A missing or wrong key stops kwatch with a clear error. Restart to change | `false` |
| `config.state.maxSizeMiB` | Size the state file is kept under, 256 to 16384. The timeline, change and flight recording caps follow it in proportion (`1024` keeps twice their default bytes). Keep it at or under a quarter of `persistence.size`: `1024` needs `4Gi`. Restart to change | `512` |
| `config.healthCheck.port` | Health port: container, probe and NetworkPolicy port. The health check cannot be disabled | `8060` |
| `networkPolicy.enabled` | Render a NetworkPolicy that admits the health port (own namespace, `kubeletCIDRs` and `healthIngressFrom` only) and allows DNS, external HTTPS (443), `networkPolicy.apiServerPorts` and kubelet (`networkPolicy.kubeletPort`, default 10250) egress. On by default; `false` opts out. Kubelet probes need no rule, since Kubernetes does not let a policy block a pod's own node | `true` |
| `networkPolicy.allowDefaults` | The dashboard ingress rules render whenever `networkPolicy.enabled` and `dashboard.enabled` are set, whatever this value is. With `false` you must give `ingress`/`egress`, `extraEgressPorts` or `allowProbeEgressAll`, or the render fails (an empty policy would deny all traffic and kwatch could not start). Admit the health port and open DNS, `apiServerPorts`, kubelet and DNS metrics egress. `false` only when your own rules cover the API server, kubelets and probes. TCP 443 is always opened to any address for `api.kwatch.dev`, `api.github.com` and HTTPS providers, even if `apiServerPorts` omits 443 | `true` |
| `networkPolicy.apiServerPorts` | TCP ports open to any address for the API server and HTTPS providers; at least one is required (an empty list would open all egress) | `[443, 6443]` |
| `networkPolicy.kubeletPort` | Kubelet HTTPS port opened for node stats | `10250` |
| `networkPolicy.kubeProxyHealthPort` | kube-proxy health page port opened on every node; `0` omits it | `10256` |
| `networkPolicy.dnsMetricsPort` | Cluster DNS metrics port opened to the DNS pods in `kube-system` (DNS request and SERVFAIL rates); `0` omits it | `9153` |
| `networkPolicy.allowClusterEgress` | With `allowDefaults`, allow egress to pods in any namespace on any port, so in-cluster alert receivers, probe targets and Services work without extra rules. External egress stays limited to 443 and what you open. `false` to list in-cluster peers yourself in `extraEgress` | `true` |
| `networkPolicy.allowProbeEgressAll` | Allow all egress from the pod. Needed for active probes, `autoServices`, `autoDependencies`, a proxy or providers on unusual ports unless you open them one by one; `helm install` warns when these are configured with the policy on | `false` |
| `networkPolicy.ingress` / `networkPolicy.extraEgress` / `networkPolicy.egress` | Extra full NetworkPolicy rules appended to the defaults, for example to limit a port to one address (`egress` is the older name of `extraEgress`; both render) | `[]` |
| `networkPolicy.extraEgressPorts` | Extra TCP egress ports open to any address, for providers not on 443: SMTP (`25`, `465` or `587`) for email, or a webhook's custom port | `[]` |
| `networkPolicy.proxyPort` | TCP egress port of the proxy kwatch uses, open to any address. `0` reads it from `config.app.proxyURL`; set it when that is a `${...}` reference or lives in your own config Secret | `0` |
| `networkPolicy.kubeletCIDRs` | Node address ranges the kubelet egress rule is limited to; empty allows any address. Also admitted to the health port, for kubelet probes on a network plugin that enforces policy on node traffic | `[]` |
| `networkPolicy.healthIngressFrom` | Extra peers (`namespaceSelector`, `podSelector` or `ipBlock`) that may reach the health port (`/health`, `/metrics`, `/status`), such as your Prometheus namespace. Without it only pods in the release namespace (and `kubeletCIDRs`) can | `[]` |
| `dashboard.enabled` | Serve the read-only dashboard (web UI and `/api/*`) on its own port and ClusterIP Service `<fullname>-dashboard` | `false` |
| `dashboard.service.leaderOnly` / `alertmanager.service.leaderOnly` | Send the dashboard or Alertmanager receiver Service to the leader only (`kwatch.dev/role: leader`), not to every pod. Needs `replica.roleLabel` | `false` |
| `dashboard.port` | Dashboard port; must not equal the health port `config.healthCheck.port` (the render fails when they are equal) | `8061` |
| `dashboard.trustedProxies` | CIDRs or addresses of the proxies that terminate TLS in front of kwatch (Ingress controller, Gateway, load balancer), for example `["10.0.0.0/8"]`. `X-Forwarded-For` and `X-Forwarded-Proto` count only from these peers, and the client is the first hop from the right that is not itself listed. Any entry (or `dashboard.tls.secretName`) makes the dashboard https only: sign-in over plain http is refused and the cookie is `Secure`. Empty means local (port-forward over http); behind a proxy, sign-in failures are then limited per connecting address, so set it | `[]` |
| `dashboard.tls.secretName` | `kubernetes.io/tls` Secret kwatch serves https from itself, for a LoadBalancer or NodePort with nothing in front. Renewals are picked up without a restart | `""` |
| `dashboard.sessionLifetime` | How long a sign-in lasts, as a duration between `15m` and `168h` (7 days); the chart refuses a value outside that range. Empty keeps `12h` | `""` |
| `dashboard.signInHelp` | Plain text the sign-in page shows above the link "How to get the password", such as where your team keeps it. Shown as text, never as HTML; at most 500 characters | `""` |
| `observability` | Metrics and logs backends for incidents, rendered into kwatch's `observability` settings. `{}` keeps auto-discovery of Prometheus, Thanos, VictoriaMetrics and Loki Services that answer without credentials. Keys: `disabled`, `metrics` and `logs` (each `url`, `pathPrefix`, `tenant`; `logs.labels` with `namespace`, `pod`, `container`) | `{}` |
| `observability.metrics.existingSecret`, `observability.logs.existingSecret`, `.secretKey` | Secret and key holding a bearer token. The chart mounts it as a file and sets `tokenFile`; with `configSecretName` set `tokenFile` yourself: `/var/run/secrets/kwatch-observability/metrics-token` or `logs-token` | `""`, `token` |
| `dashboard.auth` | Single sign-on (off by default), rendered into kwatch's `dashboard.auth` settings: `oidc` (OpenID Connect), `proxy` (a trusted authenticating proxy, needs `dashboard.trustedProxies`), `allow` (`emails`, `domains`, `groups`; required with either) and `password.enabled`, `sessionLifetime` (a shorter life for single sign-on sessions, between `15m` and `168h` and no longer than `dashboard.sessionLifetime`; the chart refuses a value outside that range), `oidc.hostedDomain` and `proxy.secretHeader`/`proxy.secret` (a shared secret the proxy sends; give it as a `${file:...}` reference to a Secret you mount with `extraVolumes`). Header mode needs single-address `trustedProxies`. See [dashboard](../../docs/dashboard.md#single-sign-on) | `{}` |
| `dashboard.auth.oidc.existingSecret`, `.secretKey` | Secret and key holding the OIDC client secret. The chart mounts it as a file and sets `clientSecret` to the `${file:...}` reference; with `configSecretName` set the reference yourself: `${file:/var/run/secrets/kwatch-dashboard/oidc-client-secret}` | `""`, `client-secret` |
| `dashboard.auth.github.existingSecret`, `.secretKey` | Secret and key holding the client secret of the GitHub App. The chart mounts it as a file and sets `clientSecret` to the `${file:...}` reference; with `configSecretName` set the reference yourself: `${file:/var/run/secrets/kwatch-dashboard-github/client-secret}` | `""`, `client-secret` |
| `dashboard.auth.proxy.existingSecret`, `.secretKey` | Secret and key holding the shared secret of header mode (`secretHeader`). The chart mounts it as a file and sets `secret` to the `${file:...}` reference; with `configSecretName` set the reference yourself: `${file:/var/run/secrets/kwatch-dashboard-proxy/proxy-secret}`, or set `KWATCH_DASHBOARD_PROXY_SECRET` | `""`, `proxy-secret` |
| `dashboard.existingSecret` | Existing Secret with the keys `password` (sign-in) and `token` (API bearer token). Without it the chart ships `<release>-dashboard` empty and kwatch writes a generated password (`XXXX-XXXX-XXXX-XXXX`) and token into it once, so every renderer (`helm template`, Argo CD, Flux) sees the same manifest and the values never change. kwatch gets and updates only that Secret. Edits take effect after a restart; changing the password signs everyone out | `""` |
| `config.investigation.logs` | Evidence reads container logs (redacted, bounded). `false` reads none and the dashboard shows the log section as turned off | `true` |
| `config.investigation.sampleLogs` | Samples a bounded slice of the logs of Running and Ready pods for a burst of errors (redacted). `false` reads none | `true` |
| `config.redact.entropy` | Redacts tokens that look random, such as keys in formats no pattern knows. Set `false` to turn it off | `true` |
| `config.redact.allow` | Patterns (whole-token match) whose tokens the entropy rule keeps | `[]` |
| `config.redact.extraPatterns` | Your own redaction patterns (`name`, `pattern`; at most 20): every match is redacted and group 1 stays visible. A bad pattern stops startup | `[]` |
| `dashboard.networkPolicyFrom` | With `networkPolicy.enabled`: extra peers (your ingress controller, `ipBlock`s for load balancer clients) allowed to reach the dashboard port. The release namespace and `healthIngressFrom` always may | `[]` |

Sign-ins last 12 hours. A password change or a kwatch restart (upgrade,
rollout, rescheduling) signs everyone out. Behind an Ingress, set
`dashboard.trustedProxies`: without it every client shares the Ingress's
address, and ten wrong passwords in a minute from anyone lock everyone
out of sign-in for that minute.

The `<release>-dashboard` Secret carries
`helm.sh/resource-policy: keep`: uninstalling or turning the dashboard off
leaves it, so a reinstall keeps the saved password. Delete it to forget the
password. It is shipped empty and kwatch fills it, so the manifest is the
same on every render (including `helm template` and GitOps controllers) and
the password never changes by itself. To use your own values create the Secret yourself (keys `password` and
`token`, for example with a sealed or external secret) and set
`dashboard.existingSecret`.

The chart does not expose the dashboard outside the cluster. To expose it,
run the kwatch.sh Dashboard menu or create your own Ingress or route
pointing at Service `<release>-dashboard` (port name `dashboard`).

| `image.repository` / `image.tag` / `image.pullPolicy` | Container image; an empty tag uses the chart's `appVersion` | `ghcr.io/abahmed/kwatch` / `""` / `IfNotPresent` |
| `crd.install` | Install the shared `KwatchConfig` CRD with this release; skipped automatically when another release owns it. `config.crd.enabled` is separate: it turns the live overlay on | `true` |
| `rbac.mode` | `least-privilege` grants an explicit read-only `list`/`watch` set, plus the custom resources of known tools with `rbac.tools: true` (the default); kinds outside it show as `permission_denied` in `/health` coverage (kwatch logs one INFO line about them, health is not degraded, and the install notes say so); `full` grants `list`/`watch` on every resource, except that `full` with `watch.secrets: false` renders the least-privilege list. Both grant `get` only on namespaces, nodes, `nodes/stats`, `nodes/metrics` and `pods/log`. Set `full` to watch every custom resource | `least-privilege` |
| `replicas` | kwatch pods: one leader, the rest standbys, at most 10. `null` leaves the count to `kubectl scale` | `1` |
| `replica.port` | Port the standbys copy the state over | `8063` |
| `replica.handoverSeconds` | How long a leader that is stopped waits for a standby to have its state; added to `terminationGracePeriodSeconds` | `90` |
| `replica.minReadySeconds` | How long a pod stays ready before it counts as available | `10` |
| `replica.topologySpread` | Spread the pods over zones and nodes where the cluster has room (never a reason to stay `Pending`) | `true` |
| `replica.roleLabel` | kwatch labels its pods `kwatch.dev/role=leader` or `standby`; needs patch on its own pods | `true` |
| `replica.replaceStuckDisks.enabled` / `.after` | While it leads, kwatch deletes the claim and pod of a standby stuck that long on a volume it cannot attach, so the standby starts again on a new claim. A disk local to a cordoned node is kept. Needs delete on its own pods and claims | `true` / `10m` |
| `replica.forceDeleteStuck.enabled` / `.after` | While it leads, kwatch force-deletes a standby pod stuck terminating that long on a node that is not ready | `false` / `5m` |
| `replica.pvcRetention` | `Delete` or `Retain`: what happens to the claims when the StatefulSet is deleted (Kubernetes 1.27 or newer) | `Delete` |
| `replica.pvcRetentionScaled` | `Retain` or `Delete`: what happens to a pod's claim when the pod is scaled away. With `Delete`, scaling to 0 deletes the whole state | `Retain` |
| `migration.legacyDeployment` | The v2.0 Deployment during a move from 2.0: `auto` keeps it while a lookup finds it on its claim and no StatefulSet pod is ready, `true` always renders it (for `helm template` and GitOps), `false` never | `auto` |
| `standby.*` | Deprecated v2.0 values, still read: `replicas` (pods beyond the first), `port`, `handoverSeconds` | `{}` |
| `persistence.size` | Size of each pod's state volume (PVC). The state file is capped at 512 MiB of logical data (`config.state.maxSizeMiB`), is rewritten at startup when it grows more than a quarter past that, and no backups are kept; the file and the temporary rewrite copy share the volume, so keep the volume at least four times `maxSizeMiB` | `2Gi` |
| `persistence.existingClaim` | Reuse an existing PVC for the state file; `replicas: 1` only | `""` |
| `persistence.emptyDir` | Keep state in an `emptyDir` instead of a PVC. All state is lost when the Pod is rescheduled, so use it only for evaluation; installing with it prints a warning | `false` |
| `persistence.pinToStorageDriverNodes` | When the StorageClass's CSI driver is registered on only some nodes, require the driver's topology label so the state claim can bind where the Pod lands. Looked up at install/upgrade; `helm template` and Argo CD renders cannot look it up | `true` |
| `persistence.storageDriverTopologyKey` | The driver's topology label to require explicitly (for offline renders), for example `topology.ebs.csi.aws.com/zone` | `""` |
| `persistence.flightRecorderText` | Keep scrubbed log error lines, event and condition messages in the flight recording `kwatch replay-export` exports (names, hosts, emails, images and credentials inside them hidden); `false` drops all free text. Sets `KWATCH_FLIGHT_TEXT` | `true` |
| `persistence.emptyDirSizeLimit` | `sizeLimit` of the `emptyDir`; also passed to kwatch as `KWATCH_VOLUME_LIMIT` so the startup rewrite checks the real limit | `2Gi` |
| `watch.secrets` | Watch Secrets; `false` removes all Secret RBAC (in both `rbac.mode` values) and Secret-based checks report that they cannot verify. Secrets are watched by default, which lets the kwatch ServiceAccount list and watch Secrets cluster-wide; set `watch.secrets: false` to remove all Secret RBAC and the Secret watch. | `true` |
| `watch.configmaps` | Watch ConfigMaps; `false` removes all ConfigMap RBAC (in both `rbac.mode` values) and ConfigMap-based checks report that they cannot verify | `true` |
| `resources` | CPU and memory requests/limits; the chart sets `KWATCH_MEMORY_LIMIT` from the memory limit and kwatch sets the Go soft limit to 90% of it. Live heap is about 24 KB per pod just after start, and hours of churn add about a quarter: the default 768Mi suits about 10,000 pods just after start and about 8,000 after hours of churn, and 20,000 need `1280Mi` (see docs/production-operations.md, Memory) | `100m` CPU and `128Mi` memory request (raise it to `256Mi` or more with the limit on bigger clusters), `1` CPU and `768Mi` memory limit |
| `profile` | Sizing preset that replaces `resources`: `small` (`256Mi` limit, `128Mi` request; under 100 watched kinds and 1,000 pods), `standard` (`768Mi` limit, `512Mi` request; about 10,000 pods just after start, 8,000 after hours of churn) or `large` (`1280Mi` limit, `768Mi` request; about 20,000 pods just after start, 15,000 after hours of churn). The Go soft limit follows the preset's limit | `""` |
| `securityContext.runAsUser` / `securityContext.runAsGroup` | Numeric user and group of the container; they match the image's `kwatch` user | `1000` / `1000` |
| `podSecurityContext.fsGroup` | Group that owns the state volume | `1000` |
| `persistence.storageClass` | StorageClass of the state claim; empty uses the cluster default | `""` |
| `securityContext.runAsNonRoot` | Run without root privileges | `true` |
| `securityContext.readOnlyRootFilesystem` | Use a read-only root filesystem | `true` |
| `securityContext.allowPrivilegeEscalation` | Prevent privilege escalation | `false` |
| `securityContext.capabilities.drop` | Linux capabilities removed from the container | `[ALL]` |
| `securityContext.seccompProfile.type` | Seccomp profile | `RuntimeDefault` |
| `podAnnotations` | Pod annotations; the default asks the cluster autoscaler not to scale down kwatch's node (see below) and goes away with two or more replicas, and your keys are merged with it | `cluster-autoscaler.kubernetes.io/safe-to-evict: "false"` |
| `priorityClassName` | PriorityClass of the kwatch pod, so the pod that reports failures is not the first one preempted | `""` |
| `priorityClass.create` | Create a PriorityClass for kwatch (plain Kubernetes, works on every cluster). The kwatch pod uses it unless `priorityClassName` is set, which always wins | `false` |
| `priorityClass.name` | Name of the created class; empty uses the full name plus the namespace, because a PriorityClass is cluster-wide | `""` |
| `priorityClass.value` | Priority value, at most 1000000000; pick one above your workloads | `1000000` |
| `priorityClass.preemptionPolicy` | `PreemptLowerPriority` or `Never` | `PreemptLowerPriority` |
| `priorityClass.globalDefault` | Make the class the cluster default; leave `false` | `false` |
| `imagePullSecrets` | Pull secrets for the kwatch image (a private registry mirror); a list of `{name: <secret>}` | `[]` |
| `extraVolumes` / `extraVolumeMounts` | Extra volumes and mounts of the kwatch container, for example a Secret holding the CA bundle `config.app.caBundlePath` names. The names `config-volume` and `data` and the paths `/config` and `/var/lib/kwatch` are taken | `[]` |
| `podLabels` | Additional Pod labels | `{}` |
| `nodeSelector` | Choose nodes by label | `{}` |
| `tolerations` | Allow configured taints | `[]` |
| `affinity` | Control Pod placement; also the way to keep kwatch on nodes where the StorageClass's CSI driver is registered when the state claim stays `Pending` | `{}` |
| `config.upgrader.disableUpdateCheck` | Disable the update check (GitHub API at startup, then daily); with `configSecretName`, set `upgrader.disableUpdateCheck` in the Secret's `config.yaml` | `false` |
| `config.kubelet.insecureSkipVerify` | Skip kubelet serving-certificate verification for node stats; only for kubelets with self-signed certificates | `false` |
| `defaultTolerations` | Not-ready/unreachable `NoExecute` tolerations (30s) merged after `tolerations`, so kwatch leaves a failed node quickly | 30s not-ready and unreachable |
| `terminationGracePeriodSeconds` | Time for workers and savers to stop, must be at least 60; the pod gets it plus `replica.handoverSeconds` | `60` |
| `sacAnnotations` | Annotations for the kwatch ServiceAccount (for example a cloud IAM role: `eks.amazonaws.com/role-arn` gives AWS SES and SNS their credentials through IAM roles for service accounts; see the AWS credentials section of docs/providers.md) | `{}` |
| `nameOverride` | Override the chart name used in resource names and labels | `""` |
| `fullnameOverride` | Override the full resource name prefix | `""` |

With one replica, kwatch writes one state file under one lock, so an eviction
means a restart and a gap in monitoring, but the restart resumes from the
volume. With two or more, an eviction moves one pod and the lead hands over
to a standby. With one replica the default
`podAnnotations` carry only `cluster-autoscaler.kubernetes.io/safe-to-evict:
"false"`, a plain annotation that asks the cluster autoscaler not to scale
down kwatch's node; the chart drops it from two replicas on. Remove it (`--set
'podAnnotations.cluster-autoscaler\.kubernetes\.io/safe-to-evict=null'`) where
scale-down matters more. The chart does **not** set
`karpenter.sh/do-not-disrupt`: it pins the node and Karpenter reports it as
`DisruptionBlocked` for as long as the pod runs. Ask for it yourself with
`--set-string 'podAnnotations.karpenter\.sh/do-not-disrupt=true'`. The
chart's PodDisruptionBudget has `maxUnavailable: 1`: on a single pod it allows
the one eviction a drain needs, and with standbys a drain moves one pod at a
time.

Delivery is at least once: queued notifications are kept in a persisted outbox
(at most 2048 jobs, none older than 24 hours), so a restart does not lose them,
and a send interrupted mid-request may repeat.

kwatch is free during early access, no credit card required. Registering
with an email address through the installer registers the cluster. kwatch
renews the license about once a day with a hashed cluster ID, the license ID,
the version and the node count, and sends nothing else to kwatch.dev. To know
when kwatch stops, set the dead man's switch `heartbeatMonitor.url` to your
own monitoring.

The full configuration reference is in [`docs/configuration.md`](../../docs/configuration.md).
