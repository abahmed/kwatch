package compose

import (
	"strings"
	"time"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/notification"
	"github.com/abahmed/kwatch/internal/rootcause/explain"
)

// maxSummaryNamed bounds how many existing problems the startup
// summary describes one by one.
const maxSummaryNamed = 5

// StartupKey is the conversation key of the startup summary sent at at.
// Each session gets its own key, so a restart never reuses the previous
// session's conversation or paging alert.
func StartupKey(at time.Time) string {
	return notification.SummaryKeyPrefix + at.UTC().Format("20060102T150405.000Z")
}

// StartupSummary is one message listing the incidents that already existed
// when kwatch started, instead of one alert each. Its key is derived from
// now; see StartupKey.
//
// Each listed incident keeps its own conversation: its later updates and
// its resolve are sent under the incident's key, not under the summary.
// The summary itself is closed by StartupResolved once every listed
// incident has resolved.
func (w Writer) StartupSummary(
	decisions []incident.Decision, now time.Time,
) notification.Message {
	// The caller's order is its own; the summary sorts a copy.
	decisions = append([]incident.Decision(nil), decisions...)
	sortByImpact(decisions)
	mark, status := notification.MarkerLow, notification.StatusLow
	if len(decisions) > 0 {
		mark = marker(decisions[0].Incident)
		status = tierStatus(decisions[0].Incident.Tier)
	}
	sentences := []sentence{{part: partLead, text: "kwatch" +
		w.clusterTag() + " started and found " +
		plural(len(decisions), "problem") + " that " +
		"began before it was watching."}}
	// The lead named the cluster; the listed titles do not repeat it.
	sentences = append(sentences, w.digestTitles(decisions, now, "")...)
	sentences = append(sentences, sentence{part: partAction,
		text: eachOwn(len(decisions))})
	msg := notification.Message{
		Key: StartupKey(now), Revision: 1, Status: status, Opens: true,
		Route: summaryRoute(decisions, nil),
	}
	fill(&msg, mark, sentences)
	msg.Doc = w.listDoc(mark, "kwatch started", []string{countFact(
		len(decisions), "problem") + " began before it was watching"},
		decisions, now)
	return w.linkedList(msg)
}

// eachOwnMessage closes a message that lists several incidents, and
// oneOwnMessage one that lists a single incident.
const (
	eachOwnMessage = "Each one alerts on its own when it changes or " +
		"resolves."
	oneOwnMessage = "It alerts on its own when it changes or resolves."
)

// eachOwn is the closing line of a list of n incidents.
func eachOwn(n int) string {
	if n == 1 {
		return oneOwnMessage
	}
	return eachOwnMessage
}

// RollupKey is the conversation key of the roll-up sent at at.
func RollupKey(at time.Time) string {
	return notification.RollupKeyPrefix + at.UTC().Format("20060102T150405.000Z")
}

// Rollup is one message for several incidents announced at the same
// moment, instead of one message each. Like the startup summary it only
// names them: each keeps its own conversation for its updates and its
// resolve, and RollupResolved closes the roll-up once all have resolved.
func (w Writer) Rollup(
	decisions []incident.Decision, now time.Time,
) notification.Message {
	decisions = append([]incident.Decision(nil), decisions...)
	sortByImpact(decisions)
	mark, status := notification.MarkerLow, notification.StatusLow
	if len(decisions) > 0 {
		mark = marker(decisions[0].Incident)
		status = tierStatus(decisions[0].Incident.Tier)
	}
	titles := w.digestTitles(decisions, now, "")
	sentences := []sentence{{part: partLead, text: "kwatch" +
		w.clusterTag() + " found " + plural(len(decisions), "new problem") +
		" at the same time.",
		shortSwap: [2]string{" at the same time.",
			rollupShort(decisions, titles, now)}}}
	sentences = append(sentences, titles...)
	sentences = append(sentences, sentence{part: partAction,
		text: eachOwn(len(decisions))})
	msg := notification.Message{
		Key: RollupKey(now), Revision: 1, Status: status, Opens: true,
		Route: summaryRoute(decisions, nil),
	}
	fill(&msg, mark, sentences)
	msg.Doc = w.listDoc(mark, "kwatch roll-up", []string{countFact(
		len(decisions), "new problem") + " at the same time"},
		decisions, now)
	return w.linkedList(msg)
}

