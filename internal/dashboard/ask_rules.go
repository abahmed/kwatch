package dashboard

import (
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/question"
)

// The questions rules read better than the model does.
var (
	orderWords = regexp.MustCompile(`^it restart(?: now| please)?[.! ]*$|` +
		`^(?:please |(?:can|could) (?:you|u) |pls |plz |can (?:i|we) |` +
		`kwatch,? |i |we |just |need to |have to |want to |wanna |` +
		`going to |let's |go ahead and )*(?:(?:restart|delete|remove|` +
		`scale|roll ?back|undo|revert|redeploy|stop|stopping|kill|drain|cordon|` +
		`reset|clear|clean ?up|halt|pause|freeze|suspend|hold|` +
		`shut ?down)\b|take \S+(?: \S+)? (?:down|offline)\b)`)
	// restartCount is a question about restarts, not an order.
	restartCount = regexp.MustCompile(`\brestart (?:count|history|reason|` +
		`loop)|\bstop (?:giving|telling|showing|saying|asking|sending)\b`)
	// repairAsked wants the way to do it, or has a failure to undo.
	repairAsked = regexp.MustCompile(`\bhow (?:do|can|to)\b|\b(?:cmd|` +
		`command|way to)\b|\bdied\b|\bagain\b.*\bre-?run\b`)
	futureWords = regexp.MustCompile(`^will\b|\bwill (?:it|this|there|` +
		`we|the|\S+) .*\b(?:crash|fail|break|happen|go down|again)|` +
		`\bgoing to (?:crash|fail|break|go down|happen)`)
	// errorsInLog asks for the errors of a named workload's log.
	errorsInLog = regexp.MustCompile(`\berrors?\b.*\blogs?\b|` +
		`\blogs?\b.*\berrors?\b`)
	// printed asks for the lines a program wrote, named or not.
	printed = regexp.MustCompile(`\bstack ?traces?\b|\bprinted\b|` +
		`\b(?:standard|std) ?(?:output|out|err)\b`)
	// releaseDone asks whether the last release has ended.
	releaseDone = regexp.MustCompile(`\b(?:deploy(?:ment|s)?|rollout|` +
		`release|upgrade|update)\b(?: \w+){0,3} (?:finish\w*|done|` +
		`complete\w*|over)\b|\bhas .*\b(?:deploy|rollout|release)\b.*` +
		`\bended\b`)
	toldWords = regexp.MustCompile(`\bwho (?:got|was|has been|is|did ` +
		`(?:it|you|kwatch)) ?(?:paged?|told|tell|notified|notify|` +
		`alerted|alert)\b|\b(?:was|has) (?:anyone|anybody|someone) ` +
		`(?:been )?(?:paged|told|notified|alerted)\b`)
)

// byRule answers orders, the future, error texts, who was told, who uses
// what and a bare name; it reports whether it did.
func (q asked) byRule(spoken string, out *AskResponse) bool {
	switch {
	case q.subject.name != "" && removalWords.MatchString(q.text):
		// Who would miss it: the workloads that use it.
		out.Kind, out.Answer = "impact", q.usersText()
		out.facts = []string{"impact"}
	case q.causeAndRepair(out):
	case q.clearly(out):
	case q.orders():
		q.takeOrder(out)
	case futureWords.MatchString(q.text) && (q.subject.name == "" ||
		!whoFeels.MatchString(q.text)):
		q.period = question.Period{Name: "now", Kind: question.PeriodNow}
		out.Kind = "problems"
		q.reply(out.Kind, out)
		out.Answer = "kwatch reports what is happening now, not what " +
			"will happen. " + out.Answer
	case printed.MatchString(q.text):
		out.Kind = "logs"
		q.reply(out.Kind, out)
	case errorWords.MatchString(q.text) ||
		q.subject.name != "" && errorsInLog.MatchString(q.text):
		q.errors(out)
	case toldWords.MatchString(q.text):
		out.Kind = "told"
		out.facts = []string{"problems"}
		text, about := q.told()
		out.Answer = text
		q.link(out, about)
	default:
		return q.byLink(spoken, out)
	}
	return true
}

// takeOrder answers an order: kwatch only reads, so it says how to do it.
func (q asked) takeOrder(out *AskResponse) {
	q.period = question.Period{Name: "now", Kind: question.PeriodNow}
	out.Kind = "fix"
	out.facts = []string{"other"}
	if topic := q.outside(); topic != "" {
		out.Kind, out.Answer = "other", topic
		return
	}
	if brokenWords.MatchString(q.text) {
		// "Restart the crashed pod" wants the repair.
		out.facts = nil
		q.reply("fix", out)
		out.Answer = "kwatch only reads the cluster. " + out.Answer
		return
	}
	if q.subject.whole() {
		// The fix of whatever is most urgent is not this order.
		out.Answer = "kwatch only reads the cluster, so it can't do " +
			"that for you."
		return
	}
	q.link(out, q.fixNamed(out))
	out.Answer = "kwatch only reads the cluster. " + out.Answer
	if len(q.open()) == 0 {
		q.byHand(out)
		if strings.HasPrefix(out.Command, "kubectl rollout") &&
			repairAsked.MatchString(q.text) {
			// The command is the repair that was asked for.
			out.facts = []string{"fix"}
		}
	}
}

