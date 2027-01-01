package dashboard

import (
	"fmt"
	"slices"
	"strings"

	"github.com/abahmed/kwatch/internal/config"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/question"
	"github.com/abahmed/kwatch/internal/version"
)

// selfTopics are the exact things people ask about kwatch itself and its
// alerts. The names are those of the question file.
func selfTopics() map[string]topicAnswer {
	return map[string]topicAnswer{
		"self_health": only(asked.ownHealth),
		"self_what": only(says("kwatch watches this cluster and tells " +
			"what is wrong and why, what changed, who is affected and how " +
			"to fix it. It also tells the current state, log lines, and " +
			"memory and CPU use. It checks what Kubernetes reports, such " +
			"as probes, events and states, not the answers of your app. " +
			"It does not measure traffic or costs")),
		"self_acts": only(says("kwatch never restarts, fixes or changes " +
			"anything in the cluster. It tells the cause and the command " +
			"that fixes it, and you run it")),
		"self_install": only(asked.ownInstall),
		"self_licence": only(asked.licence),
		"self_privacy": only(says("Logs, events and the names of what runs " +
			"here go only to your own alert channels, with secrets " +
			"redacted. kwatch.dev gets your email, the license ID, a " +
			"hashed cluster ID, the kwatch version and the node count. " +
			"kwatch sends no usage stats, only reads the cluster and never " +
			"keeps the value of a secret")),
		"self_keeps": only(says("kwatch keeps issues and releases for 7 " +
			"days in its own state file, and log lines only with an issue. " +
			"It keeps no old metrics")),
		"self_clusters": only(says("One kwatch watches one cluster, the " +
			"one it is installed in. Each other cluster needs its own, and " +
			"the setting \"app.clusterName\" puts the cluster's name in " +
			"the alerts. \"kubectl config current-context\" shows which " +
			"cluster your kubectl uses")),
		"self_works_with": only(says("kwatch works with Argo CD and Flux, " +
			"and names the application and commit behind a change. It " +
			"takes alerts from Alertmanager. It does not replace " +
			"Prometheus or Grafana, which keep metrics and graphs, and " +
			"needs neither")),
		"self_dashboard": only(says("This is the dashboard. To open it " +
			"from your computer, forward port 8061 of the service whose " +
			"name ends in \"-dashboard\" and open http://localhost:8061. " +
			"The installer's Dashboard menu shares it or shows the " +
			"password")),
		"self_decides": only(says("kwatch reads what Kubernetes reports: " +
			"states, events, exit codes, probes and logs. It names a cause " +
			"only with evidence, which the issue page shows, so you can " +
			"check it. It can still be wrong and keeps no count of false " +
			"alarms")),
		"self_chat": only(says("You are talking to kwatch, a program, not " +
			"a person. It answers in English from what it reads in this " +
			"cluster. Try \"Is anything broken?\", \"What changed today?\" " +
			"or \"Why is checkout failing?\"")),
		"self_settings": only(says("kwatch is set through the values of " +
			"its Helm chart, under \"config\", or the installer's menus. " +
			"\"namespaces\" lists what it watches, and !name leaves one " +
			"out. The docs list every setting: https://docs.kwatch.dev")),
		"alert_mute":    only(asked.muting),
		"alert_where":   only(asked.destinations),
		"alert_watch":   only(asked.watchFor),
		"alert_missing": only(asked.missingAlert),
		"alert_many":    only(asked.grouping),
		"alert_meaning": topicAnswer{tell: asked.alertMeans},
		"alert_list":    first(asked.noDestination),
	}
}

func (q asked) noDestination(inventory.Reader) string {
	if report, ok := q.s.selfReport(); ok && report.Alerting != "" {
		return "No alert destination is set, so kwatch sends no messages"
	}
	return ""
}

func (q asked) ownHealth(m inventory.Reader) string {
	said := "kwatch is running: it is what answers you now"
	if none := q.noDestination(m); none != "" {
		said += ". " + none
	}
	return said
}