// RollupResolved closes the roll-up with key once every incident it
// listed has resolved.
func (w Writer) RollupResolved(key string, count int) notification.Message {
	msg := notification.Message{
		Key: key, Revision: 2, Status: notification.StatusResolved,
	}
	fill(&msg, notification.MarkerResolved, []sentence{{part: partLead,
		text: sentenceCase("all " + plural(count, "problem") +
			" found at the same time have resolved")}})
	return msg
}

// DigestKey is the conversation key of the digest sent at at. Each digest
// is its own conversation; nothing ever updates or resolves it.
func DigestKey(at time.Time) string {
	return notification.DigestKeyPrefix + at.UTC().Format("20060102T150405.000Z")
}

// Digest is one message for the low-priority incidents of the last
// window: the ones that opened, at their current state, the ones an
// earlier digest listed that have resolved, and the workloads whose pods
// never become ready, found since the last digest. None of them
// interrupts on its own. Configuration advice is not part of it.
func (w Writer) Digest(
	opened, resolved []incident.Decision, risks []detection.Finding,
	now time.Time,
) notification.Message {
	return w.DigestWith(opened, resolved, risks, DigestExtras{}, now)
}

// DigestWith is Digest with its extras: the problems an earlier digest
// listed that are still open, and the summary of a cluster wake-up.
func (w Writer) DigestWith(
	opened, resolved []incident.Decision, risks []detection.Finding,
	extras DigestExtras, now time.Time,
) notification.Message {
	opened = append([]incident.Decision(nil), opened...)
	sortByImpact(opened)
	risks = neverReady(risks)
	counts := digestCounts(opened, resolved, risks, extras)
	sentences := []sentence{{part: partLead, text: "kwatch summary" +
		w.clusterTag() + ": " + joinWords(counts) + "."}}
	if extras.Wake != nil {
		sentences = append(sentences, sentence{part: partProof,
			text: extras.Wake.Text()})
	}
	list := foldLeftovers(opened, extras)
	sentences = append(sentences, w.digestTitles(list.opened, now, "")...)
	sentences = append(sentences, lineSentences(list.full)...)
	sentences = append(sentences, lineSentences(list.ongoing)...)
	sentences = append(sentences, ongoingSentences(list.extras, now)...)
	sentences = append(sentences, lineSentences(list.same)...)
	sentences = append(sentences,
		w.digestTitles(resolved, now, "Resolved: ")...)
	sentences = append(sentences, riskTitles(risks)...)
	sentences = append(sentences, urgencySentences(
		len(opened)+len(extras.Ongoing)+len(extras.Unchanged)+
			riskWorkloads(risks))...)
	msg := notification.Message{
		Key: DigestKey(now), Revision: 1, Status: notification.StatusLow,
		Opens: true,
		Route: summaryRoute(append(append([]incident.Decision(nil),
			opened...), resolved...), risks),
	}
	fill(&msg, notification.MarkerLow, sentences)
	msg.Doc = w.digestDoc(opened, resolved, risks, extras, now)
	msg.Listed = &notification.Listed{Lines: len(msg.Lines),
		Summaries: summaryLines(extras.Wake, list)}
	return w.linkedList(msg)
}

// urgencySentences close a digest that lists open problems: none of them
// interrupts, and one that gets worse gets its own message. A digest of
// one problem says "It", and one with nothing open says nothing.
func urgencySentences(open int) []sentence {
	text := ""
	switch {
	case open == 1:
		text = "Not urgent: kwatch alerts on its own if it gets worse."
	case open > 1:
		text = "None is urgent: kwatch alerts on its own if one gets " +
			"worse."
	}
	if text == "" {
		return nil
	}
	return []sentence{{part: partAction, text: text}}
}

