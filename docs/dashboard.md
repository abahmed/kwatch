# Dashboard

The dashboard is a read-only web UI and JSON API for incidents. It is a Pro
feature, off by default, and runs on its own port, never on the health
port. Community refuses it: the port is never opened. How the pages are
built is documented next to the code, in
`internal/dashboard/UI_NOTES.md`.

## Enabling

```yaml
dashboard:
  enabled: true
  port: 8061          # must differ from healthCheck.port
```

With the Helm chart set `dashboard.enabled=true`. The chart adds a ClusterIP
Service `<fullname>-dashboard` (`kwatch-dashboard` for a release named
`kwatch`, `<release>-kwatch-dashboard` otherwise) and never exposes it
outside the cluster:
use the installer's Dashboard menu, or point your own Ingress, Gateway or
Route at that Service.

## Access

- **Local** (the default): `kubectl port-forward svc/<fullname>-dashboard
  8061:8061`, then open `http://localhost:8061`. Plain http is allowed.
- **Shared**: the dashboard is shared, and https only, when it is behind
  proxies you list in `dashboard.trustedProxies`, or when kwatch serves TLS
  itself (`dashboard.tls.secretName`). Sign-in over plain http is refused,
  the cookie is `Secure` and responses carry HSTS. There is no separate
  mode setting.

`dashboard.trustedProxies` takes CIDRs or addresses of the proxies that end
TLS in front of kwatch (for example `["10.0.0.0/8"]`). `X-Forwarded-For`,
`X-Forwarded-Proto` and `X-Forwarded-Host` are believed only from those
peers. The browser's `Origin` must match the request `Host`, or the
`X-Forwarded-Host` of a trusted proxy, so sign-in and push work behind a
proxy that rewrites `Host`. The client is
the first `X-Forwarded-For` hop, read from the right, that is not itself a
trusted proxy. Without the list, the headers are ignored, kwatch logs a
warning once, and every client behind a proxy shares one sign-in failure
limit. List only the proxies: any peer inside a listed range can name any
client and claim https, so an entry wider than /16 (IPv4) or /48 (IPv6),
such as a whole pod network, is accepted with a warning at start.

## Authentication

Two credentials live in the Secret `<release>-dashboard` (keys `password`
and `token`), or in `dashboard.existingSecret`:

- **Password**: people sign in on the web page (`POST /login`). The session
  cookie lasts 12 hours from sign-in, is `HttpOnly`, `SameSite=Strict`
  and, in shared mode, `Secure`. Sessions are kept in the state file, so a
  kwatch restart does not sign anyone out. Signing out ends the session at
  once, also for later restarts; a new password or token signs everyone
  out. The state file keeps only a random signing seed, a slow (PBKDF2)
  digest of the password and token, and the SHA-256 of each session ID
  with its expiry: never the password or a session ID. At most 1,024
  sessions are kept; past that a new sign-in ends the oldest. A new or
  reset state file, a standby replica, or a kwatch that could not read
  its state file keeps sessions in memory only, so they end when kwatch
  restarts; the sign-in page then says "You were signed out because
  kwatch restarted."
- **Token**: API clients send `Authorization: Bearer <token>`. In shared
  mode the token must arrive over https.

The chart ships the Secret empty and kwatch fills both values itself the
first time it starts (it may only get and update that one Secret), so
`helm template`, Argo CD and Flux render the same manifest every time and
the password never changes by itself. Edits to the Secret apply when kwatch
restarts.

Wrong credentials are limited per client (10 failures a minute; an IPv6
client counts under its /64). Through one trusted proxy, at most 1,000
failures a minute pass in all, so a peer that keeps naming new clients is
still bounded; past that its sign-ins wait for the next minute. When the
limiter's memory is full the oldest client is forgotten, so a flood of
new clients never locks out one it has not seen. A correct token or
session is never held back by these limits.

The generated password (`XXXX-XXXX-XXXX-XXXX`) is accepted in any case and
with or without its dashes. A password you choose (`existingSecret`) must
be typed exactly as set.

## Single sign-on

Single sign-on is Pro and off by default. With none of it configured,
the shared password and the API token work exactly as described above.
It lets people sign in with the account they already have, shows who is
signed in, and names them in kwatch's log. You can use one of the first
two ways, and the third beside it:

- **OpenID Connect** (`dashboard.auth.oidc`): kwatch itself signs people
  in with Google, Microsoft Entra ID, Okta, Keycloak, Auth0, GitLab, Dex
  or any provider that speaks OpenID Connect.
- **GitHub** (`dashboard.auth.github`): kwatch signs people in with a
  GitHub App you register, and lets in members of your organizations or
  teams.
- **A proxy in front of kwatch** (`dashboard.auth.proxy`): your
  authenticating proxy (Cloudflare Access, Google IAP, an AWS load
  balancer, oauth2-proxy, Pomerium) signs people in and tells kwatch who
  they are.

In every case, `dashboard.auth.allow` says who may see the dashboard: an
`emails` list, a `domains` list, a `groups` list. A person is let in when
any entry matches. With single sign-on on and no rule, kwatch does not
start and says so: with no rule nobody would be let in. Emails and domains
are compared in lower case and a domain is exact (`example.com` does not
match `mail.example.com`); groups are compared exactly as the provider
sends them.

```yaml
dashboard:
  auth:
    allow:
      domains: [example.com]     # anyone with an example.com address
      emails: [pat@partner.test] # plus this person
      groups: [sre]              # plus members of this group
```

