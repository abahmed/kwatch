package dashboard

import (
	"fmt"
	"regexp"

	"github.com/abahmed/kwatch/internal/config"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/version"
)

// selfFacts are what kwatch tells about itself, by the part asked about.
// They are read only when the question is known to be about kwatch.
var selfFacts = []struct {
	about *regexp.Regexp
	text  string
}{
	{regexp.MustCompile(`\b(?:prometheus|alertmanager|grafana|datadog|` +
		`zabbix|nagios|robusta|differ\w*|instead)\b`),
		"kwatch reads the cluster itself and reports one problem with its " +
			"cause, without rules to write. Prometheus and Grafana keep " +
			"metrics and graphs, which kwatch does not"},
	{regexp.MustCompile(`\bnamespaces?\b`),
		"The setting \"namespaces\" lists the namespaces kwatch watches; " +
			"!name leaves one out. Without it kwatch watches all"},
	{regexp.MustCompile(`\b(?:keep\w*|store\w*|retention|history|how long|` +
		`old\w*|days?)\b`), "kwatch keeps issues and releases for 7 days, " +
		"and log lines only with an issue"},
	{regexp.MustCompile(`\b(?:silenc\w*|mut(?:e|ed|ing)|ignor\w*|noisy|` +
		`exclud\w*|snooz\w*)\b`), "The setting \"silences\" holds back " +
		"alerts by rule, and \"ignorePodNames\" and " +
		"\"ignoreContainerNames\" leave out pods and containers"},
	{regexp.MustCompile(`\b(?:slack|teams|telegram|discord|ntfy|e?mails?|` +
		`webhooks?|pagerduty|opsgenie|notif\w*|channels?|destinations?)\b`),
		"kwatch sends its alerts to the destinations under the setting " +
			"\"alert\", such as Slack, Teams, email or a webhook"},
	{regexp.MustCompile(`\b(?:how many|limit\w*|rate|spam\w*|flood\w*|` +
		`per hour)\b`), fmt.Sprintf("Each destination gets at most %d new "+
		"issues an hour, and a summary of the rest. The setting is "+
		"\"hourlyBudget\"", config.DefaultHourlyBudget)},
	{regexp.MustCompile(`\b(?:permissions?|access|rbac|secrets?|safe|` +
		`secur\w*|write|chang\w*|restart\w*|fix\w*|heal\w*|delet\w*|` +
		`data|sen[dt]\w*)\b`), "kwatch only reads the cluster: it changes " +
		"nothing in it and never reads the value of a secret"},
	{regexp.MustCompile(`\b(?:can(?:'?t| ?not)?|do(?:es)?(?:n'?t| not)?|` +
		`see|read|watch\w*|support\w*|know)\b`), "kwatch tells what is " +
		"wrong and why, what changed, who is affected, how to fix it, the " +
		"current state, log lines, and memory and CPU use. It does not read " +
		"traffic or costs, and it changes nothing"},
}

var ownVersion = regexp.MustCompile(`\b(?:versions?|updated?|upgraded?|` +
	`latest|outdated|release)\b`)

// aboutItself answers a question about kwatch as a tool.
func (q asked) aboutItself(inventory.Reader) string {
	if ownVersion.MatchString(q.text) {
		return "This is kwatch " + version.Short() + ". This box can't tell " +
			"whether a newer one is out"
	}
	for _, f := range selfFacts {
		if f.about.MatchString(q.text) {
			return f.text
		}
	}
	text, _ := q.problems()
	return "kwatch is running and answers from what it read last. " + text
}

// asksToAct answers an order. A single workload that can be named in a
// command is left to the answer that gives it.
func (q asked) asksToAct(inventory.Reader) string {
	if q.subject.name != "" && q.orders() {
		return ""
	}
	return "kwatch only reads the cluster and changes nothing in it, so it " +
		"can't do that for you"
}
