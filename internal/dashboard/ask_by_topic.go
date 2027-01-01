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

// costs says that kwatch reads none, and tells the use when it is asked.
func (q asked) costs(inventory.Reader) string {
	const none = "kwatch does not read costs"
	if !measuredUse.MatchString(q.text) {
		return none
	}
	text, _ := q.metrics()
	return none + ". " + text
}
