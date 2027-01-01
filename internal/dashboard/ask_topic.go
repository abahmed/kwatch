package dashboard

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// topic is a thing a question can name that the kind of fact alone does
// not tell: "why is nothing scheduled" and "why is it slow" both ask what
// is wrong. Where the answer does not speak of it, topicFact does.
type topic struct {
	words *regexp.Regexp
	// tell is the fact, or "" when there is none to tell; nil for what
	// kwatch does not read.
	tell func(asked, inventory.Reader) string
	// unread is what kwatch says it does not read, for a nil tell.
	unread string
	// alone replaces the answer, whatever kind of fact was read.
	alone bool
	// only limits it to one kind of fact.
	only string
}

// says is a topic whose answer is always the same.
func says(text string) func(asked, inventory.Reader) string {
	return func(asked, inventory.Reader) string { return text }
}

var topics = []topic{
	{words: regexp.MustCompile(`\bwhat (?:can|do|could) ?(?:you|kwatch)?` +
		` ?(?:not|n[o']t|cant|can't) \w+|\bwhat can't (?:you|kwatch)\b`),
		alone: true, tell: says("kwatch changes nothing in the cluster. It " +
			"does not measure traffic, costs, response times or what users do " +
			"inside an app, and it does not predict")},
	{words: regexp.MustCompile(`\b(?:how long|how many days|does|do)\b.*` +
		`\b(?:kwatch|you)\b.*\b(?:keep|store|retain)\b (?:\w+ ){0,2}(?:logs?|` +
		`history|data|issues?|events?|releases?|for|them|it)\b|` +
		`\bretention\b`), alone: true,
		tell: says("kwatch keeps issues and releases for 7 days, and log " +
			"lines only with an issue")},
	{words: regexp.MustCompile(`^(?:please |can you |could you |pls )*` +
		`(?:restore|bring back)\b`), alone: true, tell: says("kwatch changes " +
		"nothing in the cluster and keeps no copy of an object, so it can't " +
		"restore one")},
	{words: regexp.MustCompile(`\b(?:do|does|will|did) (?:you|kwatch) (?:\w+ )?` +
		`(?:restart|fix|heal|delete|scale|change|roll ?back|repair)\w*\b`),
		alone: true, tell: says("No. kwatch only reads the cluster and " +
			"changes nothing in it")},
	{words: regexp.MustCompile(`\b(?:drain\w*)\b.*\bnodes?\b|\b(?:runs?|` +
		`running|scheduled|is|whats|what's) (?:\w+ )?on (?:\w+ )?nodes?\b|` +
		`\bnodes?\b.*\b(?:runs|running|was) on it\b`), tell: asked.onNodes},
	{words: regexp.MustCompile(`\bdisks?\b|\bstorage\b`),
		only: "metrics", tell: asked.diskNow},
	{words: regexp.MustCompile(`\bbacklogs?\b|\bconsumers?\b|\bmessages\b.*` +
		`\b(?:waiting|stuck|queued?|behind)\b|\bqueue (?:depth|length|size|` +
		`lag)\b`), unread: "queues or the messages in them"},
	{words: regexp.MustCompile(`\bregions?\b`), unread: "regions"},
	{words: regexp.MustCompile(`\bdebug (?:mode|level|logging)\b`),
		unread: "an app's own settings, such as a debug mode"},
	{words: regexp.MustCompile(`\bauto ?scalers?\b|\bhpas?\b`),
		tell: asked.scalers},
	{words: regexp.MustCompile(`\b(?:deleted|removed|lost)\b.*\b(?:restor\w*|` +
		`bring (?:it|them) back|get (?:it|them) back|recover(?:ed)?|undo)\b`),
		alone: true, tell: says("kwatch keeps no copy of an object, so it " +
			"can't restore one. Apply it again from Git, Helm or a backup")},
	{words: regexp.MustCompile(`\bknown (?:issue|bug)\b.*\bkwatch\b|` +
		`\bbug in kwatch\b`), alone: true, tell: says("kwatch can't tell " +
		"that: it does not read the list of its own bugs")},
	{words: regexp.MustCompile(`\bwhat should\b.*\bbe\b|\bright value\b|` +
		`\bbest (?:value|setting)\b`), tell: says("kwatch can't tell what a " +
		"setting should be, only what it is")},
	{words: regexp.MustCompile(`\btime ?line\b|\b(?:broke|failed|started|` +
		`happened|went down) first\b|\bfirst (?:thing|failure|to (?:break|` +
		`fail))\b|\bearliest\b`), alone: true, tell: asked.ordered},
	{words: regexp.MustCompile(`\bnon[- ]?technical\b|\bnot technical\b|` +
		`\bjargon\b|\bplain (?:words|english|language)\b|\bsimple (?:words|` +
		`terms|english)\b|\b(?:in )?one sentence\b`), alone: true,
		tell: asked.plainWords},
	{words: regexp.MustCompile(`\boom ?killed\b|\boom kill\w*\b`),
		only: "problems", tell: asked.killed},
	{words: regexp.MustCompile(`\bnodes?\b.*\b(?:not ?ready|cordon\w*|down|` +
		`unhealthy|pressure)\b`), tell: asked.nodesNow},
	{words: regexp.MustCompile(`\bhow (?:many|often)\b.*\brestart\w*\b|` +
		`\brestarts?\b.*\bcount\b`), tell: asked.restarts},
	{words: regexp.MustCompile(`\b(?:no|not|never|n[o']t|why) .*\b(?:alerts?|` +
		`messages?|notif\w+|pag(?:e|ed))\b.*\b(?:sent|send|get|got|come|` +
		`came|fired?|receiv\w*)\b|\b(?:not|n[o']t|never) (?:\w+ ){0,2}` +
		`(?:alerted|paged|notified)\b`), tell: asked.alerting},
	{words: regexp.MustCompile(`\b(?:who|which team|whom)\b.*\b(?:owns?|` +
		`owner|wake|call|contact|responsible|maintains?)\b|\bowner of\b`),
		tell: asked.ownerOf},
	{words: regexp.MustCompile(`\bpending\b|\b(?:nothing|not|n[o']t|un)` +
		`(?: \w+){0,2} ?schedul(?:ed|able|ing)\b`), tell: asked.pending},
	{words: regexp.MustCompile(`\b(?:stuck|hang\w*|still) (?:in |on )?` +
		`(?:delet\w+|terminat\w+)\b|\b(?:delet|terminat)ing\b`),
		tell: asked.deleting},
	{words: regexp.MustCompile(`\bkubelets?\b.*\b(?:versions?|old|skew)\b|` +
		`\bversions?\b.*\bkubelets?\b`), tell: asked.kubelets},
	{words: regexp.MustCompile(`\bsingle[- ](?:replicas?|pod)\b|\b(?:only|` +
		`just) (?:one|1|a single) (?:replica|copy|pod)\b`),
		tell: asked.single},
	{words: regexp.MustCompile(`\bscaled?\b.*\b(?:zero|0)\b|\b(?:zero|0) ` +
		`replicas\b`), tell: asked.atZero},
	{words: regexp.MustCompile(`\bpdbs?\b|\bdisruption budgets?\b`),
		tell: ofSelecting(kube.KindPDB, "disruption budget")},
	{words: regexp.MustCompile(`\bnetwork ?polic(?:y|ies)\b`),
		tell: ofSelecting(kube.KindNetworkPolicy, "network policy")},
	{words: regexp.MustCompile(`\bpvcs?\b|\bvolumes?\b`),
		tell: ofSubject(asked.volumesOf)},
	{words: regexp.MustCompile(`\b(?:certs?|certificates?|tls|not secure)\b`),
		tell: ofSubject(asked.certsOf)},
	{words: regexp.MustCompile(`\b(?:cron ?jobs?|jobs?|back-?ups?)\b`),
		tell: asked.jobs},
	{words: regexp.MustCompile(`\b(?:egress|ingress|network) (?:traffic|` +
		`bandwidth|usage)\b|\bnetwork (?:egress|ingress)\b|\bbandwidth\b`),
		unread: "network traffic"},
	{words: regexp.MustCompile(`\bimages?\b.*\bsign(?:ed|atures?)\b`),
		unread: "image signatures"},
	{words: regexp.MustCompile(`\bimages?\b.*\b(?:days?|weeks?|months?) old\b|` +
		`\bolder than\b.*\bimages?\b|\bimages?\b.*\bolder than\b`),
		unread: "the age of images"},
	{words: regexp.MustCompile(`\bthrottl\w+\b`), unread: "CPU throttling"},
	{words: regexp.MustCompile(`\bwho (?:has )?(?:restarted|deleted|changed|` +
		`scaled|deployed|edited|did)\b`), unread: "who made a change"},
	{words: regexp.MustCompile(`\bconnection pools?\b`),
		unread: "connection pools"},
	{words: regexp.MustCompile(`\b(?:staging|other cluster|another cluster)` +
		`\b.*\b(?:prod\w*|different|differences?|compared?)\b`),
		unread: "other clusters than this one"},
	{words: regexp.MustCompile(`\b(?:orders?|log ?ins?|log in|sign in)\b.*` +
		`\b(?:lost|users?|customers?|cant|can't|fail\w*|broke\w*|tickets?)` +
		`\b|\b(?:users?|customers?|cant|can't|lost)\b.*\b(?:orders|log ?in|` +
		`sign in)\b`), unread: "what users do inside an app"},
	{words: regexp.MustCompile(`\bslow\w*\b|\blatency\b`),
		unread: "response times"},
}

