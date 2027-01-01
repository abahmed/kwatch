package dashboard

import (
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/question"
)

// topicLead is the lead from which the topic decides the answer.
const topicLead = .15

// factNear is how near a question must be to a single fact for that fact to
// be the whole answer.
const factNear = .45

// topicAnswer is what kwatch tells about one topic. An empty text leaves
// the question to the answer of its kind.
type topicAnswer struct {
	tell func(asked, inventory.Reader) string
	// then adds the answer of the kind: what is wrong may be the reason.
	then bool
}

func only(tell func(asked, inventory.Reader) string) topicAnswer {
	return topicAnswer{tell: tell}
}

func first(tell func(asked, inventory.Reader) string) topicAnswer {
	return topicAnswer{tell: tell, then: true}
}

func notRead(what string) topicAnswer {
	return first(says("kwatch does not read " + what))
}

// mentions answers with the open problems that speak of a symptom.
func mentions(topic string) topicAnswer {
	return topicAnswer{tell: func(q asked, _ inventory.Reader) string {
		return q.mentioning(topic)
	}}
}

// topicAnswers are the topics that need more than the answer of their
// kind. The names are those of the question file.
var topicAnswers map[string]topicAnswer

func init() {
	topicAnswers = map[string]topicAnswer{
		"first_last":     only(asked.ordered),
		"recovered":      only(asked.recovered),
		"plain_summary":  only(asked.plainWords),
		"flapping":       first(asked.restartsNow),
		"restarts":       only(asked.restartsNow),
		"oom":            first(asked.killedAndLimit),
		"image_pull":     mentions("image_pull"),
		"config_missing": mentions("config_missing"),
		"probe":          mentions("probe"),
		"eviction":       mentions("eviction"),
		"dns":            mentions("dns"),
		"connect":        mentions("connect"),
		"http_error":     mentions("http_error"),
		"permission":     only(asked.permissions),
		"quota":          first(asked.quotas),
		"tls":            first(asked.certificates),
		"config_changed": only(asked.configEdits),
		"pending":        first(asked.pendingAndTaints),
		"terminating":    first(asked.deleting),
		"slow":           notRead("response times"),
		"security":       first(asked.exposedToHost),
		"safe": first(says("kwatch can't decide whether that is safe, " +
			"only tell what is wrong now")),
		"who":      first(asked.whoDid),
		"rollback": only(asked.rollback),
		"do_it":    only(asked.asksToAct),
		"rollout":  only(asked.rolledOut),
		"images_old": first(says("kwatch does not know which image " +
			"versions are out of date")),
		"env": only(orNone(asked.envOf, "sets no environment variable "+
			"directly")),
		"limits":     only(ofSubject(asked.limitsOf)),
		"where":      only(asked.places),
		"on_node":    only(asked.onNodes),
		"node_state": only(asked.nodesAndTaints),
		"exposed":    only(asked.exposure),
		"netpol":     only(asked.netpols),
		"autoscaler": only(asked.scalers),
		"pdb":        only(asked.budgets),
		"volume":     first(asked.volumes),
		"jobs":       only(asked.jobs),
		"owner":      only(asked.ownerOf),
		"single":     only(asked.single),
		"created":    only(ofSubject(asked.runningFor)),
		"compare":    notRead("other clusters than this one"),
		"events": first(says("kwatch keeps no list of events, only the " +
			"issues it makes of them")),
		"use_trend": first(says("kwatch keeps no long history of use, " +
			"only the last readings")),
		"use_vs_set": only(asked.usedOfSet),
		"node_use":   only(asked.room),
		"image":      only(asked.latestImages),
		"disk_use":   only(asked.diskNow),
		"traffic": first(says("kwatch does not measure traffic, queues or " +
			"what users do")),
		"cost":        only(asked.costs),
		"alerts":      first(asked.alerting),
		"kwatch_self": only(asked.aboutItself),
		"explain":     only(asked.meaning),
	}
	maps.Copy(topicAnswers, selfTopics())
}

