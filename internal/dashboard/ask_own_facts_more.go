package dashboard

import "maps"

func init() { maps.Copy(ownFacts, ownFactsMore) }

// ownFactsMore goes on from ownFacts with the details people ask for when
// they install, set up and use kwatch.
var ownFactsMore = map[string]string{
	"private_registry": "Copy ghcr.io/abahmed/kwatch:v<version> to your " +
		"registry, " +
		"for example with skopeo copy --all, then install the " +
		"Helm chart with image.repository set to your mirror.",
	"settings_keep": "Yes. The installer keeps your settings and data on " +
		"upgrade, and backs up the configuration first. With " +
		"Helm, pass your values again.",
	"config_reload": "Yes. kwatch reads config.yaml at start, so restart it " +
		"after editing by hand. The installer does this for you, " +
		"and KwatchConfig changes restart kwatch automatically.",
	"rollback": "Run helm rollback kwatch --namespace kwatch for a Helm " +
		"install. To leave a new major version, you can also run " +
		"the installer and install the release you had.",
	"upgrade_impact": "No, upgrading replaces only kwatch's own pods, never " +
		"your workloads. One replica has a short monitoring gap; " +
		"with a standby, the old pods keep watching until a new " +
		"one takes over.",
	"install_where": "Run it on any computer where kubectl is connected to " +
		"your cluster and curl is installed, not inside a pod. It " +
		"asks which context to manage if you have several.",
	"install_no_helm": "Yes. The installer needs only kubectl and curl. Without " +
		"Helm it applies plain manifests; when Helm is available " +
		"it lets you pick either.",
	"install_rights": "You need permission to install resources in a namespace, " +
		"plus to create a CRD and cluster RBAC. A cluster admin " +
		"has this.",
	"helm_values": "Only a license key: set license.existingSecret to a " +
		"Secret with the key license-key. The chart fails to " +
		"render without a key.",
	"gitops_install": "Yes. Point an Argo CD Application or a Flux HelmRelease " +
		"at chart kwatch from https://kwatch.dev/charts, with " +
		"license.existingSecret naming a Secret you create.",
	"install_namespace": "In the kwatch namespace by default. To use " +
		"another, set " +
		"KWATCH_NAMESPACE when you run the installer.",
	"release_notes": "Read RELEASES.md in the kwatch repository or the " +
		"releases page at github.com/abahmed/kwatch/releases.",
	"install_stuck": "Run kubectl describe pod -n kwatch -l app=kwatch and " +
		"kubectl logs -n kwatch deployment/kwatch. If Pending, " +
		"also check the volume claim: kubectl describe pvc -n " +
		"kwatch kwatch-data.",
	"email_missing": "Check spam and try again later, or write to " +
		"support@kwatch.dev. A code works for 10 minutes, and " +
		"pressing Enter on an empty line sends it again after 60 " +
		"seconds.",
	"key_paste": "Run the installer, open License and choose Paste a key. " +
		"Keys come from app.kwatch.dev.",
	"license_menu": "Run bash <(curl -fsSL https://kwatch.dev/kwatch.sh) " +
		"again and choose License. It can register the cluster, " +
		"take a pasted key or sign out.",
	"cluster_limit": "During early access, up to 20 clusters per company with " +
		"a work email and 5 with a personal email. You can ask " +
		"for more from your account.",
	"team_accounts": "No. Alerts reach everyone in your channels, and " +
		"teammates can open the dashboard with its shared " +
		"password, or their own accounts if you set up single " +
		"sign-on.",
	"health_check": "Run the installer and choose View status, or open the " +
		"dashboard's kwatch health page. /readyz on port 8060 " +
		"succeeds only when monitoring is ready.",
	"own_logs": "Run kubectl logs -n kwatch deployment/kwatch, or choose " +
		"View recent logs in the installer.",
	"restart_gap": "kwatch is not watching while it is down. It then " +
		"restores open incidents and records changes made " +
		"meanwhile, but Kubernetes Events that expired in the gap " +
		"are lost.",
	"cluster_load": "By default its pod is limited to 500m CPU and 512Mi " +
		"memory, and it follows the cluster with watches, " +
		"changing none of your workloads.",
	"api_outage": "If the API server is away long enough to cost kwatch its " +
		"state lock, it stops sending, rejoins when it returns " +
		"and then sends queued alerts. Meanwhile only your " +
		"heartbeat monitor can warn you.",
	"need_metrics": "No. kwatch alerts without metrics-server or Prometheus. " +
		"It reads usage from each node's kubelet, and those tools " +
		"only add evidence when present.",
	"watch_scope": "No, kwatch always watches every supported resource. " +
		"namespaces and namespaceSelector only filter which " +
		"incidents are delivered to you.",
	"log_level": "kwatch has no log level setting in config.yaml. It uses " +
		"klog, whose -v flag raises detail; " +
		"KWATCH_LOG_FORMAT=json changes only the format.",
	"config_check": "Run kubectl -n kwatch exec deploy/kwatch -- kwatch lint. " +
		"Add --strict to reject unknown keys and --check to test " +
		"provider credentials.",
	"unknown_setting": "An unknown key does not stop startup: kwatch logs a " +
		"warning naming its line and path. Some invalid values, " +
		"such as a bad app.proxyURL, do stop it.",
	"time_zone": "Times in alerts are in UTC, and kwatch has no setting to " +
		"change that. weeklySummary.timezone only sets when the " +
		"weekly summary is sent.",
	"alert_language": "No. kwatch has no language setting for alerts; they are " +
		"written in English.",
	"alert_delay": "About 15 seconds for urgent problems and 75 seconds for " +
		"others, so related failures arrive as one message. " +
		"kwatch has no setting to change this.",
	"restart_limit": "A running, recently restarted container is reported from " +
		"5 restarts, or 3 when killed for memory. kwatch has no " +
		"setting for these; waiting states like CrashLoopBackOff " +
		"are reported separately.",
	"alert_logs": "Yes, alerts can quote up to five relevant log lines, " +
		"redacted. To turn log reading off, set " +
		"investigation.logs: false.",
	"settings_docs": "See docs.kwatch.dev/general-configuration for every " +
		"setting, and the chart's values.yaml for Helm values.",
	"clusterrole_verbs": "Mostly list and watch, get on a few things such as " +
		"pods/log and nodes, and create only on " +
		"selfsubjectaccessreviews. No update, patch or delete on " +
		"your resources.",
	"fewer_alerts": "Narrow what is delivered: \"namespaces\", \"reasons\" or " +
		"\"silences\" in the settings, or give a destination " +
		"\"routes\" with only the severities you want.",
	"why_again": "One cause should make one message. It repeats only for " +
		"news, a reminder (a page after 6 hours, then weekly) or " +
		"a return after recovery. The issue's Alerts tab lists " +
		"each send.",
	"noisy_top": "Yes. The dashboard Overview has \"Noisiest this week\": up " +
		"to five failures that sent the most messages in the last " +
		"7 days, with advice.",
	"same_problem": "kwatch folds failures with one cause into one incident. " +
		"The issue page shows what it affects, and messages say " +
		"\"Caused by\" when a problem comes from another one.",
	"export_api": "kwatch has no CSV or PDF export. Scripts can read " +
		"incidents and timelines as JSON from the dashboard API, " +
		"GET /api/incidents, with the token from the " +
		"<release>-dashboard Secret.",
	"close_manual": "No. kwatch has no button or command to close an incident " +
		"by hand. It resolves by itself once the failure is gone " +
		"and stays healthy.",
	"add_note": "Annotate the failing object with kwatch.dev/ack, for " +
		"example kubectl annotate deploy/api " +
		"kwatch.dev/ack=\"restart planned\". kwatch quotes the note " +
		"in the thread, up to 200 bytes.",
	"urgency_seen": "Look at the message's emoji: 🔴 page, look now; 🟠 " +
		"something failed, look soon; 🟡 low, can wait. The " +
		"dashboard says Urgent, Needs attention or Low.",
	"message_parts": "The first lines say what failed, where and what changed. " +
		"Then come the error, a \"Fix\" with any command, and " +
		"\"Proof\", the evidence. The issue page shows more.",
	"short_outage": "A failure that recovers before kwatch sends, within " +
		"about 75 seconds (15 for pages), makes no message. The " +
		"dashboard shows such incidents as \"Settled on its own\".",
	"missed_check": "Check that the namespace or reason is not filtered by " +
		"\"namespaces\", \"reasons\" or \"silences\", and no " +
		"maintenance annotation holds it. Then run kwatch " +
		"test-alert in the kwatch pod.",
	"who_told": "Open the issue's Alerts tab: \"Who was alerted\" lists the " +
		"first alert, updates and resolve, with the channel, time " +
		"and whether each send worked.",
	"quiet_or_broken": "Open the dashboard's kwatch page: it says whether " +
		"kwatch " +
		"is working, what it can see and whether alerts get out. " +
		"kwatch test-alert checks your destinations.",
	"delivery_retry": "Yes. Timeouts, server errors and rate limits are retried " +
		"for up to 24 hours; permanent rejections are not. See " +
		"failures on the kwatch page under \"Where alerts go\".",
	"quiet_hours": "No. kwatch has no quiet hours or time-of-day rules. You " +
		"can hold one workload until a set time with the " +
		"kwatch.dev/maintenance-until annotation, or silence it " +
		"with \"silences\".",
	"silenced_now": "kwatch has no list of what is silenced. Check \"silences\" " +
		"in the settings and the kwatch.dev/maintenance and " +
		"maintenance-until annotations on your workloads and " +
		"namespaces.",
	"unmute": "Remove what holds them back: delete the rule under " +
		"\"silences\", or remove the annotation, for example " +
		"kubectl annotate deployment/checkout -n shop " +
		"kwatch.dev/maintenance- (and maintenance-until- if set).",
	"weekly_report": "Turn on \"weeklySummary.enabled\" and set " +
		"\"weeklySummary.channel\" to your email destination: one " +
		"message a week of what opened and resolved. kwatch has " +
		"no daily report.",
	"louder": "kwatch has no temporary or per-workload boost. " +
		"\"severityByReason\" and \"severityByOwnerKind\" make " +
		"incidents louder by reason or by kind, until you change " +
		"the setting back.",
	"change_dest": "Run the installer and choose \"Edit notification " +
		"providers\". It changes the email recipient " +
		"(alert.email.to, a comma-separated list is allowed) or " +
		"replaces a rotated Slack webhook.",
	"templates": "\"templates\" maps a reason to a Go text/template using " +
		".Message and .Text, for plain-text providers only. The " +
		"custom webhook sends structured JSON, which templates do " +
		"not change.",
	"escalation": "No. kwatch has no escalation to another person when " +
		"nobody acknowledges. An open page is repeated after 6 " +
		"hours, then weekly. Your pager tool can escalate.",
	"opsgenie": "Yes. Set alert.opsgenie.apiKey (region \"eu\" if needed). " +
		"Each incident opens an Opsgenie alert, which is closed " +
		"when the incident resolves.",
	"program": "A program. Your questions are answered by kwatch from " +
		"what it reads in your cluster; no person is on the other " +
		"end.",
	"typos": "Usually yes. It corrects many spelling mistakes in " +
		"longer words. Write in English; short plain questions " +
		"work best, and naming the workload helps.",
	"multi_dash": "No. kwatch has no combined view of several clusters. " +
		"Each install has its own dashboard showing only its " +
		"cluster.",
	"which_cluster": "The cluster where this kwatch is installed. The " +
		"dashboard's side bar and browser tab name it; set " +
		"app.clusterName if no name shows.",
	"dash_not_open": "Check that the dashboard is enabled (it is off by " +
		"default), that your port-forward to port 8061 is still " +
		"running, and that a shared dashboard is opened over " +
		"https.",
	"readonly_access": "Share the dashboard over https; it is read-only. With " +
		"single sign-on, list the person under " +
		"dashboard.auth.allow. Otherwise they need the dashboard " +
		"password.",
	"internet": "Not by default. Its Service is only inside the cluster. " +
		"It is reachable from outside only if you share it " +
		"through an Ingress, load balancer or similar.",
	"sign_out": "Click \"Sign out\" in the side bar. Sessions also end " +
		"after 12 hours. Behind an authenticating proxy, sign out " +
		"through the proxy instead.",
	"who_changes": "Whoever can change kwatch's installation in the cluster, " +
		"with the installer or Helm. The dashboard is read-only, " +
		"so signing in there lets nobody change settings or " +
		"destinations.",
	"confidence": "The issue page says \"likely cause\" or \"possible cause\", " +
		"and says when the cause is not found. Its Proof tab " +
		"shows the evidence and what kwatch checked.",
	"wrong_answer": "Check the evidence on the issue's Proof tab and trust " +
		"what your cluster shows. To report it, open a GitHub " +
		"issue or use app.kwatch.dev/help. kwatch has no " +
		"correction button.",
	"detect_speed": "kwatch watches changes as Kubernetes reports them, then " +
		"waits briefly to group findings: about 75 seconds before " +
		"the first message, 15 for urgent ones.",
	"read_from": "From what Kubernetes in your cluster reports: object " +
		"states, events, exit codes, probes and logs, plus the " +
		"change history kwatch records and tools it finds " +
		"installed.",
	"uninstall_history": "Only if you ask. helm uninstall keeps the state " +
		"volume " +
		"with the history. The installer offers to keep it or to " +
		"remove everything, including the incident history.",
	"old_messages": "Open the issue and its Alerts tab: \"What we sent\" shows " +
		"the message text. Resolved incidents stay for 7 days by " +
		"default; your chat channel keeps its own history.",
	"silence_audit": "No. kwatch does not record who silenced something. " +
		"Silences are settings or annotations, and Kubernetes " +
		"records the tool that wrote them, not the person.",
	"blind_spots": "It judges what Kubernetes reports, so wrong results from " +
		"an app that looks healthy go unseen. The dashboard's " +
		"kwatch page shows what it cannot read in your cluster.",
	"sub_minute": "They can be seen, but may not be sent: a failure that " +
		"recovers within the wait (about 75 seconds, 15 for " +
		"pages) closes without a message.",
	"latency": "Not in general. For HTTP targets you list under " +
		"activeProbeMonitor.http, you can set latencyWarningMs " +
		"and latencyCriticalMs limits.",
	"kubectl_cmd": "Open the issue in the dashboard: it offers commands to " +
		"copy, such as the describe command for affected objects " +
		"and fix commands when there is one.",
	"price_later": "The price after early access is not announced yet. You " +
		"are told before a cluster's free period ends, and you are " +
		"never charged unless you say yes.",
	"uninstall_apps": "No. Uninstalling removes only what belongs to kwatch. " +
		"It never touches your own workloads.",
}
