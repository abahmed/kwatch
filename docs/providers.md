# 📣 Alert providers

This is the complete provider reference for kwatch. If you are choosing a
channel for the first time, start with the [quick-start guide](../README.md)
or the [channel picker on kwatch.dev](https://kwatch.dev/docs/channels).

In simple terms: configure a provider under `alert:`, give kwatch its webhook
or credential, and it will send problems to that destination.

Provider credentials must never appear directly in `config.yaml`. Put every
webhook, token, key, password, and other credential in a mounted Kubernetes
Secret, then use an exact `${file:/absolute/path}` reference. kwatch rejects
plain credentials and `${ENV_VAR}` substitutions for sensitive fields.

## How providers work

- **One config block per provider.** Every provider is configured under `alert.<name>`,
  e.g. `alert.slack`, `alert.discord`, `alert.email`. You can enable as many as you like —
  Pro sends every alert to all of them; Community sends to one provider
  (pick it with `app.communityProvider`).
- **Two flavors.** Most providers need a **webhook URL** (a URL you copy from the provider's
  settings — the provider does the authentication). A few need a **token or key** (an API
  credential you create for kwatch). The tables below say which, and always tell you exactly
  what to fill in.
- **Pick the one your team already lives in.** Team chat for day-to-day noise (Slack,
  Discord, Teams), paging for serious stuff (PagerDuty, Opsgenie, SIGNL4, Squadcast), email
  or SMS if you want a paper trail, and the **Custom Webhook** if you have anything else in
  mind.
- **Every provider says the same thing.** Every provider receives the same
  incident message and renders it itself (see
  [What each provider receives](#what-each-provider-receives)). No provider is
  a second-class citizen.
- **Reliability is built in.** Every provider shares the same routing, retry, and fallback
  controls (shown at the top under Slack — they apply to all providers).
- **One HTTP path.** Every provider that talks HTTP sends through the same helper
  (`delivery/transport`), so a `429` is always honored with its `Retry-After`, a `4xx` is never
  retried (the payload will not get better), and a `5xx` or network error always is. A
  provider cannot have its own idea of what a status code means — the linter rejects raw
  `net/http` calls under `internal/alert/`.
- **No cloud metadata.** A send to a cloud instance-metadata address is
  refused and never retried: 169.254.169.254 and the rest of
  169.254.0.0/16 and fe80::/10, fd00:ec2::254, 100.100.100.200,
  `metadata.google.internal` and `metadata.goog`. kwatch checks the URL and
  the address it connects to, so a name pointing there is refused
  too, and the send trail says "blocked: cloud metadata address". Private,
  loopback and in-cluster addresses (an in-cluster Mattermost, ntfy or
  Gotify) work as before. Behind `app.proxyURL` the proxy resolves the
  name, so only the URL is checked; the proxy's own address is never
  checked, so a link-local proxy works.

## What each provider receives

kwatch writes one message per incident update. It has two texts:

- **Note** is the full narrative in a few plain sentences: what is wrong
  and, on Pro, the proof, the consequence and one suggested command.
- **Short** is for places with little room: the first sentence, and when that
  sentence does not say why, one more from the Note with the cause, or the
  program's or Kubernetes' own words. It is one line, under about 200
  characters, and the first sentence always comes first, so a provider that
  cuts it shorter keeps what happened. A resolve's Short is the first sentence.

Both start with exactly one status marker and carry no other emoji:
🔴 page, 🟠 notify, 🟡 low, ✅ resolved. Every message of one incident shares a
stable key, so a provider can update and close the same alert, thread or
issue. Paging providers and webhooks use `kwatch-<cluster>-<key>` as that
id (spaces in the cluster name become `-`; without `app.clusterName` it is
`kwatch-<key>`), so two clusters that share one service never merge or resolve
each other's alerts. Set `app.clusterName` on every cluster: it is the only
identity a reader can tell apart. Without it kwatch warns at start and builds
the `<key>` of each new incident from the cluster's own identity (the
`kube-system` namespace UID, hashed), so two unnamed clusters still get
different keys. An alert keeps the key it was opened with, so alerts that are
open during an upgrade or restart are still updated and resolved. Setting
`app.clusterName` later changes the id of the alerts open at that moment;
close those by hand. Plain operator messages (startup, upgrade, test) share
`kwatch-<cluster>-notice`.

Plain operator messages are not incidents. Providers that open an alert
someone must close — PagerDuty, Opsgenie, GoAlert, ilert, incident.io, Rootly,
Squadcast, Zenduty and SIGNL4 — skip them, so a startup banner never pages
anyone. Sensu Go records them as a passing (OK) check.

| Group | Providers | What they send |
|:--|:--|:--|
| 💬 Chat | Slack, Discord, Microsoft Teams, Teams Workflow, Mattermost, Rocket.Chat, Google Chat, Webex, Matrix, Telegram, Zulip, Feishu, DingTalk, WeCom, Flock, Threema, Signal | The Note as the message text, escaped for the chat's markup, with recent application output as a code or quoted block when there is any. Broadcast mentions such as `@channel` are neutralized, and only where they stand alone: an `@` inside an email address or a URL is left as it is. Mattermost and Rocket.Chat neutralize every `@name`, because both notify the user or group of any name. WeCom and Teams Workflow escape Markdown in the narrative. Matrix sends the Note as `body` and HTML-escaped as `formatted_body`. Slack with a bot token announces each incident as one root message holding the whole Note and its output, keeps every update and the resolve in its thread, and edits the root to the same announcement under the new status marker when the status changes (a thread reply that is not a status change leaves the root alone; after a restart the root cannot be rebuilt, so only the thread grows). A recovery that stays healthy for 30 minutes is confirmed once by editing the resolve reply, or by one short reply in the thread; it never posts at top level. Application output is fenced with a code fence longer than any run of backticks in it, so it cannot close the block; it is cut before the closing fence is added. WeCom `<@userid>` and Zulip `@*group*` mentions in workload text are neutralized too, and so is Telegram's `@username` (a zero-width space follows the `@`). Microsoft Teams shows the incident title as escaped text, so a title taken from the cluster never becomes a link or a mention. |
| 🚨 Paging | PagerDuty, Opsgenie, Splunk On-Call, GoAlert, ilert, incident.io, Rootly, Squadcast, Zenduty, SIGNL4, Alerta, Datadog, New Relic, AWS SNS, Splunk HEC, Sensu Go | The Short as the alert title or summary, the Note (plus output) as details, the incident id as the dedup or alert key, and the provider's resolve or close action when the incident resolves. Severity follows the incident severity: only a page-tier incident gets the priority that pages (for ilert the configured `priority`); a notify or low tier incident is sent at a lower one (ilert `LOW`, Opsgenie P3 or P4). When an incident the pagers heard below Urgent rises to Urgent, PagerDuty and ilert open a second alert under the incident key plus `-page` and close the first, because an open alert keeps the urgency it was opened with; later updates and the resolve go to the `-page` alert, and the resolve closes both keys. Zenduty, Squadcast, SIGNL4 and incident.io keep the urgency of the first alert; to page only on Urgent there, route the provider with `severities: [critical]`, so the rise is the first alert it hears. An incident that paged and falls back to notify because the previous version serves again (only the new rollout fails) sends these providers one paging-only update ("is no longer urgent"): Opsgenie lowers the open alert to P3, PagerDuty updates the alert's severity to `warning` but keeps the urgency of the incident it opened. AWS SNS and Splunk HEC also receive the paging-only messages (the close of an incident another one took over), because their subscribers track the incident key; so do the keyed structured receivers (Custom Webhook, n8n, Zapier). When Community picks its one provider, AWS SNS ranks with chat, not with the paging services. |
| 📋 Issue trackers | GitHub, GitLab, Gitea, Jira, ClickUp, ServiceNow | One issue per incident: the Short as title and the Note (plus output and the cluster name) as body. Updates add a comment (a work note in ServiceNow). ServiceNow resolves its incident on recovery and reopens it within the reopen window (see its section). On resolve kwatch comments and closes the issue (GitHub, GitLab, Gitea; Jira moves it through `closeTransition` and ClickUp to `closeStatus` when you set one, otherwise they only comment, because workflows are defined per project or list). A resolved incident that fails again within its reopen window comments on the same issue and reopens it on GitHub, GitLab and Gitea. Jira (`reopenTransition`) and ClickUp (`reopenStatus`) reopen only when you configure both the close and the reopen name; otherwise the mapping is forgotten at resolve and a recurrence opens a new issue. Pod-controlled text in the Note has its `@mentions` neutralized, and Jira wiki markup in it is escaped. A GitHub 403 that says the rate limit was hit is retried like a 429. A recovery that stays healthy for 30 minutes is confirmed with one comment on the incident's issue; it never reopens or creates an issue. |
| 📱 SMS and push | Twilio, Plivo, Vonage, MessageBird, Pushover, Pushbullet, Gotify, ntfy, IFTTT, Home Assistant | The Short. A resolve is never louder than the incident: for Pushover, Gotify and ntfy it is sent at the configured priority capped at normal, or at `resolvedPriority` when set. IFTTT also sends the Note as `value2` and the status as `value3`. |
| 📧 Email | Email (SMTP), AWS SES, SendGrid, Mailgun, Resend | Subject is the Short on one line; the body is the Note followed by recent output as a `> ` quoted block. A Pro message with evidence is sent as the same plain text plus an HTML alternative, by all five (SMTP, SES, SendGrid, Mailgun and Resend). Teams and email also show the evidence's users, grouped and replicas lines (at most two replica lines) and up to five "What kwatch checked" items. Email (SMTP) sends the 30-minute fix confirmation as one more mail in the incident's thread. |
| 🔗 Structured | Custom Webhook, n8n, Zapier | The whole message as JSON (fields below). |

Long texts are cut at the provider's size limit on a character boundary and end
in `…`. The cut is deterministic, so a retried delivery sends the same bytes.

### Link to the dashboard

When the Pro dashboard is on (`dashboard.enabled`) and something exposes it,
every message about one incident ends with an `Open in dashboard` link to
`https://<host><path>/issues/<incident id>`, and a message that lists
several (digest, roll-up, startup and restart summaries, namespace outage)
ends with an `Open dashboard` link to `https://<host><path>/issues`. Chat
messages, mail, paging details and issue bodies carry it; SMS and push
texts (the Short) and the `Note` field of the structured providers do
not. Without
the dashboard, or with no address found, messages are unchanged.

On Pro, an announcement or a `failing again` update can carry two more
links before that one. `Cause in dashboard` links `…/issues/<id>`, the
incident named by its `Caused by: …` line (below), and `Earlier times`
links `…/issues?status=all&like=<incident id>`, the earlier incidents with
the same error when the root failed for the fourth time or more this
week.

Each link is on its own line, and the label is the link where the
provider has link markup:

| Providers | Link |
|:--|:--|
| Slack, Google Chat | `<address\|label>` |
| Discord, Microsoft Teams, Teams Workflow, Mattermost, Rocket.Chat, Webex, Zulip, Feishu, DingTalk, WeCom, GitHub, GitLab, Gitea, ClickUp, the `markdown` field of the structured providers | `[label](address)` |
| Telegram, Matrix (`formatted_body`) | `<a href="address">label</a>` |
| Jira | `[label\|address]` |
| Every other provider (mail, paging, SMS-style text, Matrix `body`) | `label: address` |

The label is escaped like any other text of that provider. Only an
`http` or `https` address becomes a link; in the address, spaces, quotes,
parentheses, brackets, angle brackets, `|`, `\` and non-ASCII bytes are
percent-encoded, so it cannot end the markup around it. Any other
address is written as the plain `label: address` text. A message cut to
fit its provider's size limit drops a link line whole, never part of its
markup; after a pinned fix the links are kept with the fix.

### Lines that tie an alert to what you already know

These are written by `compose` from what the incident already holds; none
of them changes whether, when or how loudly kwatch alerts. All of them are
Pro: a Community message says neither `Caused by` nor `Likely caused by`,
names no recurrence, pod count or fixer.

- `Caused by: <title>.` (Pro) An announcement or a `failing again` update names
  the open incident this one is caused by, when people already heard about
  it (it was announced in scope and a message about it was written). Two
  incidents are tied only when the reasoning ties them: the failure chain
  of one goes on past its limit into the other's failures, or one is
  blamed on the root of the other (`incident.Related`, `relations.go`).
  When the incident has no cause of its own and the tie is only the other
  incident's chain reaching it, the line says `Likely caused by: <title>;
  kwatch is still checking.`, and the lines that say the cause is unclear or
  what was checked are dropped.
- `This is the fourth time this week on deployment/api.` (Pro) The recurrence
  line names the object once the root failed four times or more in seven
  days (announced occurrences only, this one included); a `failing again`
  update adds it when that count is higher than its own "Nth time in 2h".
  That count is the run of told returns, each within 2h of the resolve
  before it, so it only grows for one incident, pages and notifications
  alike; a run that began more than 2h ago says so ("6th time in 4h").
- `Three pods were affected.` (Pro) A resolve says how many pods failed
  at the incident's widest, when that is more than one. Its duration and
  who fixed it are said already ("It was failing for 42 minutes"; "alice
  rolled back to revision 13 at 14:09").

The other parts of a blast radius (Services, Ingresses, workloads) are
already named by the alert ("service cart can't serve traffic", "Affected: checkout
in shop"), so the one-line summary is only shown by the
dashboard (`blastRadius`).

There is nothing to configure: kwatch finds the address itself, from the
Ingresses and Gateway API HTTPRoutes in its own namespace (`POD_NAMESPACE`)
that send traffic to its dashboard Service. That Service is
`<deployment>-dashboard` (`kwatch-dashboard` for the default release; the
chart and `kwatch.sh` both name it so), and a backend matches when it uses
the port named `dashboard`, the dashboard port number (`dashboard.port`,
8061), or any other port of that Service that leads to it. The link is
`https://<host><path>` or `http://<host><path>`; the scheme is chosen in
this order, the first that applies wins:

1. https when the Ingress has a TLS entry for the host, or for an
   HTTPRoute, since TLS ends at its Gateway;
2. https when the latest dashboard request for that host came over https:
   kwatch served TLS itself, or a proxy listed in `dashboard.trustedProxies`
   said so in `X-Forwarded-Proto` (a load balancer that ends TLS
   before an Ingress without a `tls:` block, as in the installer's
   upstream mode). From any other peer the header is ignored;
3. https in shared mode (trusted proxies or kwatch's own TLS), which refuses sign-in
   over plain http, so an http link could not be used;
4. otherwise http.

kwatch remembers the scheme of the latest request for up to 16 hosts, in
memory only, so after a restart step 2 applies again from the first visit.
Wildcard hosts, rules without a host and regular-expression paths name no
address and are skipped. With several matches, one with https wins, then
the first by host, path and object name. The address is read from kwatch's live
model each time a message is written, so adding, editing or deleting the
Ingress or route changes the link from the next message on.

To get the link, expose the dashboard the usual way: let `kwatch.sh` set
up the dashboard, or point your own Ingress or HTTPRoute in kwatch's
namespace at the `<fullname>-dashboard` Service, port `dashboard`, with a
host (and TLS). A dashboard reached only through `kubectl port-forward`,
a LoadBalancer or NodePort Service, or a route in another namespace has
no address kwatch can name, so messages carry no link.

Times in a note are UTC and say so (`10:03 UTC`), because the people who read
one are not all in one zone.

Text a pod or an event wrote is quoted as it was written: kwatch never
rewrites it, and only credentials are removed from it. Rich chat messages
show it as a code span, or as a code block when it is long, has several
lines, a backtick, a run of spaces or a space at either end. A syntax that
cannot hold such text in a span writes it between double quotes as plain
text instead. Slack and Google Chat have no escape for their own markers:
text that holds `_` or `*` is written plain rather than in italics or bold,
never with the character dropped, and an inline code span there writes a
backtick as `ˋ` (U+02CB), which is why text with backticks goes in a block.

## How to pick

| You want... | Start here |
|:--|:--|
| Team chat alerts | 💬 Slack · 💬 Discord · 💼 Microsoft Teams · 🚀 Rocket Chat · 🌐 Mattermost |
| A page when it's serious | 🚨 PagerDuty · 🔔 Opsgenie · 🆘 SIGNL4 · 📟 Squadcast · 🔭 ilert · 🆘 Splunk OnCall |
| An email or SMS trail | 📧 Email (SMTP) · ✈️ SendGrid · ☁️ AWS SES · ✉️ Twilio |
| Alerts to your own system | 🔗 Custom Webhook · 🔔 Ntfy · 📳 Gotify · 🏠 HomeAssistant |
| An issue/ticket system | 📋 Jira · 🎫 ServiceNow · 📋 ClickUp · 🐙 GitHub · 🦊 GitLab · 🦘 Gitea |

Everything below is a reference — one section per provider, with the parameter table you need.

### 💬 Slack

**What it is:** the classic team chat. The quickest way to get an alert into a channel.

**Webhook mode:**
| Parameter | What it does |
|:---|---|
| `alert.slack.webhook` | 🔗 Slack webhook URL |
| `alert.slack.channel` | 📢 Override channel |
| `alert.slack.compact` | 📏 Single-line mode |

**Bot Token mode:**
| Parameter | What it does |
|:---|---|
| `alert.slack.token` | 🔑 Bot token (`xoxb-...`) |
| `alert.slack.channel` | 📢 Channel to post to |
| `alert.slack.compact` | 📏 Single-line mode |

**Compact mode:**
```yaml
alert:
  slack:
    webhook: "${file:/config/slack-webhook}"
    compact: true
```

> 💡 **Pro tip:** When using bot token mode, alerts become threaded conversations — the full alert is the root message, updates and the resolve are replies, and the root's status marker follows the incident. Clean and organized! 🧹

#### 📬 Several channels of one provider

Add a label after the provider's name to send to more than one channel of the
same provider. Each entry has its own credentials, routes and limits:

```yaml
alert:
  slack:
    webhook: ${file:/config/slack-ours}
  slack/customer-a:
    webhook: ${file:/config/slack-customer-a}
    routes:
      - namespaces: [customer-a]
```

- The label has at most 40 lower-case letters, digits and dashes. It works for
  every provider: `teams/platform`, `pagerduty/ops`, `email/managers`.
- Use the full name wherever a setting names a channel, such as
  `fallback: slack/customer-a`.
- Without `routes`, a channel gets every alert.
- Each entry counts as a provider: Pro sends to all of them, Community to one.

#### 📮 Routing, Retry & Fallback (applies to every provider)

In plain words: the same options work for all providers, not just Slack.

- **`routes`** — if you have several *channels* for one provider, send only some alerts to
  each (filtered by `namespaces`, `severities`, `reasons` or `owners`, the
  `kwatch.dev/owner` of the workload or namespace). A route severity is one of
  `critical` (pages), `warning` (notifies) or `info` (digest); any other value is rejected
  at startup because it would never match. Other route keys are ignored with a warning.
- **`retry`** — how hard kwatch tries before giving up: `maxAttempts` times, waiting `delay`
  between tries. Only failures that *can* succeed on a retry are retried — a timeout, a 5xx,
  a rate limit (which waits exactly as long as the provider's `Retry-After` asks). A failure
  that says the request itself is wrong — a 4xx, a rejected payload, an unknown channel, a
  revoked token — is given up on immediately and goes straight to the dead-letter queue, so
  it cannot hold up the alerts queued behind it. The retry options are
  `maxAttempts` (default 3, 1 to 20), `delay` (default `1s`), `maxBackoff`
  (cap on the growing wait, default `30s`), `jitterEnabled` (default `true`,
  so many clusters alerting into one provider do not retry in lockstep)
  and `jitterFactor` (0 to 1, default `0.25`, used only when jitter is on).
  Durations are strings such as `5s`.
- **`fallback`** — if this provider fails for good, hand the alert to another provider
  (e.g. Slack → PagerDuty when Slack is down). It must name a provider that is
  configured under `alert`; startup and `kwatch lint` reject an unknown name.
- **`templates`** — message text per reason for this provider, overriding the
  global `templates` (see the configuration reference). An invalid template is a
  configuration error.
- **`hourlyBudget`** — at most this many new conversations per hour
  (default 60, `0` is unlimited); the rest go into one overflow digest.

```yaml
alert:
  slack:
    webhook: "${file:/config/slack-webhook}"
    routes:
      - namespaces: ["production"]
        severities: ["critical"]
    retry:
      maxAttempts: 3
      delay: 5s
```

Need a backup? Set a fallback:
```yaml
alert:
  slack:
    webhook: "${file:/config/slack-webhook}"
    fallback: "pagerduty"    # 🆘 tries PagerDuty if Slack fails
    retry:
      maxAttempts: 3
```

### 💬 Discord

**What it is:** chat with pretty message embeds — the easiest one-click setup of them all
(one webhook URL from your server's channel settings).

| Parameter | What it does |
|:---|---|
| `alert.discord.webhook` | 🔗 Discord webhook URL |

> An incident is one message: updates and the resolve edit it, silently. An
> incident that becomes urgent, or fails again after its resolve, is a new
> message. (Pro, like Slack threads; Community sends each message on its own.)

### 📧 Email

**What it is:** good old SMTP email to one or more inboxes — a simple paper trail anyone can
search.

> With the chart's NetworkPolicy enabled, add your SMTP port (25, 465 or
> 587) to `networkPolicy.extraEgressPorts`; only 443 is open by default.

| Parameter | What it does |
|:---|---|
| `alert.email.from` | 📤 From address, plain or with a name (`Kwatch <kwatch@example.com>`); an invalid address fails the config |
| `alert.email.password` | 🔑 SMTP password (optional for a relay without authentication). kwatch logs in with `AUTH PLAIN`, or with `AUTH LOGIN` on a server that offers only that |
| `alert.email.username` | 👤 SMTP username (optional, defaults to the address in `from`) |
| `alert.email.tls` | 🔒 `required` (default) or `none` for a trusted relay |
| `alert.email.host` | 🖥️ SMTP host |
| `alert.email.port` | 🔌 SMTP port |
| `alert.email.to` | 📥 Receiver email; a list separated by commas or semicolons is allowed (an address that cannot be parsed disables the provider at startup, with the reason in the log). A recipient the server refuses is skipped and logged; the mail fails only if all are refused |

### 🚨 PagerDuty

**What it is:** real paging with on-call schedules and escalation — for when an alert means
someone should be woken up.

| Parameter | What it does |
|:---|---|
| `alert.pagerduty.integrationKey` | 🔑 PagerDuty integration key |
| `alert.pagerduty.region` | 🌍 Service region: `us` (default) or `eu` |

> 💡 An incident PagerDuty heard below Urgent that rises to Urgent opens a
> second alert at `critical` under its dedup key plus `-page`, and the first
> alert is resolved: on a service with urgency based on alert severity, the
> incident the first alert opened keeps its low urgency.

### ✈️ Telegram

**What it is:** instant push straight to your phone or desktop — create a bot with the Bot
Father to get a `token` and a `chatId`.

| Parameter | What it does |
|:---|---|
| `alert.telegram.token` | 🔑 Bot token |
| `alert.telegram.chatId` | 💬 Chat ID |

> An incident is one message: updates and the resolve edit it, silently. An
> incident that becomes urgent, or fails again after its resolve, is a new
> message that replies to the first. (Pro, like Slack threads; Community
> sends each message on its own.)

### 💼 Microsoft Teams

kwatch posts to a channel through a webhook of the Teams **Workflows** app:

1. In Teams, open **Workflows** and create a workflow from the template that
   sends webhook alerts to a channel.
2. Pick the team and the channel, save, and copy the webhook address.
3. Set it as `alert.teams.webhook`. Anyone who has the address can post to the
   channel, so keep it in a Secret and use a `${file:/path}` reference.

```yaml
alert:
  teams:
    webhook: "${file:/config/teams-webhook}"
```

| Parameter | What it does |
|:---|---|
| `alert.teams.webhook` | 🔗 Webhook URL |
| `alert.teams.title` | ✏️ Custom title |

> Addresses of the older Office 365 connectors (`*.webhook.office.com`) no
> longer deliver: [Microsoft retired them in May 2026](https://learn.microsoft.com/en-us/microsoftteams/platform/webhooks-and-connectors/how-to/add-incoming-webhook).
> kwatch and `kwatch lint` warn when one is configured.
>
> `alert.teams.maxRetries` is ignored: Teams used to retry inside the provider on top of the
> shared delivery retry, so a rate-limited flow was hammered twice. Retries are now governed
> only by the shared retry settings above, like every other provider.

### 🚀 Rocket Chat

| Parameter | What it does |
|:---|---|
| `alert.rocketchat.webhook` | 🔗 Webhook URL |

### 🌐 Mattermost

| Parameter | What it does |
|:---|---|
| `alert.mattermost.webhook` | 🔗 Webhook URL |

### 🔔 Opsgenie

| Parameter | What it does |
|:---|---|
| `alert.opsgenie.apiKey` | 🔑 API Key |
| `alert.opsgenie.region` | 🌍 API region: `us` (default) or `eu` |

Opsgenie creates alerts asynchronously, so an update or a close sent right after the create can answer 404. kwatch retries an update a few times (1 s, then 2 s). A close that finds no alert is kept and retried in the background with growing waits for up to 5 minutes, without holding the alerts behind it. A close that is still not found by then, or is rejected, is given up: kwatch logs it and counts it in `kwatch_delivery_resolves_lost_total`, because that alert may stay open.

### 🏗️ Matrix

| Parameter | What it does |
|:---|---|
| `alert.matrix.homeServer` | 🖥️ HomeServer URL (a trailing `/` is ignored). A 429 is retried after the server's `retry_after_ms` |
| `alert.matrix.accessToken` | 🔑 Access token |
| `alert.matrix.internalRoomId` | 🆔 Room ID |

### 🔔 DingTalk

| Parameter | What it does |
|:---|---|
| `alert.dingtalk.accessToken` | 🔑 Access token |
| `alert.dingtalk.secret` | 🔐 Signing secret |
| `alert.dingtalk.title` | ✏️ Custom title |

### 🐦 FeiShu

| Parameter | What it does |
|:---|---|
| `alert.feishu.webhook` | 🔗 Webhook URL |
| `alert.feishu.title` | ✏️ Custom card title (default: `kwatch`) |
| `alert.feishu.secret` | 🔑 Signing secret. Set it when the bot has signature verification on; every message is then signed, and a bot with verification on rejects unsigned ones |

### 🛡️ Zenduty

| Parameter | What it does |
|:---|---|
| `alert.zenduty.integrationKey` | 🔑 Integration Key |
| `alert.zenduty.alertType` | 🏷️ Alert type (default: critical) |

### 💬 Google Chat

| Parameter | What it does |
|:---|---|
| `alert.googlechat.webhook` | 🔗 Webhook URL |

### 📳 Gotify

| Parameter | What it does |
|:---|---|
| `alert.gotify.url` | 🔗 Gotify server URL |
| `alert.gotify.token` | 🔑 App token |
| `alert.gotify.priority` | 🎚️ Priority (optional) |
| `alert.gotify.resolvedPriority` | 🔕 Priority 0-10 of a resolve (optional). Default: the priority, capped at 5; with no priority the server default applies |
| `alert.gotify.title` | ✏️ Custom title |

```yaml
alert:
  gotify:
    url: "https://gotify.example.com"
    token: "${file:/config/gotify-token}"
```

### 🔔 Ntfy

| Parameter | What it does |
|:---|---|
| `alert.ntfy.topic` | 📢 Topic to publish to. kwatch publishes JSON to the server root with the topic in the body, as ntfy documents |
| `alert.ntfy.url` | 🔗 Server URL (default: `https://ntfy.sh`) |
| `alert.ntfy.token` | 🔑 Optional auth token |
| `alert.ntfy.priority` | 🎚️ Priority 1-5 (optional; ntfy uses 3 when unset) |
| `alert.ntfy.resolvedPriority` | 🔕 Priority 1-5 of a resolve (optional). Default: the priority, capped at 3 |
| `alert.ntfy.title` | ✏️ Custom title |

```yaml
alert:
  ntfy:
    topic: "${file:/config/ntfy-topic}"
```

### 📲 Pushover

| Parameter | What it does |
|:---|---|
| `alert.pushover.token` | 🔑 Application token |
| `alert.pushover.user` | 👤 User or group key |
| `alert.pushover.priority` | 🎚️ Priority from -2 to 2 (optional). It applies to the announcement of an incident only; priority 2 (emergency) only to a page-tier announcement, other tiers are held at 1. Updates, summaries, digests, startup and plain messages are normal priority. A resolve cancels the emergency receipt first, so the alarm stops repeating, and then sends the "resolved" push at the priority capped at normal; if the cancel fails transiently nothing is sent and the whole resolve is retried |
| `alert.pushover.resolvedPriority` | 🔕 Priority from -2 to 1 of the "resolved" push (optional); 2 is not allowed. Default: the priority, capped at 0 |
| `alert.pushover.retry` | ⏱️ Emergency retry interval in seconds |
| `alert.pushover.expire` | ⌛ Emergency expiration in seconds |
| `alert.pushover.title` | ✏️ Custom title |

### 🟣 Webex

| Parameter | What it does |
|:---|---|
| `alert.webex.accessToken` | 🔑 Bot access token |
| `alert.webex.roomId` | 🚪 Room ID (provide this or `toPersonEmail`, not both) |
| `alert.webex.toPersonEmail` | ✉️ Person email (provide this or `roomId`) |

### 🐙 GitHub

| Parameter | What it does |
|:---|---|
| `alert.github.token` | 🔑 Personal access token |
| `alert.github.owner` | 👤 Repository owner |
| `alert.github.repo` | 📦 Repository name |
| `alert.github.url` | 🔗 Optional endpoint override (e.g. GitHub Enterprise) |

```yaml
alert:
  github:
    token: "${file:/config/github-token}"
    owner: "acme"
    repo: "infra"
```

### 🦊 GitLab

| Parameter | What it does |
|:---|---|
| `alert.gitlab.token` | 🔑 Personal access token |
| `alert.gitlab.projectId` | 🆔 Project ID |
| `alert.gitlab.url` | 🔗 Optional endpoint override (e.g. self-hosted GitLab) |

```yaml
alert:
  gitlab:
    token: "${file:/config/gitlab-token}"
    projectId: "12345"
```

### 🦘 Gitea

| Parameter | What it does |
|:---|---|
| `alert.gitea.token` | 🔑 Access token |
| `alert.gitea.owner` | 👤 Repository owner |
| `alert.gitea.repo` | 📦 Repository name |
| `alert.gitea.url` | 🔗 Optional endpoint override (e.g. self-hosted Gitea) |

### 🧩 Zapier

| Parameter | What it does |
|:---|---|
| `alert.zapier.url` | 🔗 Zap webhook URL |
| `alert.zapier.token` | 🔑 Optional token |
| `alert.zapier.title` | ✏️ Title (plain messages only) |

### ⚡ n8n

| Parameter | What it does |
|:---|---|
| `alert.n8n.url` | 🔗 Workflow webhook URL |
| `alert.n8n.token` | 🔑 Optional auth header value |
| `alert.n8n.title` | ✏️ Title (plain messages only) |

### 🧙 IFTTT

| Parameter | What it does |
|:---|---|
| `alert.ifttt.key` | 🔑 Webhooks key |
| `alert.ifttt.event` | 🎯 Event name (default: `kwatch`) |

```yaml
alert:
  ifttt:
    key: "${file:/config/ifttt-key}"
```

### 🗒️ Microsoft Teams Workflow

| Parameter | What it does |
|:---|---|
| `alert.teamsworkflow.webhook` | 🔗 Power Automate / Teams Workflow URL |

> Takes the same address as [Microsoft Teams](#-microsoft-teams) and sends a
> card with text only. For a new setup use `teams`, whose card also has a title
> and, in Pro, the evidence.

### 👑 Zulip

| Parameter | What it does |
|:---|---|
| `alert.zulip.email` | ✉️ Bot email |
| `alert.zulip.token` | 🔑 Bot API key |
| `alert.zulip.channel` | 📢 Channel/stream to post to |
| `alert.zulip.url` | 🔗 Server URL (required; example hosts are rejected) |
| `alert.zulip.title` | ✏️ Custom title |

### 🏠 HomeAssistant

| Parameter | What it does |
|:---|---|
| `alert.homeassistant.token` | 🔑 Long-lived access token |
| `alert.homeassistant.url` | 🔗 Server URL (default: `http://localhost:8123`) |
| `alert.homeassistant.service` | 🔧 Notification service (default: `notify`) |

### 🔆 Splunk

| Parameter | What it does |
|:---|---|
| `alert.splunk.url` | 🔗 HEC endpoint URL (`/services/collector/event` is added when no path is given) |
| `alert.splunk.token` | 🔑 HEC token |
| `alert.splunk.source` | 🏷️ Source name (optional) |
| `alert.splunk.sourcetype` | 🏷️ Source type (optional) |
| `alert.splunk.index` | 📚 Index name (optional) |
| `alert.splunk.host` | 🖥️ Host name (optional) |

```yaml
alert:
  splunk:
    url: "https://splunk.example.com:8088/services/collector/event"
    token: "${file:/config/splunk-token}"
```

### 🐕 Datadog

| Parameter | What it does |
|:---|---|
| `alert.datadog.apiKey` | 🔑 API key |
| `alert.datadog.site` | 🌍 Datadog site as a bare host name (default: `datadoghq.com`). Examples: `datadoghq.eu`, `us3.datadoghq.com`, `us5.datadoghq.com`, `ap1.datadoghq.com`, `ddog-gov.com`. Events go to `https://api.<site>`. A value with a scheme, path, port or space fails config validation (lint and startup) |
| `alert.datadog.applicationKey` | 🔑 Optional application key |
| `alert.datadog.alertType` | 🏷️ Fixed alert type for every incident: `error`, `warning`, `info`, `success`, `user_update`, `recommendation` or `snapshot`. Unset, each incident uses its own severity; an unknown value is ignored with a log line |
| `alert.datadog.title` | 🏷️ Fixed event title, cut to Datadog's 100-byte limit |
| `alert.datadog.tags` | 🏷️ Comma-separated tags. Every event also carries `cluster:<clusterName>` unless you set a `cluster:` tag yourself |

### 📈 New Relic

| Parameter | What it does |
|:---|---|
| `alert.newrelic.apiKey` | 🔑 User API key |
| `alert.newrelic.accountId` | 🆔 Account ID |
| `alert.newrelic.region` | 🌍 Data-center region: `us` (default) or `eu`. An EU account must set `eu`, or New Relic rejects the key |

```yaml
alert:
  newrelic:
    apiKey: "${file:/config/newrelic-api-key}"
    accountId: "1234567"
```

### 📋 ClickUp

| Parameter | What it does |
|:---|---|
| `alert.clickup.token` | 🔑 Personal API token |
| `alert.clickup.listId` | 🆔 List ID to create tasks in |
| `alert.clickup.priority` | 🎚️ Optional task priority (1-4) |
| `alert.clickup.closeStatus` | ✅ List status a resolve moves the task to, for example `complete`. Unset, a resolve only comments. A name the list does not have is logged and ignored |
| `alert.clickup.reopenStatus` | 🔁 List status a closed task returns to when its incident fails again, for example `to do`. Needs `closeStatus`. Unset, a recurrence opens a new task |

```yaml
alert:
  clickup:
    token: "${file:/config/clickup-token}"
    listId: "901234567"
```

### 🔭 ilert

| Parameter | What it does |
|:---|---|
| `alert.ilert.integrationKey` | 🔑 Integration key. Sent in the body of a `POST https://api.ilert.com/api/events` request (ilert's Events API), never in the URL |
| `alert.ilert.priority` | 🎚️ Priority of a page-tier incident (HIGH or LOW, default: HIGH; CRITICAL is accepted and sent as HIGH). Notify and low tier incidents are always sent as LOW, so they never page |

> 💡 An open ilert alert keeps its priority, so an incident ilert heard as
> `LOW` that rises to Urgent opens a second alert at the configured
> `priority` under its `alertKey` plus `-page`, and the `LOW` alert is
> resolved. A refused resolve of a key ilert has no open alert for is not
> counted as a failure.

### 🚨 Incident.io

| Parameter | What it does |
|:---|---|
| `alert.incidentio.url` | 🔗 Incident.io URL |
| `alert.incidentio.apiKey` | 🔑 Optional API key |

> 💡 Also accepted as `incident.io` in config.

### 🚨 Rootly

| Parameter | What it does |
|:---|---|
| `alert.rootly.token` | 🔑 Generic webhook secret |
| `alert.rootly.url` | 🔗 Optional webhook URL |

> 💡 Rootly's alert source must map `alert_title`, `alert_description`,
> `external_id` and `state` (`triggered` or `resolved`).

### 📟 Squadcast

| Parameter | What it does |
|:---|---|
| `alert.squadcast.serviceKey` | 🔑 Service key |

### 🆘 SIGNL4

| Parameter | What it does |
|:---|---|
| `alert.signl4.teamSecret` | 🔑 Team secret |
| `alert.signl4.title` | ✏️ Custom title |
| `alert.signl4.user` | 👤 Optional alerting user |
| `alert.signl4.url` | 🔗 Optional endpoint override |

### ✉️ Twilio

| Parameter | What it does |
|:---|---|
| `alert.twilio.accountSid` | 🔑 Account SID |
| `alert.twilio.authToken` | 🔑 Auth token |
| `alert.twilio.from` | 📤 Sender phone number |
| `alert.twilio.to` | 📥 Recipient phone number |

```yaml
alert:
  twilio:
    accountSid: "${file:/config/twilio-account-sid}"
    authToken: "${file:/config/twilio-auth-token}"
    from: "+12025550100"
    to: "+12025550101"
```

### 📱 Vonage

| Parameter | What it does |
|:---|---|
| `alert.vonage.apiKey` | 🔑 API key |
| `alert.vonage.apiSecret` | 🔑 API secret |
| `alert.vonage.from` | 📤 Sender name/number |
| `alert.vonage.to` | 📥 Recipient phone number |

### 📱 Plivo

| Parameter | What it does |
|:---|---|
| `alert.plivo.authId` | 🔑 Auth ID |
| `alert.plivo.authToken` | 🔑 Auth token |
| `alert.plivo.from` | 📤 Sender number |
| `alert.plivo.to` | 📥 Recipient phone number |

### 🐦 MessageBird

| Parameter | What it does |
|:---|---|
| `alert.messagebird.accessKey` | 🔑 Access key |
| `alert.messagebird.from` | 📤 Sender number |
| `alert.messagebird.to` | 📥 Recipient phone number |

### 🟡 Signal

| Parameter | What it does |
|:---|---|
| `alert.signal.number` | 📤 Sender phone number |
| `alert.signal.to` | 📥 Recipient phone number |
| `alert.signal.url` | 🔗 REST API URL (default: `http://localhost:8080`) |

### ✈️ SendGrid

| Parameter | What it does |
|:---|---|
| `alert.sendgrid.apiKey` | 🔑 API key |
| `alert.sendgrid.from` | 📤 From address |
| `alert.sendgrid.to` | 📥 Recipients (list of addresses) |
| `alert.sendgrid.subject` | ✏️ Email subject (plain messages only) |

```yaml
alert:
  sendgrid:
    apiKey: "${file:/config/sendgrid-api-key}"
    from: "kwatch@example.com"
    to:
      - "ops@example.com"
      - "oncall@example.com"
```

### ☁️ AWS SES

| Parameter | What it does |
|:---|---|
| `alert.ses.accessKeyId` | 🔑 AWS access key ID (optional: leave both keys out to use the pod's IAM role, see [AWS credentials](#aws-credentials-ses-and-sns)) |
| `alert.ses.secretAccessKey` | 🔑 AWS secret access key (set together with `accessKeyId`) |
| `alert.ses.sessionToken` | 🎟️ Session token for temporary credentials (optional). It expires and kwatch cannot refresh it, so kwatch logs a warning at startup; prefer an IAM role |
| `alert.ses.region` | 🌍 AWS region (default: `us-east-1`). SES is not offered in the China regions (`cn-…`): with one the provider does not start and the log says why, unless `endpoint` is set |
| `alert.ses.endpoint` | 🔗 Endpoint URL override (optional; default: the region's endpoint), for example a VPC endpoint. Must be an http or https URL, or the provider does not start |
| `alert.ses.from` | 📤 Verified sender address |
| `alert.ses.to` | 📥 Recipients (comma-separated) |
| `alert.ses.subject` | ✏️ Email subject (plain messages only) |

```yaml
alert:
  ses:
    accessKeyId: "${file:/config/ses-access-key-id}"
    secretAccessKey: "${file:/config/ses-secret-access-key}"
    region: "us-east-1"
    from: "kwatch@example.com"
    to: "ops@example.com, oncall@example.com"
```

### 📣 AWS SNS

| Parameter | What it does |
|:---|---|
| `alert.sns.accessKeyId` | 🔑 AWS access key ID (optional: leave both keys out to use the pod's IAM role, see [AWS credentials](#aws-credentials-ses-and-sns)) |
| `alert.sns.secretAccessKey` | 🔑 AWS secret access key (set together with `accessKeyId`) |
| `alert.sns.sessionToken` | 🎟️ Session token for temporary credentials (optional). It expires and kwatch cannot refresh it, so kwatch logs a warning at startup; prefer an IAM role |
| `alert.sns.region` | 🌍 AWS region (default: `us-east-1`). A China region (`cn-…`) uses the `amazonaws.com.cn` endpoints |
| `alert.sns.endpoint` | 🔗 Endpoint URL override (optional; default: the region's endpoint), for example a VPC endpoint. Must be an http or https URL, or the provider does not start |
| `alert.sns.topicArn` | 📢 SNS topic ARN (optional when using `targetArn`). FIFO topics (`.fifo`) are not supported and fail startup |
| `alert.sns.targetArn` | 📢 SNS endpoint or target ARN (alternative to `topicArn`) |
| `alert.sns.subject` | ✏️ Optional subject (email subscriptions) |

```yaml
alert:
  sns:
    accessKeyId: "${file:/config/sns-access-key-id}"
    secretAccessKey: "${file:/config/sns-secret-access-key}"
    region: "us-east-1"
    topicArn: "arn:aws:sns:us-east-1:123456789012:kwatch"
```

### AWS credentials (SES and SNS)

SES and SNS sign every request with AWS Signature Version 4. kwatch takes
the credentials from the first of these that is set:

1. `accessKeyId` and `secretAccessKey` in the provider settings.
2. IAM roles for service accounts (IRSA): `AWS_ROLE_ARN` and
   `AWS_WEB_IDENTITY_TOKEN_FILE` (optional `AWS_ROLE_SESSION_NAME`,
   default `kwatch`), which EKS sets when the ServiceAccount carries the
   role annotation. kwatch calls STS `AssumeRoleWithWebIdentity` over
   HTTPS at `sts.<region>` of the provider's region (override with
   `AWS_ENDPOINT_URL_STS`, which must be https) and reads the token file
   again on every call, since kubelet rotates it.
3. EKS Pod Identity: `AWS_CONTAINER_CREDENTIALS_FULL_URI` and
   `AWS_CONTAINER_AUTHORIZATION_TOKEN_FILE`, which EKS sets when a Pod
   Identity association names the ServiceAccount. kwatch asks the node's
   Pod Identity agent and connects only to its addresses
   (`169.254.170.23`, `fd00:ec2::23`) or a loopback address; any other
   host in the URL disables the provider with the reason in the log.

With none of them the provider does not start, and the log says why.
Temporary credentials are cached and fetched again 5 minutes before they
expire. When AWS answers 403 `ExpiredToken`, `InvalidClientTokenId` or
`SignatureDoesNotMatch` (or `ExpiredTokenException` or
`UnrecognizedClientException`, the same refusals as the JSON APIs name
them), kwatch drops the role credentials, fetches new
ones and retries once before the send counts as rejected. With static
keys an expired `sessionToken` is rejected at once and the send trail
reads "AWS session token expired". The log shows the role ARN and the
expiry, never a token or key.

The EC2 instance role (the node's instance metadata service) is not
used: kwatch refuses the cloud metadata address for every provider, so
the node's instance role is never used, even where pods can reach the
metadata service.

The role needs `sns:Publish` on the topic or target (SNS) or
`ses:SendEmail` for the sender identity (SES).

IRSA with the Helm chart (the role's trust policy must allow
`sts:AssumeRoleWithWebIdentity` from the cluster's OIDC provider for
this ServiceAccount):

```yaml
sacAnnotations:
  eks.amazonaws.com/role-arn: "arn:aws:iam::123456789012:role/kwatch"
```

EKS Pod Identity (install the EKS Pod Identity Agent add-on; the role
trusts `pods.eks.amazonaws.com` for `sts:AssumeRole` and
`sts:TagSession`):

```sh
aws eks create-pod-identity-association --cluster-name my-cluster \
  --namespace kwatch --service-account kwatch \
  --role-arn arn:aws:iam::123456789012:role/kwatch
```

Then leave the keys out:

```yaml
alert:
  sns:
    region: "eu-west-1"
    topicArn: "arn:aws:sns:eu-west-1:123456789012:kwatch"
```

With the chart's network policy enabled, Pod Identity also needs egress
to the agent on port 80 (`extraEgressPorts`); STS uses port 443, which
the defaults allow. Restart the pod after adding the annotation or the
association: EKS sets the variables when the pod starts.

### 📋 Jira

| Parameter | What it does |
|:---|---|
| `alert.jira.url` | 🔗 Jira base URL |
| `alert.jira.user` | 👤 Email or username |
| `alert.jira.apiToken` | 🔑 API token |
| `alert.jira.projectKey` | 🆔 Project key |
| `alert.jira.issueType` | 🏷️ Issue type (default: `Task`) |
| `alert.jira.closeTransition` | ✅ Workflow transition a resolve applies, for example `Done` (matched against the transition name or its target status). Unset (the default), a resolve only comments, because workflows differ per project. A project without that transition is logged and left as it is |
| `alert.jira.reopenTransition` | 🔁 Transition that reopens a closed issue when its incident fails again, for example `Reopen`. Needs `closeTransition`. Unset, a recurrence opens a new issue |

```yaml
alert:
  jira:
    url: "https://kwatch.atlassian.net"
    user: "ops@example.com"
    apiToken: "${file:/config/jira-api-token}"
    projectKey: "OPS"
```

kwatch finds an incident's issue with `/rest/api/2/search` and, where the
server has retired it (404 or 410), with `/rest/api/2/search/jql`.

### 🎫 ServiceNow

One ServiceNow incident per kwatch incident, through the Table API
(`/api/now/table/incident`):

- **Open:** kwatch first looks for an open incident whose `correlation_id`
  is the kwatch incident's reference (`kwatchkey…`, built from the alert key
  and the cluster name) and creates one only when none is found. A create
  retried after a lost answer, a restart or a reset of kwatch's state
  therefore never files a duplicate. The `sys_id` is kept in kwatch's
  state file like the other trackers' issue ids.
- **Update:** a journal entry in `noteField` (`work_notes` by default;
  `comments` makes it customer-visible).
- **Resolve:** a journal entry, then `state` = `resolveState`, `close_code`
  = `closeCode` and `close_notes` = `closeNotes`. A failure within the
  reopen window sets `reopenState` and notes on the same incident;
  `reopenState: ""` files a new incident instead.
- **Text:** the Short (one line, 160 characters) as `short_description`,
  the Note as plain text (no markup) plus recent output between `----`
  lines as `description`, each cut to fit 4000 characters.
- **Urgency and impact** follow the tier: `page` 1, `notify` 2, `low` 3
  unless you map them. They are set when the incident is filed; a later
  rise is told in the work notes.
- Startup banners, summaries and other plain notices are skipped, like
  the other trackers.

| Parameter | What it does |
|:---|---|
| `alert.servicenow.instanceURL` | 🔗 Instance address, `https://<name>.service-now.com` or your custom domain. https only, no path |
| `alert.servicenow.user` / `password` | 👤🔑 Basic authentication with an integration user |
| `alert.servicenow.clientID` / `clientSecret` | 🔑 OAuth client credentials instead of a user (`/oauth_token.do`); the token is cached and fetched again when it expires or is refused |
| `alert.servicenow.table` | 🗂️ Table (default `incident`) |
| `alert.servicenow.assignmentGroup` | 👥 Assignment group (sys_id or name) |
| `alert.servicenow.caller` | 🙋 Caller (sys_id or user name) |
| `alert.servicenow.category` | 🏷️ Category |
| `alert.servicenow.urgency` / `impact` | 🎚️ Value per tier, for example `{page: "1", notify: "2", low: "3"}` (the default) |
| `alert.servicenow.fields` | ➕ Extra columns set on a new incident, for example `{u_cluster: prod}` |
| `alert.servicenow.noteField` | 📝 Journal column for updates (default `work_notes`) |
| `alert.servicenow.resolveState` | ✅ State a resolve sets (default `6`, Resolved) |
| `alert.servicenow.closeCode` | ✅ Resolution code (default `Solution provided`; use a value from your instance's choice list) |
| `alert.servicenow.closeNotes` | ✅ Resolution notes (default `Resolved by kwatch: the failure recovered.`) |
| `alert.servicenow.reopenState` | 🔁 State a recurrence sets (default `2`, In Progress); `""` files a new incident |

Set exactly one pair: `user` and `password`, or `clientID` and
`clientSecret`. Both secrets must be `${file:…}` references.

```yaml
alert:
  servicenow:
    instanceURL: "https://example.service-now.com"
    user: "kwatch.integration"
    password: "${file:/config/servicenow-password}"
    assignmentGroup: "Platform Operations"
```

On the ServiceNow side:

- Create an integration user (Web service access only) with the `itil`
  role, or a role that can create, read and write incidents and their
  `correlation_id`, `correlation_display`, `work_notes`, `state`,
  `close_code` and `close_notes` fields. Read access matters: a user that
  cannot read the incidents it filed never finds them again, and every
  retry files a new one.
- For OAuth, create an OAuth API endpoint for external clients with the
  client credentials grant and an OAuth application user that has the
  same role.
- If your instance changed the incident states or resolution codes, set
  `resolveState`, `reopenState` and `closeCode` to the values (not the
  labels) of its choice lists. A data policy that requires more fields on
  resolve refuses the resolve; add those columns to `fields` or relax the
  policy for the integration user.

A `401` or `403` (credentials or role) and a `404` (wrong table) are
refusals: kwatch stops retrying and the dashboard says to fix the
settings. A `429` waits for its `Retry-After`; a `5xx`, a timeout or an
answer that is not the Table API's (a hibernating instance) is retried.

### 🟩 WeCom (WeChat Work)

| Parameter | What it does |
|:---|---|
| `alert.wecom.webhook` | 🔗 Group robot webhook URL |

```yaml
alert:
  wecom:
    webhook: "${file:/config/wecom-webhook}"
```

### 🆘 Splunk OnCall (VictorOps)

| Parameter | What it does |
|:---|---|
| `alert.splunkoncall.apiKey` | 🔑 API key |
| `alert.splunkoncall.routingKey` | 🔀 Routing key |
| `alert.splunkoncall.url` | 🔗 Optional endpoint override |

```yaml
alert:
  splunkoncall:
    apiKey: "${file:/config/splunk-oncall-api-key}"
    routingKey: "${file:/config/splunk-oncall-routing-key}"
```

### ✉️ Mailgun

| Parameter | What it does |
|:---|---|
| `alert.mailgun.apiKey` | 🔑 API key |
| `alert.mailgun.domain` | 📦 Sending domain |
| `alert.mailgun.from` | 📤 From address |
| `alert.mailgun.to` | 📥 Recipients (comma-separated) |
| `alert.mailgun.subject` | ✏️ Email subject (plain messages only) |
| `alert.mailgun.url` | 🔗 Optional endpoint override (e.g. EU region) |

```yaml
alert:
  mailgun:
    apiKey: "${file:/config/mailgun-api-key}"
    domain: "mg.example.com"
    from: "kwatch@mg.example.com"
    to: "ops@example.com"
```

### ✉️ Resend

| Parameter | What it does |
|:---|---|
| `alert.resend.apiKey` | 🔑 API key |
| `alert.resend.from` | 📤 From address |
| `alert.resend.to` | 📥 Recipients (comma-separated) |
| `alert.resend.subject` | ✏️ Email subject (plain messages only) |

```yaml
alert:
  resend:
    apiKey: "${file:/config/resend-api-key}"
    from: "kwatch@example.com"
    to: "ops@example.com, oncall@example.com"
```

### 🚨 GoAlert

| Parameter | What it does |
|:---|---|
| `alert.goalert.url` | 🔗 GoAlert server URL (required) |
| `alert.goalert.token` | 🔑 API token |
| `alert.goalert.serviceId` | 🆔 Service ID (optional, unused) |

```yaml
alert:
  goalert:
    url: "https://goalert.example.invalid"
    token: "${file:/config/goalert-token}"
    serviceId: "SVC123"
```

### 🚦 Alerta

| Parameter | What it does |
|:---|---|
| `alert.alerta.url` | 🔗 Alerta server URL |
| `alert.alerta.apiKey` | 🔑 API key |
| `alert.alerta.environment` | 🌍 Environment (default: `Production`) |
| `alert.alerta.service` | 🏷️ Service name (default: `kwatch`) |

```yaml
alert:
  alerta:
    url: "https://alerta.example.com"
    apiKey: "${file:/config/alerta-api-key}"
```

### 🟩 Threema Gateway

| Parameter | What it does |
|:---|---|
| `alert.threema.gatewayId` | 🔑 Threema Gateway ID |
| `alert.threema.secret` | 🔑 Gateway secret |
| `alert.threema.to` | 📥 Recipient Threema ID |

### 💬 Flock

| Parameter | What it does |
|:---|---|
| `alert.flock.webhook` | 🔗 Incoming webhook URL |

### 🔵 Pushbullet

| Parameter | What it does |
|:---|---|
| `alert.pushbullet.accessToken` | 🔑 Access token |

### 📟 Sensu Go

| Parameter | What it does |
|:---|---|
| `alert.sensugo.url` | 🔗 Sensu Go API URL |
| `alert.sensugo.apiKey` | 🔑 API key |
| `alert.sensugo.namespace` | 🗂️ Namespace (default: `default`) |
| `alert.sensugo.entity` | 🖥️ Entity name (default: `kwatch`) |

```yaml
alert:
  sensugo:
    url: "http://sensu.example.com:8080"
    apiKey: "${file:/config/sensugo-api-key}"
```

Each event is a proxy entity (`entity_class: proxy`) with a check that has a
60-second interval; both carry the configured namespace.

### 🔗 Custom Webhook

**What it is:** any URL that accepts a POST. Your catch-all for tools kwatch doesn't have a
dedicated page for — an IRC bot, a home-grown dashboard, a Zapier-style glue job.

| Parameter | What it does |
|:---|---|
| `alert.webhook.url` | 🔗 Webhook URL |
| `alert.webhook.headers` | 📋 Custom headers |
| `alert.webhook.basicAuth.username` | 👤 Basic-auth username |
| `alert.webhook.basicAuth.password` | 🔑 Basic-auth password |

A malformed `headers` entry (not a name and value pair, or a header name or value
HTTP cannot carry, such as a newline) or a `basicAuth` with only one of
username and password fails startup, so the provider never runs without its
credentials. An `http://` URL with headers or basic auth starts with a warning,
because the credentials travel unencrypted.

> Requests are sent as `POST` with `Content-Type: application/json` unless one of your
> `headers` sets `Content-Type` itself.

Incidents are posted as one JSON object. n8n and Zapier receive the same
object. Plain operator messages keep their own small shape
(`{"Cluster","Message"}` for the webhook).

| Field | Meaning |
|:--|:--|
| `cluster` | Configured cluster name |
| `key` | Incident key, the same for every message of one incident |
| `alertKey` | `kwatch-<cluster>-<key>`, the id to deduplicate on |
| `revision` | Increasing number that orders messages of one incident |
| `status` | `critical`, `warning`, `flapping`, `resolved` or `info` |
| `resolved` | `true` only on the message that closes the incident |
| `marker` | The one status emoji |
| `short` | The marker, the lead sentence and, when the lead does not say why, one sentence that does |
| `note` | The full narrative as one plain paragraph, starting with the marker |
| `markdown` | The same narrative as CommonMark: short lines, bold names, code spans and a code block for the command (omitted when the message has no structure) |
| `title` | One line: what is wrong and where |
| `lines` | Explanation sentences (omitted when empty) |
| `timeline` | Relevant events, oldest first (omitted when empty) |
| `output` | The application's recent output, redacted (omitted when empty) |
| `steps` | Suggested actions as `{"Text","Command","Mutating"}` (omitted when empty) |
| `confidence` | How sure the cause is (omitted when empty) |
| `route` | `{"Namespaces","Reasons","Severity"}` used by routing rules |
| `opens` | `true` on the message that announces the incident (omitted otherwise) |
| `pagingOnly` | `true` on a message meant for receivers that track incidents by `alertKey`: the close of an incident whose failures another incident took over. If you opened that `alertKey`, close it (omitted otherwise) |
| `skipPaging` | `true` on the resolve of an incident whose announcement was never sent to receivers that track alerts by key, because a digest or summary carried it. There may be nothing for you to close (omitted otherwise) |
| `carrier` | `digest`, `roll-up` or `startup summary`: the message that carries this one to people (omitted otherwise) |
| `reopenWithinSeconds` | On a resolve that may reopen: a failure within this many seconds continues the same incident (omitted otherwise) |

The same flag fields (`opens`, `pagingOnly`, `skipPaging`, `carrier`,
`reopenWithinSeconds`) are added to Splunk events when set.

## Provider contract tests and the opt-in smoke test

Every provider has a contract test (`TestContract` in its package) that
renders a fixed set of messages (page-tier open, notify update, resolve,
digest, markdown with code, unicode and a message near the provider's size
limit) against a recording server and compares the exact request with a
golden file in `testdata/contract/`. Secrets, signatures and timestamps are
redacted and JSON keys are sorted. Goldens change only with a scoped
update, for example
`go test ./internal/alert/slack -run 'TestContract/resolve$' -update`;
`KWATCH_UPDATE_ALL=1` is the deliberate full regeneration.

`make provider-smoke` sends one real open and resolve to the accounts you
configure, for Slack, PagerDuty, Opsgenie, Teams and a generic webhook. It
reads `KWATCH_SMOKE_SLACK_WEBHOOK`, `KWATCH_SMOKE_PAGERDUTY_KEY`,
`KWATCH_SMOKE_OPSGENIE_KEY`, `KWATCH_SMOKE_TEAMS_WEBHOOK` and
`KWATCH_SMOKE_WEBHOOK_URL`, and skips every provider whose variable is
unset. It is not part of `make verify` or CI, and no CI secrets are
configured. To run it nightly, export the variables from a scheduler you
own and run the target there.