// byTopic answers the exact thing asked.
func (q asked) byTopic(kind question.Kind, out *AskResponse) bool {
	model := q.s.sources.model.Load()
	t, ok := topicAnswers[kind.Topic]
	if !ok || model == nil || kind.TopicLead < topicLead {
		return false
	}
	fact := t.tell(q, *model)
	if own := ownFacts[kind.Fact]; own != "" && kind.FactNear >= factNear {
		// One thing of the topic is asked, not the topic.
		fact, t.then = own, false
	}
	if fact == "" {
		return false
	}
	out.Sure, out.Kind = true, kind.Name
	if !t.then {
		out.facts = append(out.facts, kind.Name)
		out.Answer = sentence(fact)
		if kind.Name == "problems" {
			q.link(out, q.open())
		}
		return true
	}
	q.reply(kind.Name, out)
	out.Answer = strings.TrimSpace(sentence(fact) + " " + out.Answer)
	return true
}

// permissions tells the refusals; the roles themselves are not read.
func (q asked) permissions(inventory.Reader) string {
	return "kwatch does not read who may do what, only refusals it sees. " +
		q.mentioning("permission")
}

// mentioning tells the open problems that speak of the symptom, or that
// none does.
func (q asked) mentioning(topic string) string {
	s, ok := complaintOf[topic]
	if !ok {
		return ""
	}
	open := q.open()
	var about []incident.Incident
	for _, p := range open {
		if s.told.MatchString(q.wordsOf(p)) {
			about = append(about, p)
		}
	}
	switch {
	case len(about) == 1:
		return "One open problem mentions " + s.name + ": " +
			q.describe(about[0])
	case len(about) > 1:
		return fmt.Sprintf("Of the open problems, %d mention %s. ",
			len(about), s.name) + q.listOpen(about)
	}
	none := "No open problem mentions " + s.name
	if q.subject.name != "" {
		none = "No open problem of " + q.subject.label() + " mentions " +
			s.name
	}
	if len(open) == 0 {
		if q.subject.name == "" {
			return none + ", and nothing else is open"
		}
		if ready := q.readyNow(); ready != "" {
			return none + ", and nothing else of it is open. " + ready
		}
		return none
	}
	text, _ := q.problems()
	return none + ". " + text
}

func (q asked) recovered(inventory.Reader) string {
	open := q.open()
	of := ""
	if q.subject.name != "" {
		of = " for " + q.subject.label()
	}
	if len(open) == 0 {
		text, _ := q.latest()
		return "Nothing is open now" + of + ". " +
			strings.TrimPrefix(text, "Nothing is open now. ")
	}
	text, _ := q.problems()
	return "Still open. " + text
}

// restartsNow tells the restarts of the subject's containers, or the
// containers with the most.
func (q asked) restartsNow(m inventory.Reader) string {
	const since = ". kwatch counts them since each pod was created"
	if q.subject.name == "" {
		return strings.TrimSuffix(q.mostRestarts(m), ".") + since
	}
	var rows []string
	for _, id := range q.subject.ids {
		for _, pod := range incident.PodsOf(m, id, nil) {
			for _, c := range containerIDs(m, pod) {
				e, _ := m.Entity(c)
				row := fmt.Sprintf("%s %.0f", c.Name,
					number(e, kube.AttrRestarts))
				if !slices.Contains(rows, row) {
					rows = append(rows, row)
				}
			}
		}
	}
	if len(rows) == 0 {
		return ""
	}
	return "Restarts of " + q.subject.label() + ": " + listed(rows) + since
}

func (q asked) killedAndLimit(m inventory.Reader) string {
	said := q.killed(m)
	if limits := ofSubject(asked.limitsOf)(q, m); limits != "" {
		said += ". " + limits
	}
	return said
}

