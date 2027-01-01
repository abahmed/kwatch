package dashboard

// ownFacts are the single facts kwatch tells about itself, by the name the
// question model gives them. Each is taken from the documentation; change
// both together.
var ownFacts = map[string]string{
	"reg_how": "The installer registers your cluster: it sends a code to " +
		"your email, you type it, and the cluster is registered.",
	"reg_required": "Yes. kwatch needs a license to watch a cluster. Without a " +
		"key the pod runs but is not ready and does not watch.",
	"free_now": "Yes, kwatch is free during early access, and no credit card " +
		"is required.",
	"free_end": "You are told in your channel and by email before a cluster's " +
		"free period ends, and you are never charged unless you say " +
		"yes.",
	"license_multi": "No. One license runs one cluster, so each cluster " +
		"needs its " +
		"own.",
	"multi_install": "Yes, install one kwatch in each cluster. Each " +
		"watches only " +
		"its own cluster, and app.clusterName puts the cluster name " +
		"in its alerts.",
	"license_move": "Yes. Move or release a cluster at app.kwatch.dev or in the " +
		"installer's License menu, then use the license on the other " +
		"cluster.",
	"license_renew": "Yes. kwatch renews the license by itself about once a day.",
	"license_refused": "kwatch keeps watching for 7 more days and says so " +
		"in your " +
		"alert channels on day 0, 3 and 6. After that it stops " +
		"watching until the license is renewed.",
	"open_source": "kwatch is source available under the Elastic License 2.0. " +
		"You may use it free in your own clusters, read, change and " +
		"share the code, but not offer it as a hosted service or " +
		"remove license checks.",
	"install": "Run the installer: bash <(curl -fsSL " +
		"https://kwatch.dev/kwatch.sh). It walks you through the " +
		"cluster, your email and where alerts go.",
	"install_helm": "Yes. Get a key at app.kwatch.dev, then follow the " +
		"Helm chart " +
		"guide.",
	"requirements": "kwatch needs Kubernetes 1.23 or newer, on x86 or ARM, " +
		"including Raspberry Pi.",
	"update": "Run the installer again to upgrade, or use helm upgrade if " +
		"you installed with Helm.",
	"update_notice": "Yes. kwatch checks for a newer release at startup " +
		"and then " +
		"daily and tells your channels. upgrader.disableUpdateCheck: " +
		"true turns it off.",
	"uninstall": "Run helm uninstall kwatch --namespace kwatch, or use the " +
		"installer, which can also remove it.",
	"leftovers": "Helm uninstall keeps the state volume, kwatch's own Secrets " +
		"(license instance, dashboard, keys) and the KwatchConfig " +
		"CRD. Delete them yourself if you want nothing left.",
	"resources": "By default kwatch requests 100m CPU and 128Mi memory, with " +
		"limits of 500m CPU and 512Mi.",
	"disk": "kwatch keeps its state on a small volume, 2Gi by default, " +
		"capped at 512 MiB of stored data by default.",
	"replicas": "One pod watches, and by default it is the only one: " +
		"Kubernetes restarts it if it fails. Set standby.replicas " +
		"to 1 for a standby that takes over; the installer adds " +
		"one when you have two nodes.",
	"node_fail": "Kubernetes moves the pod to another node. With a standby " +
		"another pod takes over in under a minute; without one, " +
		"plan for about 7 to 8 minutes without monitoring.",
	"self_down": "Set heartbeatMonitor: kwatch pings your own monitoring on a " +
		"schedule, and that monitor alerts you when the pings stop.",
	"restart_open": "Nothing is announced again. kwatch restores open " +
		"incidents, " +
		"and after a gap of 5 minutes or more reports what changed " +
		"and crashed meanwhile.",
	"degraded": "Yes. When one of its parts stays degraded for 10 minutes, " +
		"kwatch sends one low-priority message to your channels, and " +
		"another when it is back to normal.",
	"permissions": "kwatch reads what it watches and never uses pods/exec or " +
		"nodes/proxy. It writes only its own Lease, state file and " +
		"named Secrets, plus permission self-checks.",
	"secrets_read": "By default yes: kwatch can read Secrets, to catch missing " +
		"references and expiring certificates. It keeps only hashes, " +
		"never values.",
	"secrets_off": "Yes. Set watch.secrets: false. kwatch then has no Secret " +
		"permission beyond its own, and checks that need Secrets " +
		"report they cannot verify.",
	"rbac_full": "Set rbac.mode: full to watch every resource, including " +
		"custom resources. The default least-privilege mode covers " +
		"the kinds kwatch understands.",
	"leaves": "Alerts go to your channels, kwatch.dev gets registration and " +
		"license data, and GitHub is asked for newer releases. Logs " +
		"are analyzed inside your cluster.",
	"kwatchdev_gets": "kwatch.dev gets your email and a hashed cluster ID at " +
		"registration, then daily the license ID, that hash, the " +
		"kwatch version and node count. Never names, logs or events.",
	"telemetry": "No. kwatch sends no usage stats. The old telemetry setting " +
		"is ignored.",
	"redaction": "Yes. Secrets, tokens and other credentials are redacted " +
		"before an alert is sent or shown. Private IP addresses are " +
		"shown.",
	"no_logs": "Yes. Set investigation.logs: false and kwatch reads no " +
		"container logs.",
	"questions_local": "Your question is read by the kwatch running in " +
		"your cluster, " +
		"and the answer comes from what it knows about that cluster.",
	"questions_what": "Ask what is broken and why, what changed, who is " +
		"affected, " +
		"how to fix it, current state, log lines, or memory and CPU " +
		"use.",
	"languages": "kwatch answers questions in English.",
	"what_is": "kwatch runs in your Kubernetes cluster, traces each failure " +
		"back to what started it, and sends one message: what broke, " +
		"why, what changed it, and what to do next.",
	"catches": "kwatch catches pod, node, workload, storage, network, " +
		"certificate and control plane failures, and reads tools such " +
		"as Argo CD, Flux and cert-manager. No rules to write.",
	"no_rules": "No. The checks are built in, so there are no alert rules to " +
		"write.",
	"cause_how": "kwatch follows the failure upstream through what depends on " +
		"what, and keeps only suspects that are broken or changed " +
		"just before it.",
	"cause_unknown": "When the evidence doesn't settle it, kwatch says so. The " +
		"issue page lists what was checked and found fine, and what " +
		"could not be checked.",
	"cause_wrong": "Yes, it can be wrong. It names a cause only with evidence, " +
		"which the issue page shows, so you can check it.",
	"what_changed": "Yes. kwatch records changes and who or which tool " +
		"made them, " +
		"and shows what changed just before a failure.",
	"app_answers": "Not by default. It reads what Kubernetes reports, such as " +
		"probes, events and states. You can list HTTP targets under " +
		"activeProbeMonitor to check their answers.",
	"ext_db": "Yes, when your pods' errors point to it. With " +
		"activeProbeMonitor.autoDependencies it also probes public " +
		"endpoints pods are configured to call; private addresses are " +
		"never dialled.",
	"traffic": "kwatch is not a traffic monitor. It only reads failed " +
		"request counts and timings from ingress and gateway metrics " +
		"when they exist.",
	"costs": "No. kwatch does not read costs.",
	"security_scan": "No. kwatch does not scan for vulnerabilities or check " +
		"compliance.",
	"forecast": "No. kwatch reports what is happening now, not what will " +
		"happen.",
	"argocd": "Yes. kwatch reads which workloads each Argo CD application " +
		"manages, the commits it deployed and whether it is failing.",
	"flux": "Yes. kwatch reads Flux Kustomizations, HelmReleases and " +
		"sources, including what each one deployed.",
	"certs": "Yes. It catches expired, expiring and invalid TLS " +
		"certificates. Certificates nothing renews are reported 14 " +
		"days before they end by default.",
	"other_tools": "Yes. It reads tools such as cert-manager, External Secrets, " +
		"KEDA and Karpenter, read-only, when they are installed.",
	"prometheus": "Yes, as evidence. kwatch can read a Prometheus-compatible " +
		"backend, such as memory before an OOM kill or CPU " +
		"throttling. It is optional.",
	"replace_prom": "No. Keep your metrics. kwatch says what caused a " +
		"problem and " +
		"what to do, and needs neither Prometheus nor Grafana.",
	"alertmanager": "Yes. kwatch can receive Alertmanager's webhook and " +
		"use each " +
		"alert as evidence. The receiver is off by default " +
		"(alertmanager.enabled, port 8062).",
	"clouds": "kwatch runs on any Kubernetes 1.23 or newer and needs no " +
		"cloud provider API.",
	"mcp": "Yes. kwatch has a read-only MCP endpoint, so Cursor or " +
		"another MCP client can ask about an incident and its " +
		"evidence.",
	"destinations": "More than 50, including Slack, Discord, Teams, email, " +
		"PagerDuty, Telegram and webhooks. Set them under alert in " +
		"the configuration or in the installer.",
	"slack": "Yes. Use a Slack webhook URL, or a bot token with a channel " +
		"to get each incident as a thread.",
	"discord": "Yes. Set alert.discord.webhook to a Discord webhook URL from " +
		"your channel settings.",
	"teams": "Yes. Microsoft Teams is supported, including Teams Workflow.",
	"email": "Yes. Email works through your SMTP server, or AWS SES, " +
		"SendGrid, Mailgun or Resend.",
	"pagerduty": "Yes. Set alert.pagerduty with a routing key. Urgent " +
		"incidents page, and the alert resolves when the problem is " +
		"fixed.",
	"telegram": "Yes, Telegram is a supported destination.",
	"tickets": "Yes. GitHub, GitLab, Gitea, Jira, ClickUp and ServiceNow get " +
		"one issue per incident, updated and closed or commented on " +
		"resolve.",
	"sms": "Yes. Twilio, Vonage, Plivo and MessageBird send SMS, and " +
		"Pushover, ntfy and Gotify send push messages.",
	"webhook": "Yes. The custom webhook sends the whole message as JSON; n8n " +
		"and Zapier work the same way.",
	"multi_dest": "Yes. You can enable as many as you like, and each gets every " +
		"alert unless you give it routes.",
	"routing": "Yes. Give a destination routes by namespaces, severities, " +
		"reasons or owners, and it gets only matching incidents.",
	"owner_route": "Yes. Label or annotate a workload or namespace with " +
		"kwatch.dev/owner, and give a destination a route for that " +
		"owner.",
	"test_msg": "Run kwatch test-alert in the kwatch pod. It sends a test " +
		"message to every destination, or one with --provider.",
	"no_message": "Run kwatch test-alert in its pod to test destinations. Each " +
		"issue's page shows which messages went out for it.",
	"low_digest": "Low problems are not sent one by one. A digest every 30 " +
		"minutes lists the low-priority problems that opened or " +
		"resolved.",
	"repeats": "You get one message per cause, an update only when something " +
		"new is true, and one more when it is resolved.",
	"reminders": "An open incident gets a \"still open\" update about once a " +
		"week; an urgent page is repeated after 6 hours, then weekly.",
	"coming_back": "A failure that keeps coming back is said once in its thread " +
		"and then falls to the digest, with later returns as short " +
		"thread updates. Pages are not lowered this way.",
	"grouping": "Yes. Failures with one cause, such as a shared database that " +
		"is down, are folded into one incident that names the " +
		"affected workloads.",
	"hourly": "Each destination gets at most 60 new conversations an hour " +
		"by default; the rest go into one overflow digest. Urgent " +
		"pages are never folded.",
	"mute_time": "Annotate the workload or namespace with " +
		"kwatch.dev/maintenance-until and an end time such as " +
		"2027-01-31T08:00:00Z.",
	"mute_forever": "Add a rule under silences, by namespace, reason, pod name, " +
		"container or node.",
	"maintenance": "Annotate the object or namespace with " +
		"kwatch.dev/maintenance: \"true\" while you work on it. " +
		"Problems still there when you remove it are announced then.",
	"acknowledge": "Annotate the object with kwatch.dev/ack, for example: " +
		"kubectl annotate deploy/api kwatch.dev/ack=\"looking into " +
		"it\". Reminders stop, and news and the resolve still come.",
	"severity": "Urgent incidents page, Needs attention ones notify, and Low " +
		"ones go to a digest. Quiet is the fourth level in the " +
		"dashboard.",
	"severity_change": "Yes. Use severityByReason or severityByOwnerKind " +
		"to make " +
		"incidents louder or quieter.",
	"nonprod": "Set app.environment: non-production. Nothing in that cluster " +
		"pages; such incidents arrive as Needs attention.",
	"resolved": "Yes. You get a resolve message, and after 30 healthy minutes " +
		"a \"Fix confirmed\" in the same thread on Slack with a bot " +
		"token, email and ticket tools.",
	"namespaces": "List them under namespaces, or exclude with \"!name\". By " +
		"default all namespaces are delivered.",
	"thresholds": "certExpiryDays (default 14) and oldProblemDays (default 30) " +
		"are settings. Severity can be changed by reason or owner " +
		"kind.",
	"settings_file": "Settings are in config.yaml. With Helm put them " +
		"under config " +
		"in your values; the installer menus also change them.",
	"creds": "Put every credential in a Kubernetes Secret and reference it " +
		"as ${file:/path}. kwatch rejects plain credentials in " +
		"config.yaml.",
	"cluster_name": "Set app.clusterName. It appears in alerts so you " +
		"know which " +
		"cluster they come from.",
	"dashboard_enable": "The dashboard is off by default. Enable it with the " +
		"installer's Dashboard menu, or set dashboard.enabled=true in " +
		"the chart.",
	"dashboard_open": "Port-forward the service whose name ends in " +
		"\"-dashboard\" " +
		"on port 8061, then open http://localhost:8061.",
	"dashboard_password": "It is in the Secret <release>-dashboard, key " +
		"password. The " +
		"installer's Dashboard menu can also show your access link " +
		"and password.",
	"dashboard_share": "Yes, over https only: put it behind a proxy or Ingress " +
		"listed in dashboard.trustedProxies, or let kwatch serve TLS " +
		"itself.",
	"sso": "Yes. It supports OpenID Connect (Google, Entra ID, Okta, " +
		"Keycloak and others), GitHub, or an authenticating proxy you " +
		"already run.",
	"dashboard_readonly": "No. The dashboard is read-only: everyone " +
		"allowed in sees the " +
		"same view and changes nothing.",
	"dashboard_phone": "Yes, the dashboard works on a phone. On iPhone or " +
		"iPad, add " +
		"it to the Home Screen to get browser alerts.",
	"browser_alerts": "Yes. Turn on Browser alerts on the dashboard's " +
		"Settings page " +
		"for Urgent and Needs attention issues, and send a test " +
		"notification there.",
	"history": "Resolved incidents, changes and the timeline are kept 7 " +
		"days, and evidence such as log excerpts 30 days.",
	"history_upgrade": "Yes. State stays on the volume, and upgrades " +
		"migrate it. " +
		"Only if it cannot be migrated is it set aside and started " +
		"fresh.",
	"state_where": "In a state file on a volume mounted at /var/lib/kwatch " +
		"inside your cluster. No external database is needed.",
	"old_metrics": "No. kwatch keeps no old metrics, only usage peaks for the " +
		"last 24 hours. It can read history from your Prometheus.",
	"air_gap": "No. A cluster with no way out cannot register. kwatch needs " +
		"api.kwatch.dev on port 443, directly or through a proxy.",
	"offline_time": "It keeps watching until its license lease ends, " +
		"about 60 to " +
		"90 days after the last contact while kwatch is free, and " +
		"warns your channel before stopping.",
	"proxy": "Yes. Set app.proxyURL, and app.caBundlePath if the proxy " +
		"re-signs TLS, and allow HTTPS to api.kwatch.dev.",
	"acts": "No. kwatch never restarts, fixes or changes anything in the " +
		"cluster. It gives the cause and the command that fixes it, " +
		"and you run it.",
	"support": "Use app.kwatch.dev/help, open a GitHub issue, or join the " +
		"Discord server.",
}