func (q asked) ownInstall(inventory.Reader) string {
	return "This is kwatch " + version.Short() + ". The installer " +
		"installs, updates and removes it: bash <(curl -fsSL " +
		"https://kwatch.dev/kwatch.sh)"
}

func (q asked) muting(inventory.Reader) string {
	what := "a workload"
	if q.subject.name != "" {
		what = q.subject.label()
	}
	return "kwatch can't mute from here. To hold back " + what +
		" for some time, annotate it with kwatch.dev/maintenance-until and " +
		"an end time such as 2027-01-31T08:00:00Z. To mute for good, add a " +
		"rule under the setting \"silences\", by namespace, reason or pod " +
		"name"
}

func (q asked) destinations(m inventory.Reader) string {
	how := "The setting \"alert\" holds the destinations, such as Slack, " +
		"Teams, email, PagerDuty or a webhook, and \"routes\" in each " +
		"picks the namespaces, severities or owners it gets"
	if none := q.noDestination(m); none != "" {
		return none + ". " + how
	}
	return how
}

func (q asked) watchFor(m inventory.Reader) string {
	said := "kwatch sends a message by itself when something it watches " +
		"fails, so there is no alert to write"
	if none := q.noDestination(m); none != "" {
		said += ". " + none + "; add one under the setting \"alert\""
	}
	return said
}

func (q asked) missingAlert(m inventory.Reader) string {
	const test = "To test the alerts, run \"kwatch test-alert\" in its pod"
	if none := q.noDestination(m); none != "" {
		return none + ". Add one under the setting \"alert\". " + test
	}
	return "A destination is set. The page of each issue shows which " +
		"messages went out for it. " + test
}

// alertMeans says that what is open is real now, and which is the most
// urgent.
func (q asked) alertMeans(inventory.Reader) string {
	open := q.open()
	if len(open) == 0 {
		return "Nothing " + strings.TrimSpace("is open now "+q.ofSubject()) +
			", so an earlier alert is over"
	}
	said := "It is real: still failing now. "
	if len(open) > 1 {
		said = fmt.Sprintf("%d problems are real and still open. The most "+
			"urgent: ", len(open))
	}
	return said + q.describe(open[0])
}

func (q asked) ofSubject() string {
	if q.subject.name == "" {
		return ""
	}
	return "for " + q.subject.label()
}

// ownTopic reports that the model read the question as one about kwatch's
// own license.
func ownTopic(kind question.Kind) bool {
	return kind.Topic == "self_licence" && kind.TopicLead >= topicLead
}

// licence tells a trouble with the license first, else how it works.
func (q asked) licence(inventory.Reader) string {
	var out AskResponse
	if q.ownLicense(&out) && q.licenseTrouble() {
		return out.Answer
	}
	return "kwatch is free during early access and " +
		"needs no credit card. A cluster is registered with an email " +
		"address in the installer, and its License menu registers, " +
		"renews or changes the license. kwatch renews it by itself " +
		"about once a day. Open it with: bash <(curl -fsSL " +
		"https://kwatch.dev/kwatch.sh)"
}

func (q asked) licenseTrouble() bool {
	return slices.ContainsFunc(q.s.blindSpots(),
		func(s BlindSpot) bool { return s.Part == "license" })
}

// grouping tells how many messages a problem makes, and how many problems
// are open now.
func (q asked) grouping(inventory.Reader) string {
	said := fmt.Sprintf("kwatch sends one message per "+
		"problem, then only when it changes or resolves. Each "+
		"destination gets at most %d new issues an hour, and a summary "+
		"of the rest (the setting \"hourlyBudget\")",
		config.DefaultHourlyBudget)
	if n := len(q.open()); n > 0 {
		said += fmt.Sprintf(". Open now: %s, each on its own",
			counted(n, "problem"))
	}
	return said
}