func (q asked) quotas(m inventory.Reader) string {
	var names []string
	for _, e := range q.within(m, kube.KindQuota) {
		names = append(names, spaced(e.ID))
	}
	if len(names) == 0 {
		return "kwatch sees no resource quota in " + q.space()
	}
	slices.Sort(names)
	return "Resource quotas: " + listed(names)
}

func (q asked) certificates(m inventory.Reader) string {
	if of := ofSubject(asked.certsOf)(q, m); of != "" {
		return of
	}
	return q.certsEnding(m) + ". kwatch reads the certificates " +
		"kept in Secrets, not the one a browser gets"
}

// covering lists the objects of a kind, or those that select the subject.
func (q asked) covering(
	m inventory.Reader, kind inventory.Kind, name, plural string,
) string {
	if q.subject.name != "" {
		return ofSelecting(kind, name)(q, m)
	}
	var names []string
	for _, e := range q.within(m, kind) {
		names = append(names, spaced(e.ID))
	}
	if len(names) == 0 {
		return "kwatch sees no " + name + " in " + q.space()
	}
	slices.Sort(names)
	return plural + ": " + strings.ReplaceAll(listed(names), ";", ",")
}

func (q asked) netpols(m inventory.Reader) string {
	return q.covering(m, kube.KindNetworkPolicy, "network policy",
		"Network policies")
}

func (q asked) budgets(m inventory.Reader) string {
	return q.covering(m, kube.KindPDB, "disruption budget",
		"Disruption budgets")
}

func (q asked) volumes(m inventory.Reader) string {
	if q.subject.name != "" {
		return ofSubject(asked.volumesOf)(q, m)
	}
	var waiting []string
	claims := q.within(m, kube.KindPVC)
	for _, e := range claims {
		if phase := text(e, kube.AttrPhase); phase != "Bound" {
			waiting = append(waiting, spaced(e.ID)+" ("+phase+")")
		}
	}
	switch {
	case len(claims) == 0:
		return "kwatch sees no volume claim in " + q.space()
	case len(waiting) > 0:
		slices.Sort(waiting)
		return "Volume claims that wait for a volume: " + listed(waiting)
	}
	return q.covering(m, kube.KindPVC, "volume claim",
		"No volume claim waits, all are bound")
}

// exposure tells the ports of the subject and what sends traffic to it.
func (q asked) exposure(m inventory.Reader) string {
	if q.subject.name == "" {
		return q.covering(m, kube.KindIngress, "Ingress", "Ingresses") +
			". " + q.openServices(m)
	}
	var parts []string
	for _, id := range q.subject.ids {
		if ports := q.portsOf(m, id); ports != "" {
			parts = append(parts, string(id.Kind)+" "+ports)
		}
	}
	if len(parts) == 0 {
		return ""
	}
	return q.subject.label() + ": " + strings.Join(parts, "; ") + ". " +
		q.usersText()
}

// rolledOut tells whether every wanted replica is ready, and the release.
func (q asked) rolledOut(m inventory.Reader) string {
	release, _ := q.changes()
	if q.subject.name == "" {
		return q.unfinished(m) + " " + release
	}
	for _, id := range q.subject.ids {
		e, ok := m.Entity(id)
		if !ok || !slices.Contains([]inventory.Kind{kube.KindDeployment,
			kube.KindStatefulSet, kube.KindDaemonSet}, id.Kind) {
			continue
		}
		want, ready := wantedReplicas(e), number(e, kube.AttrReadyReplicas)
		said := "Rolled out"
		if ready < want {
			said = "Not finished"
		}
		return fmt.Sprintf("%s: %.0f of %.0f replicas of %s are ready. %s",
			said, ready, want, q.subject.label(), release)
	}
	return ""
}