// measuredUse is what kwatch does read of use.
var measuredUse = regexp.MustCompile(`\b(?:cpu|memory|ram|mem)\b`)

// leavesOut reports a topic the question names and the answer does not.
func (q asked) leavesOut(t topic, out *AskResponse) bool {
	about := out.facts[0]
	if t.only != "" && t.only != about || !t.words.MatchString(q.text) {
		return false
	}
	narrow := about == "logs" || about == "other" || about == "fix"
	return t.alone ||
		!narrow && !t.words.MatchString(strings.ToLower(out.Answer))
}

// topicFact adds the fact about the thing the question names, or says that
// kwatch does not read it, when the answer does not speak of it.
func (q asked) topicFact(out *AskResponse) {
	model := q.s.sources.model.Load()
	if model == nil || !out.Sure || len(out.facts) == 0 {
		return
	}
	for _, t := range topics {
		if !q.leavesOut(t, out) {
			continue
		}
		fact := "kwatch does not read " + t.unread
		if t.tell != nil {
			fact = t.tell(q, *model)
		}
		if fact == "" || t.tell == nil && out.facts[0] == "metrics" &&
			measuredUse.MatchString(q.text) {
			// "It is slow, what eats the CPU" asks for the CPU.
			continue
		}
		fact = sentence(fact)
		if t.alone {
			out.Answer, out.Command = fact, ""
			return
		}
		if out.facts[0] == "problems" || t.tell == nil &&
			q.subject.name != "" {
			// What is wrong stays: it may be the reason.
			fact += " " + out.Answer
		}
		out.Answer = fact
		return
	}
	q.aboutSymptom(out)
}

