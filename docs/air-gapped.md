# 🔌 Restricted networks and private registries

Use this page when kwatch runs in a cluster whose outbound traffic is limited
to a proxy or an allow list. It says every connection kwatch makes outside the
cluster and how to turn each one off, how to install from a private registry,
and what kwatch needs from the license server.

In short:

- **kwatch needs `https://api.kwatch.dev` on port 443**, directly or through
  `app.proxyURL`, for the first activation and then a daily renewal. A cluster that cannot reach it keeps
  being watched until its signed lease ends: about 60 to 90 days after the last
  contact while kwatch is free. A cluster with no way out at all cannot register.
- **Everything else is optional.** Turn off the update check, pick an alert
  provider you can reach inside your network, and nothing else leaves the
  cluster.

## Every outbound connection

Apart from the Kubernetes API server and the kubelets, these are all the
connections kwatch opens. The update check and the license check go through kwatch's outbound HTTP client, so `app.proxyURL` and
`app.caBundlePath` apply to them, and they always verify TLS.

| Connection | Destination | When | How to turn it off | Without network |
| --- | --- | --- | --- | --- |
| Update check | The GitHub API (latest kwatch release) | At startup, then every 24 hours | `upgrader.disableUpdateCheck: true`, or `SKIP_UPGRADE_CHECK=true` | One info log line ("failed to get latest release") per attempt. Nothing is sent to your providers |
| License check | `https://api.kwatch.dev` | Activation, then about once a day | It cannot be turned off; kwatch needs it to watch the cluster | See [The license server](#the-license-server) |
| Your alert providers | The URLs and hosts you configure under `alert.*` | On every alert | Configure only providers inside your network | Failed sends are retried and then dead-lettered, like any provider outage |
| Dead man's switch | `heartbeatMonitor.url` | On its schedule | Leave `heartbeatMonitor.url` empty | Point it at monitoring inside your network |
| Active probes | The targets you list in `activeProbeMonitor` | On their schedule | Leave `activeProbeMonitor` unset | Probes reach in-cluster targets as usual |
| Dashboard browser alerts | The browser's push service (Google, Mozilla, Apple or Microsoft) | Only after someone turns on **Browser alerts** in the dashboard | Leave browser alerts off | The push services are on the internet, so these notifications cannot arrive |

Nothing else leaves the cluster. Prerelease builds skip the update check. What
each request carries is in
[What leaves my cluster](../README.md#-what-leaves-my-cluster).

## Configuration


With the Helm chart, put the switch under `config:` in your values (or in
the `config.yaml` of the Secret that `configSecretName` names, which
replaces `config:`):

```yaml
config:
  upgrader:
    disableUpdateCheck: true
```

With your own `config.yaml`, set the same key, or set the environment
variable `SKIP_UPGRADE_CHECK=true`.

## Install from a private registry

The chart installs one image, `ghcr.io/abahmed/kwatch`, tagged with the
chart's `appVersion` (for example chart `1.3.0` runs image `v1.3.0`). The
`KwatchConfig` CRD is part of the chart, so nothing else is fetched at
install time. The `kwatch.sh` installer downloads release files from GitHub
while it runs and installs the image from `ghcr.io`, so use the Helm chart
for an air-gapped cluster.

On a machine with internet access, first
[verify the release](./release-integrity.md), then copy the image and the
chart. The image is published for `linux/amd64`, `linux/arm64`,
`linux/arm/v7` and `linux/arm/v6`; `--all` keeps every architecture:

```shell
VERSION=X.Y.Z
REGISTRY=registry.example.internal

skopeo copy --all \
  docker://ghcr.io/abahmed/kwatch:v$VERSION \
  docker://$REGISTRY/kwatch/kwatch:v$VERSION

helm repo add kwatch https://kwatch.dev/charts
helm pull kwatch/kwatch --version $VERSION
helm push kwatch-$VERSION.tgz oci://$REGISTRY/charts
```

The chart package is also at `https://kwatch.dev/charts/kwatch-X.Y.Z.tgz`.
If your network has no OCI registry for charts, carry the `.tgz` file
across and install from it directly.

Then point the chart at the mirror. If the registry needs credentials,
create a pull secret in the release namespace and name it in
`imagePullSecrets`:

```yaml
image:
  repository: registry.example.internal/kwatch/kwatch
  # Empty uses the chart's appVersion; set it when you mirror another tag.
  tag: ""
imagePullSecrets:
  - name: registry-pull
config:
  upgrader:
    disableUpdateCheck: true
```

```shell
helm install kwatch oci://registry.example.internal/charts/kwatch \
  --version X.Y.Z --namespace kwatch --create-namespace \
  -f values-offline.yaml
```

Without the chart, `deploy/deploy.yaml` holds the same image reference
(`ghcr.io/abahmed/kwatch:vX.Y.Z`); change it to your mirror before you
apply the file.

## Alert providers inside your network

Any provider whose address you can set can point at a server inside your
network. Private, loopback and in-cluster addresses are allowed; only cloud
instance-metadata addresses are refused (see
[How providers work](./providers.md#how-providers-work)). These providers
take a server address and have a self-hosted version:

| Provider | Setting |
| --- | --- |
| Email (an SMTP relay) | `alert.email.host`, `alert.email.port`; `tls: none` for a trusted relay |
| Mattermost | `alert.mattermost.webhook` |
| Rocket.Chat | `alert.rocketchat.webhook` |
| Matrix | `alert.matrix.homeServer` |
| Zulip | `alert.zulip.url` |
| ntfy | `alert.ntfy.url` (the default is the public `https://ntfy.sh`, so set it) |
| Gotify | `alert.gotify.url` |
| Signal (a signal-cli REST API) | `alert.signal.url` |
| Home Assistant | `alert.homeassistant.url` |
| GitLab, Gitea, GitHub Enterprise | `alert.gitlab.url`, `alert.gitea.url`, `alert.github.url` |
| GoAlert | `alert.goalert.url` |
| Alerta | `alert.alerta.url` |
| Sensu Go | `alert.sensugo.url` |
| Splunk HTTP Event Collector | `alert.splunk.url` |
| n8n | `alert.n8n.url` |
| Custom webhook | `alert.webhook.url` |

With the chart's
NetworkPolicy on (`networkPolicy.enabled`), open a provider port other than
443 with `networkPolicy.extraEgressPorts`, for example `[587]` for SMTP.

## The license server

The license server binds each license to one cluster, and the regular check is
how it knows the same key is not running on another cluster at the same time.

- **Verification is offline, activation is not.** kwatch checks the license
  key and the activation lease against signing keys compiled into the binary,
  with no network call. But the lease itself comes only from the license
  server: without a first successful activation kwatch does not watch.
- **A key without a reachable server waits.** The pod runs and is not ready;
  `/health` says `not ready: cannot reach api.kwatch.dev:443; retrying`.
  kwatch retries after 1, 5, 15 and 30 minutes, then every hour, and starts
  watching with the first answer.
- **A running kwatch keeps watching until its lease ends.** While kwatch is
  free a lease runs about 60 to 90 days and is checked about once a day; an
  expired lease has 4 days of grace. Restarts
  do not shorten this. Your alert channels are told before kwatch would stop.
- **It comes back on its own.** The first renewal that succeeds after the
  network returns starts it again.

If the cluster may reach the internet through a proxy, kwatch works when the
proxy allows HTTPS to `api.kwatch.dev`. Set `app.proxyURL` to the proxy and,
if it re-signs TLS, `app.caBundlePath` to its CA bundle: the license call
always verifies TLS and ignores `app.insecureSkipTLSVerify`.
`api.kwatch.dev` has no fixed IP addresses, so allow it by host name at the
proxy rather than by address in a NetworkPolicy. The chart's NetworkPolicy
already opens port 443 and the port in `app.proxyURL`. If that URL is a
`${file:}` reference, set its port in `networkPolicy.proxyPort`.

## Related pages

- [Configuration notes](./configuration.md): the `license`, `upgrader` and `app` settings.
- [Production operations](./production-operations.md#security-and-data-sent-out):
  security and data sent out.
- [Licensing](./licensing.md): license keys and how they are verified.
- [Helm chart](../deploy/chart/README.md): every chart value.