Sign-in, sign-out and every refusal are logged with the person's email and
the method (`oidc`, `github`, `proxy` or `password`), and a reason for a refusal:
`dashboard sign-in user="alice@example.com" method="oidc"`. A token, a code
or a password is never logged. A person behind a proxy is logged once an
hour, not on every request.

After sign-in the sidebar shows the email instead of "Read-only
dashboard". The session is kwatch's own cookie (as for the password above);
it keeps the email, the name and the groups the provider sent, and never a
token of the provider. The allow rules are applied again on every request,
so tightening them, or removing a person from a group at the next sign-in,
takes effect without waiting for the session to end. The session records
who signed in so that a later release can map groups to roles (viewer,
responder); today everyone allowed sees the same read-only dashboard.

What to know about sessions:

- **A person disabled at the provider keeps their kwatch session** until it
  ends (`dashboard.sessionLifetime`, 12h by default): kwatch does not call
  the provider again after sign-in, and a person's groups are as they were
  at sign-in. Removing the person from `dashboard.auth.allow` works at
  once. To bound the delay, set `dashboard.auth.sessionLifetime` (for
  example `2h`): single sign-on sessions then end that soon, the password's
  do not. It can only shorten `dashboard.sessionLifetime`.
- **The person is kept in kwatch's state file** (the same Secret or volume
  that holds the session seed): email, name and the groups kwatch kept
  (at most 64), in plain text, for the life of the session and removed
  when it ends. Treat that file like the sessions in it. Nothing else of
  the provider is stored.

### Password as break-glass

`dashboard.auth.password.enabled` is `true` by default, so the shared
password keeps working beside single sign-on: if the provider is down you
can still get in. Set it to `false` to turn the password sign-in off once
single sign-on works (it is a configuration error without oidc or proxy
enabled, so the dashboard is never left without a way in). The API bearer
token is not affected by any of this.

### OpenID Connect

```yaml
dashboard:
  trustedProxies: ["10.1.2.3"]     # the one proxy or Ingress that ends TLS
  auth:
    allow:
      domains: [example.com]
    oidc:
      enabled: true
      name: Example                # the button: "Sign in with Example"
      issuer: https://idp.example.com
      clientID: kwatch
      clientSecret: ${file:/var/run/secrets/kwatch-dashboard/oidc-client-secret}
      redirectURL: https://kwatch.example.com/auth/oidc/callback
```

Register `redirectURL` with the provider (it must end in
`/auth/oidc/callback`; kwatch serves it). The client secret is never
written in the config file: use a `${file:...}` reference to a mounted
Secret, or set `KWATCH_DASHBOARD_OIDC_CLIENT_SECRET`. With the Helm chart,
give `dashboard.auth.oidc.existingSecret` (and `secretKey`, default
`client-secret`) and the chart mounts the Secret and sets the reference. A
provider that issues a public client with PKCE alone needs no secret.

How it works: kwatch reads the provider's discovery document
(`<issuer>/.well-known/openid-configuration`, https only), sends the
browser to the provider with the Authorization Code flow, PKCE (S256), a
`state` and a `nonce`, and on return exchanges the code, then checks the ID
token's signature against the provider's keys, its issuer, its audience
(your client ID), its expiry and its nonce. A mismatch of any of them
refuses the sign-in. While the sign-in is in progress the state, nonce and
PKCE verifier live only in a short-lived (10 minutes), signed, `HttpOnly`
cookie of that browser; nothing about it is kept on the server. kwatch
uses the ID token only: it does not keep the access or refresh token, and
it does not call the provider again. A provider that is down when kwatch
starts does not stop kwatch: discovery is retried when someone signs in.
If the provider says the email is not verified (`email_verified` as the
boolean `false` or the text `"false"`, which Cognito and AWS load balancers
send; also `"0"` and `0`), the sign-in is refused, whichever claim `emailClaim` names. A
provider that sends no `email_verified` at all (Entra ID) is not refused:
kwatch then trusts that the provider only issues addresses its people
own. If you read the address from another claim (`emailClaim`), the
provider's check of `email_verified` still applies, but nothing says that
the other claim is verified: authorize by `groups` in that case.

`scopes` default to `openid`, `email`, `profile`. Providers send the
groups only when asked: add the `groups` scope for Okta and Dex. Keycloak
sends them through a mapper on the client and refuses a scope it does not
know (`invalid_scope` in kwatch's log). `emailClaim`, `nameClaim` and `groupsClaim` rename the
claims read (defaults `email`, `name`, `groups`).

**Groups and Entra ID.** Microsoft Entra ID sends at most 200 groups; for a
person in more it sends no `groups` claim and points at the Graph API
instead (`_claim_names`, the "overage"). kwatch never calls Graph. It then
treats the groups as unknown: a group rule cannot match, so the person is
refused unless an email or domain rule lets them in, and the log says that
the provider did not send groups. Fix it in Entra by sending only the
groups assigned to the application, or use `domains`/`emails` rules.

Examples (only the changing lines):

```yaml
# Google (no groups: use domains or emails). hostedDomain also requires
# the token's hd claim: a consumer Google account that happens to have an
# example.com address has no hd and is refused.
oidc: {issuer: https://accounts.google.com, name: Google, clientID: <id>.apps.googleusercontent.com, hostedDomain: example.com}

# Microsoft Entra ID: authorize by group object ID. Entra's email claim is
# optional (add it to the app registration) and preferred_username is
# mutable and not verified for some account types, which Microsoft says
# not to use for authorization: use them to name a person at most, and
# let only group rules (object IDs) let people in
oidc: {issuer: "https://login.microsoftonline.com/<tenant-id>/v2.0", name: Microsoft, clientID: <app-id>, emailClaim: preferred_username}
allow: {groups: ["<group-object-id>"]}

# Okta (add a Groups claim to the ID token in the authorization server)
oidc: {issuer: https://example.okta.com, name: Okta, clientID: <id>, scopes: [openid, email, profile, groups]}

# Keycloak (add a "Group Membership" mapper to the client, claim name
# groups, "Full group path" off; no groups scope)
oidc: {issuer: https://keycloak.example.com/realms/ops, name: Keycloak, clientID: kwatch}

# Dex
oidc: {issuer: https://dex.example.com, name: Example, clientID: kwatch, scopes: [openid, email, profile, groups]}
```

Auth0 (`https://<tenant>.auth0.com/`), GitLab (`https://gitlab.com`) and
others work the same way: their issuer, client ID and secret.

### GitHub

1. Register a GitHub App in your organization's settings (Developer
   settings, GitHub Apps). Its homepage is the address people reach kwatch
   at, and its callback URL is that address plus `/auth/github/callback`.
   Turn the webhook off.