func ofSubject(
	tell func(asked, inventory.Reader, inventory.EntityID) string,
) func(asked, inventory.Reader) string {
	return func(q asked, m inventory.Reader) string {
		if q.subject.name == "" {
			return ""
		}
		for _, id := range q.subject.ids {
			if fact := tell(q, m, id); fact != "" {
				return q.subject.label() + ": " + fact
			}
		}
		return ""
	}
}

// ofSelecting names the objects of a kind that select the subject's pods.
func ofSelecting(
	kind inventory.Kind, name string,
) func(asked, inventory.Reader) string {
	return ofSubject(func(
		_ asked, m inventory.Reader, id inventory.EntityID,
	) string {
		pods := incident.PodsOf(m, id, nil)
		if len(pods) == 0 {
			return ""
		}
		var names []string
		for _, by := range selecting(m, pods[0], kind) {
			names = append(names, by.Name)
		}
		if len(names) == 0 {
			return "no " + name + " covers it"
		}
		return name + " " + strings.Join(names, ", ")
	})
}

// alerting says that no destination is set, the plainest reason for a
// message that never came.
func (q asked) alerting(inventory.Reader) string {
	if report, ok := q.s.selfReport(); ok && report.Alerting != "" {
		return "No alert destination is set, so kwatch sends no messages. " +
			"The setting \"alert\" adds one, such as Slack, Teams or email"
	}
	return ""
}

