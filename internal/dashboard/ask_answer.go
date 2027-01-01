package dashboard

import (
	"cmp"
	"context"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/question"
)

// asked is one question with what it is about.
type asked struct {
	ctx  context.Context
	s    *Server
	v    *incident.View
	now  time.Time
	zone *time.Location
	// text is in lower case, the subject's name written as "it".
	text    string
	subject askSubject
	period  question.Period
}

// clockNow is a time that is not asked about: when the person writes ("it's
// 3am and I got paged"), or a number that is no time ("about 3 restarts").
var clockNow = regexp.MustCompile(`(?i)\bit(?:'?s| is) \d{1,2}(?::\d\d)? ?` +
	`(?:am|pm)\b|\babout \d+ (?:restarts?|pods?|replicas?|errors?|alerts?|` +
	`nodes?|containers?|problems?|issues?)\b`)

// answer is the one answer to text: facts kwatch holds, in its words.
func (s *Server) answer(
	ctx context.Context, v *incident.View, reader Questions,
	text string, zone *time.Location,
) AskResponse {
	now := s.now.Now()
	names := s.askNames(v.Incidents())
	subject, spoken := names.subjectOf(text, reader.Known)
	period := question.ReadPeriod(clockNow.ReplaceAllString(text, " "),
		now, zone)
	kind := reader.Kind(reader.Clean(spoken, names.kindOfWord(subject)))
	q := asked{ctx: ctx, s: s, v: v, now: now, zone: zone,
		text: subject.nameless(text), subject: subject, period: period}
	if kind.Also == "" && kind.Name != "problems" && q.alsoBroken() {
		kind.Also = "problems"
	}
	list := names.listed(spoken)
	if len(list) > 0 {
		// One fact for each workload, not two for the first.
		kind.Also = ""
	}
	out := AskResponse{Kind: kind.Name, Period: period.Name,
		Sure: kind.Lead >= sureLead, Links: []AskLink{}}
	r := reading{names: names, reader: reader, text: text, spoken: spoken,
		kind: kind, list: list}
	ruled := q.settled(r, &out)
	if !ruled {
		q.read(r, &out)
	}
	q.finish(r, ruled, &out)
	return out
}

// reading is how one question was understood.
type reading struct {
	names  askNames
	reader Questions
	// text is as it was typed, spoken is what the model reads.
	text, spoken string
	kind         question.Kind
	// list is the workloads, when the question names several.
	list []askSubject
}

// settled gives the answers that do not rest on the model's reading; it
// reports whether one did.
func (q asked) settled(r reading, out *AskResponse) bool {
	lower := strings.ToLower(r.text)
	if secretValue.MatchString(lower) && !secretPlace.MatchString(lower) {
		out.Sure, out.Kind = true, "other"
		out.facts = []string{"other"}
		out.Answer = "kwatch never reads the value of a secret."
		return true
	}
	if len(q.subject.choices) > 0 {
		out.Sure = false
		out.Answer = "Do you mean " + eitherOf(q.subject.choices) + "?"
		return true
	}
	return q.explains(out) || q.scanned(out) ||
		!ownTopic(r.kind) && q.ownLicense(out)
}

// oneThing reports a question with one thing to tell about one known subject.
func (q asked) oneThing(r reading) bool {
	return len(r.list) == 0 && q.subject.unknown == "" &&
		(!q.asksTwo() || q.tellsThenAsks())
}

// onlyUnknown reports a question that can only be about something kwatch
// does not have.
func (q asked) onlyUnknown(r reading) bool {
	return q.subject.unknown != "" && q.subject.name == "" &&
		!q.plainWord(r.reader) && !tellsTheRest[r.kind.Name]
}

// read answers what the model understood.
func (q asked) read(r reading, out *AskResponse) {
	if q.s.stillReading() && !q.onlyUnknown(r) {
		out.Answer = "kwatch is still reading the cluster, so it can't " +
			"say yet."
		return
	}
	if !q.s.stillReading() && q.readPlain(r, out) {
		return
	}
	if q.onlyUnknown(r) {
		out.Answer = q.notFound() + "."
		return
	}
	if q.halves(r.text, q.half(r), out) {
		out.Sure = true
	} else {
		q.tell(r.spoken, r.kind, out)
		q.eachNamed(r.list, r.spoken, r.kind, out)
	}
	if r.kind.Topic == "" {
		q.topicFact(out)
	}
}

// readPlain answers a repair, an exact topic, or a question about the nodes
// or the cluster; it reports whether it did.
func (q asked) readPlain(r reading, out *AskResponse) bool {
	if r.kind.Name == "fix" && q.fixFirst(r.list, out) ||
		q.oneThing(r) && q.byTopic(r.kind, out) {
		return true
	}
	if q.agreed(r.kind, out, func(try *AskResponse) bool {
		return q.aboutNodes(try) || q.aboutCluster(try)
	}) {
		out.Sure = true
		return true
	}
	return false
}

// half reads one half of a question; one that names nothing is about the
// subject of the whole.
func (q asked) half(r reading) func(string) (
	askSubject, string, question.Kind,
) {
	return func(half string) (askSubject, string, question.Kind) {
		of, spoken := r.names.subjectOf(half, r.reader.Known)
		if of.name == "" && of.namespace == "" {
			of = q.subject
		}
		return of, spoken, r.reader.Kind(r.reader.Clean(spoken,
			r.names.kindOfWord(of)))
	}
}

func (q asked) notFound() string {
	return "kwatch finds no workload, service or namespace named " +
		q.subject.unknown
}