// unfinished names the workloads of the cluster or a namespace that miss
// ready replicas.
func (q asked) unfinished(m inventory.Reader) string {
	var late []string
	total := 0
	for _, kind := range []inventory.Kind{kube.KindDeployment,
		kube.KindStatefulSet, kube.KindDaemonSet} {
		for _, e := range q.within(m, kind) {
			total++
			want, ready := wantedReplicas(e), number(e, kube.AttrReadyReplicas)
			if ready < want {
				late = append(late, fmt.Sprintf("%s/%s (%.0f of %.0f ready)",
					e.ID.Namespace, e.ID.Name, ready, want))
			}
		}
	}
	switch {
	case total == 0:
		return "kwatch sees no workload in " + q.subject.label() + "."
	case len(late) == 0:
		return "No rollout is unfinished: every workload has its replicas " +
			"ready."
	}
	slices.Sort(late)
	text := strings.Join(late[:min(len(late), 5)], ", ")
	if more := len(late) - 5; more > 0 {
		text += fmt.Sprintf(" and %d more", more)
	}
	return "Not finished: " + text + ". All others have their replicas ready."
}

func (q asked) rollback(m inventory.Reader) string {
	for _, id := range q.subject.ids {
		if slices.Contains([]inventory.Kind{kube.KindDeployment,
			kube.KindStatefulSet, kube.KindDaemonSet}, id.Kind) {
			release, _ := q.changes()
			return "To go back to the previous version: kubectl rollout " +
				"undo " + string(id.Kind) + "/" + id.Name + " -n " +
				id.Namespace + ". " + release
		}
	}
	release, _ := q.changes()
	return "To go back to the previous version: kubectl rollout undo " +
		"deployment/<name> -n <namespace>, or helm rollback for a Helm " +
		"release. " + release
}

// usedOfSet compares the use with what the containers ask for.
func (q asked) usedOfSet(m inventory.Reader) string {
	var used, wanted, cpu, cpuWanted float64
	for _, e := range q.within(m, kube.KindContainer) {
		if q.subject.name != "" && !q.owns(m, e.ID) {
			continue
		}
		used += number(e, kube.AttrMemoryWorking)
		wanted += number(e, kube.AttrMemoryReq)
		cpu += number(e, kube.AttrCPUUsageMilli)
		cpuWanted += number(e, kube.AttrCPUReq)
	}
	if used == 0 && cpu == 0 {
		return ""
	}
	said := "The containers in " + q.subject.label() + " use " +
		memoryAmount(int64(used)) + " of memory and " +
		cpuAmount(int64(cpu)) + ", and request " +
		memoryAmount(int64(wanted)) + " and " + cpuAmount(int64(cpuWanted))
	if limits := ofSubject(asked.limitsOf)(q, m); limits != "" {
		return said + ". " + limits
	}
	if most := q.mostUnused(m); most != "" {
		said += ". " + most
	}
	return said
}

// owns reports a container of the subject.
func (q asked) owns(m inventory.Reader, c inventory.EntityID) bool {
	for _, id := range q.subject.ids {
		for _, pod := range incident.PodsOf(m, id, nil) {
			if slices.Contains(containerIDs(m, pod), c) {
				return true
			}
		}
	}
	return false
}

// meaning explains the word asked about, in general.
// twoTerms asks how two words differ.
var twoTerms = regexp.MustCompile(`\b(?:differ\w*|versus|vs|or)\b`)

func (q asked) meaning(inventory.Reader) string {
	var told []string
	for _, t := range terms {
		if t.words.MatchString(q.text) && !slices.Contains(told, t.means) {
			told = append(told, t.means)
		}
	}
	if len(told) > 1 && twoTerms.MatchString(q.text) {
		return told[0] + " " + told[1]
	}
	if len(told) == 0 {
		return ""
	}
	return told[0]
}

// readyNow is the replica count of the subject, the plainest sign that it
// runs.
func (q asked) readyNow() string {
	model := q.s.sources.model.Load()
	if model == nil {
		return ""
	}
	for _, id := range q.subject.ids {
		e, ok := (*model).Entity(id)
		if !ok || !slices.Contains([]inventory.Kind{kube.KindDeployment,
			kube.KindStatefulSet, kube.KindDaemonSet}, id.Kind) {
			continue
		}
		return fmt.Sprintf("%.0f of %.0f replicas are ready",
			number(e, kube.AttrReadyReplicas), wantedReplicas(e))
	}
	return ""
}