// digestCounts are the phrases of the lead sentence: how many problems
// of each kind the digest carries.
func digestCounts(
	opened, resolved []incident.Decision, risks []detection.Finding,
	extras DigestExtras,
) []string {
	var counts []string
	fresh := NewProblems(opened)
	if fresh > 0 {
		counts = append(counts,
			plural(fresh, "new low-priority problem"))
	}
	// A reminder or a return in the window is a problem already told, so
	// it counts as still open, as the audit's Listed.Ongoing does.
	n := len(extras.Ongoing) + len(extras.Unchanged) + len(opened) - fresh
	if n > 0 {
		counts = append(counts, plural(n, "problem")+" still open")
	}
	if len(resolved) > 0 {
		counts = append(counts, plural(len(resolved), "problem")+" resolved")
	}
	if len(risks) > 0 {
		counts = append(counts, plural(riskWorkloads(risks), "workload")+
			" with pods that never become ready")
	}
	if extras.Wake != nil && len(counts) == 0 {
		counts = append(counts, extras.Wake.Kind())
	}
	return counts
}

// NewProblems counts the decisions that announce an incident for the
// first time. The others are reminders and returns of problems already
// told. The digest's lead sentence and its audit's Listed.Opened both
// count this way.
func NewProblems(decisions []incident.Decision) int {
	count := 0
	for _, d := range decisions {
		if d.Action == incident.Announce {
			count++
		}
	}
	return count
}

// digestTitles lists up to maxSummaryNamed incidents by their title,
// as its own message leads with it (listWriter).
func (w Writer) digestTitles(
	decisions []incident.Decision, now time.Time, prefix string,
) []sentence {
	var out []sentence
	decisions = append([]incident.Decision(nil), decisions...)
	sortByImpact(decisions)
	for i, d := range decisions {
		if i == maxSummaryNamed {
			out = append(out, sentence{part: partProof,
				text: sentenceCase(numberWord(len(decisions)-i) + " more " +
					verb(len(decisions)-i, "is", "are") + " not shown")})
			break
		}
		out = append(out, sentence{part: partProof,
			text: prefix + withUsualTail(withOwnQuote(withOwnCause(
				markedTitle(w.listWriter().Write(d, now)), d, now), d, now),
				d)})
	}
	return mergeTitles(out)
}

// joinWords joins two or three phrases with commas and "and".
func joinWords(words []string) string {
	switch len(words) {
	case 0:
		return "nothing"
	case 1:
		return words[0]
	}
	return strings.Join(words[:len(words)-1], ", ") + " and " +
		words[len(words)-1]
}

// StartupResolved closes the startup summary with key once every incident
// it listed has resolved.
func (w Writer) StartupResolved(key string, count int) notification.Message {
	msg := notification.Message{
		Key: key, Revision: 2, Status: notification.StatusResolved,
	}
	text := "all " + plural(count, "problem") + " found when kwatch" +
		w.clusterTag() + " started have resolved"
	if count == 1 {
		text = "the problem found when kwatch" + w.clusterTag() +
			" started has resolved"
	}
	fill(&msg, notification.MarkerResolved, []sentence{{part: partLead,
		text: sentenceCase(text)}})
	return msg
}

// ownRootCauses are the rules whose cause is the root's own state, which
// the lead leaves out: the digest line says it, so the cause is not lost.
var ownRootCauses = map[string]string{
	explain.RuleClaimRestoresFromSnapshot: "it is restored from a " +
		"snapshot whose deletion waits for it",
	explain.RuleCallsUnservedPort: "it calls a port the Service does " +
		"not have",
}

// withOwnCause adds the cause of an own-root rule to a digest title
// whose lead leaves it out. A cause kwatch could not confirm is never
// said as a fact.
func withOwnCause(
	title string, d incident.Decision, now time.Time,
) string {
	cause := d.Incident.Cause
	if cause == nil || d.Incident.Cause.Root != d.Incident.Root ||
		unconfirmedCause(cause) {
		return title
	}
	words, ok := ownRootCauses[cause.Rule]
	if ownLogCause(cause) && explain.KubeletAnswer(cause.Mode) {
		words, ok = ownLogClassWords[string(cause.Mode)]
	}
	if !ok || leadSaysWhy(d, now) {
		return title
	}
	return strings.TrimSuffix(title, ".") + "; " + words + "."
}

// leadSaysWhy reports a title that is the incident's lead and already
// says why (chosenLead), so the cause is not said after it again.
func leadSaysWhy(d incident.Decision, now time.Time) bool {
	if d.Action == incident.Resolve || d.Action == incident.Update {
		return false
	}
	_, why := chosenLead(aboutNewFailure(gatherFacts(d, now, nil)))
	return why
}