// finish puts beside the answer what else may have been meant, and says
// what it is about.
func (q asked) finish(r reading, ruled bool, out *AskResponse) {
	if !q.bareName(r.spoken) {
		q.offerRest(r.kind, out)
		if !ruled && !q.s.stillReading() && q.oneThing(r) {
			q.orAsk(r.kind, out)
		}
	}
	q.nameIt(out)
	if r.kind.FactNear >= factNear && len(q.subject.choices) == 0 &&
		!q.s.stillReading() {
		out.More = moreFacts[r.kind.Fact]
	}
	if q.subject.unknown != "" && q.subject.name == "" && out.Sure &&
		len(out.facts) > 0 && out.facts[0] != "other" {
		out.Answer = q.notFound() + ". In the whole cluster: " + out.Answer
	}
}

// tellsTheRest are the kinds still answered when the question names
// something kwatch does not have: what is wrong and what is used in the
// whole cluster may explain it, and "other" is about no object at all. The
// state, log or repair of an unknown name can only be its own.
var tellsTheRest = map[string]bool{"problems": true, "metrics": true,
	"other": true}

// plainWord reports that the name kwatch does not know is an everyday
// word: "the database" may be any workload, so the question still stands.
func (q asked) plainWord(reader Questions) bool {
	return !strings.Contains(q.subject.unknown, "-") &&
		reader.Known(q.subject.unknown)
}

// plainLead is the lead from which the other readings are not offered beside
// the answer.
const plainLead = .7

// tell answers one question: a rule when its words are plain, else the
// kind the model read.
func (q asked) tell(spoken string, kind question.Kind, out *AskResponse) {
	switch {
	case !q.bareName(spoken) && q.byTopic(kind, out):
	case q.bareName(spoken):
		out.Sure, out.Kind = true, "problems"
		q.reply(out.Kind, out)
	case q.byWords(spoken, kind, out):
		out.Sure = true
	case out.Sure && kind.Also != "" && q.asksTwo():
		q.both(kind, out)
	case !out.Sure && q.unsureOrder(spoken, kind, out):
		out.Sure = true
	case !out.Sure && kind.Next == "":
		q.clarify(kind, out)
	case kind.Also == "changes" && kind.Name == "state" && !q.holdsState():
		// Which version is out, with no workload named: the last release.
		q.both(kind, out)
	case kind.Lead < plainLead && kind.Next != "":
		q.withOthers(kind, out)
	default:
		q.reply(kind.Name, out)
	}
}

// byWords answers by a rule the model's reading agrees with.
func (q asked) byWords(
	spoken string, kind question.Kind, out *AskResponse,
) bool {
	if (kind.Name == "problems" || kind.Name == "fix") &&
		q.causeAndRepair(out) {
		return true
	}
	return q.agreed(kind, out, func(try *AskResponse) bool {
		return q.byRule(spoken, try)
	}) || q.agreed(kind, out, func(try *AskResponse) bool {
		return q.figures(kind, try)
	})
}

// unsureOrder answers what is plain by its words while the model is not
// certain: what kwatch does not do, and an order, which has one answer
// whichever of the two it reads as.
func (q asked) unsureOrder(
	spoken string, kind question.Kind, out *AskResponse,
) bool {
	if kind.Name == "other" && q.outside() != "" {
		out.Sure = true
		q.reply("other", out)
		return true
	}
	return (kind.Name == "fix" || kind.Name == "other") &&
		q.subject.name != "" && q.orders() && q.byRule(spoken, out)
}

// agreed keeps a rule's answer only when it tells the fact the model read.
// Rules know wordings, the model knows meaning: where they differed on new
// questions the model was right nine times in ten.
func (q asked) agreed(
	kind question.Kind, out *AskResponse, rule func(*AskResponse) bool,
) bool {
	try := *out
	if !rule(&try) {
		return false
	}
	if try.alike != "" && try.alike == kind.Name {
		// The same answer serves both readings.
		try.facts = []string{kind.Name}
	}
	if kind.Name != "" && len(try.facts) > 0 &&
		(!slices.Contains(try.facts, kind.Name) ||
			len(try.facts) > 1 && !q.asksTwo()) {
		return false
	}
	*out = try
	return true
}

// nameIt says which name a mistyped one was read as.
func (q asked) nameIt(out *AskResponse) {
	if q.subject.corrected && !strings.Contains(out.Answer,
		cmp.Or(q.subject.name, q.subject.namespace)) {
		out.Answer = "For " + q.subject.label() + ": " + out.Answer
	}
}

func (s *Server) stillReading() bool {
	report, ok := s.selfReport()
	return ok && report.Startup != nil && !report.Startup.Done
}

func (q asked) reply(kind string, out *AskResponse) {
	out.facts = append(out.facts, kind)
	var about []incident.Incident
	switch kind {
	case "problems":
		out.Answer, about = q.problems()
		if len(about) == 0 && q.subject.name != "" &&
			guardWords.MatchString(q.text) {
			out.Answer = strings.TrimSpace(out.Answer + " " + q.allSettings())
		}
	case "changes":
		out.Answer, about = q.changes()
	case "impact":
		out.Answer, about = q.impact()
	case "fix":
		about = q.fixNamed(out)
	case "logs":
		about = q.logs(out)
	case "state":
		out.Answer = q.state()
	case "metrics":
		out.Answer, about = q.metrics()
	default:
		out.Answer = cmp.Or(q.outside(), q.beyond())
	}
	q.link(out, about)
}

func (q asked) link(out *AskResponse, about []incident.Incident) {
	for _, p := range about[:min(len(about), 3)] {
		title, _ := shortText(titleFor(p, q.s.texts.redact), maxInsightText)
		out.Links = append(out.Links, AskLink{ID: p.ID, Title: title})
	}
}