// orNone is ofSubject that says plainly when the workload has none.
func orNone(
	tell func(asked, inventory.Reader, inventory.EntityID) string, none string,
) func(asked, inventory.Reader) string {
	return func(q asked, m inventory.Reader) string {
		if fact := ofSubject(tell)(q, m); fact != "" ||
			q.readyNow() == "" {
			return fact
		}
		return q.subject.label() + " " + none
	}
}

// places tells the nodes of the subject, or how many pods each node runs.
func (q asked) places(m inventory.Reader) string {
	if q.subject.name != "" {
		return ofSubject(asked.nodesOf)(q, m)
	}
	var rows []string
	for _, n := range q.nodes(m) {
		rows = append(rows, n.name+" "+counted(n.pods, "pod"))
	}
	if len(rows) == 0 {
		return ""
	}
	return "Pods now: " + listed(rows) + ". kwatch does not keep where " +
		"they ran before"
}

// costs says that kwatch reads none, and tells the use when it is asked.
func (q asked) costs(inventory.Reader) string {
	const none = "kwatch does not read costs"
	if !measuredUse.MatchString(q.text) {
		return none
	}
	text, _ := q.metrics()
	return none + ". " + text
}

func (q asked) whoDid(inventory.Reader) string {
	said := "kwatch does not read who made a change"
	if ready := q.readyNow(); ready != "" {
		said += ". " + q.subject.label() + " is in the cluster: " + ready
	}
	return said
}

// taints tells the nodes that keep pods away.
func (q asked) taints(m inventory.Reader) string {
	var rows []string
	for _, id := range m.Entities(kube.KindNode) {
		if e, ok := m.Entity(id); ok && text(e, kube.AttrTaints) != "" {
			rows = append(rows, id.Name+" "+text(e, kube.AttrTaints))
		}
	}
	if len(rows) == 0 {
		return "No node has a taint"
	}
	slices.Sort(rows)
	return "Taints: " + listed(rows)
}

func (q asked) nodesAndTaints(m inventory.Reader) string {
	now := q.nodesNow(m)
	if now == "" {
		return ""
	}
	return strings.TrimSuffix(now, ".") + ". " + q.pastNodes() +
		q.taints(m)
}

func (q asked) pendingAndTaints(m inventory.Reader) string {
	return q.pending(m) + ". " + q.taints(m)
}

// configEdits tells the latest edit of a ConfigMap or Secret. kwatch sees
// that one was edited, never what a secret holds.
func (q asked) configEdits(m inventory.Reader) string {
	if q.subject.name != "" {
		said := q.lastChange()
		if said == "" {
			said = "kwatch saw no change of " + q.subject.label() +
				" itself. " + q.latestEdit(m)
		}
		if start := q.readAtStart(m); start != "" {
			said = start + ". " + said
		}
		return said
	}
	return q.latestEdit(m)
}

func (q asked) latestEdit(m inventory.Reader) string {
	since := q.now.Add(-incident.DefaultRemember)
	if q.period.Kind == question.PeriodDated {
		since = q.period.From
	}
	var last inventory.Change
	for _, kind := range []inventory.Kind{kube.KindConfigMap,
		kube.KindSecret} {
		for _, e := range q.within(m, kind) {
			for _, c := range m.Changes(e.ID, since) {
				if !c.Created && c.At.After(last.At) &&
					(q.period.Kind != question.PeriodDated ||
						c.At.Before(q.period.To)) {
					last = c
				}
			}
		}
	}
	if last.At.IsZero() {
		return "kwatch saw no ConfigMap or Secret edited." +
			q.watched(since)
	}
	return "The last ConfigMap or Secret edited: " +
		string(last.Entity.Kind) + " " + spaced(last.Entity) + " at " +
		q.when(last.At)
}