2. Give it two read-only permissions: the organization permission
   **Members** and the account permission **Email addresses**. It needs no
   repository permission.
3. Install the app on your organization, so that GitHub confirms who is a
   member.
4. Generate a client secret, put it in a Secret, and configure kwatch:

```yaml
dashboard:
  auth:
    allow:
      groups: [acme, acme/platform]  # an organization, or one of its teams
    github:
      enabled: true
      clientID: Iv23example
      clientSecret: ${file:/var/run/secrets/kwatch-dashboard-github/client-secret}
      redirectURL: https://kwatch.example.com/auth/github/callback
```

With the Helm chart, give `dashboard.auth.github.existingSecret` (and
`secretKey`, default `client-secret`) instead of `clientSecret`; without
it, `KWATCH_DASHBOARD_GITHUB_CLIENT_SECRET` works too. For GitHub
Enterprise set `url: https://github.example.com`.

A team is written by its slug, the last part of its page's address. The
`emails` and `domains` rules match any address GitHub has verified for the
account, so a work address counts even when it is not the primary one.
kwatch asks GitHub about the organizations and teams of your rules only,
revokes the person's token right after the sign-in, and never keeps it.
Membership is read at sign-in: someone who leaves the organization keeps
access until their session ends, so set `dashboard.auth.sessionLifetime`
to bound that. After adding a group rule, people it lets in sign in again.

### A proxy in front of kwatch