func (q asked) ownerOf(m inventory.Reader) string {
	if q.subject.name == "" {
		return ""
	}
	for _, id := range q.subject.ids {
		if e, ok := m.Entity(id); ok {
			if owner := text(e, kube.AttrOwner); owner != "" {
				return "The owner of " + q.subject.label() + " is " + owner
			}
		}
	}
	return q.subject.label() + " has no owner set (the label or " +
		"annotation " + kube.OwnerKey + ")"
}

// those lists the objects of the kinds that pass, or says there is none.
func (q asked) those(
	m inventory.Reader, none, some string,
	pass func(inventory.Entity) bool, kinds ...inventory.Kind,
) string {
	var names []string
	for _, kind := range kinds {
		for _, e := range q.within(m, kind) {
			if pass(e) {
				names = append(names, string(kind)+" "+spaced(e.ID))
			}
		}
	}
	if len(names) == 0 {
		return none
	}
	slices.Sort(names)
	return some + ": " + strings.ReplaceAll(listed(names), ";", ",")
}

func (q asked) pending(m inventory.Reader) string {
	return q.those(m, "No pod is pending now", "Pending pods",
		func(e inventory.Entity) bool {
			return text(e, kube.AttrPhase) == "Pending"
		}, kube.KindPod)
}

func (q asked) deleting(m inventory.Reader) string {
	return q.those(m, "Nothing kwatch reads is being deleted now",
		"Being deleted", func(e inventory.Entity) bool {
			return flag(e, kube.AttrDeleting)
		}, kube.KindPod, kube.KindNamespace, kube.KindPVC,
		kube.KindDeployment, kube.KindStatefulSet)
}

var scaledKinds = []inventory.Kind{kube.KindDeployment, kube.KindStatefulSet}

func (q asked) single(m inventory.Reader) string {
	return q.those(m, "No workload is set to one replica",
		"Set to one replica", func(e inventory.Entity) bool {
			return number(e, kube.AttrReplicas) == 1
		}, scaledKinds...)
}

func (q asked) atZero(m inventory.Reader) string {
	zero := func(e inventory.Entity) bool {
		_, ok := e.Attribute(kube.AttrReplicas)
		return ok && number(e, kube.AttrReplicas) == 0
	}
	if q.subject.name == "" {
		return q.those(m, "No workload is scaled to zero", "Scaled to zero",
			zero, scaledKinds...)
	}
	for _, id := range q.subject.ids {
		if e, ok := m.Entity(id); ok && slices.Contains(scaledKinds, id.Kind) {
			return fmt.Sprintf("%s is set to %.0f replicas",
				q.subject.label(), number(e, kube.AttrReplicas))
		}
	}
	return ""
}