// byLink answers how far a release is, who uses what, what it needs, and a
// bare name; it reports whether it did.
func (q asked) byLink(spoken string, out *AskResponse) bool {
	users, needs := q.linkQuestion(spoken)
	switch {
	case q.subject.name == "" && releaseDone.MatchString(q.text):
		// How far the last release is, with its verdict.
		text, about := q.changes()
		out.Kind, out.Answer = "state", text
		out.facts = []string{"state"}
		q.link(out, about)
	case q.subject.name == "" && runningWords.MatchString(q.text):
		out.Kind, out.Answer = "state", q.state()
		out.facts = []string{"state"}
	case users && (len(q.open()) == 0 || q.users() != ""):
		out.Kind, out.Answer = "impact", q.usersText()
		out.facts = []string{"impact"}
		if q.alsoBroken() {
			wrong, about := q.wrongNow()
			out.Answer = closed(out.Answer) + " " + wrong
			out.facts = append(out.facts, "problems")
			q.link(out, about)
		}
	case (needs || q.subject.name != "" && outgoing.MatchString(q.text)) &&
		!plainSettings.MatchString(q.text):
		out.Kind, out.Answer = "state", q.needsText()
		out.facts = []string{"state"}
	case q.plainly(out):
	case q.byPhrase(out):
	case q.bareName(spoken):
		out.Kind = "problems"
		q.reply(out.Kind, out)
	default:
		return false
	}
	return true
}

// orders reports a question that wants something done to the cluster.
func (q asked) orders() bool {
	if restartCount.MatchString(q.text) {
		return false
	}
	return orderWords.MatchString(q.text) ||
		serviceWork.MatchString(q.text) && !brokenWords.MatchString(q.text)
}

// bareName reports a question that is only a name, such as "api??".
func (q asked) bareName(spoken string) bool {
	words := slices.DeleteFunc(strings.Fields(spoken),
		func(w string) bool { return w == "the" || w == "/" })
	return len(words) > 0 && !slices.ContainsFunc(words,
		func(w string) bool {
			return w != strings.ToLower(q.subject.name) &&
				w != strings.ToLower(q.subject.namespace)
		})
}

var toldStateWords = map[string]string{"sent": "sent", "failed": "failed",
	"pending": "waiting to be sent", "open": "paged",
	"closed": "paged and closed"}

// told is where the issue's messages went, from the delivery trail.
func (q asked) told() (string, []incident.Incident) {
	list := q.open()
	if len(list) == 0 {
		list = q.recorded()
	}
	if len(list) == 0 {
		return "kwatch holds no issue for " + q.subject.label() + ".", nil
	}
	p := list[0]
	var parts []string
	if d := q.s.detailOf(q.v, p); d.Summary != nil {
		for _, t := range d.Summary.Told {
			part := t.Name + ": " + toldStateWords[t.State]
			if !t.At.IsZero() {
				part += " at " + q.when(t.At)
			}
			parts = append(parts, part)
		}
	}
	if len(parts) == 0 {
		return "kwatch has no record of who was told about this issue.",
			list[:1]
	}
	title := strings.TrimSuffix(titleFor(p, q.s.texts.redact), ".")
	return title + ". " + sentence(strings.Join(parts, "; ")) + q.others(),
		list[:1]
}

// firstRunSince is when kwatch began to watch, known only while it has
// not restarted yet.
func (q asked) firstRunSince() (time.Time, bool) {
	report, ok := q.s.selfReport()
	if !ok || report.LastStop != nil || report.StartedAt.IsZero() {
		return time.Time{}, false
	}
	return report.StartedAt, true
}

// watched notes when kwatch began, if the period starts before that.
func (q asked) watched(from time.Time) string {
	since, ok := q.firstRunSince()
	if !ok || (!from.IsZero() && !from.Before(since)) {
		return ""
	}
	return " kwatch has watched this cluster since " + q.when(since) + "."
}

// startedSlack is how soon after kwatch began a start is only the first
// time it looked.
const startedSlack = 2 * time.Minute

// seenOnly reports an onset kwatch can't tell: already broken when it
// first looked.
func (q asked) seenOnly(start time.Time) bool {
	since, ok := q.firstRunSince()
	return ok && !start.Before(since) && start.Sub(since) < startedSlack
}