`dashboard.auth.proxy` believes a user only from the peers in
`dashboard.trustedProxies`, which must be set. A request from any other
peer that carries the proxy's header is treated as having no user (the
header is ignored), so someone who reaches kwatch around the proxy cannot
name themselves. Keep it that way: allow only the proxy to reach the
dashboard port (the chart's NetworkPolicy and `networkPolicyFrom`), and
list only the proxy in `trustedProxies`: any pod in a listed range can
forge the header. Before this setting, `trustedProxies` only decided which
`X-Forwarded-*` headers to believe; with `proxy` enabled it also grants
sign-in, so keep it narrow (a signed assertion needs less of it, see
below).

Whatever the mode, kwatch refuses a request whose identity header (or, in
header mode, name or groups header) has more than one value. A proxy that
**adds** its header to the one the client sent, instead of replacing it,
leaves two, and kwatch cannot tell which is the proxy's. Configure the
proxy to **overwrite** (set, not append) the identity header and the groups
header on every request, including when it has nothing to say: a groups
header that is only copied "when present" lets a client with any login
send itself into an allowed group.

**Signed assertion (preferred).** Cloudflare Access, Google IAP and an AWS
load balancer add a signed JWT. kwatch verifies its signature against the
published keys, the audience, the issuer where set and the expiry, so even
a request that slipped past the network rule cannot name a user. Algorithms
are asymmetric only.

```yaml
# Cloudflare Access
proxy: {enabled: true, mode: assertion, header: Cf-Access-Jwt-Assertion,
  jwksURL: https://<team>.cloudflareaccess.com/cdn-cgi/access/certs,
  issuer: https://<team>.cloudflareaccess.com, audience: <application AUD tag>}

# Google IAP
proxy: {enabled: true, mode: assertion, header: x-goog-iap-jwt-assertion,
  jwksURL: https://www.gstatic.com/iap/verify/public_key-jwk,
  issuer: https://cloud.google.com/iap,
  audience: /projects/<project-number>/global/backendServices/<id>}

# AWS Application Load Balancer (ES256; one public key per key ID)
proxy: {enabled: true, mode: assertion, header: x-amzn-oidc-data,
  keyURL: "https://public-keys.auth.elb.<region>.amazonaws.com/{kid}",
  signer: <the load balancer ARN>,
  audience: <the OIDC client ID of the authenticate rule>}
```

`jwksURL` needs `audience`; `keyURL` needs `signer` and `audience`. An ALB does not publish a JWKS: it publishes one PEM key per
key ID at a regional address, and signs with base64 padding that ordinary
JWT libraries refuse, so kwatch checks that one itself (ES256 only, the
key ID must be a UUID as AWS names them, the signer pinned, the expiry
checked). On a load balancer that several applications share, every
authenticate rule has the same signer, and two rules that share a
provider have the same issuer, so the client ID (`audience`, compared with
the `client` field of the ALB's token header) must be pinned: kwatch
refuses to start the ALB mode without it (`issuer` stays optional).
Keys are fetched once per key ID, at most two fetches at a time, with
other callers queued briefly (and turned away when the queue is full), so
a client that sends made-up key IDs cannot slow sign-in down for long or
keep a real new key from being fetched. Sign-in of a person with a
fresh key may take a retry while such a flood lasts. Claims `email`, `name` and `groups` are read; rename them
with `emailClaim`, `nameClaim` and `groupsClaim`.
Cognito sends `email_verified` as text; kwatch refuses `"false"`.

**Plain header.** oauth2-proxy, Pomerium and similar set a header with the
email and nothing signs it. Use it only when the proxy is the only way to
reach kwatch:

```yaml
dashboard:
  trustedProxies: ["10.1.2.3"]        # one address: /32 or /128
  auth:
    allow: {domains: [example.com]}
    proxy:
      enabled: true
      mode: header
      header: X-Auth-Request-Email    # oauth2-proxy --set-xauthrequest
      groupsHeader: X-Auth-Request-Groups
      secretHeader: X-Kwatch-Proxy-Secret   # optional, see below
      secret: ${file:/var/run/secrets/kwatch-dashboard/proxy-secret}
```

The risk is spoofing: anyone who can reach kwatch from a trusted peer
(or whose request the proxy forwards without clearing the header) can
become anyone. So kwatch asks more of header mode than of a signed
assertion:

- Every `dashboard.trustedProxies` entry must be a **single address**
  (`/32` or `/128`). A range is a configuration error (and kwatch leaves
  the proxy sign-in off if it is set another way), because any pod in the
  range could name any user. Assertion mode keeps CIDR ranges: the
  signature, not the peer, says who the user is.
- The proxy must overwrite the identity, name and groups headers on every
  request (see above); a header with two values is refused.
- Optionally the proxy adds a **shared secret** header (`secretHeader`,
  and `secret` as a `${file:...}` reference or
  `KWATCH_DASHBOARD_PROXY_SECRET`); a request without the right value
  names nobody, so a pod that gets onto the proxy's address, or a proxy
  rule that does not run, still cannot name a user. The secret is
  compared in constant time. The chart takes it with the other values of
  `dashboard.auth.proxy`; mount it as a file as for the OIDC client secret
  (`extraVolumes` and `extraVolumeMounts`).
- Do not list a loopback address (a sidecar proxy in the same pod): then
  anything on the pod, and anyone allowed to `kubectl port-forward` to it,
  speaks as the proxy and can name any user. kwatch accepts it and logs a
  warning at start.
- An IPv4-mapped IPv6 entry (`::ffff:10.1.2.3`, or a range such as
  `::ffff:10.0.0.0/104`) never matches, because the peer address is
  compared in its IPv4 form: such a proxy is not trusted. Write the IPv4
  address. A request whose peer is IPv4-mapped does match an IPv4 entry.

Prefer a signed assertion.

A proxy signs people out, not kwatch: the sidebar shows the email and no
"Sign out".

## How to get the password

The sign-in page asks for one password and does not show how to find it.
It is in the Secret `<release>-dashboard` (key `password`), or in
`dashboard.existingSecret`. To read it:

```sh
kubectl -n <namespace> get secret <release>-dashboard \
  -o jsonpath='{.data.password}' | base64 -d
```

or open the installer, choose Dashboard, then "Show my access link and
password":

```sh
bash <(curl -fsSL https://kwatch.dev/kwatch.sh)
```

## Settings

| Setting | Default | Meaning |
|---|---|---|
| `dashboard.enabled` | `false` | Serve the dashboard. |
| `dashboard.port` | `8061` | Listener port. |
| `dashboard.trustedProxies` | `[]` | Proxies whose forwarded headers count; any entry makes the dashboard https only. |
| `dashboard.tlsCertFile`, `dashboard.tlsKeyFile` | empty | kwatch serves TLS itself (chart: `dashboard.tls.secretName`). |
| `dashboard.existingSecret` (chart) | empty | Your own Secret with `password` and `token`. |

Environment overrides set by the chart: `KWATCH_DASHBOARD_ENABLED`,
`KWATCH_DASHBOARD_PORT`, `KWATCH_DASHBOARD_TRUSTED_PROXIES` (comma
separated), `KWATCH_DASHBOARD_TLS_CERT`, `KWATCH_DASHBOARD_TLS_KEY`.

**Settings** is one item in the side bar (and in the phone's top links)
that opens its own page, `/settings`, which you can bookmark. It holds
**Theme** (System, Light or Dark), **Text size**, **High contrast**,
**Times** (Local or UTC) and **Browser alerts**. They apply at once and
are kept in this browser only. The item shows "Alerts on" when browser
alerts are on. Rows per page is the one control under the Issues table.

## Browser alerts

**Browser alerts**, on the Settings page, turns on
browser notifications for this browser. They are on by default for
Urgent and Needs attention issues: a browser that already allows
notifications for the dashboard gets them at once, and otherwise one
prompt, "Turn on alerts for Urgent and Needs attention issues", asks
(the browser only allows them after a click); "No thanks" or turning
them off is kept. kwatch sends each change at the
level you pick through the browser's push service (Web Push, encrypted
for that browser), so they arrive with every dashboard tab closed and
stay on screen until closed. They are for confirmed issues only: an
issue still settling is told once it is confirmed, and one that settles
before alerting is never told, neither new nor resolved. With browser
alerts off a tab reads nothing for them. **Send a test notification** checks the
path. They last as long as the sign-in: signing out, the end of the
session (`dashboard.sessionLifetime`, 12 hours by default), a person the
single sign-on rules no longer let in, turning them off or a new password
stops them, and the next sign-in in that browser starts them again. At
most 100 browsers are kept. A service worker (`/sw.js`)
shows them and caches nothing. On an iPhone or iPad, Safari shows
notifications only for a page added to the Home Screen: in a Safari tab
the button says "On iPhone: Share → Add to Home Screen, open kwatch from
there, then turn on alerts."

## Pages

- **Overview** (`/`): what is wrong now, in one status line and a short
  list of the issues to look at first, then the week in numbers and
  charts. While nodes come and go the status line adds "Paging held
  while the cluster scales · until ~14:20" (not on a non-production
  cluster, where nothing pages). One quiet line, "3 old problems not
  shown (already failing for 30+ days before kwatch started
  watching)", opens the list of them with how long each has failed;
  the number of days is your `oldProblemDays`, and the line is left
  out when there are none. An object is either an issue or an old
  problem, never both: an issue made only of old problems (one from
  before you set `oldProblemDays`, or kept from before a restart) moves
  to this list without a message.
- **Issues** (`/issues`): every issue in one table, with search, filters
  and saved views. Active, Resolved and All are tabs on it; with no
  filter, Active shows every active issue. The quick views
  **Ongoing** (open for over a day and unchanged since: it did not
  recover, come back or flap) and **Cleanup** (leftovers that are not
  urgent: groups of objects a removed controller left behind, objects
  stuck while deleted, unused Services or claims, expired certificates)
  narrow it like any filter (`bucket=ongoing` in the address). Old
  links with `bucket=attention` or `bucket=all` open every active
  issue. A saved view keeps the filters, search, order and columns;
  View options can update it with what is shown, rename it, make it
  the default or delete it. At most three quick views with issues
  (each with its count) and three saved views (the default, then the
  most recently used) show as chips; the **Views** menu lists them
  all, with "Save current view…" and "Edit views". An issue that
  groups the objects a removed controller left behind carries a small
  "12 objects" chip.
- **Issue page** (`/issues/<id>`): one issue, as plain questions, with the
  tabs Timeline, Proof, Impact, Alerts and Details. When kwatch lowered or
  capped the alert level, or holds the page while the cluster scales, one
  line under the level says why ("Lowered to Low: already failing for
  about 2 years when kwatch first saw it …"). When kwatch has held the
  issue's findings for 10 minutes because it can no longer read their
  kind, that line says "kwatch can't verify this right now: …" instead;
  no alert is sent for it. A group of left-behind
  objects lists them in Impact, under **Objects left behind**: kind,
  namespace/name and what is wrong, the first ten shown and "Show all".
- **Activity** (`/activity`): what changed recently, newest first.
- An address the dashboard has no page for says "Page not found", with
  links to the Overview and the Issues.
- **kwatch health** (`/kwatch`): whether kwatch itself is working, what it
  watches and where its alerts go. A cluster set as non-production says
  "Non-production cluster: nothing pages" under the verdict.
- **Sign-in**: a password field, shown when nobody is signed in. It links to
  "How to get the password" below.

## Overview and Issues

**Overview** (`/`) is four blocks. A status line says how many issues
are happening now by level, such as "1 urgent · 10 need attention · 29
low" (each part opens that level's issues); it is red only while
something is urgent, amber while something needs attention, and calm
otherwise. Under it, after an earlier visit from this browser, one line
says what changed since: "Since your last visit (14:02): 2 new · 1
resolved · 3 changes", with a link to Activity. **Look at these first**
lists up to eight issues in a list that scrolls inside the card after
about five, most urgent first and then the longest running, each with a short cause, where it is, its level and how long
ago it started; every urgent issue shows, up to eight, and "+3 more
urgent →" links the rest. **Bad releases and
recent changes** joins the releases of the last 24
hours that failed, went down or got worse with the active issues that
started right after a change; each release links the issue it opened
(resolved or not), or says none opened in the 30 minutes after it and
links its workload's issues. It shows only when there is one. **This
week** has four numbers, all over the issues someone was alerted about
(alerted, resolved this week, the urgent issues: "Alerted the
on-call person" when a pager such as PagerDuty or Opsgenie is
connected, else "Sent as urgent" with "No pager is connected, so urgent
issues go to chat only.", the median time to resolve those same
resolved issues), one line saying how many issues settled on their own before
anyone was alerted, the day-by-day chart, and the top causes beside
where the trouble is, each with a small colour key and each number
saying what it counts ("105 issues this week"). **Nodes with the most
issues** shows only when it shows a pattern: three issues or more on the
nodes listed, and a node with two or more.

**Noisiest this week** (Pro) lists up to five failures that sent the most
messages in the last 7 days, worst first, only those with three messages or
more, and shows only when there is one. Each says why in plain words and
what to change, and always says to fix the workload first. Three kinds:
paged at least twice where every page cleared on its own within 10 minutes,
with no change by a person blamed and no lost traffic; told three times or
more and cleared on its own in under 3 minutes; and one that keeps coming
back. A setting, as YAML you can copy, is offered only when it is safe. For
one noisy workload that is a `silences` rule limited to its namespace, pod
names and reason, with a warning that a silence hides it completely; a page
never gets one. When the same reason is noisy on two or more workloads that
week (the card says how many) it is the cluster-wide `severityByReason`
setting instead (`high` for pages that cleared on their own, `normal` for the
rest), which applies to every workload with that reason. A failure that lost
traffic, a Service, Ingress, node or webhook, and a page that did not clear
on its own get no setting. Whether someone acknowledged it is shown only as
extra evidence, never as the reason to lower anything. It is read only:
kwatch changes no setting itself. The same list is `insights.noisyWeek` in
`GET /api/overview` (`id`, `title`, `kind`, `messages`, `evidence`, `advice`
and `setting`; absent when empty and on Community).

**Issues** (`/issues`): every issue in one table, with search, filters
  and saved views. Active, Resolved and All are tabs on it; with no
  filter, Active shows every active issue. The quick views
  **Ongoing** (open for over a day and unchanged since: it did not
  recover, come back or flap) and **Cleanup** (leftovers that are not
  urgent: groups of objects a removed controller left behind, objects
  stuck while deleted, unused Services or claims, expired certificates)
  narrow it like any filter (`bucket=ongoing` in the address). Old
  links with `bucket=attention` or `bucket=all` open every active
  issue. A saved view keeps the filters, search, order and columns;
  View options can update it with what is shown, rename it, make it
  the default or delete it. At most three quick views with issues
  (each with its count) and three saved views (the default, then the
  most recently used) show as chips; the **Views** menu lists them
  all, with "Save current view…" and "Edit views". An issue that
  groups the objects a removed controller left behind carries a small
  "12 objects" chip.
- **Issue page** (`/issues/<id>`): one issue, as plain questions, with the
  tabs Timeline, Proof, Impact, Alerts and Details. When kwatch lowered or
  capped the alert level, or holds the page while the cluster scales, one
  line under the level says why ("Lowered to Low: already failing for
  about 2 years when kwatch first saw it …"). When kwatch has held the
  issue's findings for 10 minutes because it can no longer read their
  kind, that line says "kwatch can't verify this right now: …" instead;
  no alert is sent for it. A group of left-behind
  objects lists them in Impact, under **Objects left behind**: kind,
  namespace/name and what is wrong, the first ten shown and "Show all".
- **Activity** (`/activity`): what changed recently, newest first.
- An address the dashboard has no page for says "Page not found", with
  links to the Overview and the Issues.
- **kwatch health** (`/kwatch`): whether kwatch itself is working, what it
  watches and where its alerts go. A cluster set as non-production says
  "Non-production cluster: nothing pages" under the verdict.
- **Sign-in**: a password field, shown when nobody is signed in. It links to
  "How to get the password" below.

## Overview and Issues

**Overview** (`/`) is four blocks. A status line says how many issues
are happening now by level, such as "1 urgent · 10 need attention · 29
low" (each part opens that level's issues); it is red only while
something is urgent, amber while something needs attention, and calm
otherwise. Under it, after an earlier visit from this browser, one line
says what changed since: "Since your last visit (14:02): 2 new · 1
resolved · 3 changes", with a link to Activity. **Look at these first**
lists up to eight issues in a list that scrolls inside the card after
about five, most urgent first and then the longest running, each with a short cause, where it is, its level and how long
ago it started; every urgent issue shows, up to eight, and "+3 more
urgent →" links the rest. **Bad releases and
recent changes** joins the releases of the last 24
hours that failed, went down or got worse with the active issues that
started right after a change; each release links the issue it opened
(resolved or not), or says none opened in the 30 minutes after it and
links its workload's issues. It shows only when there is one. **This
week** has four numbers, all over the issues someone was alerted about
(alerted, resolved this week, the urgent issues: "Alerted the
on-call person" when a pager such as PagerDuty or Opsgenie is
connected, else "Sent as urgent" with "No pager is connected, so urgent
issues go to chat only.", the median time to resolve those same
resolved issues), one line saying how many issues settled on their own before
anyone was alerted, the day-by-day chart, and the top causes beside
where the trouble is, each with a small colour key and each number
saying what it counts ("105 issues this week"). **Nodes with the most
issues** shows only when it shows a pattern: three issues or more on the
nodes listed, and a node with two or more.

**Noisiest this week** (Pro) lists up to five failures that sent the most
messages in the last 7 days, worst first, only those with three messages or
more, and shows only when there is one. Each says why in plain words and
gives the setting to change as YAML you can copy: a failure paged at least
twice and never acknowledged (`severityByReason` set to `high`, so it is
sent as Needs attention), one told three times or more that recovered on its
own in under 3 minutes (`severityByReason` set to `normal`, so it goes to the
30-minute summary), and one that keeps coming back (fix the workload, or
`normal`). The setting applies to every workload with that reason. It is
read only: kwatch changes no setting itself. The same list is
`insights.noisyWeek` in `GET /api/overview` (`id`, `title`, `kind`,
`messages`, `evidence`, `advice` and `setting`; absent when empty and on
Community).

**Issues** (`/issues`) shows one toolbar row: the Active, Resolved and
All tabs, the search box, **Filters (N)**, which opens the other
filters, the severity chips, View options and Columns, and the view
chips with the **Views** menu (on their own line when the row is full).
Filters in use stay visible as chips under the row. On a wide screen the
toolbar stays put and only the table scrolls, with the table taking
most of the height. The
Status column appears only when a row is in a state other than "Happening
now" (and always on All). Titles wrap to two lines rather than end in
"…", and a second muted line gives the gist of why (the part of the
title after the short one, else the likely cause), as on the Overview.
An acknowledged issue carries an "Acknowledged" chip under its title.
The quick view **Not acknowledged** shows the urgent and needs-attention
issues nobody has acknowledged. A repeat reads "failed again 3 times", the same
words as the issue page. On a phone every issue is a small card: the
title, where it is ("staging · deployment/api", two lines at most), then
its level, how long, and its marks ("failed again 2 times", "12
objects") on the same line where they fit; the page never scrolls
sideways.

## kwatch health and Activity

**kwatch health** (`/kwatch`) opens with one sentence: "kwatch is working
normally" in green, or what is wrong in plain words in amber or red
("kwatch is running, but some alerts aren't getting out", "kwatch is
almost out of memory"), with the reasons under it. Below it, in pairs:
kwatch itself (running since, the last restart, "Last heard from the
Kubernetes API", and "Alerts waiting to be sent" only when some wait),
Resources (CPU and disk against their limits: amber from 70%, red from
90%, said in words too; memory as the memory kwatch itself holds against
what it can use, with the container's figure and the state-file cache
the system can free under it; the memory warning comes when kwatch
holds 80% of what it can use (the Go memory limit, 90% of the
container's limit) for 3 minutes, turns red at 95%, and clears only
below 70%, also after 3 minutes, so it does not flap), Where alerts go (each channel, the alerts about issues it
sent in the last 24 hours, failures only when there are some) and What
kwatch is watching ("Watching 233 of 233 resource types", with only the
counts that are not zero). Version and plan sit in a slim card at the
bottom. A part of kwatch that does not work (node stats from the
kubelets, permissions, the license, and the other optional parts
`/health` reports as degraded) gets its own notice at the top, counts
in the side bar's dot, and keeps the verdict from saying "working
normally". So do issues not announced yet only because kwatch has not
read their namespace's labels ("3 issues are waiting: kwatch hasn't
read their namespace's labels yet"); nothing is shown when none wait.

The kwatch card also says how long kwatch was not watching in the last 24
hours ("Not watching for about 5 min in the last 24 hours."), added up from
the gaps between each stop and the next start. A restart with no recorded
stop time (a crash) is not guessed; the page says how many it left out.
Its **Heartbeat** line says whether anyone is told when kwatch itself
stops: "Pinging every 5 min · last ping 14:02", "The monitoring URL
refused the ping (HTTP 404) · failing since 14:05", or, when
`heartbeatMonitor` is not set up, "Not set up. Nobody is told when kwatch
itself stops." with the setting to use. Not set up is information: it
does not turn the verdict amber. When kwatch was not watching for 15
minutes or more of the last 24 hours, the green verdict says so under
it.

kwatch was not running is never shown as a quiet time. The Overview's
"Day by day" chart hatches each day kwatch was off for 15 minutes or
more, with "6 h off" under the day (a day off all along: "off", and "not
running" across it), says it in each day's tooltip and in a "kwatch not
running" column of the table view, and the week's numbers add "Based on
5½ of 7 days of watching: kwatch was not running for 1 day 14 h this
week". Activity and an issue's timeline put a "Not watching: kwatch was
not running from 02:10 to 08:40 (6 h 30 min)" marker where the gap
falls, and the memory and CPU chart of an issue hatches the hours with no
reading. The times come from the stop and start of each restart kwatch
keeps (32 restarts, at most a week back); a stop with no stop record (a
crash, a lost node) is bounded by kwatch's last liveness stamp, at most
a minute before it stopped.
When kwatch's own node carries a known spot or preemptible label
(`karpenter.sh/capacity-type=spot`, `eks.amazonaws.com/capacityType=SPOT`,
`cloud.google.com/gke-spot=true`, `cloud.google.com/gke-preemptible=true`,
`kubernetes.azure.com/scalesetpriority=spot`,
`node.kubernetes.io/lifecycle=spot`), a notice says the cloud can take the
node back at any time and kwatch is then not watching for a few minutes. It
suggests, as optional steps, a priority class (chart value
`priorityClass.create`) and, when the cluster has stable nodes,
`nodeSelector` or `affinity`. The check is best effort: no known label, no
notice.

Once signed in, the side bar and the browser tab name the cluster
(`app.clusterName`, or "unnamed cluster"; the kwatch health page says where the name came from, or how to set one) and show "Non-production" when
`app.environment` says so. The sign-in page names no cluster: the name
may say more than the address does.

**Activity** (`/activity`) lists what changed in the last 24 hours (or
the last hour, or 7 days), newest first; the window you pick last is
kept in this browser. Each row shows the clock time and how long ago
("14:02", "2 h ago"); the issue's title is its tooltip. Each row is a sentence: "api in shop: resolved after
12 min", "service-a in shop: became Urgent (alerted the on-call person)" (with
no pager connected: "sent as urgent"),
"worker in staging: settled on its own". The line at the top counts
the changes in words ("25 issues started, 4 got more urgent and 21
resolved"). Four or more of the same change in one minute fold behind "8
more resolved at 14:55". A resolve carries `lasted`, the seconds the issue
went on, in `/api/activity`.

A **Setup checklist** on the kwatch health page (`/kwatch#setup`) says
which of five things are done, with one line on how to do each missing
one: a cluster name, the heartbeat, at least one alert channel, Secrets
watched, and complete permissions. "!" marks what needs your action (a
setting not set, or one that fails), "…" only what is still in
progress, such as the first heartbeat ping. The counts of what kwatch watches use
the same words in the card and the details: watched, read,
"blocked: can't be read" and "optional, not in kwatch's role". Optional
kinds are ones kwatch's checks don't need, such as custom resources: the
default role (`rbac.mode=least-privilege`) leaves them out on purpose,
so they don't fail "Permissions complete" or mark kwatch as needing a
look. "Permission to add" gives `list` and `watch` rules for the kinds
listed, says how many of the kinds kwatch can't read they cover, and
never gives a rule for a kind named like a credential (tokens,
passwords, OAuth codes, keys). "Last cluster check" shows the first full
read of the cluster until a later check comes.

## Issue pages

The top of an issue page answers five plain questions, each fact once:
a short title (the whole one under "Full title") with a status line
("Happening now · for 6 h · users are still served by the old version"), **What's wrong?**, **Why?** (the cause
in a sentence, the release it followed on one line, the decisive log line
or check with Copy and the key number, such as how often it restarted),
**What should I do?** (the release's undo first, then the steps, one Copy
per command) and **Who was alerted?** (the first alert and how long after
the start, the last update, whether anyone acknowledged it; if not, the
command that acknowledges it, to copy). **Copy summary** also carries the
proof line, who was alerted and when, and the cluster name. The tabs
under it are **Timeline** (what changed just before first, each change
with a short muted line saying why it is listed, such as "The failing
pods mount this ConfigMap", or nothing when kwatch knows no link;
repeated failures and recoveries grouped into one line), **Proof** (the logs,
checks, containers, warnings and node; healthy containers stay folded),
**Impact**, **Alerts** (the first alert, the updates and the resolve;
repeats folded) and **Details** (has it happened before, is it happening
anywhere else, the issue ID). On a phone the tabs are one row that scrolls
sideways (an arrow and a fade show when more wait off the edge), and the
proof line and log lines wrap. Press `t`, `p`, `i`, `a` or `d` to open a tab. The words are the
same on every page: Urgent, Needs attention, Low and Quiet for how urgent
an issue is; "Alerted" for what kwatch did to Slack or a pager; "Settled
on its own" for an issue that recovered before anyone was alerted.

Every command to copy says which cluster it is for, on the line above it
(once above a list of steps): "Run against cluster prod-eu — check
`kubectl config current-context` first", or "this cluster" with a link to
name it. The commands the dashboard writes itself use one order: the
verb and the object, then `-n`, then the other flags. When **What's
wrong?** has nothing beyond the title it quotes what Kubernetes said last
("Kubernetes says: FailedMount — …"), or is left out; the whole title
under the heading shows only when it adds words. An issue that is Urgent
or Needs attention but not sent yet says why in **Who was alerted?**
("Needs attention — not sent yet: kwatch is still confirming it is
real."), and the acknowledge command shows once. When kwatch ran its own
check between two possible causes, **Why?** says what it decided:
"Likely the external endpoint db:5432. Cluster DNS is fine: db
resolves from kwatch and accepts a connection from kwatch." In
the Timeline, the same note about several objects is one row with a
count. With times in UTC, a short time says "UTC".

When kwatch has no cause for an issue, **Why?** says "Cause not found
yet." and lists what kwatch checked for this issue and found fine, only
what it really checked: for example "its node is healthy", "its ConfigMaps
and Secrets are there and did not change", "its dependencies show no
errors" and "nothing near it was changed in the 30 minutes before it
started". It then says what it could not check, such as "kwatch cannot
read pod logs here." When the cause is only possible, the same list
follows it as "Also ruled out: its node, its image". When nothing was
checked there is no list. The sentence "Cause not found yet." is left out
when the failing object itself names its reason, such as an expired
certificate, a deleted claim or an exceeded quota: that reason is the
message, and a line saying the cause is unknown would contradict it.

A change, in **What changed just before**, on the release line of
**Why?** and on a blamed change's proof, links to where it came from:
"Source: Argo CD app shop · commit 1a2b3c4 · image api:1.5". The GitOps
application is linked only when `app.gitOpsLinks` is set, a commit only on
a known repository host, an image only on Docker Hub or Quay; otherwise
each is shown as text (see "Links to where a change came from" in
configuration.md).

An issue's **Impact** tab has **How it connects** when kwatch knows the
connections of the objects it touches: those objects and the ones next to
them (route to Service, Service to workload, the Services a workload
calls), colored by the worst open issue, the issue's own object
outlined, and the same as a list. A box with another issue opens it.

## API

All `/api/*` calls need a session cookie or the bearer token and answer
JSON. Lists carry an `ETag`; send `If-None-Match` to get `304`. Pages,
scripts, styles and JSON answers are gzip-compressed for a client that
sends `Accept-Encoding: gzip` (`Vary: Accept-Encoding`; a compressed
body's `ETag` ends in `-gz`, and either tag gets the `304`); the live
stream (`/api/events`) never is.

| Endpoint | Returns |
|---|---|
| `GET /api/session` | `204` when signed in; `{"signedIn":false}` (with `"reason":"restarted"` after a restart) otherwise. |
| `GET /api/incidents` | Paged, filtered and sorted issue list (`state` is `active` (default), `resolved` or `all`, and `status` is the same filter; `state=open` or `flapping` with a `status` picks one state; `severity`, `namespace`, `q`, `sort`, `page`, `pageSize`, ...; `bucket` is `attention`, `ongoing` or `cleanup`, one part of the active list, counted in `facets.bucket`; `presetCounts=true` adds `presetCounts`, the number of issues each quick view would show, with `todayStart` the reader's start of day). |
| `GET /api/incidents/{id}` | One issue with its timeline, evidence, delivery trail and similar issues. |
| `GET /api/overview` | Counts, what to look at first, releases, and the week's insights (including `noisyWeek`, Pro) and trends (`tz`, `tzName`). |
| `GET /api/status` | Version, edition, last scan, scope, per-channel delivery health (including failing channels), kwatch's own state, and the `kwatch` part: coverage totals, sends per channel, state file and resources. |
| `GET /api/activity` | Recent changes (`since` 1h, 24h or 7d, `untold`, `limit` 1 to 200), with totals by kind for the whole window. |
| `GET /api/push`; `POST /api/push`, `/api/push/status`, `/api/push/remove`, `/api/push/test` | Browser notifications: the push key; subscribe this browser, read its state, unsubscribe, send a test. |
| `GET /api/coverage` | What kwatch watches and the gaps. |
| `GET /api/events` | Server-sent events that say when issues changed. |

Other paths answer `404`. The API is unversioned.