func (q asked) kubelets(m inventory.Reader) string {
	var found []string
	for _, id := range m.Entities(kube.KindNode) {
		if e, ok := m.Entity(id); ok {
			if v := text(e, kube.AttrKubelet); v != "" {
				found = append(found, id.Name+" "+v)
			}
		}
	}
	if len(found) == 0 {
		return ""
	}
	slices.Sort(found)
	server, _ := m.Entity(kube.APIServer)
	said := "Kubelets: " + strings.ReplaceAll(listed(found), ";", ",")
	if v := text(server, kube.AttrServerVersion); v != "" {
		said += "; the control plane runs " + v
	}
	return said
}

// jobs says what kwatch sees of jobs: a backup or a nightly run is a
// CronJob or a Job when it is in the cluster at all.
func (q asked) jobs(m inventory.Reader) string {
	if q.subject.name != "" && slices.ContainsFunc(q.subject.ids,
		func(id inventory.EntityID) bool {
			return id.Kind == kube.KindJob || id.Kind == kube.KindCronJob
		}) {
		return ofSubject(asked.runsOf)(q, m)
	}
	var runs []string
	for _, e := range q.within(m, kube.KindCronJob) {
		runs = append(runs, spaced(e.ID)+" ("+q.runsOf(m, e.ID)+")")
	}
	failed := 0
	jobs := q.within(m, kube.KindJob)
	for _, e := range jobs {
		if number(e, kube.AttrFailed) > 0 {
			failed++
		}
	}
	if len(runs)+len(jobs) == 0 {
		return "kwatch sees no CronJob or Job in " + q.space()
	}
	said := fmt.Sprintf("%s in %s, %d with a failed run",
		plural(len(jobs), "jobs"), q.space(), failed)
	if len(runs) > 0 {
		slices.Sort(runs)
		said += "; CronJobs: " + listed(runs)
	}
	return said
}

// space is where within looks.
func (q asked) space() string {
	if q.subject.namespace != "" {
		return "namespace " + q.subject.namespace
	}
	return "the cluster"
}

// onNodes lists what runs on the node asked about, or on the only one.
func (q asked) onNodes(m inventory.Reader) string {
	nodes := m.Entities(kube.KindNode)
	var node inventory.EntityID
	for _, id := range nodes {
		if len(nodes) == 1 || slices.Contains(q.subject.ids, id) {
			node = id
		}
	}
	if node.Name == "" {
		return ""
	}
	var names []string
	pods := m.Related(node, inventory.RunsOn, inventory.Incoming)
	for _, pod := range pods {
		names = append(names, spaced(pod))
	}
	if len(names) == 0 {
		return ""
	}
	slices.Sort(names)
	return fmt.Sprintf("Node %s runs %s: ", node.Name,
		counted(len(names), "pod")) +
		strings.ReplaceAll(listed(names), ";", ",")
}

// diskNow says what kwatch knows of disks: only a node's own warning.
func (q asked) diskNow(m inventory.Reader) string {
	said := "kwatch does not measure disk use, only a node's own warning"
	var full []string
	nodes := q.nodes(m)
	for _, n := range nodes {
		if slices.Contains(n.pressure, "disk") {
			full = append(full, n.name)
		}
	}
	switch {
	case len(nodes) == 0:
		return said
	case len(full) == 0:
		return said + ". No node reports disk pressure now"
	}
	return said + ". Short of disk now: " + strings.Join(full, ", ")
}

// scalers tells every autoscaler, or the subject's.
func (q asked) scalers(m inventory.Reader) string {
	if q.subject.name != "" {
		return ofSubject(asked.scalerOf)(q, m)
	}
	var rows []string
	for _, e := range q.within(m, kube.KindHPA) {
		rows = append(rows, fmt.Sprintf("%s %.0f to %.0f", spaced(e.ID),
			max(number(e, kube.AttrMinReplicas), 1),
			number(e, kube.AttrMaxReplicas))+scalerNow(e))
	}
	if len(rows) == 0 {
		return "kwatch sees no autoscaler in " + q.space()
	}
	slices.Sort(rows)
	return "Autoscalers: " + listed(rows)
}
